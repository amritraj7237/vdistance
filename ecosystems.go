package vdistance

import (
	"regexp"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- semver

// parseSemverLike reads semver 2.0 with the relaxations registries accept:
// an optional "v", fewer than three numbers ("1.2"), and NuGet's fourth
// number ("1.2.3.4"). Build metadata ("+abc") is ignored, as semver says.
func parseSemverLike(v string) (version, bool) {
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	core, pre, hasPre := strings.Cut(v, "-")
	if hasPre && pre == "" {
		return version{}, false
	}
	rel, ok := numbers(core, ".", 4)
	if !ok {
		return version{}, false
	}
	out := version{release: rel}
	if hasPre {
		out.pre = true
		out.order = []part{{rank: rankPreOther}}
		for _, id := range strings.Split(pre, ".") {
			if id == "" {
				return version{}, false
			}
			// Semver: numeric identifiers sort before alphanumeric ones.
			if n, err := strconv.ParseUint(id, 10, 64); err == nil {
				out.order = append(out.order, part{rank: rankAlpha, num: n})
			} else {
				out.order = append(out.order, part{rank: rankBeta, str: id})
			}
		}
		// A shorter identifier list sorts first: 1.0.0-alpha < 1.0.0-alpha.1.
		out.order = append(out.order, part{rank: rankEnd})
	}
	return out, true
}

func numbers(s, sep string, maxParts int) ([]uint64, bool) {
	parts := strings.Split(s, sep)
	if len(parts) == 0 || len(parts) > maxParts {
		return nil, false
	}
	out := make([]uint64, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// ---------------------------------------------------------------- Go

// pseudo matches the three Go pseudo-version forms:
//
//	vX.0.0-yyyymmddhhmmss-abcdefabcdef        (no earlier tag)
//	vX.Y.Z-pre.0.yyyymmddhhmmss-abcdefabcdef  (after a pre-release tag)
//	vX.Y.Z-0.yyyymmddhhmmss-abcdefabcdef      (after release vX.Y.(Z-1))
var pseudo = regexp.MustCompile(`^v\d+\.\d+\.\d+-(?:(?:[0-9A-Za-z.-]+\.)?0\.)?\d{14}-[0-9a-f]{12}$`)

// parseGo reads a Go module version. Go versions are semver with a mandatory
// "v"; "+incompatible" marks a v2+ tag in a module without go.mod and does
// not change the order. A pseudo-version is a valid semver pre-release of
// the next patch, so it compares correctly as one: v1.2.4-0.2024…-abc sits
// after v1.2.3 and before v1.2.4. It is marked with NotePseudo because the
// commit may not match any tagged release.
func parseGo(v string) (version, bool) {
	if !strings.HasPrefix(v, "v") {
		return version{}, false
	}
	v = strings.TrimSuffix(v, "+incompatible")
	out, ok := parseSemverLike(v)
	if !ok || len(out.release) != 3 {
		return version{}, false
	}
	if pseudo.MatchString(v) {
		out.note = NotePseudo
	}
	return out, true
}

// GoModuleMajor returns the module path without its major-version suffix and
// the major version the path names: ("github.com/x/y", 2) for
// "github.com/x/y/v2", ("gopkg.in/yaml.", 3) for "gopkg.in/yaml.v3", and
// (path, 1) for a path without a suffix (v0 and v1 share it).
//
// A new major version of a Go module is a different module path, so the
// latest version of "github.com/x/y" never shows that "github.com/x/y/v2"
// exists. A caller that wants the true distance looks up
// GoNextMajorPath(path) as well.
func GoModuleMajor(path string) (base string, major int) {
	if m := gopkgRe.FindStringSubmatch(path); m != nil {
		n, _ := strconv.Atoi(m[2])
		return m[1], n
	}
	if m := suffixRe.FindStringSubmatch(path); m != nil {
		if n, _ := strconv.Atoi(m[2]); n >= 2 {
			return m[1], n
		}
	}
	return path, 1
}

// GoNextMajorPath returns the module path of the next major version:
// "github.com/x/y/v2" for "github.com/x/y", "github.com/x/y/v3" for
// "github.com/x/y/v2", "gopkg.in/yaml.v4" for "gopkg.in/yaml.v3".
func GoNextMajorPath(path string) string {
	base, major := GoModuleMajor(path)
	if strings.HasPrefix(path, "gopkg.in/") && gopkgRe.MatchString(path) {
		return base + strconv.Itoa(major+1)
	}
	return base + "/v" + strconv.Itoa(major+1)
}

var (
	gopkgRe  = regexp.MustCompile(`^(gopkg\.in/.+?\.v)(\d+)$`)
	suffixRe = regexp.MustCompile(`^(.+)/v(\d+)$`)
)

// GoDistanceAcrossMajors corrects a same-path distance when a newer major
// module path has a release. newestMajor is the highest major whose path
// has a release (from GoNextMajorPath lookups); inUse is the major of the
// installed module path.
func GoDistanceAcrossMajors(sameModule Result, inUse, newestMajor int) Result {
	if newestMajor > inUse {
		return Result{Major, "newer_major_module_path"}
	}
	return sameModule
}

// ---------------------------------------------------------------- PyPI

// pep440 follows the PEP 440 public version grammar (normalised and the
// common unnormalised spellings): [N!]N(.N)*[{a|b|rc}N][.postN][.devN][+local].
var pep440 = regexp.MustCompile(`(?i)^v?(?:(\d+)!)?(\d+(?:\.\d+)*)` +
	`(?:[-_.]?(a|alpha|b|beta|c|rc|pre|preview)[-_.]?(\d*))?` +
	`(?:(?:-(\d+))|(?:[-_.]?(post|rev|r)[-_.]?(\d*)))?` +
	`(?:[-_.]?(dev)[-_.]?(\d*))?` +
	`(?:\+[a-z0-9]+(?:[-_.][a-z0-9]+)*)?$`)

func parsePEP440(v string) (version, bool) {
	m := pep440.FindStringSubmatch(v)
	if m == nil {
		return version{}, false
	}
	rel, ok := numbers(m[2], ".", 64)
	if !ok {
		return version{}, false
	}
	out := version{release: rel}
	num := func(s string) uint64 { n, _ := strconv.ParseUint(s, 10, 64); return n }
	out.epoch = num(m[1])
	switch strings.ToLower(m[3]) {
	case "":
	case "a", "alpha":
		out.pre, out.order = true, append(out.order, part{rank: rankAlpha, num: num(m[4])})
	case "b", "beta":
		out.pre, out.order = true, append(out.order, part{rank: rankBeta, num: num(m[4])})
	default: // c, rc, pre, preview
		out.pre, out.order = true, append(out.order, part{rank: rankRC, num: num(m[4])})
	}
	if m[5] != "" || m[6] != "" {
		n := m[5]
		if n == "" {
			n = m[7]
		}
		if len(out.order) == 0 {
			out.order = append(out.order, part{rank: rankRelease})
		}
		out.order = append(out.order, part{rank: rankPost, num: num(n)})
	}
	if m[8] != "" {
		// 1.0.dev1 < 1.0a1, and 1.0a1.dev1 < 1.0a1: a dev
		// token sorts below every other token in its position.
		out.pre = true
		out.order = append(out.order, part{rank: rankDev, num: num(m[9])})
	}
	return out, true
}

// ---------------------------------------------------------------- Maven

// Maven qualifiers, after ComparableVersion: alpha < beta < milestone < rc <
// snapshot < "" (= ga = final = release) < sp.
var mavenQualifier = map[string]int{
	"alpha": rankAlpha, "a": rankAlpha,
	"beta": rankBeta, "b": rankBeta,
	"milestone": rankMilestone, "m": rankMilestone,
	"rc": rankRC, "cr": rankRC,
	"snapshot": rankSnapshot,
	"":         rankRelease, "ga": rankRelease, "final": rankRelease, "release": rankRelease,
	"sp": rankPost,
}

var mavenNum = regexp.MustCompile(`^\d+$`)

func parseMaven(v string) (version, bool) {
	tokens := strings.FieldsFunc(strings.ToLower(v), func(r rune) bool { return r == '.' || r == '-' || r == '_' })
	if len(tokens) == 0 || !mavenNum.MatchString(tokens[0]) {
		return version{}, false
	}
	out := version{}
	i := 0
	for ; i < len(tokens) && mavenNum.MatchString(tokens[i]); i++ {
		n, err := strconv.ParseUint(tokens[i], 10, 64)
		if err != nil {
			return version{}, false
		}
		out.release = append(out.release, n)
	}
	for ; i < len(tokens); i++ {
		t := tokens[i]
		if mavenNum.MatchString(t) {
			n, _ := strconv.ParseUint(t, 10, 64)
			if len(out.order) > 0 {
				out.order[len(out.order)-1].num = n
				continue
			}
			out.order = append(out.order, part{rank: rankRelease, num: n})
			continue
		}
		// "1.0-beta2", "1.0.RC1": split a trailing number off the word.
		word, digits := splitTrailingDigits(t)
		rank, known := mavenQualifier[word]
		if !known {
			// A qualifier Maven does not define ("jre8", "android") names a
			// variant, not a newer or older release: leave it out of the order.
			out.note = NoteQualifier
			continue
		}
		if rank < rankRelease {
			out.pre = true
		}
		p := part{rank: rank}
		if digits != "" {
			p.num, _ = strconv.ParseUint(digits, 10, 64)
		}
		out.order = append(out.order, p)
	}
	return out, true
}

func splitTrailingDigits(s string) (string, string) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	return s[:i], s[i:]
}
