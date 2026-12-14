// Package vdistance computes how far an installed package version is behind
// the latest release, in the encoding BOMHort issue #509 proposes:
//
//	0 current · 1 patch · 2 minor · 3 major · 255 unknown
//
// The rule is "never guess". A version that cannot be read in its
// ecosystem's syntax (a range, a missing version, a literal "unknown") gives
// Unknown together with a machine-readable reason, so a caller can report
// "not evaluated: version_range" instead of a silent zero.
//
// Only the standard library is used.
package vdistance

import (
	"strings"
)

// Code is the #509 distance encoding.
type Code uint8

const (
	Current Code = 0
	Patch   Code = 1
	Minor   Code = 2
	Major   Code = 3
	Unknown Code = 255
)

func (c Code) String() string {
	switch c {
	case Current:
		return "current"
	case Patch:
		return "patch"
	case Minor:
		return "minor"
	case Major:
		return "major"
	}
	return "unknown"
}

// Reasons for Unknown, and notes on a known distance.
const (
	ReasonNoVersion   = "no_version"    // installed version empty or a placeholder ("unknown")
	ReasonRange       = "version_range" // "^4.17.21", ">= 7.2, < 8", "1.x"
	ReasonUnparseable = "unparseable"   // not valid in the ecosystem's syntax
	ReasonNoLatest    = "no_latest"     // the source gave no latest version
	ReasonEcosystem   = "unsupported_ecosystem"

	NoteAhead      = "ahead_of_latest" // installed is newer than latest (e.g. a pre-release of the next version)
	NotePrerelease = "prerelease"      // installed is a pre-release of the latest version
	NotePseudo     = "go_pseudo_version"
	NoteQualifier  = "unknown_qualifier_ignored" // Maven "1.0.0.jre8"
	NoteEpoch      = "different_epoch"           // PyPI "1!2.0" vs "3.0"
)

// Result is a distance with the reason (for Unknown) or a note.
type Result struct {
	Code   Code
	Reason string
}

// Distance returns how far installed is behind latest. ecosystem is the PURL
// type: golang, npm, cargo, nuget, pypi or maven. latest is the source's
// default version, which is never a pre-release in deps.dev or the
// registries; pre-releases are not treated as newer.
func Distance(ecosystem, installed, latest string) Result {
	installed, latest = strings.TrimSpace(installed), strings.TrimSpace(latest)
	if isPlaceholder(installed) {
		return Result{Unknown, ReasonNoVersion}
	}
	if looksLikeRange(ecosystem, installed) {
		return Result{Unknown, ReasonRange}
	}
	if isPlaceholder(latest) {
		return Result{Unknown, ReasonNoLatest}
	}
	parse := parserFor(ecosystem)
	if parse == nil {
		return Result{Unknown, ReasonEcosystem}
	}
	a, ok := parse(installed)
	if !ok {
		return Result{Unknown, ReasonUnparseable}
	}
	b, ok := parse(latest)
	if !ok {
		return Result{Unknown, ReasonNoLatest}
	}
	return compare(a, b)
}

// version is the ecosystem-neutral form every parser produces.
type version struct {
	epoch   uint64   // PyPI epoch ("1!2.0"); 0 elsewhere
	release []uint64 // numeric release segments, at least one
	pre     bool     // pre-release (alpha, beta, rc, dev, SNAPSHOT, semver "-x")
	order   []part   // full ordering key, compared after release
	note    string   // e.g. NotePseudo
}

// part is one comparable token of the suffix after the release numbers.
type part struct {
	rank int    // token class, compared first
	num  uint64 // numeric value within the class
	str  string // alphanumeric value within the class
}

func compare(a, b version) Result {
	if a.epoch != b.epoch {
		// A new epoch restarts the numbering, so the numbers say nothing
		// about distance: an older epoch is a whole scheme behind.
		if a.epoch < b.epoch {
			return Result{Major, NoteEpoch}
		}
		return Result{Current, NoteAhead}
	}
	c := cmpRelease(a.release, b.release)
	if c == 0 {
		c = cmpOrder(a, b)
	}
	if c == 0 {
		return Result{Current, a.note}
	}
	if c > 0 {
		return Result{Current, NoteAhead}
	}
	note := a.note
	if a.pre && note == "" {
		note = NotePrerelease
	}
	switch {
	case seg(a.release, 0) != seg(b.release, 0):
		return Result{Major, note}
	case seg(a.release, 1) != seg(b.release, 1):
		return Result{Minor, note}
	}
	return Result{Patch, note}
}

func seg(r []uint64, i int) uint64 {
	if i < len(r) {
		return r[i]
	}
	return 0
}

func cmpRelease(a, b []uint64) int {
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		x, y := seg(a, i), seg(b, i)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func cmpOrder(a, b version) int {
	n := max(len(a.order), len(b.order))
	for i := 0; i < n; i++ {
		x, y := partAt(a.order, i), partAt(b.order, i)
		if x.rank != y.rank {
			if x.rank < y.rank {
				return -1
			}
			return 1
		}
		if x.num != y.num {
			if x.num < y.num {
				return -1
			}
			return 1
		}
		if x.str != y.str {
			if x.str < y.str {
				return -1
			}
			return 1
		}
	}
	return 0
}

// partAt pads with the "release" token, which sorts after every pre-release
// token and before every post-release token.
func partAt(p []part, i int) part {
	if i < len(p) {
		return p[i]
	}
	return part{rank: rankRelease}
}

// Token classes, in ascending order.
const (
	rankEnd = iota - 1 // end of a semver pre-release identifier list
	rankDev
	rankAlpha
	rankBeta
	rankMilestone
	rankRC
	rankSnapshot
	rankPreOther
	rankRelease
	rankPost
)

func isPlaceholder(v string) bool {
	switch strings.ToLower(v) {
	case "", "unknown", "noassertion", "none", "latest", "*", "(devel)":
		return true
	}
	return false
}

// looksLikeRange catches range syntax that a manifest-based SBOM (for example
// GitHub's dependency graph) writes in place of a resolved version.
func looksLikeRange(ecosystem, v string) bool {
	if strings.ContainsAny(v, "^~<>=|* ,") {
		return true
	}
	if ecosystem == "maven" && (strings.HasPrefix(v, "[") || strings.HasPrefix(v, "(")) {
		return true
	}
	for _, s := range strings.Split(v, ".") {
		if s == "x" || s == "X" {
			return true
		}
	}
	return false
}

func parserFor(ecosystem string) func(string) (version, bool) {
	switch strings.ToLower(ecosystem) {
	case "golang", "go":
		return parseGo
	case "npm", "cargo", "nuget", "composer", "gem":
		return parseSemverLike
	case "pypi":
		return parsePEP440
	case "maven":
		return parseMaven
	}
	return nil
}
