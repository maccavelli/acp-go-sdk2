---
status: in-progress
date: 2026-12-21
associated-madr: "0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md"
---

*(2026-12-19: phases 0 to 2 are complete as of 2026-12-11, CI green on `a439e61`; that status was `complete`. Phases 3 and 4,
below, carry the MADR's "Amendment 2026-12-19: the floor rises to Go 1.27.5", rows G1 to G21. ~~They are `proposed` until the
owner approves the amendment and these phases.~~ 2026-12-21: the owner ruled "Yes, run 0063 Phase 3 now (Recommended)" and
"Accept with Phase 3 (Recommended)"; the amendment is `accepted`, this PLAN is `in-progress` (Phase 3 built, to be committed by
the owner; Phase 4, CI on the owner's push, remains).)*

# Implement 0063: pin Go 1.27.5 as the toolchain and move the floor to Go 1.26.12

Associated MADR: [0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md](0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md)

## Goal

Move every pin of the toolchain to go1.27.5 and the floor to go1.26.12 (the owner's ruling of 2026-12-11, "raise the
floor to 1.26.12 anywhere relevant"), so that `govulncheck` passes at both versions in CI. No tag is cut (row S16). The
model is [0055-PLAN-pin-go-1-27-4-and-floor-1-26-11.md](0055-PLAN-pin-go-1-27-4-and-floor-1-26-11.md).
*(2026-12-19, proposed: Phases 3 and 4 then move the floor to go1.27.5, equal to the toolchain, with one Go in CI, by the
MADR's amendment of that date.)*

## Scope

**Preconditions.** The MADR is `accepted`. The owner approves this PLAN. The pair and its two index rows are committed
alone (bootstrap exception). Predecessors: none; this repository's build does not wait on another repository's.

**Files changed.**

| Phase | Files |
| :--- | :--- |
| 1 | `go.mod`; `cmd/generate/go.mod`; `.github/workflows/ci.yml`; `README.md` (lines 20-21); `cmd/generate/internal/mutate/mutate_test.go`; `docs/README.md` (the "I want to" row and the two rows of this pair); `CHANGELOG.md` (`Unreleased`); new `scripts/check_go_pins.py` and `scripts/test_check_go_pins.py` (S23) |
| 2 | this PLAN's execution record; the MADR's status |
| 3 (proposed 2026-12-19) | the files Phase 3 names (the floor to 1.27.5, G1 to G21) |
| 4 (proposed 2026-12-19) | this PLAN's execution record and status |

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

### Phase 3: the floor to Go 1.27.5 (proposed 2026-12-19; one pass, a fresh worker)

Carries the MADR's amendment of 2026-12-19, rows G1 to G21, on the owner's rulings **"Raise acp-go-sdk2's floor to 1.27"**
and **"go 1.27.5, matrix drops to one Go (Recommended)"**. It is committed before
[0064-PLAN-export-the-process-tree-and-supervisor.md](0064-PLAN-export-the-process-tree-and-supervisor.md) P2 starts (G19).

**Preconditions.** The amendment is approved and the owner says `do phase 3`. The tree is clean apart from records; HEAD is
`9f34f17` or a descendant whose `git diff --stat 9f34f17 HEAD -- go.mod cmd/generate/go.mod .github/workflows/ci.yml Makefile
scripts/go-precheck.sh scripts/check_go_pins.py scripts/test_check_go_pins.py tools/floor.py README.md
cmd/generate/internal/mutate/mutate_test.go` is empty; a difference is a deviation.

**Files.** `go.mod`; `cmd/generate/go.mod`; `.github/workflows/ci.yml`; `Makefile`; `scripts/go-precheck.sh`;
`scripts/check_go_pins.py`; `scripts/test_check_go_pins.py`; `tools/floor.py`; `README.md` (`:20`-`:21`, `:334`-`:335`, `:398`);
`cmd/generate/internal/mutate/mutate_test.go`; `docs/README.md` (the "I want to" row and this pair's two rows); `CHANGELOG.md`
(`Unreleased`); `docs/decisions/0033-MADR-traceback-on-windows-floor-ci.md` (one dated note, G5). **Not changed:** `go.sum`;
`tools/test_tools.py`; the five leak guards (G18); any other `.go` file. *(Amended 2026-12-21, deviation 1, the owner's "Allow
the 11 test rewrites (Recommended)": the Files list also admits the 11 test-only literal rewrites of golangci-lint
`modernize`/`embedlit` in `clienthost/files_test.go`, `clienthost/terminals_test.go`, `gates_surface_test.go`, `gates_test.go`
and `system_prompt_test.go`, listed in the deviation below; "any other `.go` file" excludes them.)*

1. **Re-ground.** Read at HEAD every line the amendment cites (`ci.yml:53`-`:105`, `:133`-`:135`, `:154`-`:155`;
   `Makefile:54`-`:65`, `:75`, `:129`, `:130`, `:139`, `:154`; `scripts/go-precheck.sh:71`-`:83`, `:134`; `tools/floor.py:55`;
   `README.md:20`-`:21`, `:334`-`:335`, `:398`; `mutate_test.go:92`, `:287`; `docs/README.md:224`). Run
   `git grep -n -E '1\.26\.1[12]|go1\.26'` outside `docs/decisions/` and `docs/reports/` into a scratch file, exit status read
   first, and compare its file-and-line list with the amendment's places; a hit the amendment does not name is a deviation:
   stop.
2. **The checker first, and red** (G7). Extend `scripts/check_go_pins.py` with the equal mode and `scripts/test_check_go_pins.py`
   with its three plants. Before step 3, `python3 -B scripts/check_go_pins.py --floor 1.27.5 --newest 1.27.5` on the unmodified
   tree exits 1 and names the `go` lines, the `toolchain` lines, the two-version matrix and the `include` entries; its text goes
   in the execution record. The unit tests' copies are scratch; the tree is never dirtied for a plant. Each new test is seen to
   fail against a deliberately broken copy of the checker in a scratch directory before it is trusted; the failure text goes in
   the record.
3. `go mod edit -go=1.27.5 -toolchain=none` in the root and in `cmd/generate` (G2, G3); `go mod tidy` in each; `go.sum`
   unchanged.
4. `ci.yml` (G4, G5, G6): `go: ['1.27.5']`; the floor `include` entry and the `GOEXPERIMENT` env line removed; the Windows
   entry `- os: windows-2025` with `traceback: crash`; the two pin steps replaced by "the go line is the installed Go"; the
   comments at `:53`-`:56` and `:133`-`:135`.
5. `Makefile` (G8), `scripts/go-precheck.sh` (G9), `tools/floor.py` (G10).
6. `README.md` (G11), the fixtures (G12), `docs/README.md` (G13), `CHANGELOG.md` (G14), 0033's dated note (G5).
7. Checks, each command's output to a scratch file and its exit status read before any filter:
   * the grep of step 1 finds exactly G21's allowlist;
   * `python3 -B scripts/check_go_pins.py --floor 1.27.5 --newest 1.27.5` exit 0 (green after step 2's red);
     `python3 -B -m unittest discover -s scripts -p 'test_check_go_pins.py'` exit 0, the planted copies' failures in the record;
   * `go mod tidy -diff` prints nothing in both modules; `git diff --stat -- go.sum` empty;
   * `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...` in both modules, exit 0 each (G17);
   * `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12` exit 0 (G6);
   * `git tag --points-at HEAD` prints nothing (G15).
8. Gates, one heavy run per host at a time:
   * this macOS machine, each through `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- <cmd>`, in order:
     `make pre-add-check FILES="go.mod cmd/generate/go.mod .github/workflows/ci.yml Makefile scripts/go-precheck.sh
     scripts/check_go_pins.py scripts/test_check_go_pins.py tools/floor.py README.md
     cmd/generate/internal/mutate/mutate_test.go"`; then `python3 tools/gates.py floor api tidy nojsonv2 winvet platforms`;
     then `make test`;
   * the light gates: `make check-tools`, `make check-records`, `make markdownlint`, `make disclosure-check`, exit 0 each;
   * the native Linux machine: `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --no-wsl --race -- go
     test -race -count=1 -shuffle=on ./...`, then the same for `go -C cmd/generate test -race -count=1 -shuffle=on ./...`;
   * the native Windows laptop: `run-on-host --need windows -- go test -count=1 -shuffle=on ./...`, then the same for
     `cmd/generate`;
   * each log names `go1.27.5`; a host not reached is recorded as not run, with the reason, never as a pass.
   * **Note 2026-12-21 (0064's review, finding B7; the owner's ruling of 2026-12-20, "Full host runs before pushes").** This
     step's three-host list is the pre-push run, not the phase gate. The phase gate runs on **one** host chosen by
     `pick-host` (`run-on-host --need any --no-wsl`, a race run `--need linux --no-wsl --race`; a darwin-specific step stays
     on this macOS machine under `run-heavy`): the pre-add checks, the changed packages' tests and `-race`, the plants.
     The three-host `go test` runs of the two bullets above ("the native Linux machine", "the native Windows laptop") run
     once, before the push, by the coordinator. The owner's words: "not every single commit requires that, use that sparingly
     before pushes". The bullets are annotated, not rewritten.
9. Stage by path, show `git diff --cached`, and stop. The owner commits. No push is asked for as this phase's exit, and no
   tag (G15).

Exit criterion: no blocker; every row G1 to G21 checked; the checker's red run and green run seen; every plant of step 2
caught; the three hosts' runs exit 0.

### Phase 4: CI on the owner's push (proposed 2026-12-19)

Read after the owner pushes, which is the owner's act and word: `python3 tools/watch_ci.py <rev> --settle 900`, or `gh run
watch` and `gh run view --log`. The three jobs (`validate` on `ubuntu-24.04`, `macos-15`, `windows-2025`, each at `1.27.5`)
pass; the Linux job's pin step and both `govulncheck` runs print their success lines; the Windows job runs with
`GOTRACEBACK: crash`. A job at another Go version, or a pin step that fails, is a deviation: stop and report, never edit the
matrix to match a job. The push may be the one that carries 0064's later commits; this phase is then read on that push.
Exit criterion: no blocker; this PLAN set `complete`.

## Verification

* Both `go.mod` files read `toolchain go1.27.5` and `go 1.26.12`; `go.sum` unchanged. *(Phases 1-2. After Phase 3: both
  read `go 1.27.5` with no `toolchain` line.)*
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

### Phase 3, pass 1, 2026-12-21 (built in the tree, not committed; STOPPED at the pre-add gate, deviation 1)

The owner's word, 2026-12-21: "Yes, run 0063 Phase 3 now (Recommended)". The amendment was read in full: well formed, quotes the
owner's floor ruling, rows G1 to G21 with none open. Step 8's host list is annotated above (0064's review, B7).

1. **Re-ground.** HEAD `dd3b220`; `git diff --stat 9f34f17 HEAD` over the PLAN's file list is empty. The grep of step 1 found only
   the amendment's places plus `tools/test_tools.py:270` (`go1.26.10`, a literal input to `floor_env`, G10's "unchanged" file,
   data and not a pin).
2. **The checker first, red.** `python3 -B scripts/check_go_pins.py --floor 1.27.5 --newest 1.27.5` on the unmodified tree: exit 1
   (`go: go.mod has go line '1.26.12', want '1.27.5'`, the same for `cmd/generate/go.mod`, `matrix: ... lists ['1.26.12', '1.27.5'],
   want ['1.27.5', '1.27.5']`, two `include` entries at `'1.26.12'`, two sweep lines); the `toolchain` lines already equal the
   old newest, so the old equal mode did not name them. The new `OneVersionTests` (6 tests) failed on the old checker (5 failures,
   e.g. `AssertionError: Lists differ: ["toolchain: go.mod has toolchain line None, want 'go1.27.5'", ...]`). After the
   change: 17 tests, exit 0, and the tree's check exit 0. Plants, each a scratch copy of the checker with one condition broken
   (`plants.py`, scratch): "no toolchain check" is caught by `test_toolchain_line_left_in` and `test_main_exit_codes`;
   "two-version matrix accepted" by `test_matrix_of_two_versions`; "include ignored" by
   `test_include_entry_names_a_go_version`. All three CAUGHT.
3. **Edits.** `go.mod` and `cmd/generate/go.mod`: `go 1.27.5`, no `toolchain` line; `go mod tidy -diff` exit 0 in both; `go.sum`
   unchanged. `ci.yml`: one-version matrix, no floor `include`, no `GOEXPERIMENT`, the two pin steps replaced by "the go line is
   the installed Go", `!matrix.floor` conditions removed, comments; `actionlint` exit 0. `Makefile` (LEAKGUARD_ENV gone),
   `scripts/go-precheck.sh`, `tools/floor.py`, `README.md`, the two fixtures, `docs/README.md:224`, `CHANGELOG.md`, and
   0033's dated note. The grep after finds only G21's allowlist. `git tag --points-at HEAD` prints nothing. `go build ./...` and
   `go vet ./...` exit 0 at go1.27.5.
4. **Gates.** The shared tree also holds 0064 P1's unfinished files, so the gates ran on a scratch clone of `dd3b220` carrying the
   Phase 3 files alone. Light gates there, exit 0 each: `make check-records`, `markdownlint`, `disclosure-check`, `check-tools`.
   `make pre-add-check` on one host (the native Linux machine, `run-on-host --host <linux> --no-wsl --race`): **exit non-zero**,
   golangci-lint `modernize` `embedlit`, 11 issues, in root and `clienthost` test files (below). `tools/gates.py` and
   `make test` were not run.

**Deviation 1, 2026-12-21 (resolved: the owner ruled "Allow the 11 test rewrites (Recommended)", resolution 1, same day; see
"Phase 3, pass 2" below).** At `go 1.27.5` golangci-lint v2.15.0 reports `embedlit` (the
`modernize` analyzer, "embedded field type can be removed from struct literal", a Go 1.27 language feature) at 11 sites, all in `.go`
test files that Phase 3 does not list: `clienthost/files_test.go:229`, `clienthost/terminals_test.go:374`,
`gates_surface_test.go:104`, `:355`, `gates_test.go:455`, `:459`, `:464`, `:469`, `:476`, `:538`, `system_prompt_test.go:132`.
Proof the floor causes it: `golangci-lint run ./clienthost/` on the clone at `dd3b220` exits 0 (0 `embedlit`); with the Phase 3 files
it exits 1 (2 `embedlit`). The amendment says "no Go test file changes but G12's fixtures" (Files, G18). Resolutions: (1) amend the
Files and G18 and rewrite the 11 literals to the shorter form, as the linter suggests (`golangci-lint run --fix` or by hand);
cost: eleven test-only edits, no behaviour change, one more row; (2) disable `embedlit` in `.golangci.yml`; cost: a loosened
lint, not recommended; (3) leave the floor at 1.26.12; reverses the owner's ruling. If nothing is done the pre-add gate and CI's
lint step stay red.

### Phase 3, pass 2, 2026-12-21 (built in the tree, not committed)

The owner's rulings, 2026-12-21, recorded before the edits: on deviation 1, **"Allow the 11 test rewrites (Recommended)"**
(resolution 1: the Files list and G18 admit the 11 test-only rewrites, exactly the linter's suggestion, no behaviour change); on
acceptance, **"Accept with Phase 3 (Recommended)"** (the MADR amendment `accepted`, this PLAN `in-progress`: Phase 4 remains).

1. **The rewrites.** On the scratch clone, `golangci-lint run --fix --enable-only modernize ./...` (v2.15.0, exit 0) made the
   linter's own rewrite in the five test files; the files were then copied to the tree (four unmodified there) and the one
   line `clienthost/terminals_test.go:374` edited by hand, the same text. Each literal drops the embedded field's type name:
   `&fileClient{Command: testCommand, MkdirAll: true}`, `&hostClient{Command: testCommand}`, and `valueGate{wire: ..., variant:
   ...}` for the nine `valueGate` literals (the closing brace of `gatedMethod{...}` moves to the end of the literal;
   `system_prompt_test.go:132` is re-indented by `gofmt`). 11 sites: `clienthost/files_test.go:229`,
   `clienthost/terminals_test.go:374`, `gates_surface_test.go:104`, `:355`, `gates_test.go:455`, `:459`, `:464`, `:469`, `:476`,
   `:538`, `system_prompt_test.go:132`. No other line of those files changed. `clienthost/terminals_test.go` also carries 0064
   P1's import-line change, a separate hunk.
2. **Gates, on the scratch clone** (the shared tree holds 0064 P1's unfinished files), `go1.27.5`:
   * `make pre-add-check` over Phase 3's files plus the five test files, `run-on-host --need linux --no-wsl --race`, on the native
     Linux machine (`<linux-host>`): exit 0; golangci-lint, `-race -shuffle=on` tests (uncached), tidy and `govulncheck` in both modules
     (pass 1 had failed here with the 11 `embedlit` reports).
   * `python3 tools/gates.py floor api tidy nojsonv2 winvet platforms`, the same host: all six `ok`, exit 0.
   * `make test`, the same host: exit 0.
   * `go build ./...`, `go vet ./...`, `go mod tidy -diff` in the root and `cmd/generate`, on this macOS machine: exit 0 each, no
     tidy output. `actionlint@v1.7.12`: exit 0.
   * Light gates `make check-records`, `markdownlint`, `disclosure-check`, `check-tools`: see the handoff (run after this entry).
3. **Not run, by the owner's ruling of 2026-12-20 ("not every single commit requires that, use that sparingly before
   pushes"):** the three-host `go test` runs of step 8 (the native Windows laptop and the second Linux run); the coordinator
   runs them once before the push. Plants of step 2 were caught in pass 1 and are unchanged.

Deviation 1 is resolved; the amendment is `accepted`; no blocker. Phase 4 (CI on the owner's push) remains.
