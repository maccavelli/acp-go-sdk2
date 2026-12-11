---
status: proposed
date: 2026-12-11
decision-makers: the repository owner
consulted: "this tree at `f263ee7`, clean; `govulncheck` v1.9.0 run here at go1.27.5, go1.26.11 and go1.26.12; the module proxy; the coordinator's fleet measurements of 2026-12-11"
informed: gobble-cli, the coordinator
---

# Pin Go 1.27.5 as the toolchain and move the floor to Go 1.26.12

## Context and Problem Statement

A Go security release landed on 2026-12-11. The owner's words: "i had to update the go version and toolkits to 1.27.5
due to a CVE vulnerability that just came out. i want the environment assessed, documentation updated, and stable
before we resume real coding work." The coordinator measured, with `govulncheck -mode=binary` on installed fleet
binaries built with go1.27.4, standard-library advisories GO-2026-7037, GO-2026-7038, GO-2026-7039, GO-2026-7049,
GO-2026-7051 and GO-2026-7052 (`net/http`, `net/http/httputil`, `mime/multipart`, `encoding/json`,
`encoding/json/v2`), each fixed in go1.27.5. That is the coordinator's evidence, not re-run here for go1.27.4:
go1.27.4 is not installed on this macOS machine (`GOTOOLCHAIN` is `go1.27.5`, so `GOTOOLCHAIN=go1.27.4 go version`
prints "go1.27.4: not downloaded").

[0055-MADR-pin-go-1-27-4-and-floor-1-26-11.md](0055-MADR-pin-go-1-27-4-and-floor-1-26-11.md) is the earlier pin and
the model for this record. Read on 2026-12-11, on `f263ee7`, with a clean tree; the repository was only read.

### Where the pins are

`git grep -n -E '1\.27\.4|1\.26\.11'`, with `docs/decisions/` and `docs/reports/` left out, finds:

| Id | Place | Class | What it pins |
| :--- | :--- | :--- | :--- |
| T1 | `go.mod:5`, `toolchain go1.27.4` | current state | the toolchain the root module prefers as the main module |
| T2 | `cmd/generate/go.mod:5`, `toolchain go1.27.4` | current state | the same for the generator's module |
| T3 | `.github/workflows/ci.yml:59`, `go: ['1.26.11', '1.27.4']` | current state | the versions CI installs |
| T4 | `README.md:20`-`:21`, "CI tests Go 1.26.11 and 1.27.4" | current state | what the README tells a user |
| T5 | `docs/README.md:220`, "built with go1.27.4" | current state | the "I want to" row for the pins |
| F1 | `go.mod:3`, `go 1.26.11` | current state | the version every consumer must have |
| F2 | `cmd/generate/go.mod:3`, `go 1.26.11` | current state | the same for the generator's module |
| F3 | `ci.yml:59`, `:61` and `:68`, the matrix's `'1.26.11'` and its two `include` entries | current state | the floor jobs |
| F4 | `README.md:20`, "It requires Go 1.26.11 or newer" | current state | what the README tells a user |
| F5 | `cmd/generate/internal/mutate/mutate_test.go:92`, `:287`, `go 1.26.11` | current state, test data that holds the floor (0024) | two fixtures' `go.mod` |
| H1 | `docs/README.md:170`-`:171`, the index rows of 0055 | history | what 0055 decided |
| D1 | `tools/test_tools.py:722`-`:726` | test data | version strings given to `consumer_probe` and compared with themselves; they read no pin of this repository (`ROOT` at `:993` is used only to run `make`). 0055's question 2 left them |

### How CI chooses Go

* `actions/setup-go` is pinned to `b7ad1dad31e06c5925ef5d2fc7ad053ef454303e` (v7.0.0) at `ci.yml:86`, with
  `go-version: ${{ matrix.go }}` at `:88`. No job uses `go-version-file`, so which directive that input reads is not
  a question for this repository. `docs.yml` installs no Go.
* The job env sets `GOTOOLCHAIN: local` (`ci.yml:74`), so each job runs the version it installed, never the one
  `go.mod` selects.
* Matrix: `os: [ubuntu-24.04, macos-15, windows-2025]` by `go: ['1.26.11', '1.27.4']` (`:58`-`:59`), six jobs. The
  `include` entries (`:60`-`:69`) mark `go: '1.26.11'` as `floor: true` with `experiment: goroutineleakprofile`, and
  `windows-2025` at `go: '1.26.11'` with `GOTRACEBACK=crash`. The floor jobs are the `1.26.11` ones.
