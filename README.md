# vdistance

How far is an installed package version behind the latest release? A small, stdlib-only Go package that answers this in the encoding proposed in [BOMHort #509](https://github.com/seebom-labs/BOMHort/issues/509):

| Code | Meaning |
|---|---|
| 0 | current |
| 1 | patch behind |
| 2 | minor behind |
| 3 | major behind |
| 255 | unknown, **always with a reason** |

```go
vdistance.Distance("npm", "4.16.0", "4.17.21")      // {Minor, ""}
vdistance.Distance("npm", "^4.17.21", "4.18.1")     // {Unknown, "version_range"}
vdistance.Distance("maven", "unknown", "2.0.0")     // {Unknown, "no_version"}
vdistance.Distance("golang", "v0.0.0-20240101120000-abcdef123456", "v0.5.0") // {Minor, "go_pseudo_version"}
vdistance.Distance("pypi", "1.0rc1", "1.1")         // {Minor, "prerelease"}
```

## Rules

- **Never guess.** A range (`^4.17.21`, `>= 7.2, < 8`, `1.x`, `[1.0,2.0)`), a missing version, a placeholder (`unknown`, `NOASSERTION`) or a string that is not valid in the ecosystem's syntax gives `Unknown` and a reason: `no_version`, `version_range`, `unparseable`, `no_latest` or `unsupported_ecosystem`. A caller can then report *not evaluated: version_range* instead of a silent zero.
- **Pre-releases are not newer.** An installed pre-release of the latest version is behind it (note `prerelease`). An installed version that is newer than the source's default (a pre-release of the next version, or a pseudo-version after the last tag) is `current` with note `ahead_of_latest`.
- **Stdlib only**, no dependencies.

## Ecosystems

| PURL type | Version syntax |
|---|---|
| `golang` | Semver with mandatory `v`. `+incompatible` is accepted. Pseudo-versions are ordered as the pre-releases they are (`v1.2.4-0.2024…-abc` sits between v1.2.3 and v1.2.4) and carry the note `go_pseudo_version`. |
| `npm`, `cargo`, `nuget`, `composer`, `gem` | Semver 2.0 precedence, plus `v` prefixes, short versions (`1.2`) and NuGet's fourth number. Build metadata is ignored. |
| `pypi` | PEP 440: epochs, `a`/`b`/`rc`, `.post`, `.dev` and local versions, including the common unnormalised spellings. |
| `maven` | ComparableVersion qualifier order: alpha < beta < milestone < rc < snapshot < release (`ga`, `final`, `RELEASE`) < sp. Qualifiers Maven does not define (`jre`, `jre8`, `android`) name a variant, so they are left out of the order (note `unknown_qualifier_ignored`). |

### Go: the major-version blind spot

A new major version of a Go module is a **different module path** (`github.com/x/y/v2`). The latest version of `github.com/x/y` therefore never shows that v2 exists, and a same-path comparison says *current* for a module that is a whole major behind. `GoModuleMajor` and `GoNextMajorPath` give the path to look up, and `GoDistanceAcrossMajors` corrects the result:

```go
vdistance.GoNextMajorPath("github.com/x/y")     // "github.com/x/y/v2"
vdistance.GoNextMajorPath("gopkg.in/yaml.v3")   // "gopkg.in/yaml.v4"
r := vdistance.Distance("golang", "v1.9.3", "v1.9.3")      // current on its own path
vdistance.GoDistanceAcrossMajors(r, 1, 2)                  // {Major, "newer_major_module_path"}
```

## Tests

```bash
go test ./...
go test -run '^$' -fuzz FuzzDistance -fuzztime 30s .
```

- **Table tests** for every ecosystem and every reason.
- **Reference orderings:** the semver.org §11 precedence list and the PEP 440 ordering example must come out in order.
- **Properties** on 12,000 random versions: a version is never behind itself; if `a` is behind `b`, `b` is not behind `a`; and if `a` < `b` < `c`, then `a` < `c`.
- **No Unknown without a reason**, for every ecosystem and malformed input.
- **Fuzzing:** 2.5 million inputs in 30 s with no panic and no Unknown without a reason.
- **Real corpus:** `testdata/corpus.csv` holds the 6,096 distinct (installed, latest) pairs from 16 real SBOMs in my [bomhort-coverage](https://github.com/amritraj7237/bomhort-coverage) research. `go test -run TestCorpus -v` prints the distribution:

| Ecosystem | Pairs | Distance known | Unknown (reason) |
|---|---|---|---|
| golang | 1,047 | 1,029 | 17 no_latest, 1 unparseable |
| npm | 4,442 | 3,418 | 603 version_range, 415 no_version, 5 no_latest, 1 unparseable |
| pypi | 294 | 240 | 53 no_version, 1 no_latest |
| maven | 313 | 154 | 157 no_version, 2 no_latest |

## How this fits BOMHort

BOMHort already orders distro versions in `internal/advisory/version.go` and has a semver parser there. In BOMHort I would reuse that parser instead of adding a second one, and add the PEP 440 and Maven orderings next to it. This repository is where I worked out the edge cases and the tests first.

## License

Apache-2.0
