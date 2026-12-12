---
status: complete
date: 2026-12-11
associated-madr: "0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md"
---

# Implement 0063: pin Go 1.27.5 as the toolchain and move the floor to Go 1.26.12

Associated MADR: [0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md](0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md)

## Goal

Move every pin of the toolchain to go1.27.5 and the floor to go1.26.12 (the owner's ruling of 2026-12-11, "raise the
floor to 1.26.12 anywhere relevant"), so that `govulncheck` passes at both versions in CI. No tag is cut (row S16). The
model is [0055-PLAN-pin-go-1-27-4-and-floor-1-26-11.md](0055-PLAN-pin-go-1-27-4-and-floor-1-26-11.md).

## Scope

**Preconditions.** The MADR is `accepted`. The owner approves this PLAN. The pair and its two index rows are committed
alone (bootstrap exception). Predecessors: none; this repository's build does not wait on another repository's.

**Files changed.**

| Phase | Files |
| :--- | :--- |
| 1 | `go.mod`; `cmd/generate/go.mod`; `.github/workflows/ci.yml`; `README.md` (lines 20-21); `cmd/generate/internal/mutate/mutate_test.go`; `docs/README.md` (the "I want to" row and the two rows of this pair); `CHANGELOG.md` (`Unreleased`); new `scripts/check_go_pins.py` and `scripts/test_check_go_pins.py` (S23) |
| 2 | this PLAN's execution record; the MADR's status |

**Not changed:** `go.sum`; any `.go` file but the two fixtures; `tools/test_tools.py` (S11); the Makefile (S8, and
`make check-tools` already compiles and runs every `scripts/*.py` and `scripts/test_*.py`); `tools/gates.py` and
`tools/remote.py` (not run for the hosts, S24); the two CI pin-check steps; `docs/README.md` rows of the 0054 REPORT
and 0055 (history, H1 and H3).

**Out of scope:** the `x/net` and `x/crypto` modules (S13); the machines' `GOTOOLCHAIN` (S19); a release, a tag and a
notes report (S16, decided: none now).

## Host plan: one heavy run per host

Every heavy run of this build goes to one host at a time, and the next waits for the previous to finish.

| Host | How | Run |
| :--- | :--- | :--- |
| This macOS machine | `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- <cmd>`, one command at a time | `make pre-add-check FILES=...` (it runs `-race`); then `python3 tools/gates.py floor api tidy nojsonv2 winvet platforms` |
| The Linux machine | `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux -- <cmd>` | `go test -count=1 -shuffle=on ./...`, then `go -C cmd/generate test -count=1 -shuffle=on ./...` |
| The Windows laptop | `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need windows -- <cmd>` | the same two commands |

* `scripts/run-on-host` does not exist in this repository: the tool is the skill's, at the path above.
* `tools/gates.py linux windows` is **not run**, and `--all` is never passed. Its `linux` and `windows` gates call
  `tools/remote.py tree`, which ships the tree over its own SSH (`tools/remote.py:111`-`:112`, `:169`-`:184`) and runs
  `go test` there outside the host queues; wrapping it in `run-on-host` would copy the tree to a host that then SSHes
  again. The two `go test` commands above are what that gate runs, so nothing is lost and the queues are kept.
* None of the Linux or Windows commands races, so `--race` is not passed and a WSL distro may serve `--need linux`; the
  log's `go version` line and host are recorded. `-race` runs only in the macOS commands, which are `run-heavy`
  runs on this machine.
* The `floor` gate (`tools/floor.py`, `go test -race` at the floor) and `make pre-add-check` are two separate
  `run-heavy` commands started one after the other, never together. If another build's heavy run holds a host,
  `run-heavy` and `run-on-host` queue; `run-heavy --status` shows it. A host that is not reached is recorded as not run,
  with the reason, never as a pass.
* Light work needs no slot: `govulncheck`, `actionlint`, `go version -m`, the record checks, `check_go_pins.py`.

## Implementation Steps

### Phase 0: re-ground

At HEAD, with each result recorded in the execution record:

1. `git status --porcelain` (clean apart from the pair, else S20).
2. `git grep -n -E '1\.27\.4|1\.26\.11'` outside `docs/decisions/` and `docs/reports/`: its file-and-line list equals
   the MADR's table, T1-T5, F1-F5, H1-H4 and D1 (`CHANGELOG.md:118`; `docs/README.md:169`, `:170`, `:171`, `:186`,
   `:222`; `tools/test_tools.py:722`-`:728`, `:735`-`:742`; and the `go.mod`, `ci.yml`, `README.md` and `mutate_test.go`
   lines of the table). A difference is a deviation (S22): stop.