* Two steps keep the pins together, both run on Linux only: "the floor is the go line" (floor job; the `go` line of
  each module equals the matrix's floor, `ci.yml:89`-`:97`) and "the newest is the toolchain line" (newest job; each
  `toolchain` line equals `go` plus the matrix version, `:99`-`:104`). Neither names a version, so no step changes with
  a pin.
* `govulncheck` (`:141`-`:146`) runs on the Linux job at **each** version.

### What the Makefile note means

`Makefile:51`-`:56`: "Tools built with Go 1.27, such as golangci-lint, reject [the `goroutineleakprofile` experiment], so
nothing else [sets it]." On go1.26 the root tests' leak guard needs `GOEXPERIMENT=goroutineleakprofile`, which go1.27
rejects, so `LEAKGUARD_ENV` sets it when `go env GOVERSION` matches `go1.26%` (`Makefile:60`-`:65`). `go1.26.12` matches
that pattern, so a floor at 1.26.12 needs no change there. The note is about experiments, not about the pins.

### The floor cannot stay at 1.26.11

The coordinator's sweep assumed the floor stays. The evidence here says otherwise:

* `GOTOOLCHAIN=go1.26.11 go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` in the root module: exit 1, "Your code
  is affected by 3 vulnerabilities from the Go standard library": GO-2026-7052, GO-2026-7051 and GO-2026-7049, each
  "Found in: net/http@go1.26.11", "Fixed in: net/http@go1.26.12".
