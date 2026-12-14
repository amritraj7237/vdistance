package vdistance

import (
	"math/rand"
	"strconv"
	"testing"
)

func TestDistance(t *testing.T) {
	cases := []struct {
		eco, installed, latest string
		want                   Code
		reason                 string
	}{
		// semver ecosystems
		{"npm", "4.17.21", "4.17.21", Current, ""},
		{"npm", "4.17.20", "4.17.21", Patch, ""},
		{"npm", "4.16.0", "4.17.21", Minor, ""},
		{"npm", "3.10.1", "4.17.21", Major, ""},
		{"npm", "v1.2.3", "1.2.3", Current, ""},
		{"npm", "2.0.0-rc.1", "2.0.0", Patch, NotePrerelease},
		{"npm", "2.1.0-beta.1", "2.0.0", Current, NoteAhead}, // pre-release of a newer version
		{"npm", "1.0.0+build.5", "1.0.0", Current, ""},
		{"cargo", "0.4.3", "0.5.0", Minor, ""},
		{"nuget", "13.0.1.2", "13.0.3", Patch, ""},
		{"nuget", "13.0.3.1", "13.0.3.2", Patch, ""},
		// never guess
		{"npm", "^4.17.21", "4.18.1", Unknown, ReasonRange},
		{"npm", "~1.2.3", "1.2.4", Unknown, ReasonRange},
		{"npm", "1.x", "1.2.4", Unknown, ReasonRange},
		{"npm", ">= 1.0 < 2", "1.2.4", Unknown, ReasonRange},
		{"pypi", ">= 7.2.0,< 8.0.0", "8.1.0", Unknown, ReasonRange},
		{"npm", "", "1.0.0", Unknown, ReasonNoVersion},
		{"maven", "unknown", "2.0.0", Unknown, ReasonNoVersion},
		{"npm", "1.0.0", "", Unknown, ReasonNoLatest},
		{"npm", "not-a-version", "1.0.0", Unknown, ReasonUnparseable},
		{"deb", "1.0-1", "1.0-2", Unknown, ReasonEcosystem},
		// Go
		{"golang", "v1.9.0", "v1.9.3", Patch, ""},
		{"golang", "1.9.0", "v1.9.3", Unknown, ReasonUnparseable}, // Go needs the v
		{"golang", "v2.3.0+incompatible", "v2.4.0+incompatible", Minor, ""},
		{"golang", "v0.0.0-20240101120000-abcdef123456", "v0.5.0", Minor, NotePseudo},
		{"golang", "v1.2.4-0.20240101120000-abcdef123456", "v1.2.3", Current, NoteAhead},
		{"golang", "v1.2.4-0.20240101120000-abcdef123456", "v1.2.4", Patch, NotePseudo},
		{"golang", "v1.5.0-rc.1.0.20240101120000-abcdef123456", "v1.6.0", Minor, NotePseudo},
		// PyPI (PEP 440)
		{"pypi", "2.31.0", "2.32.3", Minor, ""},
		{"pypi", "2.0", "2.0.0", Current, ""},
		{"pypi", "1.0a1", "1.0", Patch, NotePrerelease},
		{"pypi", "1.0.dev3", "1.0", Patch, NotePrerelease},
		{"pypi", "1.0.post1", "1.0", Current, NoteAhead},
		{"pypi", "1.0", "1.0.post2", Patch, ""},
		{"pypi", "1.0rc1", "1.1", Minor, NotePrerelease},
		{"pypi", "1!1.0", "2.0", Current, NoteAhead},
		{"pypi", "2.0", "1!1.0", Major, NoteEpoch},
		{"pypi", "1.0+ubuntu1", "1.0", Current, ""},
		// Maven
		{"maven", "5.3.20.RELEASE", "5.3.20", Current, ""},
		{"maven", "6.4.4.Final", "6.6.1.Final", Minor, ""},
		{"maven", "2.0-SNAPSHOT", "2.0", Patch, NotePrerelease},
		{"maven", "1.0-beta-2", "1.0", Patch, NotePrerelease},
		{"maven", "1.0-beta-2", "1.0-beta-10", Patch, NotePrerelease},
		{"maven", "1.0.0.jre8", "1.0.0", Current, NoteQualifier},
		{"maven", "31.1-jre", "33.3.1-jre", Major, NoteQualifier},
		{"maven", "1.0-sp1", "1.0", Current, NoteAhead},
		{"maven", "[1.0,2.0)", "1.5", Unknown, ReasonRange},
	}
	for _, c := range cases {
		got := Distance(c.eco, c.installed, c.latest)
		if got.Code != c.want || got.Reason != c.reason {
			t.Errorf("Distance(%s, %q, %q) = %v/%q, want %v/%q", c.eco, c.installed, c.latest, got.Code, got.Reason, c.want, c.reason)
		}
	}
}