3. `ci.yml` lines 59-69 (matrix and `include`), 74, 86-88, 89-104, 141-146; `Makefile:22`-`:26` and `:60`-`:65`;
   `tools/remote.py:111`-`:112`, `:169`-`:184`; `tools/test_tools.py:722`-`:742`; `README.md:20`-`:21`;
   `mutate_test.go:92`, `:287`.
4. `go version` prints `go1.27.5` here; `govulncheck@v1.9.0 ./...` at go1.26.11 exits 1 and at go1.26.12 exits 0 in the
   root, as the MADR measured.
5. With go1.27.4, run as `GOTOOLCHAIN=local <GOMODCACHE>/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go` (S25;
   `GOMODCACHE` from `go env GOMODCACHE`): `go version` prints `go1.27.4`, and `govulncheck@v1.9.0 ./...` in both modules,
   recorded for the record (not a gate: the coordinator's advisories were measured in binary mode).

A difference in any is a deviation: stop. Exit criterion: no blocker; each cited line read at HEAD.

### Phase 1: the build (one pass, a fresh worker)

1. **The checker first, and red.** Add `scripts/check_go_pins.py` (Python 3.12, standard library, no shell) and
   `scripts/test_check_go_pins.py` (S23). The checker takes `--root DIR` (default: the repository) and `--floor V` and
   `--newest V`, and reads `ci.yml`'s matrix line `go: ['<floor>', '<newest>']` and its two `include` entries. It fails,
   printing one line per failure, unless: both modules' `go` lines equal the floor; both `toolchain` lines equal
   `go<newest>`; the matrix lists exactly the floor and the newest; and both `include` entries name the floor. The tests
   run it on a temporary copy of the tree's four files and report every failure as a FAIL line naming its case: the tree
   at the new pins passes; plants fail, each for its own message: `toolchain go1.27.4` in the root `go.mod`; `go
   1.26.11` in `cmd/generate/go.mod`; a matrix floor that differs from the `go` line; an `include` entry that differs.
   Red first: before any edit of step 2, `python3 -B scripts/check_go_pins.py --floor 1.26.12 --newest 1.27.5` on the
   unmodified tree exits 1 and names the pins it found; its text goes in the execution record. The unit tests' copies
   are scratch; the working tree is never dirtied for a plant.
2. `go mod edit -toolchain=go1.27.5 -go=1.26.12` in the root and in `cmd/generate` (S1, S2, S3); `go mod tidy` in each
   module; `go.sum` must not change.
3. `ci.yml`: `go: ['1.26.12', '1.27.5']` (`:59`) and `go: '1.26.12'` in the two `include` entries (`:61`, `:68`)
   (S4, S5).
4. `README.md:20`-`:21` (S9); the two fixtures at `mutate_test.go:92` and `:287` (S12).
5. `docs/README.md`: the "I want to" row, both numbers, linking this MADR (S10); this pair's two rows (the MADR row's
   "rows S3 and S16 open" becomes decided). `CHANGELOG.md`: one bullet under `## Unreleased` (S17).
6. Check (each command's output to a scratch file, its exit status read before any filter):
   * `git grep -n -E '1\.27\.4|1\.26\.11'` outside the records finds exactly the allowlist of the MADR's Confirmation (H1-H4,
     D1, and the changelog bullet if it names the old versions): none in `go.mod`, `cmd/generate/go.mod`, `ci.yml`,
     `README.md` or `mutate_test.go`.
   * `python3 -B scripts/check_go_pins.py --floor 1.26.12 --newest 1.27.5` exit 0 (green after the red of step 1);
     `python3 -B -m unittest discover -s scripts -p 'test_check_go_pins.py'` exit 0, and the planted copies' failures
     shown in the record.
   * `go mod tidy -diff` prints nothing in both modules; `go.sum` is unchanged (`git diff --stat`).
   * `govulncheck@v1.9.0 ./...` (the version `ci.yml:143` pins) in both modules at go1.27.5, and with
     `GOTOOLCHAIN=go1.26.12`: four runs, each exit 0 (S14).
   * `actionlint .github/workflows/ci.yml` exit 0 (S7).
   * `make test` under `GOTOOLCHAIN=go1.26.12` passes the root's leak guard (S8), through `run-heavy`.
   * `git tag --points-at HEAD` prints nothing (S16).