* The same with `GOTOOLCHAIN=go1.26.12`: exit 0 in both modules. `cmd/generate` at go1.26.11: exit 0.
* Under the current go1.27.5 (this machine's `GOTOOLCHAIN`), both modules: exit 0, "No vulnerabilities found."
* go1.26.12 exists: the module proxy answers HTTP 200 for `golang.org/toolchain@v0.0.1-go1.26.12.linux-amd64.info`
  (go1.27.6: 404); `go.dev/dl/?mode=json` lists go1.27.5 and go1.26.12 as stable.

So CI's floor job at `1.26.11` fails its `govulncheck` step (`ci.yml:141`), as 0055's O2 described for 1.26.10.
Output is in the scratch files of the run, not committed.

### The `x/` modules and the consumers

* `golang.org/x/net` and `golang.org/x/crypto`: `go list -m all` and `go mod why -m` in each module report "main
  module does not need module golang.org/x/net" (and `x/crypto`), and neither appears in `go.mod` or `cmd/generate/go.mod`.
  So GO-2026-7051/7052's `x/net` side and GO-2026-5932 do not touch this repository. `go.sum` does not change.
* A consumer inherits a dependency's `go` line, not its `toolchain` line. This record relies on 0055's reading of
  <https://go.dev/doc/toolchain> and on the repository's own `tools/consumer_probe.py:44`-`:46`, which requires a
  consumer's `go.mod` to carry no `toolchain` line. The installed SDK's `go doc cmd/go` only points at that page, and
  the page was not fetched for this record, so the sentence is recorded as 0055's, not newly verified.

### The release and the changelog

`CHANGELOG.md` has an `Unreleased` section (empty at `f263ee7`) above `v1.38.0 — 2026-11-29`; each release has a notes
report under `docs/reports/`. This is a library: it builds no binary of its own that ships, and the advisories are in
the Go standard library of whoever builds a program with it. `remote.Handler` serves HTTP, so a program that serves it
is fixed by its own build's Go, not by an SDK release. A floor at 1.26.12 changes only the `go` line a consumer of the
next release must have. The previous pin, 0055, shipped in `v1.36.0` with other work, not alone.

### The gate

`make all` is only `help` (`Makefile:69`). The gate the repository's `AGENTS.md` names is `make pre-add-check`
(`scripts/go-precheck.sh`: lint, `go vet`, `go test -race -shuffle=on`, `go mod tidy -diff`, `govulncheck`, both
modules), with `make check-records`, `make markdownlint`, `make disclosure-check` and, when a workflow changes,
`make check-tools`. It includes `-race`.

## Decision Drivers

* **The gates must pass.** `govulncheck` is a pre-add check and a CI step at both versions.
* **0024's policy:** CI runs the floor and the latest stable, each pinned exactly; the floor is the `go` line.
* **One version in every pin,** so CI tests what the machines build with. Every dev host runs go1.27.5 with the exact
  pin `GOTOOLCHAIN=go1.27.5`, so a local build ignores the `toolchain` line; only CI reads the repository's pins.
* **No compatibility engineering** (the owner's standing ruling).

## Considered Options

* **O1.** Toolchain pins to go1.27.5, floor to go1.26.12 (see row S3 for the floor's own options).
* **O2.** Toolchain pins to go1.27.5, floor left at go1.26.11.
* **O3.** Leave the pins.

## Decision Outcome

Chosen option (proposed): "O1", because it is the only option under which every gate, the floor job's `govulncheck`
included, passes with no check loosened. O2 leaves the floor job red on GO-2026-7049, -7051 and -7052. O3 leaves a
failing security check.

This supersedes the versions of [0055-MADR-pin-go-1-27-4-and-floor-1-26-11.md](0055-MADR-pin-go-1-27-4-and-floor-1-26-11.md),
`go1.27.4` and `1.26.11`; 0024's policy and 0028's and 0055's pin checks stand.

### State table

| Row | Input or condition | Status | Outcome and the check that pins it |
| :--- | :--- | :--- | :--- |
| S1 | `go.mod:5` toolchain | decided | `toolchain go1.27.5`; `go mod edit -toolchain=go1.27.5`; CI's "newest is the toolchain line" |
| S2 | `cmd/generate/go.mod:5` toolchain | decided | same; the same CI step |
| S3 | `go` line of both modules, F1/F2 | **open** | see the owner's options below; evidence: go1.26.11 fails `govulncheck` (3 advisories), go1.26.12 passes |
| S4 | CI matrix newest, `ci.yml:59` | decided | `'1.27.5'`; "the newest is the toolchain line"; six jobs pass on the owner's push |
| S5 | CI matrix floor, F3 and the two `include` entries | follows S3 | `'1.26.12'` in all three places under S3's recommended option; "the floor is the go line" |
| S6 | floor jobs (ubuntu, macos, windows) | decided | each installs the floor and `GOTOOLCHAIN: local`; the Windows floor job keeps `traceback: crash`; no per-OS pin exists |
| S7 | `GOTOOLCHAIN: local`, `setup-go` v7.0.0, `go-version: ${{ matrix.go }}` | decided | unchanged; no `go-version-file` in this repository; `actionlint` exits 0 |
| S8 | `Makefile:56` leak-guard switch | decided | no change: `go1.26%` matches go1.26.12; `make test` under `GOTOOLCHAIN=go1.26.12` passes the root's leak guard |
| S9 | `README.md:20`-`:21`, F4/T4 | decided | "It requires Go 1.26.12 or newer, the `go` line of `go.mod`; CI tests Go 1.26.12 and 1.27.5." (floor per S3) |
| S10 | `docs/README.md:220` (T5) | decided | "built with go1.27.5", link to this MADR; the new rows are added; H1 rows (`:170`-`:171`) stay as history |
| S11 | `tools/test_tools.py`, D1 | decided | unchanged: inputs, not pins (0055's question 2); `make check-tools` exits 0 |
| S12 | mutate fixtures, F5 | follows S3 | `go 1.26.12` at `:92` and `:287`; `cmd/generate` tests pass |
| S13 | `golang.org/x/net`, `golang.org/x/crypto` | out of scope | in neither module's graph (`go list -m all`, `go mod why -m`); `go.sum` unchanged |
| S14 | `govulncheck` | decided | `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` exit 0 in both modules at go1.27.5 and at the floor (here: go1.27.5 and go1.26.12 exit 0; go1.26.11 exit 1 in the root) |
| S15 | published library, consumers | decided | the `toolchain` line is not inherited (0055, `tools/consumer_probe.py:44`); only S3's `go` line reaches a consumer, of the next release |
| S16 | release | **open** | see the owner's options below |
| S17 | changelog | decided | one bullet under `## Unreleased` in the build phase: the toolchain pin, the floor if S3 moves it, and its reason |
| S18 | Linux, macOS, Windows CI | decided | all six jobs in the matrix pass on the owner's push, `python3 tools/watch_ci.py <rev>` |
| S19 | the machines' `GOTOOLCHAIN` | out of scope | the coordinator measured go1.27.5 with an exact pin on each host; this macOS machine checked here |
| S20 | dirty tree | decided | the tree was clean at `f263ee7`; the build stages by path; a file already modified when the build runs is staged by its own hunk alone (`git show :<path>`, `hash-object -w`, `update-index --cacheinfo`) and the staged diff shown |
| S21 | rollback | decided | before any release: revert the commit; after: the pins only move forward (0055) |

### Questions for the owner

**S3. The `go` line (the floor).** Each option with its cost.

1. *Recommended:* `go 1.26.12` in both modules, the matrix floor and its two `include` entries at `1.26.12`, README and
   fixtures to match. Cost: a consumer of the next release needs go 1.26.12 or newer; gobble-cli is on 1.27, so
   none of the known consumers is raised.
2. `go 1.26.11` stays and the floor job installs go1.26.12 (its matrix entry and the two `include` entries). Cost: "the floor is the go line" then fails by design
   and must be rewritten; the floor stops meaning "the go line", against 0024.
3. `go 1.26.11` stays, the floor job stays on 1.26.11, and the `govulncheck` step (`ci.yml:141`, `if: runner.os ==
   'Linux'`, so it runs in the Linux floor job today) skips the floor job, scanning at 1.27.5 only. Cost: the floor
   is no longer scanned, a loosened check, and the floor job tests a Go with three known `net/http` advisories. A floor
   job left red instead is not offered: it is no resolution.

Measured for this row on 2026-12-11, in answer to go-selfupdate-lib's finding that its floor job goes red: here, with
the Linux floor job's own command, `GOTOOLCHAIN=go1.26.11 go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` exits
1 in the root module (`go run`'s status; the program's own was not read), reporting GO-2026-7049, -7051 and -7052,
each "Fixed in net/http@go1.26.12", and `GOTOOLCHAIN=go1.26.12` exits 0 in both modules. So this repository's floor job, which
runs `govulncheck` and `GOTOOLCHAIN: local`, is affected the same way. The premise held under this run.

**S16. The release.**

1. *Recommended:* no release now; the `Unreleased` entry rides the next release. Cost: no tag carries the new floor
   until then; a program using `remote` is fixed by its own Go either way. Matches 0058, which cut no release.
2. A patch release, `v1.38.1`, tagged by the owner after CI passes. Cost: a release for a change with no SDK code, and
   a notes report under `docs/reports/`.
3. A patch release only if S3's option 1 is chosen, so the new floor reaches consumers. Cost: the same as option 2,
   plus a conditional step in the PLAN.

### Consequences

* Good, because `govulncheck` passes at both versions in CI and every pin names what the machines run.
* Bad, because the floor moves for consumers (S3 option 1), and each Go security release repeats this by hand, as 0028
  and 0055 said.
* Neutral, because the `toolchain` line does not reach consumers.

### Confirmation

* `git grep -n -E '1\.27\.4|1\.26\.11'`, outside `docs/decisions/` and `docs/reports/`, finds `docs/README.md`'s
  history rows (`:170`-`:171`) and `tools/test_tools.py` (D1) only.
* `govulncheck` exits 0 in both modules at go1.27.5 and at the floor.
* The commands of CI's two pin checks, run locally, pass on the tree and fail on a copy whose matrix and `toolchain`
  line disagree.
* `make pre-add-check`, `make check-tools`, `make check-records`, `make markdownlint`, `make disclosure-check` and
  `actionlint` exit 0.
* `go version -m` is not applicable: this repository ships no binary.
* CI's six jobs pass on the owner's pushed commit.

## Pros and Cons of the Options

### O1. Both pins

* Good, because every gate passes and the fix reaches both supported lines.
* Bad, because the floor moves for consumers.

### O2. The toolchain alone

* Good, because no consumer's `go` line can be raised.
* Bad, because CI's floor job fails `govulncheck` on every run.

### O3. Leave the pins

* Good, because nothing changes.
* Bad, because a failing security check stays failing.

## More Information

* **Related records:** [0024-MADR-go-sdk-best-practices-on-a-go-1-26-9-floor.md](0024-MADR-go-sdk-best-practices-on-a-go-1-26-9-floor.md),
  the policy; [0028-MADR-pin-go-1-27-3-and-floor-1-26-10.md](0028-MADR-pin-go-1-27-3-and-floor-1-26-10.md);
  [0058-MADR-pin-golangci-lint-2-15-0.md](0058-MADR-pin-golangci-lint-2-15-0.md), the last short pin record.
* **The PLAN** is [0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md](0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md).
* **Not verified here:** `govulncheck` at go1.27.4 (not installed on this machine); the six advisories' text (the
  coordinator's measurement); <https://go.dev/doc/toolchain> (see above).