func TestSemverPrereleaseOrder(t *testing.T) {
	// semver.org §11, in ascending order.
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta",
		"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0"}
	for i := 0; i < len(order)-1; i++ {
		a, _ := parseSemverLike(order[i])
		b, _ := parseSemverLike(order[i+1])
		if r := compare(a, b); r.Code == Current {
			t.Errorf("%s should be behind %s, got %v/%s", order[i], order[i+1], r.Code, r.Reason)
		}
		if r := compare(b, a); r.Code != Current || r.Reason != NoteAhead {
			t.Errorf("%s should be ahead of %s, got %v/%s", order[i+1], order[i], r.Code, r.Reason)
		}
	}
}

func TestPEP440Order(t *testing.T) {
	// PEP 440 example ordering, ascending.
	order := []string{"1.0.dev456", "1.0a1", "1.0a2.dev456", "1.0a12.dev456", "1.0a12",
		"1.0b1.dev456", "1.0b2", "1.0b2.post345.dev456", "1.0b2.post345", "1.0rc1.dev456",
		"1.0rc1", "1.0", "1.0.post456.dev34", "1.0.post456", "1.1.dev1"}
	for i := 0; i < len(order)-1; i++ {
		a, ok1 := parsePEP440(order[i])
		b, ok2 := parsePEP440(order[i+1])
		if !ok1 || !ok2 {
			t.Fatalf("parse failed: %s %v, %s %v", order[i], ok1, order[i+1], ok2)
		}
		if r := compare(b, a); r.Code != Current || r.Reason != NoteAhead {
			t.Errorf("%s should sort after %s, got %v/%s", order[i+1], order[i], r.Code, r.Reason)
		}
	}
}

func TestGoModuleMajor(t *testing.T) {
	cases := []struct {
		path, base string
		major      int
		next       string
	}{
		{"github.com/x/y", "github.com/x/y", 1, "github.com/x/y/v2"},
		{"github.com/x/y/v2", "github.com/x/y", 2, "github.com/x/y/v3"},
		{"github.com/x/y/v1", "github.com/x/y/v1", 1, "github.com/x/y/v1/v2"}, // /v1 is not a major suffix
		{"gopkg.in/yaml.v3", "gopkg.in/yaml.v", 3, "gopkg.in/yaml.v4"},
		{"k8s.io/api", "k8s.io/api", 1, "k8s.io/api/v2"},
	}
	for _, c := range cases {
		base, major := GoModuleMajor(c.path)
		if base != c.base || major != c.major || GoNextMajorPath(c.path) != c.next {
			t.Errorf("GoModuleMajor(%q) = %q,%d next %q; want %q,%d next %q", c.path, base, major, GoNextMajorPath(c.path), c.base, c.major, c.next)
		}
	}
	same := Distance("golang", "v1.9.3", "v1.9.3")
	if r := GoDistanceAcrossMajors(same, 1, 2); r.Code != Major {
		t.Errorf("newer major path must give Major, got %v", r.Code)
	}
	if r := GoDistanceAcrossMajors(same, 2, 2); r != same {
		t.Errorf("no newer major must keep the same-path result, got %v", r)
	}
}