7. Gates, by the host plan above, one heavy run per host at a time:
   * macOS, `run-heavy`, in this order, each exit 0: `make pre-add-check FILES="go.mod cmd/generate/go.mod
     .github/workflows/ci.yml README.md cmd/generate/internal/mutate/mutate_test.go scripts/check_go_pins.py
     scripts/test_check_go_pins.py"` (includes `-race` and `govulncheck`); then `python3 tools/gates.py floor api tidy
     nojsonv2 winvet platforms`.
   * the light record gates: `make check-tools`, `make check-records`, `make markdownlint`, `make disclosure-check`,
     each exit 0.
   * Linux: `run-on-host --need linux -- go test -count=1 -shuffle=on ./...`, then, when it has finished,
     `run-on-host --need linux -- go -C cmd/generate test -count=1 -shuffle=on ./...`.
   * Windows: the same two commands with `--need windows`.
   * each host's log names `go1.27.5`; the hosts not reached are recorded as not run, with the reason.
   * `go version -m` is not run: this repository builds no shipped binary.
8. Stage by path (S20), show `git diff --cached`, and stop. The owner commits and pushes. No tag.

Exit criterion: no blocker; every decided row S1-S12, S14, S17, S22-S25 checked; the red run of step 1 seen, the green
run seen, every plant caught.

### Phase 2: CI, on the owner's push

`python3 tools/watch_ci.py <rev>` (with `--settle 900`, as 0055's record found necessary): the six jobs pass at
`1.26.12` and `1.27.5`. If CI picks a different Go (a job shows another `go version`, or a pin check fails), stop and
report: it means a pin was missed or the matrix and a `toolchain` line disagree; do not edit the matrix to match a
job. There is no release step (S16): the `Unreleased` bullet rides the next release.
Exit criterion: no blocker; S18 checked; this PLAN set `complete`.

## Verification

* Both `go.mod` files read `toolchain go1.27.5` and `go 1.26.12`; `go.sum` unchanged.
* `govulncheck` exits 0 in both modules at go1.27.5 and at the floor.
* `scripts/check_go_pins.py` exits 1 on the unmodified tree and 0 on the built one; its tests fail each plant.
* `make pre-add-check` (with `-race`), `make check-tools` and the gates above exit 0; the Linux and Windows runs went
  through `run-on-host`.
* The Confirmation's grep finds only the allowlisted lines.
* CI's six jobs pass on the pushed commit.

## Rollout and Rollback

* **Rollout:** one commit on `main`, by the owner (`AGENTS.md`, "Commits"), then the owner's push. No tag (S16).
* **Rollback before a release:** revert the commit. `govulncheck` then fails again at go1.26.11 and in a go1.27.4 job.
* **After a release:** the pins only move forward, by a record like this one.

## Execution record

### Pass 1, 2026-12-11 (phases 0 and 1; staged for the owner, not committed)

**Phase 0.** Tree clean apart from the pair. `git grep -n -E '1\.27\.4|1\.26\.11'` outside the records listed exactly the
MADR's table (`CHANGELOG.md:118`, `docs/README.md` rows, `tools/test_tools.py:722`-`:742`, and the pin lines). `go version`
printed go1.27.5. `govulncheck@v1.9.0 ./...`: go1.26.11 root exit 1, go1.26.12 root exit 0 (as the MADR measured). With
the cached go1.27.4 (`GOTOOLCHAIN=local`): `go version` go1.27.4; `govulncheck` exit 1 in both modules (recorded, not a
gate).

**Phase 1.**

1. Red first: `python3 -B scripts/check_go_pins.py --floor 1.26.12 --newest 1.27.5` on the unmodified tree exited 1:
   `go: go.mod has go line '1.26.11', want '1.26.12'`, the same for the `toolchain` line (`go1.27.4`), both lines of
   `cmd/generate/go.mod`, `matrix: ... lists ['1.26.11', '1.27.4']`, and two `include` entries at `'1.26.11'`.
2. `go mod edit -toolchain=go1.27.5 -go=1.26.12` and `go mod tidy` in both modules; `go.sum` unchanged.
3. `ci.yml`, `README.md`, the two fixtures, the `docs/README.md` rows and the `Unreleased` bullet edited as the PLAN says.
4. The checker has a fifth check, the sweep, added on the coordinator's course correction of 2026-12-11 (a sibling's
   token regex never matched the `goX.Y.Z` form): any `go 1.X.Y` or `go1.X.Y` token in the two `go.mod` files and
   `ci.yml` that is neither pin is a failure; a module version such as `v1.26.3` is not a token. Plant seen caught: a
   `# was GOTOOLCHAIN=go1.27.4` comment appended to `ci.yml`, and `// old: go 1.26.11` to `go.mod`, each fail exactly one
   check (`sweep:`) with every pin line right. A new pass was not opened; this went beyond step 1's four conditions (see deviation 1, pass 2).