// Properties that must hold for any version.
func TestProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	gen := map[string]func() string{
		"npm": func() string { return semverGen(rng, "") },
		"golang": func() string {
			return semverGen(rng, "v")
		},
		"pypi": func() string {
			v := strconv.Itoa(rng.Intn(4)) + "." + strconv.Itoa(rng.Intn(4))
			switch rng.Intn(5) {
			case 0:
				v += "a" + strconv.Itoa(rng.Intn(3))
			case 1:
				v += ".post" + strconv.Itoa(rng.Intn(3))
			case 2:
				v += ".dev" + strconv.Itoa(rng.Intn(3))
			}
			return v
		},
		"maven": func() string {
			v := strconv.Itoa(rng.Intn(4)) + "." + strconv.Itoa(rng.Intn(4)) + "." + strconv.Itoa(rng.Intn(4))
			q := []string{"", ".Final", "-SNAPSHOT", "-beta-1", "-rc2", "-sp1"}[rng.Intn(6)]
			return v + q
		},
	}
	for eco, g := range gen {
		for i := 0; i < 3000; i++ {
			a, b, c := g(), g(), g()
			// Reflexive: a version is never behind itself.
			if r := Distance(eco, a, a); r.Code != Current {
				t.Fatalf("%s: Distance(%q,%q) = %v", eco, a, a, r)
			}
			ab, ba := Distance(eco, a, b), Distance(eco, b, a)
			// Antisymmetric: a behind b means b is not behind a.
			if ab.Code != Current && ba.Code != Current {
				t.Fatalf("%s: %q and %q are both behind each other: %v %v", eco, a, b, ab, ba)
			}
			// Transitive: a behind b and b behind c means a behind c.
			bc := Distance(eco, b, c)
			if behind(ab) && behind(bc) && !behind(Distance(eco, a, c)) {
				t.Fatalf("%s: %q < %q < %q but not %q < %q", eco, a, b, c, a, c)
			}
		}
	}
}

func behind(r Result) bool { return r.Code != Current && r.Code != Unknown }

func semverGen(rng *rand.Rand, prefix string) string {
	v := prefix + strconv.Itoa(rng.Intn(3)) + "." + strconv.Itoa(rng.Intn(3)) + "." + strconv.Itoa(rng.Intn(3))
	if rng.Intn(3) == 0 {
		v += "-" + []string{"alpha", "beta", "rc"}[rng.Intn(3)]
		if rng.Intn(2) == 0 {
			v += "." + strconv.Itoa(rng.Intn(3))
		}
	}
	return v
}

func TestUnknownAlwaysHasReason(t *testing.T) {
	inputs := []string{"", " ", "x", "1..2", "v", "1.0-", "^", "[", "1.0.0.0.0", "latest", "(devel)", "v1.2.3-", "1!", "0!0"}
	for _, eco := range []string{"npm", "golang", "pypi", "maven", "cargo", "nuget", "conan"} {
		for _, a := range inputs {
			for _, b := range inputs {
				r := Distance(eco, a, b)
				if r.Code == Unknown && r.Reason == "" {
					t.Errorf("%s: Distance(%q,%q) is Unknown without a reason", eco, a, b)
				}
			}
		}
	}
}

func FuzzDistance(f *testing.F) {
	for _, s := range []string{"1.2.3", "v1.2.3-0.20240101120000-abcdef123456", "1.0a1.post2.dev3", "1.0-beta-2", "^1", "1!2.0"} {
		f.Add("npm", s, "1.2.3")
	}
	f.Fuzz(func(t *testing.T, eco, a, b string) {
		r := Distance(eco, a, b)
		if r.Code == Unknown && r.Reason == "" {
			t.Errorf("Unknown without reason for %q %q %q", eco, a, b)
		}
		if a == b && r.Code != Current && r.Code != Unknown {
			t.Errorf("Distance(%q, %q, %q) = %v, want Current", eco, a, a, r)
		}
	})
}