5. Checks, exit 0 each: `check_go_pins.py` (green after the red); `unittest discover ... test_check_go_pins.py`, 10
   tests, the plants caught (`toolchain go1.27.4`, `go 1.26.11`, matrix floor, matrix newest, include entry, no include
   entry, the sweep, a missing file exits 2); `git grep` finds only the allowlist (the changelog bullet names go1.26.11;
   `CHANGELOG.md:124` is H2, moved by the bullet; corrected in pass 2: the staged grep also hit `scripts/check_go_pins.py:13` and
   `scripts/test_check_go_pins.py`, the checker's own plant data, now row D2 of the MADR and its Confirmation); `go mod tidy -diff` empty in both modules; `git tag --points-at HEAD`
   empty; `actionlint` 0; `govulncheck@v1.9.0`, four runs (go1.27.5 and go1.26.12, each module) all 0; `make check-tools`,
   `make check-records`, `make markdownlint`, `make disclosure-check` 0.
6. Heavy runs, one at a time: `make pre-add-check FILES=...` through `run-heavy`, exit 0 (156 s), rerun after the sweep
   was added, exit 0; `tools/gates.py floor`, `api`, `tidy`, `nojsonv2`, `winvet`, `platforms`, each its own `run-heavy`
   command, each exit 0; `make test` under `GOTOOLCHAIN=go1.26.12` through `run-heavy`, exit 0, the leak guard's
   `GOEXPERIMENT=goroutineleakprofile` set (S8). Windows laptop (`run-on-host --need windows`, go1.27.5 windows/amd64):
   root and `cmd/generate` `go test -count=1 -shuffle=on ./...`, exit 0 each. Linux (`run-on-host --need linux`, a WSL
   distro, go1.27.5 linux/amd64): the same two, exit 0 each.

Phase 2 (CI on the owner's push) is not run.

**Deviation 1, 2026-12-11.** The sweep (item 4 above) is a fifth check beyond step 1's four conditions. Cause: the
coordinator's mid-build correction after a sibling repository's checker missed the `go1.27.4` form. Resolution: a fifth
check, `sweep`; MADR row S23 amended by a dated note naming it.

### Pass 2, 2026-12-11 (code review's findings; staged for the owner, not committed)

1. Deviation 1 recorded above; S23 amended; the "No deviation" line replaced by it.
2. `git grep -n -E '1\.27\.4|1\.26\.11'` outside the records also finds the checker and its tests: added to the MADR as
   row D2 and to the Confirmation; the pass-1 sentence corrected.
3. `TOKEN_RE`'s lookahead was `(?![\w.])`, so a token followed by a sentence period or an archive suffix was missed. It is
   now `(?!\w|\.\d)`. Red first: a new test, `test_stray_token_before_a_period_or_in_an_archive_name`, plants
   `# pinned to go1.27.4.`, `# was go 1.26.11.`, `# https://go.dev/dl/go1.27.4.linux-amd64.tar.gz` and
   `# toolchain@v0.0.1-go1.27.4.darwin-arm64`; on the pass-1 checker it failed:
   `AssertionError: 0 != 1 : ('# pinned to go1.27.4.\n', [])` (exit 1). After the change all 11 tests pass; `v1.26.3`
   module versions stay unmatched (`test_sweep_ignores_module_versions_and_pins`).
4. MADR "Chosen option (proposed)" now "Chosen option"; `INCLUDE_RE =re.compile(` now `INCLUDE_RE = re.compile(`.

Gates, exit 0 each (this macOS machine): `python3 scripts/test_check_go_pins.py`; `python3 scripts/check_go_pins.py
--floor 1.26.12 --newest 1.27.5`; `make check-tools`, `make check-records`, `make markdownlint`,
`make disclosure-check`, `actionlint`. No Go file changed, so no heavy run. Not in scope, recorded as a follow-up for the
coordinator: running the checker against the real tree from `make check-tools`.

### Phase 2, CI on the owner's push (2026-12-11)

The owner committed the build as `a439e61` and pushed it. CI run 48910935719 on `a439e61` ended `success`, all six jobs
(`validate` on `ubuntu-24.04`, `macos-15` and `windows-2025`, each at `1.26.12` and `1.27.5`). Each job's setup step
printed "Successfully set up Go version" and `go version` at its matrix value: `go1.26.12` on the three floor jobs and
`go1.27.5` on the three newest jobs; both modules' `govulncheck` printed "No vulnerabilities found." in the two Ubuntu
jobs. The Docs run 48910935255 on the same commit ended `success`. The run was watched with `gh run watch` and read with
`gh run view --log` (saved in the coordinator's scratch area), not `tools/watch_ci.py`; the evidence is the same run.
S18 checked; no blocker; no release step (S16). This PLAN is `complete`.
