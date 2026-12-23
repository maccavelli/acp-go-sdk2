---
status: in-progress
date: 2026-12-23
associated-madr: "0064-MADR-export-the-process-tree-and-supervisor.md"
---

# Implement 0064: export the process tree, the ladder and the supervisor

Associated MADR: [0064-MADR-export-the-process-tree-and-supervisor.md](0064-MADR-export-the-process-tree-and-supervisor.md)

*(Record pass 2, 2026-12-19: rewritten with the MADR's record pass 2. Phases re-cut so that no phase exports a name that does
not exist yet; heavy runs routed through the host queues; local runs, not CI, are each phase's exit; a plant table per phase
with a host per plant; rows and tests one-to-one. Pass 1's defects and their fixes are listed in the MADR's "Record pass 2,
2026-12-19".)*

*(Record pass 3, 2026-12-21: amended with the MADR's record pass 3, the owner's rulings D1 to D7 of 2026-12-21 quoted there.
The host plan is re-cut by D6 (**"One host per phase + OS tests (Recommended)"**): one host per phase plus only the
OS-specific tests and plants on their own OS, and P4's three-host `-race` run before the push and the tag; pass 2's host plan
is struck through below. New rows R91', R92', U18 and X1b land in P2, U71b and X11b in P3; `scripts/check_api.py` joins P1
(D7); 37 plants are added to the phase tables; m10 and m11 are applied in P2's Files and P4. ~~Row X4b is open: P2 does not
start until the owner has decided it.~~)*

*(2026-12-21: the owner decided X4b, **"Release waits for End (Recommended)"**, and accepted the MADR, **"Accept; build it
(Recommended)"**. X4b's two Windows tests and two Windows plants join P2; this PLAN is `in-progress`. Entries in the
execution record.)*

## Goal

Ship the exported `proctree` package the MADR decides — the tree start, the ladder on gobble's API with `agentproc` and
`clienthost` moved onto it, and the supervisor with its hook, both halves of its protocol and its codec — with every decided
row tested, every moved plant caught on its host in its phase and again at the tag candidate, and both consumers run against
the candidate. The owner tags `v1.39.0` (or the next free minor) when P4 says so. gobble-cli's 0087 P3 starts only after that
tag exists.

## Scope

**Preconditions.** The MADR is `accepted`. The owner approves this PLAN and says `proceed`, `execute the plan` or `do phase N`.
This pair, the two dated notes to 0041 and 0029, and the index rows are committed alone (the bootstrap exception); everything
else lands in its phase, committed by the owner or under the owner's word. `0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md`
Phase 3 is committed before P2 starts (MADR X19).

**Paths outside this repository.** A checkout of gobble-cli at `1a9ae0f` or later, written `<gobble-cli>` here, and one of
go-shared at `8c381df` or later, written `<go-shared>`, for its plant runner `<go-shared>/scripts/plant.py`. Their absolute
paths are given in each builder's brief and recorded in the execution record only as `<gobble-cli>` and `<go-shared>`; no
real-machine path is committed. A scratch directory outside the tree, `<scratch>`, holds every plant clone and the consumer
run.

**Files changed (by phase).**

| Phase | Files |
| :--- | :--- |
| 0 | none (the execution record) |
| 1 | `internal/proctree/*` → `proctree/*` (moved); `proctree/doc.go` (new, merging `proctree.go`'s doc); `proctree/options.go` (new: `Option`, `WithBreakaway`, `WithSession`); `proctree/tree_unix.go`, `proctree/tree_windows.go`, `proctree/tree_other.go` (`Prepare` with options; the `Tree` keeps acp's shapes until P2); ~~`proctree/prepare_test.go` (new: X3, U6)~~ *(2026-12-21, deviation, the owner: **"Split into _unix/_windows tests (Recommended)"**)* `proctree/prepare_unix_test.go` (new, `//go:build unix`: X3's Unix test, U6) and `proctree/prepare_windows_test.go` (new: X3's Windows test); `agentproc/tree.go`, `agentproc/agentproc.go`, `agentproc/abandon_test.go`, `agentproc/tree_test.go`, `agentproc/tree_windows_test.go`, `clienthost/terminals.go`, `clienthost/terminals_test.go` (the import path only); *(pass 3, D7)* `scripts/check_api.py` (`"proctree"` added to `REPORTED`, with its comment citing this pair; it must land with the move, since a reported package missing from the tree is a tool error), `scripts/test_check_api.py` (`test_proctree_is_reported_and_not_gated`) |
| 2 | from `<gobble-cli>/internal/proctree` at the recorded sha, merged, not copied over: `tree_unix.go` (the ladder into P1's file), `tree_linux.go`, `tree_darwin.go`, `seams.go`, `tree_other.go` → `tree_unix_other.go` (`unix && !linux && !darwin`); acp's `tree_other.go` → `tree_none.go` (`!unix && !windows`, the full API); `tree_windows.go` (`Watch`, `End`, `Release`, `Exit`, `Reaped`, the job's breakaway an option, the wait handle from `WithHandle`); tests `tree_test.go`, `alive_unix_test.go`, `alive_windows_test.go`, `ladder_0087_unix_test.go`, `ladder_0087_linux_test.go`, `ladder_0087_darwin_test.go`, `job_0087_windows_test.go` (ported; the last's env var renamed `PROCTREE_0087_JOB`), `tree_watch_test.go` (new: S20, X3, X6-X9), `job_windows_test.go` (new: S2, U5, X2, X4, L6; *2026-12-21:* X4b); `agentproc/agentproc.go`, `agentproc/inprocess.go`, `agentproc/tree.go`, `agentproc/agentproc_test.go`, `agentproc/child_unix_test.go` (the `parent-stderr-escape` mode), `agentproc/watch_test.go` (new, X1); `clienthost/terminals.go`, `clienthost/terminals_test.go`, `clienthost/terminals_windows_test.go` (new, L7); *(pass 3)* `agentproc/abandon_test.go` (m10: its `attachTree` replacement, a `func(*exec.Cmd) (*proctree.Tree, error)` at `abandon_test.go:25`-`:27`, follows `watchTree`'s `Watch` signature); `proctree/report.go` (new: `Report` with `Status`, `WaitStatus`, built on every GOOS, R91'); `proctree/group_unix.go`, `proctree/group_none.go` (new: `EndGroup`, `ErrProofFailed`, U18); `proctree/group_test.go` (new: U18); `proctree/status_test.go` (new: R91', L13, L14, S19's `TestHookOpVocabulary`); `proctree/job_windows_test.go` gains R92'; `agentproc/watch_test.go` and `clienthost/terminals_test.go` gain X1b; *(2026-12-21, deviation, the owner: **"Split like P1 (Recommended)"**, D-B)* `proctree/status_unix_test.go` and `proctree/group_unix_test.go` (new, `//go:build unix`: the legs that use `sys`, `sysOps` or `member`), beside `status_test.go` and `group_test.go`, which keep the untagged or `!unix` legs (L13's `TestWatchRefusesUnstarted`; `TestEndGroupRefuses`'s every-GOOS legs); *(2026-12-21, deviation, the owner: **"Add all four to P2 (Recommended)"**)* `clienthost/exit_unix.go`, `clienthost/exit_other.go` (a `proctree.WaitStatus` named as the terminal's exit status, X1b), `proctree/options.go` (`WithBreakaway`'s comment made true; `apply` moved there for every GOOS's `Watch`), `proctree/doc.go` (the ladder's layer text, the test seams and the hook's `Event.Op` vocabulary) |
| 3 | `proctree/protocol_unix.go`, `proctree/protocol_test.go`, `proctree/fuzz_test.go`, `proctree/supervisor_unix.go`, `proctree/supervisor_linux.go`, `proctree/supervisor_other.go`, `proctree/host_unix.go` (`SupervisorCommand`, `HostPipes`), `proctree/start_unix.go` (`StartLocked`), `proctree/starttime_linux.go`, `proctree/starttime_darwin.go`, `proctree/starttime_other.go`, `proctree/supervisor_test.go`, `proctree/supervisor_linux_test.go`, `proctree/supervisor_windows_test.go`; `proctree/tree_test.go` (its `TestMain` grows the supervisor's dispatch) *(pass 3: and sets L15's hook before `IfAsked`)*; *(pass 3)* `proctree/supervisor_inproc_test.go` (new, package `proctree`: the run driven through its unexported entry on the fake clock, X11b, R91'); `proctree/start_unix.go` with U71b's signature; *(2026-12-22, the owner's rulings A to E on P2's review)* `proctree/doc.go` (`unlock` in the `Event.Op` vocabulary; the supervisor's layer, no longer "arrives with the record's third phase"; X11b's host bound), `proctree/seams.go` (`unlock` in `Event`'s vocabulary), `proctree/tree_unix.go` (L21's `reapFirst` and `leaderReaped`; L22's watch error on the off-call path, and a watch seam for its test), `proctree/report.go` (`Report.Err`'s doc, which L22 makes false; added by the record review), `proctree/tree_unix_other.go` (L21), `proctree/group_unix.go` (L23), `proctree/status_unix_test.go` (L21, L22, and `TestHookOpVocabulary`'s `unlock`), `proctree/group_unix_test.go` (L23), `proctree/ladder_0087_darwin_test.go` (L20), `proctree/job_windows_test.go` (L18), `agentproc/tree.go` (L16, L22), `agentproc/agentproc.go` (L17's two comments), `agentproc/tree_test.go` (L16's `TestReportErrorText`), `agentproc/watch_test.go` (L19, L22), `clienthost/terminals_test.go` (L19); *(2026-12-22, the owner's rulings on L24 and L25)* `agentproc/agentproc.go` (L24: `Wait` keeps its first error), `agentproc/watch_test.go` (L24's test), `clienthost/terminals.go` (L25: the terminal's unknown exit), `clienthost/terminals_test.go` (L25's test); *(2026-12-22, the owner's rulings at P3's third pass)* `proctree/tree_windows.go` (L18: the unexported job-handle counter), `proctree/host_unix.go` (L26 to L29: `(*HostPipes).Started`), `proctree/supervisor_test.go` (L26 to L29's tests); *(2026-12-22, the owner's rulings at P3's fifth pass)* `proctree/supervisor_unix.go` (L30: the pid recorded after `Start`; L5's comment), `proctree/supervisor_linux.go` (L30: no reap while the leader is 0), `proctree/protocol_unix.go` (L31's bound in `EncodeReady`; L32 to L35: `(*LineReader).Close`), `proctree/host_unix.go` (L31's bound in `SupervisorCommand`; L32's and L36's docs; the unexported `linesR` dropped), `proctree/doc.go` (L5's doc), `proctree/protocol_test.go` (L31, L33 to L35), `proctree/supervisor_test.go` (L32, L36; the tests' reads through `linesR` moved to `Lines.Close`), `proctree/supervisor_linux_test.go` (L30). No file is added: `LineReader` lives in `protocol_unix.go`, already P3's |
| 4 | `docs/README.md` (two rows), `docs/architecture.md` (the `proctree` section), `CHANGELOG.md` (`Unreleased`), `docs/decisions/0041-MADR-…` and `0029-MADR-…` (if not already in the bootstrap commit), this pair's status, this PLAN's execution record; `docs/reports/NNNN-REPORT-release-notes-v1-39-0.md` (the release notes, its number from `--next` when written) |

**Not changed.** The schema; `cmd/generate`; CI's triggers and jobs (0063 Phase 3 changes the matrix, not this PLAN);
`go.mod`'s requirements (`golang.org/x/sys` v0.49.0 is already required, `go.mod:9`); `agentproc`'s and `clienthost`'s
exported API.

**Out of scope.** Any gobble-cli change (its 0087 P3 consumes the tag; X7's clock move and X10's dated note are gobble's);
gobble's registry, ledger, sweep, views, exit set; a Windows supervisor (S8); surfacing `Report` in `agentproc` or `clienthost`
(a follow-up); running the ladder on a FreeBSD host (no such host: X5 is vetted, not run); `GOMAXPROCS`/`FreeOSMemory` cuts
(0087 R77, R78, not taken).

## Host plan

*(Record pass 3, 2026-12-21: pass 2's host plan, struck through below, ran three hosts in every phase against the fleet
rulings of 2026-12-20 and 2026-12-21; the owner's D6, **"One host per phase + OS tests (Recommended)"**, replaces it.)*

~~One heavy run per host at a time. Every heavy run on this macOS machine goes through
`~/.agents/skills/available-dev-hosts/scripts/run-heavy -- <cmd>`; every Linux run through
`~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --no-wsl [--race] -- <cmd>` on the native Linux
machine, never a WSL distro; every Windows run through `run-on-host --need windows -- <cmd>` on the native Windows laptop.
A builder that dispatches more than one heavy run serialises them per host. A plant run is started from its scratch clone's
directory.~~

~~Pass 2's host table. This macOS machine: `run-heavy -- make pre-add-check FILES=…`; `run-heavy -- go test -race -count=1
./proctree/ ./agentproc/ ./clienthost/`; the repeat runs; the darwin plants; the GOOS vets (light). The native Linux machine:
`run-on-host --need linux --no-wsl --race -- go test -race -count=1 ./proctree/ ./agentproc/ ./clienthost/`; `-shuffle=on`;
the repeat runs; the Linux plants. The native Windows laptop: `run-on-host --need windows -- go test -count=1 ./proctree/
./agentproc/ ./clienthost/`; the Windows plants.~~

~~**The repeat rule** for every new goroutine or timer test (the owner's standing rule): before its phase's commit,
`run-heavy -- env GOMAXPROCS=2 go test -race -count=50 -run '<the new tests>' ./<pkg>/` on this machine, and
`run-on-host --need linux --no-wsl --race -- env GOMAXPROCS=2 go test -race -count=50 -run '<the new tests>' ./<pkg>/`.~~

One heavy run per host at a time; a builder that dispatches more than one serialises them per host; a plant run is started
from its scratch clone's directory; never a WSL distro (`--no-wsl` on every Linux run). Each phase names, in its execution
record, the host each run landed on. `run-on-host` and `run-heavy` below are
`~/.agents/skills/available-dev-hosts/scripts/run-on-host` and `.../run-heavy`.

| Who | Host | Runs, per phase |
| :--- | :--- | :--- |
| **The phase host** | one host chosen by pick-host in the fleet's form for a race run, `run-on-host --need linux --no-wsl --race -- <cmd>` (today the native Linux machine) | `make pre-add-check FILES=…` (lint, `-race`, tidy, `govulncheck`); `go test -race -count=1 -shuffle=on ./proctree/ ./agentproc/ ./clienthost/`, which runs every portable, both-Unix and Linux-only test; every plant whose Host is "phase host" or "Linux" |
| darwin-specific | this macOS machine, `run-heavy -- <cmd>` | `go test -race -count=1 -run '<the darwin-only tests>' ./proctree/` (the `ladder_0087_darwin_test.go` tests, and the R91' test `TestSurvivorStatusReported`, whose status source on darwin is its own); the plants whose Host is "macOS"; the GOOS vets and `go doc` gates (light, no queue needed) |
| Windows-specific | one native Windows laptop, `run-on-host --need windows -- <cmd>` (pick-host chooses between the two) | `go test -count=1 -run '<the Windows-only tests>' ./proctree/ ./agentproc/ ./clienthost/`; the plants whose Host is "Windows" |
| the repeat rule | this macOS machine, `run-heavy` | for every new goroutine or timer test, before its phase's commit: `run-heavy -- env GOMAXPROCS=2 go test -race -count=50 -run '<the new tests>' ./<pkg>/`; the Linux leg runs once, in P4's pre-push run (program rule of 2026-12-20) |
| **P4 only** | the three hosts | the full-module `-race` run before the push and the tag (P4 step 3b) |

In the plant tables, "phase host" replaces pass 2's "macOS, Linux" for a plant whose code is common to both Unix systems; a
plant whose break is in darwin's or Linux's or Windows's own file keeps that OS. No wall-clock deadline decides a result: a
timing test waits on an event or on the fake clock.

## Implementation Steps

### P0. Re-ground (read only)

1. `git status --porcelain` — clean apart from this pair's files; record `git log --oneline -1`.
2. `python3 scripts/check_records.py --next` prints the next free number (`0065` while this pair is the newest record);
   `--check-all` exits 0.
3. `go version` prints `go1.27.5`; `go list -m -f '{{.GoVersion}}'` prints `1.27.5` once 0063 Phase 3 is committed — before
   it, P0 may run, but P2 may not start (X19).
4. `git -C <gobble-cli> rev-parse --short HEAD` is `1a9ae0f` or a descendant whose `git diff --stat 1a9ae0f HEAD --
   internal/proctree` is empty; record the sha. A difference is a deviation: stop.
5. `<go-shared>/scripts/plant.py` exists; record go-shared's sha.
6. Read at HEAD every line the MADR cites in this repository (`internal/proctree/*`; `agentproc/agentproc.go:249`-`:294`,
   `:327`-`:358`, `:655`-`:712`; `agentproc/agentproc_test.go:225`-`:283`; `agentproc/agentproc_unix_test.go:88`-`:160`;
   `clienthost/terminals.go:120`-`:334`; *pass 3:* `scripts/check_api.py:60`-`:65`, `agentproc/abandon_test.go:25`-`:27`,
   `agentproc/agentproc.go:415`-`:445`) and in `<gobble-cli>` (`internal/proctree/*.go`; the 0087 rows the U rows cite).
   `git grep -n 'internal/proctree' -- '*.go'` lists seven files. The S9 grep over `<gobble-cli>`'s seven non-test files
   counts 13 hits.
7. `make help` lists `pre-add-check`, `api`, `check-records`, `lint`, `markdownlint`.

Exit: no blocker; every citation read at HEAD; a difference is a deviation: stop.

### P1. The package moves and `Prepare` widens

1. `git mv internal/proctree proctree`; update the seven importing files; `git grep -n 'internal/proctree' -- '*.go'` empty
   (S1).
2. `proctree/doc.go`: the package comment (`Stability: beta`; the three layers; the test seams; rows cited as `0087 R<n>`;
   the host's `init` contract, L3), merging `proctree.go`'s comment.
3. `Option`, `WithBreakaway()`, `WithSession()`; `Prepare(cmd, opts...) error` keeping acp's contract (X3), `WithSession`
   setting `Setsid` alone (U6). The `Tree` keeps acp's shapes and its Windows job keeps today's breakaway in P1: the tests of a
   `Tree` (S2, U4, U5, L6, L7) need P2's, so they land there, untagged in between. `agentproc` and `clienthost` change only
   their import path.
   *(Pass 3, D7.)* In the same change, `scripts/check_api.py`'s `REPORTED` gains `"proctree"` (its comment citing this
   pair), and `scripts/test_check_api.py` gains `test_proctree_is_reported_and_not_gated` beside the `unstable` and `remote`
   cases (S12).
4. Tests: `TestPrepareKeepsCallerFields`, `TestWithSessionLeadsSession` (both Unix); `TestPrepareRefusesSuspended` (Windows);
   *(pass 3)* `python3 -B -m unittest scripts/test_check_api.py` (S12).
   *(2026-12-21, deviation.)* The two Unix tests are in `proctree/prepare_unix_test.go` (`//go:build unix`; the session read
   with `golang.org/x/sys/unix.Getsid`, already a dependency through `golang.org/x/sys`; `Pdeathsig` set by reflection, since
   the field exists only on Linux and FreeBSD and X5's vets compile test files), the Windows test in
   `proctree/prepare_windows_test.go`.
5. Gates, in order: `go build ./...`; `go vet ./...`; the X5 vets (`GOOS=wasip1 GOARCH=wasm`, `GOOS=js GOARCH=wasm`,
   `GOOS=freebsd GOARCH=amd64`, *(pass 3, m9)* `GOOS=openbsd`, `netbsd`, `dragonfly`, `solaris`, `illumos` with
   `GOARCH=amd64`, `GOOS=aix GOARCH=ppc64`, each `go vet ./proctree/ ./agentproc/ ./clienthost/`); ~~`run-heavy -- make
   pre-add-check FILES=…` (lint, `-race`, tidy, `govulncheck`)~~ *(pass 3, D6)* the phase host's `make pre-add-check
   FILES=…` and suite, by the host plan; `make api` (0 incompatible in the gated packages, `proctree` listed as reported,
   S12); `go doc -short ./proctree` against S19's list as it stands in P1, *(pass 3, m9)* under `GOOS=linux`, `darwin`,
   `freebsd`, `windows`, and `js` and `wasip1` with `GOARCH=wasm`, each against its class; ~~Linux `run-on-host --need linux
   --no-wsl --race -- go test -race -count=1 ./proctree/ ./agentproc/ ./clienthost/`;~~ Windows `run-on-host --need windows
   -- go test -count=1 -run 'TestPrepareRefusesSuspended' ./proctree/` *(pass 3: the Windows-only tests only)*.
6. **P1's plants**, each on its own scratch clone of P1's head (`git clone <repo> <scratch>/plant-<id>`), the one-line break
   applied there by `<go-shared>/scripts/plant.py`, the killing test run on its host, expecting a failure that names the test;
   the clone deleted after. Logged: plant, file:line, host, command, exit code, first failing line.

   | Plant | Row | Break | Killing test | Host |
   | :--- | :--- | :--- | :--- | :--- |
   | PL6 | U6 | `Setpgid` in place of `Setsid` under `WithSession` | `TestWithSessionLeadsSession` | ~~macOS, Linux~~ phase host |
   | PL-X3 | X3 | `Prepare` replaces `SysProcAttr` | `TestPrepareKeepsCallerFields` | ~~macOS, Linux~~ phase host |
   | PL-X3b | X3 | a caller's `CREATE_SUSPENDED` accepted (pass 3, m8) | `TestPrepareRefusesSuspended` | Windows |
   | PL-S12 | S12 | `"proctree"` left out of `REPORTED` (pass 3, D7) | `test_proctree_is_reported_and_not_gated` | this macOS machine (light) |

7. Record: the call-site diff stat; that no line changed outside `proctree/` but the seven import paths and the two comments
   that name `internal/proctree` (`agentproc/tree.go:11`, `agentproc/tree_windows_test.go:7`) *(2026-12-21, deviation: and
   pass 3's `scripts/check_api.py` and `scripts/test_check_api.py`, step 3's D7 change)*.

Exit: no blocker; every P1 row's test green on its hosts (S1, S12, S19 as of P1, X3's P1 tests, X5's vets, U6); every P1
plant caught; the execution record updated. The owner commits; no push is a phase exit.

~~*(Pass 3.)* MADR row X4b (Windows `Release` against an in-flight `End`, and `End` after `Release`) is open and is put to the
owner with the record's acceptance; the MADR is not `accepted`, and no phase starts, until it is decided. Its tests and plants
then join P2 (its proposed `TestReleaseConcurrentWithEnd`, `TestEndAfterReleaseReaps`, PL-X4b, PL-X4c, all Windows).~~
*(2026-12-21: X4b decided by the owner, "Release waits for End (Recommended)"; its tests and plants are in P2's steps 2, 5
and 8 and its exit.)*

### P2. The ladder lands and the callers move onto `Watch`

**Needs.** P1's exit; 0063 Phase 3 committed (`go list -m -f '{{.GoVersion}}'` prints `1.27.5`).

1. **Merge** gobble's ladder into P1's files at the recorded sha: `tree_unix.go`'s `Tree`, `Watch`, `Attach(*os.Process)`,
   `Exit`, `End`, `ladder`, `signal`, `perMember`, `sys`; `tree_linux.go`; `tree_darwin.go`; `seams.go` (the clock, the hook,
   `Report`); gobble's `tree_other.go` as `tree_unix_other.go`, its reap-first path running the full ladder with the listing
   unsupported (X5); acp's `tree_other.go` renamed `tree_none.go` with the full API. Not a copy over acp's files.
2. **Reshape** to the MADR: `Terminate() error`, `Kill() error` (X2); `Prepare` stays P1's (X3); `Reaped()` (X8); `Release`
   closing once and every method a no-op after it (X4); `Report.NoHandle` and the pidfd open in `sys` (X9); `WaitDelay`
   exported, `KillGrace` deleted (X6); `Attach`'s `End` SIGTERM-only, `Exit` and `Reaped` nil (S20); Windows `Watch`, `End`,
   `Release` merged with acp's suspended start, the wait handle duplicated from `WithHandle` (U4, U5, L6); the job with no
   breakaway unless `WithBreakaway()` (S2).
   *(Pass 3.)* And: `Report.Status` and `WaitStatus` in `report.go` on every GOOS, filled from the Linux `WNOWAIT` siginfo,
   darwin's `NOTE_EXITSTATUS`, the reap on other Unix and `tree_none.go`, and `GetExitCodeProcess` on Windows (R91');
   Windows `End`'s wait after `TerminateJobObject` bounded by `WaitDelay`, the leader named in `Survivors`, the wait and the
   reap off the call (R92'); `EndGroup` and `ErrProofFailed` in `group_unix.go` and `group_none.go`, sharing the ladder's
   signal, listing and per-member code with a `proof` call before each signal (U18); `Watch` and `Attach` refusing a nil
   process (L13); `Terminate` and `Kill` sending nothing after `End` or the reap (L14).
   *(2026-12-21, X4b.)* Windows `Release` takes the tree's lock, so it waits for an in-flight `End` or `Kill` and closes the
   job's handle after it; an `End` after `Release` terminates nothing but still waits for and reaps the leader.
3. **Rewrite the 13 S9 hits** in the merged non-test files to name no host; comments cite rows as `0087 R<n>`.
4. **Port the tests**: `tree_test.go` (`GOBBLE_PROCTREE_HELPER` → `PROCTREE_HELPER`; `Prepare`'s error checked),
   `alive_unix_test.go`, `alive_windows_test.go`, `ladder_0087_unix_test.go` (`GOBBLE_PROCTREE_0087` → `PROCTREE_0087`; every
   `End(KillGrace)` → `End(testGrace)`, a test-local `testGrace = 3 * time.Second`), `ladder_0087_linux_test.go`,
   `ladder_0087_darwin_test.go`, `job_0087_windows_test.go` (`GOBBLE_PROCTREE_0087_JOB` → `PROCTREE_0087_JOB`). The helpers `record`, `fakeClock` and `drive` keep their names. One `TestMain` (in
   `tree_test.go`, package `proctree_test`) and one `init` dispatcher (in `ladder_0087_unix_test.go`, package `proctree`)
   stay; no second `TestMain` is added in any phase.
5. **Add** `TestLadderGraceIsCallerProvided_0087` (fake clock: `End(250 * time.Millisecond)` against a SIGTERM-ignoring
   helper; no SIGKILL before 250 ms, one after); `TestAttachEndTerminatesOnly` (S20); `TestWatchWithoutPrepare` (X3);
   `TestTerminateUnsupportedOnWindows` (X2); `TestReleaseClosesJobOnce` (X4); `TestWaitDelayIsPostKillBound` (X6);
   `TestFakeClockDrivesLadderAndCallerTimers` (X7); `TestReapedClosesAfterReap`, `TestReapedAfterOffCallReap` (X8);
   `TestPidfdRefusedNamedInReport` (X9); `TestPrepareWithoutWatchStaysSuspended` (X3); on Windows
   `TestJobNoBreakawayByDefault`, `TestJobBreakawayOption` (S2), `TestJobHoldsEarlyGrandchild` (U5, `AttachDelay` set),
   `TestWatchNeverOpensByPid` (L6). *(Pass 3:)* `TestSurvivorStatusReported` (R91'); `TestWindowsEndBoundedAfterTerminate`
   (R92', Windows); `TestEndGroupProvenLadder`, `TestEndGroupProofFails`, `TestEndGroupRefuses` (U18; the refusal cases
   only through the recording `sys` seam, which never signals); `TestWatchRefusesUnstarted` (L13); `TestStopAfterReapReturnsNil`
   (L14); `TestHookOpVocabulary` (S19). *(2026-12-21, X4b:)* `TestReleaseConcurrentWithEnd` (Windows, `-race`),
   `TestEndAfterReleaseReaps` (Windows), in `job_windows_test.go`.
6. **Move the callers** (X1, X4, S2, L7, L8): `agentproc`'s `agent` interface (`exited`, `reap`), its watcher, `run`'s unlock
   after `Reaped`, Close's steps reading the exit, `watchTree` with `WithBreakaway()`; `clienthost`'s `start` (`Watch` with
   `WithBreakaway()`) and `wait` (`End(0)` outside `term.mu`, `Release`). Tests: `TestAgentLeftoverIgnoringTermDies`, `TestAgentReapAfterGroupSignals`,
   `TestCloseInputEndWithStubbornLeftover`, `TestStderrHeldByEscapedDescendant` (both Unix, with the `parent-stderr-escape`
   helper mode), `TestStderrHeldByDescendant`'s assertion as the MADR's "What becomes of" says; `TestTerminalLeftoverIgnoringTermDies`,
   `TestKillTerminalNotBlockedByEnd`, `TestTerminalBreakawayKept` (Windows, L7). *(Pass 3, D2, X1b:)* `run` unlocks at
   `Exit`, not at `Reaped`; `Wait`, `Close` and the terminal's exit return when `End` returns, with the status from
   `Report.Status` when the reap went off the call; tests `TestCloseReturnsWithSurvivor`, `TestTerminalExitWithSurvivor`.
7. Gates: as P1's step 5 ~~, now with `GOOS=darwin` covered by this machine's runs~~ *(pass 3, D6: the phase host's suite,
   then the darwin-only tests on this machine and the Windows-only tests on a Windows laptop, by the host plan)*; the repeat
   rule for every test of steps 5 and 6 that waits on a goroutine or a timer; ~~`go test -count=1 -shuffle=on ./proctree/
   ./agentproc/ ./clienthost/` on the Linux host~~ (now in the phase host's suite); the S9 grep empty; `go doc -short
   ./proctree` against S19's list as it stands in P2, per GOOS class (m9).
8. **P2's plants**, as P1's step 6:

   | Plant | Row | Break | Killing test | Host |
   | :--- | :--- | :--- | :--- | :--- |
   | PL39a | S3 (R39) | `syscall.Kill(pid, …)` by number after `Wait` | `TestSignalNeverAfterReap_0087` | ~~macOS, Linux~~ phase host |
   | PL39b | S3 (R39) | darwin's waiter calls `cmd.Wait` outside the mutex | `TestSignalNeverAfterReap_0087` with `-race -count=50` | macOS |
   | PL40 | S3 (R40) | the reap before the group signals | `TestGroupSignalsBeforeReap_0087` | ~~macOS, Linux~~ phase host |
   | PL41 | S3 (R41) | the re-read before a per-member signal dropped | `TestEPERMPerMemberFallback_0087` | macOS |
   | PL54b | S3 (R54) | `3 * time.Second` inside `End` in place of `grace` | `TestLadderGraceIsCallerProvided_0087` | ~~macOS, Linux~~ phase host |
   | PL62 | S3 (R62) | the SIGCONT dropped | `TestLadderContinuesStoppedMember_0087` | ~~macOS, Linux~~ phase host |
   | PL66a | S3 (R66) | `EV_ERROR` read as a failure | `TestNoteExitAttach_0087` | macOS |
   | PL66b | S3 (R66) | a warning on ESRCH | `TestNoteExitAttach_0087` | macOS |
   | PL67 | S3 (R67) | `kill(-pgid, 0)` as the liveness test | `TestLadderSeesZombieOnlyGroupAsEmpty_0087` | ~~macOS, Linux~~ phase host |
   | PL82 | S3 (R82) | a failed listing read as empty | `TestLadderUnlistableGroupFailsSafe_0087` | ~~macOS, Linux~~ phase host |
   | PL83a | S3 (R83) | the signal without the pidfd re-read | `TestLinuxGroupSignalRefusedFallback_0087` | Linux |
   | PL83b | S3 (R83) | the other user's member never named | `TestLinuxGroupSignalRefusedFallback_0087` | Linux |
   | PL84a | S3 (R84) | no survivors reported; no off-call reap | `TestSurvivorOfSIGKILLReported_0087` | ~~macOS, Linux~~ phase host |
   | PL4 | U4 | `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` dropped | `TestJobDiesWithGobble_0087` | Windows |
   | PL5 | U5 | `CREATE_SUSPENDED` dropped from `Prepare` | `TestJobHoldsEarlyGrandchild` | Windows |
   | PL-S2a | S2 | `BREAKAWAY_OK` always set | `TestJobNoBreakawayByDefault` | Windows |
   | PL-S2b | S2 | `WithBreakaway` ignored | `TestJobBreakawayOption` | Windows |
   | PL-L6 | L6 | the wait handle opened by pid | `TestWatchNeverOpensByPid` | Windows |
   | PL-L7 | L7 | `clienthost` drops `WithBreakaway()` | `TestTerminalBreakawayKept` | Windows |
   | PL-X1a | X1 | `agentproc`'s watcher calls `cmd.Wait` before `End` | `TestAgentReapAfterGroupSignals` | ~~macOS, Linux~~ phase host |
   | PL-X1b | X1 | `End` not called at the leader's exit | `TestAgentLeftoverIgnoringTermDies` | ~~macOS, Linux, Windows~~ phase host; Windows |
   | PL-X2 | X2 | Windows `Terminate` terminates the job, returns nil | `TestCloseLadder` (`agentproc`, "exits on SIGTERM") | Windows |
   | PL-X4 | X4 | `Release` does not close | `TestReleaseClosesJobOnce` | Windows |
   | PL-X5 | X5 | `tree_none.go`'s tag narrowed to `js` | the `GOOS=wasip1` vet | macOS |
   | PL-X6 | X6 | the post-SIGKILL wait uses the grace | `TestWaitDelayIsPostKillBound` | ~~macOS, Linux~~ phase host |
   | PL-X7 | X7 | `NewTimer` ignores the clock set | `TestFakeClockDrivesLadderAndCallerTimers` | ~~macOS, Linux~~ phase host |
   | PL-X8 | X8 | `Reaped` closed at `Exit` | `TestReapedClosesAfterReap` | ~~macOS, Linux~~ phase host |
   | PL-X9 | X9 | the silent return on a refused pidfd | `TestPidfdRefusedNamedInReport` | Linux |
   | PL91 | R91' | the status taken from `End`'s nil `Err` (moved from gobble, D1) | `TestSurvivorStatusReported` | phase host; macOS |
   | PL92 | R92' | the unbounded wait after `TerminateJobObject` restored (moved from gobble, D1; fails at `go test -timeout 120s`) | `TestWindowsEndBoundedAfterTerminate` | Windows |
   | PL18a | U18 | no re-check before the SIGKILL (moved from gobble, D3) | `TestEndGroupProvenLadder` | phase host |
   | PL18b | U18 | the proof's result ignored (moved from gobble, D3) | `TestEndGroupProofFails` | phase host |
   | PL-U18c | U18 | the `pgid` check dropped (the recording `sys` seam only; nothing is signalled) | `TestEndGroupRefuses` | phase host |
   | PL-X1c | X1b | `run` waits for `Reaped` before it unlocks (fails at `go test -timeout 120s`) | `TestCloseReturnsWithSurvivor` | phase host |
   | PL-X1d | X1b | `clienthost`'s `wait` records the exit only after `Reaped` | `TestTerminalExitWithSurvivor` | phase host |
   | PL-L13 | L13 | the nil check dropped from `Watch` | `TestWatchRefusesUnstarted` | phase host |
   | PL-L14 | L14 | `os.ErrProcessDone` returned after the reap | `TestStopAfterReapReturnsNil` | phase host |
   | PL-S3a | S3 | `Terminate` signals the leader's pid, not `-pgid` | `TestTerminateReachesGrandchild` | phase host |
   | PL-S3b | S3 | `Kill` signals the leader only | `TestKillReachesGrandchild` | phase host |
   | PL-S3c | S3 | a stop after `End` signals the group again | `TestStopAfterEndIsNoop_0087` | phase host |
   | PL-S19 | S19 | the ladder's `recheck` op renamed | `TestHookOpVocabulary` | phase host |
   | PL-S20 | S20 | `Attach`'s `End` runs the full ladder | `TestAttachEndTerminatesOnly` | phase host; Windows |
   | PL-X3c | X3 | `Watch` refuses a command started without `Prepare` | `TestWatchWithoutPrepare` | phase host |
   | PL-X3d | X3 | `CREATE_SUSPENDED` dropped from `Prepare` | `TestPrepareWithoutWatchStaysSuspended` | Windows |
   | PL-X8b | X8 | `Reaped` never closed by the off-call reap | `TestReapedAfterOffCallReap` | phase host |
   | PL-L8 | L8 | `End` called under `term.mu` | `TestKillTerminalNotBlockedByEnd` | phase host |
   | PL-U4b | U4 | `End` terminates the leader alone (`TerminateProcess` in place of `TerminateJobObject`) | `TestJobEndsGrandchild_0087` | Windows |
   | PL-X4b | X4b | `Release` closes the handle without taking the tree's lock (2026-12-21) | `TestReleaseConcurrentWithEnd` (`-race`) | Windows |
   | PL-X4c | X4b | `End` after `Release` returns without the reap (2026-12-21) | `TestEndAfterReleaseReaps` | Windows |

Exit: no blocker; every P2 row's test green on its hosts (S2, S3, S9, S10, S19 as of P2, S20, X1, X2, X3's P2 tests, X4, X5,
X6, X7, X8, X9, L6, L7, L8, U4, U5; *pass 3:* R91''s P2 test, R92', U18, X1b, L13's P2 test, L14, and X4b ~~as the owner
decides it~~ *(decided 2026-12-21)*), the repeat rule met; every P2 plant caught; the execution record updated. The owner commits.

### P3. The supervisor, its protocol and the locked start

1. `protocol_unix.go`: `ProtocolVersion = 1`; the fd constants (unexported); the six encoders; `LineReader`, `Line`;
   `DecodeExit` ~~and `WaitStatus`~~ (L1; *pass 3:* `WaitStatus` is P2's, in `report.go`); the line bound, sanitising and the writer mutex (L2).
2. `starttime_*.go`: `StartTime` (S18). `start_unix.go`: `StartLocked` (U71, X8) *(pass 3: with U71b's signature
   `(*Tree, error)`, the lock on a goroutine it owns, released at `Exit` with an `unlock` hook event; L13's refusal of a
   started `cmd`)*.
3. `host_unix.go`: `SupervisorCommand`, `HostPipes` (X16, U3, U71's no `Pdeathsig`).
4. `supervisor_unix.go`, `supervisor_linux.go`: `Config`, `IfAsked` (S4, S5, S7), and the run in the MADR's eleven steps
   (X10-X15, U16, U54, U57, U61, U63, U65, U69, U85, U90, L5). `supervisor_other.go`: `Config`, and `IfAsked` refusing the
   sentinel (L4). Test seams for the setup calls (`prctl`, the `comm` write, the marking) are unexported package variables.
   *(Pass 3:)* the D4 signal set notified, dumped to fd 2, laddered, exit 2 (L5); `exit` written from `Report.Status` when
   the ladder returns (R91'); `stuck` within `grace + WaitDelay +` one listing, stated in the package doc with the host's
   `grace + 2 × WaitDelay` (X11b); the latch set once (L12); `started <pid> 0` and a `warn` on a failed `StartTime` (L11);
   `Config` validation and `SupervisorCommand`'s refusals (L10); `LineReader`'s end of stream (L9); the hook kept across
   `IfAsked` (L15). The run's body is an unexported function taking its descriptors and using the clock seam, so
   `supervisor_inproc_test.go` drives it in-process (X11b, R91').
   *(2026-12-22, the record review.)* The Linux-only setup (the `comm` write, the subreaper, R85's listing and reaping) is
   reached through unexported package variables in `supervisor_unix.go` whose defaults are no-ops; `supervisor_linux.go`
   sets them in an `init`. So darwin and the other Unix systems of X5 build with no file of their own.
5. `tree_test.go`'s `TestMain` calls `proctree.IfAsked` first with the tests' `Config`, as a host's `main` does; the tool
   helpers are new `PROCTREE_HELPER` modes in the same `TestMain`; the supervisor is this test binary re-executed through
   `SupervisorCommand`.
6. Tests: `TestIfAskedReturnsWithoutSentinel`, `TestIfAskedServesAndExits` (S4); `TestSupervisorReadyCarriesHostBuildID`
   (S5); `TestLineReaderRefusesOtherMajor` (S6); `TestHookRefusesSentinelWithoutPipes` (S7); `TestProtocolRoundTrip`,
   `FuzzSupervisorProtocol` (S17); `TestStartTimeMatchesKernel` (S18); `TestSupervisorToolStartFails` (X10);
   `TestSupervisorStuckLine` (X11); `TestSupervisorOutlivesHost` (X12); `TestSupervisorEndBeforeStart`,
   `TestSupervisorEndDuringStart` (X13); `TestSupervisorMarksNotCloses` (X14); `TestSupervisorNamesLeaderThread` (X15);
   `TestSupervisorCommandLayout` (X16); `TestDecodeExit` (L1); `TestLineBounds` (L2); `TestIfAskedRefusesSentinelOffUnix`
   (L4); `TestSupervisorQuitDumpsToLog` (L5); `TestSupervisedTreeShape` (U3); `TestSupervisorRelaysStatus` (U16);
   `TestSupervisorGraceFromArgs` (U54); `TestSupervisorProtocolOrder`, `TestSupervisorPassesArgvEnvDir` (U57);
   `TestSupervisorSignals` (U61); `TestSubreaperNeverReapsLeaderEarly` (U63); `TestToolInheritsNoSupervisorPipe`,
   `TestSupervisorClosesToolStdio` (U65); `TestSupervisorStripsSentinel` (U69); `TestStartLockedSetsPdeathsig`,
   `TestStartLockedSurvivesThreadExit`, `TestSupervisorHasNoPdeathsig` (U71); `TestSubreaperReapsAdoptedDuringTree` (U85);
   `TestSupervisorSetupRefused` (U90). Linux-only tests are in `supervisor_linux_test.go`; the darwin legs skip with the reason.
   ~~`TestSupervisorQuitDumpsToLog` (L5)~~ *(pass 3:)* `TestSupervisorFatalSignalsLadder` (L5, D4; *2026-12-22, fourth
   pass:* its macOS SIGILL leg checks the runtime's crash, L5 as amended);
   `TestSupervisorStuckWithinOneWaitDelay` (X11b); `TestSupervisorExitBeforeSurvivorsReaped` (R91');
   `TestStartLockedCallerReturnsBeforeReap` (U71b, Linux); `TestStartLockedRefusesStarted` (L13, Linux);
   `TestLineReaderEnds` (L9); `TestSupervisorCommandRefuses`, `TestConfigValidated` (L10); `TestSupervisorStartTimeUnavailable`
   (L11); `TestSupervisorSecondEndIgnored` (L12); `TestSupervisorHookEventsOnLog` (L15).
   *(2026-12-22, the owner's rulings A to E:)* `TestReportErrorText` (L16); L17's `go doc` gate; `TestReleaseClosesJobOnce`
   with the allowance of 5 and its delta logged (L18); the 5 s read deadline in `leftoverGone` and `ended` (L19);
   `TestNoteExitAttach_0087/zombie-survivor` (L20, darwin); `TestReapFirstStopsSignals` (L21); `TestWatchErrorReportedOffCall`,
   `TestCloseUnknownStatusWithSurvivor` (L22); `TestEndGroupRefusesOwnGroup` (L23); S19's gate checks `FakeClock`'s
   `NewTimer`, `Advance` and `WaitTimers` and `LineReader`'s `Next` beside `Tree`'s and `Report`'s methods (B);
   `TestHookOpVocabulary` requires an `unlock` event from `StartLocked`.
   *(2026-12-22, the owner's rulings on L24 and L25:)* `TestWaitSameErrorAfterOffCallReap` (L24, `agentproc`);
   `TestTerminalUnknownExit` (L25, `clienthost`).
   *(2026-12-22, the owner's rulings at P3's third pass:)* ~~`TestReleaseClosesJobOnce` with the allowance of 5~~
   `TestReleaseClosesJobOnce` asserting the job-handle counter back where it began, an allowance of 0, the process's delta
   logged (L18); `TestHostPipesStartedClosesEnds` (L26), `TestHostPipesStartedTwice` (L27),
   `TestHostPipesStartedBeforeStart` (L28), `TestHostPipesWithoutStarted` (L29), in `supervisor_test.go`; S19's gate checks
   `HostPipes`' `Started`.
   *(2026-12-22, the owner's rulings at P3's fifth pass:)* `TestSupervisorSigchldBeforeWatch`,
   `TestAdoptedReaperSkipsWithoutLeader` (L30, Linux); `TestGraceBoundRoundTrip` (L31); `TestLineReaderCloseLeavesNoDescriptor`
   (L32, run on the Linux machine and on this macOS machine), `TestLineReaderCloseThenNext` (L33), `TestLineReaderCloseTwice`
   (L34), `TestLineReaderCloseWhileNextBlocks` (L35), `TestLineReaderCloseAfterFailedStart` (L36); S19's gate checks
   `LineReader`'s `Close`; L5's doc gate (`go doc ./proctree` and `go doc -u ./proctree fatalSignals` name macOS's
   `kill`-sent SIGILL as the runtime's crash). The race repeat covers the changed SIGCHLD path on the Linux machine.
7. `FuzzSupervisorProtocol`: seeds for each verb (`ready 1 id 3000`, `started 42 9`, `failed no such file`, `warn x`,
   `stuck 1 2`, `exit 256`) and malformed lines; 60 s (`-fuzztime 60s`) ~~through `run-heavy` on this machine, then on the Linux
   host~~ *(pass 3, D6: on the phase host, once)*; asserts no panic, only the six verbs decode, and every decoded line encodes
   back to itself.
8. Gates: as P2's step 7; the S9 grep empty; `go doc -short ./proctree` equals S19's full list *(pass 3: per GOOS class,
   m9)*; the repeat rule for every new
   test of step 6 that waits on a goroutine, a signal or a timer.
9. **P3's plants**, as P1's step 6:

   | Plant | Row | Break | Killing test | Host |
   | :--- | :--- | :--- | :--- | :--- |
   | PL3d | U3 | `Setsid` dropped from `SupervisorCommand` | `TestSupervisedTreeShape` | ~~macOS, Linux~~ phase host |
   | PL16a | U16 | the tool's signal re-raised after `signal.Reset` | `TestSupervisorRelaysStatus` | ~~macOS, Linux~~ phase host |
   | PL54 | U54 | a fixed grace in the supervisor | `TestSupervisorGraceFromArgs` | ~~macOS, Linux~~ phase host |
   | PL57a | U57 | the `exit` line dropped | `TestSupervisorProtocolOrder` | ~~macOS, Linux~~ phase host |
   | PL57b | U57 | the supervisor's stderr given to the tool | `TestSupervisorProtocolOrder` | ~~macOS, Linux~~ phase host |
   | PL57c | U57 | the tool's argv split at the last `--` | `TestSupervisorPassesArgvEnvDir` | ~~macOS, Linux~~ phase host |
   | PL61a | U61 | `signal.Ignore(SIGINT)` | `TestSupervisorSignals` | ~~macOS, Linux~~ phase host |
   | PL61b | U61 | SIGTERM only | `TestSupervisorSignals` | ~~macOS, Linux~~ phase host |
   | PL61d | U61 | the Linux name not set | `TestSupervisorSignals` | Linux |
   | PL63 | U63 | `wait4(-1)` | `TestSubreaperNeverReapsLeaderEarly` | Linux |
   | PL65a | U65 | no close-on-exec mark | `TestToolInheritsNoSupervisorPipe` | ~~macOS, Linux~~ phase host |
   | PL65b | U65 | fds 5 to 7 kept open | `TestSupervisorClosesToolStdio` | ~~macOS, Linux~~ phase host |
   | PL69 | U69 | the sentinel left in the tool's environment | `TestSupervisorStripsSentinel` | ~~macOS, Linux~~ phase host |
   | PL71a | U71 | `Pdeathsig` dropped from `StartLocked` | `TestStartLockedSetsPdeathsig` | Linux |
   | PL71b | U71 | the start made unlocked | `TestStartLockedSurvivesThreadExit` | Linux |
   | PL71c | U71 | `Pdeathsig` set by `SupervisorCommand` | `TestSupervisorHasNoPdeathsig` | Linux |
   | PL85a | U85 | no reap on SIGCHLD | `TestSubreaperReapsAdoptedDuringTree` | Linux |
   | PL85b | U85 | one listing at the end | `TestSubreaperReapsAdoptedDuringTree` | Linux |
   | PL89 | S7 | the descriptor check dropped | `TestHookRefusesSentinelWithoutPipes` | ~~macOS, Linux~~ phase host |
   | PL90a | U90 | a refused subreaper ends the supervisor | `TestSupervisorSetupRefused` | Linux |
   | PL90b | U90 | the marking moved after `ready` | `TestSupervisorSetupRefused` | Linux |
   | PL-S5 | S5 | the build id from `debug.ReadBuildInfo` | `TestSupervisorReadyCarriesHostBuildID` | ~~macOS, Linux~~ phase host |
   | PL-S6 | S6 | the major not compared | `TestLineReaderRefusesOtherMajor` | ~~macOS~~ phase host |
   | PL-L2 | L2 | the decoder reads an unbounded line | `TestLineBounds` | ~~macOS~~ phase host |
   | PL-L4 | L4 | `IfAsked` returns at once off Unix | `TestIfAskedRefusesSentinelOffUnix` | Windows |
   | PL-X10 | X10 | exit 1 with no `failed` line | `TestSupervisorToolStartFails` | ~~macOS, Linux~~ phase host |
   | PL-X11 | X11 | exit right after `exit` | `TestSupervisorStuckLine` | ~~macOS, Linux~~ phase host |
   | PL-X12 | X12 | no `signal.Notify` for SIGPIPE | `TestSupervisorOutlivesHost` | ~~macOS, Linux~~ phase host |
   | PL-X13 | X13 | the latch ignored before the start | `TestSupervisorEndBeforeStart` | ~~macOS, Linux~~ phase host |
   | PL-X14 | X14 | close in place of mark | `TestSupervisorMarksNotCloses` | ~~macOS, Linux~~ phase host |
   | PL-X15 | X15 | `prctl(PR_SET_NAME)` on the calling thread | `TestSupervisorNamesLeaderThread` | Linux |
   | PL-X16 | X16 | two `ExtraFiles` swapped | `TestSupervisorCommandLayout` | ~~macOS, Linux~~ phase host |
   | PL71d | U71b | the owning goroutine unlocked when `StartLocked` returns | `TestStartLockedCallerReturnsBeforeReap` | Linux |
   | PL-L13b | L13 | `StartLocked`'s goroutine left locked on a refused start | `TestStartLockedRefusesStarted` | Linux |
   | PL-X11b | X11b | a second `WaitDelay` before `stuck` | `TestSupervisorStuckWithinOneWaitDelay` | phase host |
   | PL91b | R91' | the supervisor writes `exit` only at the reap | `TestSupervisorExitBeforeSurvivorsReaped` | phase host |
   | PL-L5 | L5 | SIGQUIT and SIGABRT left out of the notify list | `TestSupervisorFatalSignalsLadder` | phase host |
   | PL-L9 | L9 | a partial last line returned as a line | `TestLineReaderEnds` | phase host |
   | PL-L10 | L10 | a nil `stdio` entry passed into `ExtraFiles` | `TestSupervisorCommandRefuses` | phase host |
   | PL-L10b | L10 | a 16-byte `Name` accepted | `TestConfigValidated` | phase host |
   | PL-L11 | L11 | the supervisor ends with no `started` line when `StartTime` fails | `TestSupervisorStartTimeUnavailable` | phase host |
   | PL-L12 | L12 | a second ladder started on the second end | `TestSupervisorSecondEndIgnored` | phase host |
   | PL-L15 | L15 | `IfAsked` resets the hook before serving | `TestSupervisorHookEventsOnLog` | phase host |
   | PL-S4 | S4 | `IfAsked` returns under the sentinel after serving | `TestIfAskedServesAndExits` | phase host |
   | PL-S17 | S17 | `EncodeWarn` keeps an LF | `TestProtocolRoundTrip` | phase host |
   | PL-S18 | S18 | Linux reads `/proc/<pid>/stat` field 21 in place of 22 | `TestStartTimeMatchesKernel` | Linux |
   | PL-L1 | L1 | the core bit mask `0x40` in place of `0x80` | `TestDecodeExit` | phase host |
   | PL-X13b | X13 | the latch read only before the start | `TestSupervisorEndDuringStart` | phase host |
   | PL-L16 | L16 | ` (core dumped)` dropped from `reportError` (2026-12-22) | `TestReportErrorText` | phase host |
   | PL-L17 | L17 | `StderrTail`'s old sentence, "final once Wait has returned", restored (2026-12-22) | L17's `go doc` gate | this macOS machine (light) |
   | PL-L18 | L18 | `Release` leaves the handle of every fifth tree open (2026-12-22) | `TestReleaseClosesJobOnce` | Windows |
   | PL-X1b (re-run) | X1, L19 | `End` not called at the leader's exit; `want` now `[X1] the agent's leftover` (2026-12-22) | `TestAgentLeftoverIgnoringTermDies` | phase host |
   | PL-L19 | L19 | `clienthost`'s `wait` calls `term.cmd.Wait()` in place of `End` (2026-12-22; the record review: a `wait` with no reap at all is caught by the exit-code checks first) | `TestTerminalLeftoverIgnoringTermDies` (the `[X1]` line within 5 s and slack) | phase host |
   | PL-L20 | L20 | the zombie's `P_xstat` read dropped (2026-12-22) | `TestNoteExitAttach_0087` | macOS |
   | PL-L21 | L21 | `reapFirst` leaves `leaderReaped` unset (2026-12-22) | `TestReapFirstStopsSignals` | phase host |
   | PL-L22a | L22 | the off-call path drops the watch error (2026-12-22) | `TestWatchErrorReportedOffCall` | phase host |
   | PL-L22b | L22 | `reportError` returns nil for a nil `Status` and `Err` with survivors (2026-12-22) | `TestCloseUnknownStatusWithSurvivor` | phase host |
   | PL-L23 | L23 | `EndGroup`'s own-group check dropped (2026-12-22) | `TestEndGroupRefusesOwnGroup` | phase host |
   | PL-S19b | S19 | `FakeClock.WaitTimers` unexported, its test callers renamed with it (2026-12-22) | the S19 gate | this macOS machine (light) |
   | PL-L24 | L24 | `Wait` makes its error afresh on every call (2026-12-22) | `TestWaitSameErrorAfterOffCallReap` | phase host |
   | PL-L25a | L25 | off the call, `Status` read whatever `Report.Err` holds (2026-12-22) | `TestTerminalUnknownExit` | phase host |
   | PL-L25b | L25 | on the call, `ProcessState` read only when `Report.Err` is nil or an `*exec.ExitError` (2026-12-22) | `TestTerminalUnknownExit` | phase host |
   | PL-L26 | L26 | `Started` leaves the stderr pipe's write end open (2026-12-22, third pass) | `TestHostPipesStartedClosesEnds` | phase host |
   | PL-L27 | L27 | no once guard in `Started` (2026-12-22, third pass) | `TestHostPipesStartedTwice` | phase host |
   | PL-L28 | L28 | `Started`'s start check dropped (2026-12-22, third pass) | `TestHostPipesStartedBeforeStart` | phase host |
   | PL-L29 | L29 | `Log` made by `cmd.StderrPipe` (2026-12-22, third pass) | `TestHostPipesWithoutStarted` | phase host |
   | PL-L30a | L30 | the leader-0 skip removed from `reapZombieChildren` (2026-12-22, fifth pass) | `TestAdoptedReaperSkipsWithoutLeader` | Linux |
   | PL-L30b | L30 | the tool's pid recorded after `Watch` again (2026-12-22, fifth pass) | `TestSupervisorSigchldBeforeWatch` | Linux |
   | PL-L31a | L31 | `EncodeReady`'s upper bound dropped (2026-12-22, fifth pass) | `TestGraceBoundRoundTrip` | phase host |
   | PL-L31b | L31 | `SupervisorCommand`'s upper bound dropped (2026-12-22, fifth pass) | `TestGraceBoundRoundTrip` | phase host |
   | PL-L32 | L32 | `LineReader.Close` closes nothing (2026-12-22, fifth pass) | `TestLineReaderCloseLeavesNoDescriptor` | phase host |
   | PL-L33 | L33 | `Next` ignores the close and returns the buffered line (2026-12-22, fifth pass) | `TestLineReaderCloseThenNext` | phase host |
   | PL-L34 | L34 | no once guard in `LineReader.Close` (2026-12-22, fifth pass) | `TestLineReaderCloseTwice` | phase host |
   | PL-L35 | L35 | `Close` takes a lock that `Next` holds through its read (2026-12-22, fifth pass) | `TestLineReaderCloseWhileNextBlocks` | phase host |
   | PL-L36 | L36 | `HostPipes.Lines` made over a reader that is not the pipe's `*os.File` (2026-12-22, fifth pass) | `TestLineReaderCloseAfterFailedStart` | phase host |
   | PL-L5b | L5 | the package doc's old sentence restored, every signal the runtime would dump on laddered (2026-12-22, fifth pass) | L5's doc gate | this macOS machine (light) |

Exit: no blocker; every P3 row's test green on its hosts (S4-S7, S9, S17, S18, S19, X10-X16, L1, L2, L4, L5, U3, U16, U54,
U57, U61, U63, U65, U69, U71, U85, U90; *pass 3:* X11b, U71b, R91''s P3 test, L9, L10, L11, L12, L13's P3 test, L15;
*2026-12-22:* L16 to L23, S19's amended gate; *later that day:* L24, L25; *at the third pass:* L18 as amended, L26 to
L29; *at the fifth pass:* L30 to L36, L5's doc gate, S19's gate with `LineReader.Close`, the race repeat of L30 on the
Linux machine), the
repeat rule met, the fuzz run clean; every P3 plant caught; the execution record
updated. The owner commits.

### P4. Records, the tag candidate's plants, the consumers, the tag

1. `docs/README.md`: this pair's two rows, status matching this PLAN's. `docs/architecture.md`: a `proctree` section (the
   three layers, beta, the consumers, the wire format in one line, links to the MADR). `CHANGELOG.md` `Unreleased`: the new
   package; `agentproc`'s and `clienthost`'s behaviour changes (X1: SIGTERM and SIGCONT before a leftover's SIGKILL; an
   in-group descendant holding `Cmd.Stderr` killed before the reap, so no `exec.ErrWaitDelay`; *pass 3:* X1b's return past a
   survivor of SIGKILL, its error not an `*exec.ExitError`); `proctree` beta with its changes listed by `make api` (S12); the
   floor from 0063.
2. The dated notes on 0041 and 0029, if the bootstrap commit did not carry them: "(amended 2026-12-19: superseded by
   0064-MADR-export-the-process-tree-and-supervisor.md; see there)".
3. **The tag candidate** is P4's final commit after steps 1-2. On it: `make check-records`, `make markdownlint`, `make api`
   (0 incompatible *in the gated packages; `proctree` listed, S12*), the S11 gate, `git status` clean.
   3b. *(Pass 3, D6.)* **The three-host run**, once, on the candidate, before the push and the tag, one host at a time per
   queue: this macOS machine `run-heavy -- go test -race -count=1 ./...`; the native Linux machine `run-on-host --need linux
   --no-wsl --race -- go test -race -count=1 -shuffle=on ./...`, then the repeat rule's Linux leg, `run-on-host --need linux
   --no-wsl --race -- env GOMAXPROCS=2 go test -race -count=50 -run '<every new timing test of P1-P3>' ./proctree/
   ./agentproc/ ./clienthost/`; a native Windows laptop `run-on-host --need windows --race -- go test -race -count=1 ./...`.
   Never WSL. Each logged with its host, exit code and last lines; a failure is a deviation: stop.
4. **X18**: every plant of P1, P2 and P3 re-run on its host against the tag candidate, each on a fresh scratch clone, logged
   as in P1's step 6 with the candidate's sha.
5. **X20, the consumer run** (read only, `<scratch>/consumers/`): clone gobble-cli and magic-cli-remote into
   `<scratch>/consumers/`; ~~write `<scratch>/consumers/go.work` with `go 1.27.5` and `use` lines for the candidate's clone and
   the two consumer clones~~ *(amended 2026-12-22, owner ruling in the MADR's "Owner ruling on X20's check": write no
   `go.work`; run `go mod edit -replace github.com/maccavelli/acp-go-sdk2=<candidate's clone>` in each consumer clone)*;
   never in any tree, never in a plant run. Run, each through the host queues, on this machine and
   on the Linux host: `go test -race -count=1 ./acpclient/... ./acpserver/...` in gobble-cli's clone and `go test -race
   -count=1 ./internal/provider/acpagent/... ./internal/wirecap/...` in magic-cli-remote's, ~~with `GOWORK` set to that
   file~~ *(amended 2026-12-22)* with `GOWORK=off`.
   Log each command, its exit code and its last lines. A failure is a deviation: stop and report; the tag waits. This is the
   owner's reading of 0087 R76 (X20).
6. The execution record complete; this PLAN set `complete` only after steps 3 to 5; the release-notes report written; then
   the owner is asked for the tag. After the owner's push, CI is read (the jobs 0063's Phase 3 leaves); a red job is a
   deviation.
7. The owner tags `v1.39.0` (or the then-next free minor; `git tag --list 'v1.3*'` decides). *(Pass 3, m11.)* Before the
   tag, the tagged sha is checked against the candidate of step 3: equal, or every commit after it is docs-only, shown by
   `git diff --stat <candidate> <tagged>` listing only `docs/` and `CHANGELOG.md`; otherwise steps 3 to 5 run again on the
   new commit. Verify: `GOPROXY=direct go list -m -versions github.com/maccavelli/acp-go-sdk2` includes it. gobble's 0087 P3
   may then start.

Exit: no blocker; X18's re-run catches every plant; *(pass 3)* step 3b's three-host run exits 0; X20's runs exit 0; S11,
S12, S13 checked; the tagged sha checked against the candidate (m11); the owner's word for the tag.

### P5. `v1.39.1`: thread-aware liveness (L37, L38; 2026-12-22)

**Needs.** The MADR `accepted` again with L37 and L38, this phase approved, the owner's word. `v1.39.0` tagged (met:
`git tag --list 'v1.39*'` shows it).

**Files.** `proctree/tree_linux.go` (`readStat` computes `ended` from one read; `listGroup` and `signalMember` use it; a test
seam for the `/proc` root), `proctree/tree_windows.go` (`End`'s freeze, snapshot, per-member handles, bounded wait,
`Survivors`); tests `proctree/ladder_0087_linux_test.go`, `proctree/group_unix_test.go` (the `EndGroup` leg), `proctree/fuzz_test.go`
(seeds), `proctree/tree_test.go` (the `zmain` helper mode), `proctree/job_0087_windows_test.go`, `proctree/job_windows_test.go`;
`CHANGELOG.md`; the release notes, `docs/reports/NNNN-REPORT-release-notes-v1-39-1.md`, its number from
`python3 scripts/check_records.py --next` when written, with its row in `docs/README.md`. No exported name changes.
*(Record pass 10, 2026-12-22:)* also `proctree/supervisor_linux.go` (`reapZombieChildren` on `ended`, M2) and its
`TestSubreaperReapsAdoptedDuringTree`; `proctree/tree_windows.go`'s `Attach` (the `SYNCHRONIZE` handle kept, L41) and `End`
(the buffer grown, `ListErr`, `NoHandle`, the `Attach` and released paths, L40, L41); the ladder's listing carrying unreadable
pids to `ListErr` (L39). `Report` already has `NoHandle` and `ListErr` (`proctree/report.go:31`-`:32`), so still no exported
name changes.

**The deterministic fixture.** A helper mode, `zmain`: `init` locks the main goroutine to the main thread; the mode ignores
SIGTERM, starts a goroutine locked to its own thread that holds the pipe, writes its pid, then ends the main thread alone with
`syscall.RawSyscall(SYS_EXIT, 0, 0, 0)` (`exit`, not `exit_group`). `/proc/<pid>/stat` then reads `Z` with `num_threads` 2 or
more for as long as the test wants. Each test reads that state before it goes on and fails, never skips, without it.

**Steps.**

1. Re-ground the cited lines at HEAD: `proctree/tree_linux.go:80`, `:121`, `:165`; `proctree/tree_windows.go:291`-`:320`;
   `EndGroup`'s listing in `proctree/group_unix.go`. A cite that moved is corrected in the record first.
2. L37: `readStat` reads field 20 from the same buffer as the state; `ended` replaces `zombie`; `TestProcessEndedRule`,
   `FuzzReadStat` seeds, the `zmain` helper, `TestLadderZombieLeaderWithThreadsIsLive_0087`,
   `TestEndGroupZombieLeaderWithThreadsIsLive`, `TestPerMemberSignalsZombieLeaderWithThreads`.
3. L38: `End` on Windows as the row says; `TestJobEndWaitsForMembers_0087`, `TestJobFreezeRefusesLateChild`,
   `TestWindowsMemberSurvivorNamed`; U4's and R92''s tests green again.
   *(Record pass 10, 2026-12-22:)*
   * L37 (M5, M2): `Z`/0 and `X`/0 in `TestProcessEndedRule`; `reapZombieChildren` on `ended`;
     `TestSubreaperReapsAdoptedDuringTree/zmain_adopted`.
   * L38 (M5): `TestJobEndWaitsBeyond64`.
   * L39 (M1): only `ENOENT` or `ESRCH` means ended; the error cases in `TestProcessEndedRule`;
     `TestLadderUnreadableMemberFailsSafe`.
   * L40 (M3): `TestJobPidListGrows`, `TestJobEnumerationFailsSafe`, `TestJobMemberNoHandleNamed`.
   * L41 (M4): `TestAttachEndWaitsForMembers`, which replaces `TestAttachEndTerminatesOnly`'s Windows leg;
     `TestEndAfterReleaseWaitsLeaderOnly`. `TestEndAfterReleaseReaps` (X4b) stays green.
4. Plants, each on a fresh scratch clone, each seen failing, logged with its row:

   | Plant | Row | Change | Caught by | Host |
   | :--- | :--- | :--- | :--- | :--- |
   | PL-L37a | L37 | the `Z`-only rule restored in `readStat` | `TestLadderZombieLeaderWithThreadsIsLive_0087` | the Linux machine |
   | PL-L37b | L37 | `num_threads` read from a second, separate read (`/proc/<pid>/status` `Threads:`) | `TestProcessEndedRule` | the Linux machine |
   | PL-L37c | L37 | `signalMember` skips a `Z` main thread | `TestPerMemberSignalsZombieLeaderWithThreads` | the Linux machine |
   | PL-L38a | L38 | `End` waits until the job's `ActiveProcesses` is 0 | ~~`TestJobEndWaitsForMembers_0087`~~ `TestJobEndWaitsBeyond64` *(2026-12-23, the owner: "Catch it with the 64-handle test (Recommended)"; a valid catch of the bug class, not behavioural proof: the plant's `QueryInformationJobObject` fails at once on fake handle 1 and `End` waits on no handle, "waited []"; `TestJobEndWaitsForMembers_0087` remains the real-process guard)* | the Windows laptop |
   | PL-L38b | L38 | no freeze before the snapshot | `TestJobFreezeRefusesLateChild` | the Windows laptop |
   | PL-L37d | L37 | `num_threads == 1` in place of `<= 1` (record pass 10, M5; gobble-cli's PL93b) | `TestProcessEndedRule` (`Z`/0, `X`/0) | the Linux machine |
   | PL-L37e | L37 | `children` drops a child whose stat reads `Z` (M2) | `TestSubreaperReapsAdoptedDuringTree/zmain_adopted` | the Linux machine |
   | PL-L38c | L38 | only the first batch of 64 handles waited (M5; PL97c) | `TestJobEndWaitsBeyond64` | the Windows laptop |
   | PL-L38d | L38 | a member not signalled by `WaitDelay` left out of `Survivors` (M5; PL97d) | `TestWindowsMemberSurvivorNamed` | the Windows laptop |
   | PL-L39a | L39 | any stat read error read as ended, as built (M1; PL98a) | `TestProcessEndedRule` (`EACCES`), `TestLadderUnreadableMemberFailsSafe` | the Linux machine |
   | PL-L39b | L39 | a `readUID` failure drops the pid, as built (M1; PL98b) | `TestProcessEndedRule` (no `Uid:` line) | the Linux machine |
   | PL-L40a | L40 | one pid-list query, `ERROR_MORE_DATA` ignored (M3; PL99a) | `TestJobPidListGrows` | the Windows laptop |
   | PL-L40b | L40 | a failed freeze or list ignored (M3; PL99b) | `TestJobEnumerationFailsSafe` | the Windows laptop |
   | PL-L40c | L40 | a member `OpenProcess` refuses dropped silently (M3; PL99c) | `TestJobMemberNoHandleNamed` | the Windows laptop |
   | PL-L41a | L41 | an `Attach` tree's `End` waits for nothing, as built (M4; PL100a) | `TestAttachEndWaitsForMembers` | the Windows laptop |
   | PL-L41b | L41 | `End` after `Release` freezes and lists (M4; PL100b) | `TestEndAfterReleaseWaitsLeaderOnly` | the Windows laptop |

5. Gates: pre-add on the changed packages; `make api` shows no change to the exported API (a patch release); `make check-records`;
   `make markdownlint`; the Linux tests and plants through `run-on-host --need linux --no-wsl` (`--race` with `-race`); the
   Windows ones through `run-on-host --need windows`; the new Linux tests under `-race -count=50` with `GOMAXPROCS=2` on the
   Linux machine and `TestJobEndWaitsForMembers_0087` with `-count=50` on the Windows laptop; before the push, P4's three-host
   `-race` run once on the candidate (`run-on-host`, one host at a time).
6. gobble-cli's consumer run against the candidate, as X20 runs it (a scratch clone's `go mod edit -replace`, no `go.work`):
   its `internal/proctree`, `mcpclient` and `tool/builtin` tests green on this macOS machine and the Linux machine.
7. The candidate docs commit; the owner pushes; CI is read. **The tag `v1.39.1` is the owner's**, on the owner's word in that
   turn, after the m11 sha check of P4 step 7 against this phase's candidate. This PLAN does not tag.

**Rows.** L37, L38 (and U4, R92' again) *(record pass 10: and L39, L40, L41, with U85, S20 and X4b again)*. **Exit.** No
blocker; every row tested; PL-L37a to PL-L37c and PL-L38a, PL-L38b caught on their hosts *(record pass 10: and PL-L37d,
PL-L37e, PL-L38c, PL-L38d, PL-L39a, PL-L39b, PL-L40a to PL-L40c, PL-L41a, PL-L41b; at gobble-cli's P3 also its PL13d, as
PL-L37a)*; the race repeats green; `make api` unchanged; the consumer run green; the owner's tag. **Size.** ~~S~~ M *(record pass 10: sixteen plants and two more Windows
paths)*.

## Rows and tests

One line per row of the MADR's state table. A test appears on one line only.

| Row | Test or gate | Phase |
| :--- | :--- | :--- |
| S1 | gate: `git grep` empty, `go list ./proctree` | P1 |
| S2 | `TestJobNoBreakawayByDefault`, `TestJobBreakawayOption` | P2 |
| S3 | the ported ladder tests (ten), `TestLadderGraceIsCallerProvided_0087`, `TestTerminateReachesGrandchild`, `TestKillReachesGrandchild` | P2 |
| S4 | `TestIfAskedReturnsWithoutSentinel`, `TestIfAskedServesAndExits` | P3 |
| S5 | `TestSupervisorReadyCarriesHostBuildID` | P3 |
| S6 | `TestLineReaderRefusesOtherMajor` | P3 |
| S7 | `TestHookRefusesSentinelWithoutPipes` | P3 |
| S8 | out of scope | — |
| S9 | gate: the S9 grep | P2, P3 |
| S10 | the P2 plant log (the thirteen) | P2 |
| S11 | gate: no `replace`, no `go.work` | P4 |
| S12 | `make api` (gated packages 0 incompatible; `proctree` listed); `test_proctree_is_reported_and_not_gated` (P1) | P1-P4 |
| S13 | `make check-records` | P4 |
| S14 | the owner's word | P4 |
| S17 | `TestProtocolRoundTrip`, `FuzzSupervisorProtocol` | P3 |
| S18 | `TestStartTimeMatchesKernel` | P3 |
| S19 | gate: `go doc -short ./proctree` per GOOS class, and *(2026-12-22)* the methods of `Tree`, `Report`, `FakeClock`, `LineReader` *(fifth pass: `Next` and `Close`)* *(third pass: and `HostPipes`)*; `TestHookOpVocabulary` (P2, P3) | P1-P3 |
| S20 | `TestAttachEndTerminatesOnly` | P2 |
| X1 | `TestAgentLeftoverIgnoringTermDies`, `TestAgentReapAfterGroupSignals`, `TestCloseInputEndWithStubbornLeftover`, `TestStderrHeldByEscapedDescendant`, `TestTerminalLeftoverIgnoringTermDies`; `TestStderrHeldByDescendant` re-asserted | P2 |
| X1b | `TestCloseReturnsWithSurvivor`, `TestTerminalExitWithSurvivor` | P2 |
| X2 | `TestTerminateUnsupportedOnWindows`; `TestCloseLadder` unchanged | P2 |
| X3 | `TestPrepareKeepsCallerFields`, `TestPrepareRefusesSuspended` (P1); `TestWatchWithoutPrepare`, `TestPrepareWithoutWatchStaysSuspended` (P2) | P1, P2 |
| X4 | `TestReleaseClosesJobOnce` | P2 |
| X4b | ~~open: proposed~~ *(decided 2026-12-21)* `TestReleaseConcurrentWithEnd`, `TestEndAfterReleaseReaps` (Windows) ~~once the owner decides~~ | P2 |
| X5 | gate: the ~~three~~ GOOS vets (*pass 3:* nine, m9) | P1-P3 |
| X6 | `TestWaitDelayIsPostKillBound` | P2 |
| X7 | `TestFakeClockDrivesLadderAndCallerTimers` | P2 |
| X8 | `TestReapedClosesAfterReap`, `TestReapedAfterOffCallReap` | P2 |
| X9 | `TestPidfdRefusedNamedInReport` | P2 |
| X10 | `TestSupervisorToolStartFails` | P3 |
| X11 | `TestSupervisorStuckLine` | P3 |
| X11b | `TestSupervisorStuckWithinOneWaitDelay` | P3 |
| X12 | `TestSupervisorOutlivesHost` | P3 |
| X13 | `TestSupervisorEndBeforeStart`, `TestSupervisorEndDuringStart` | P3 |
| X14 | `TestSupervisorMarksNotCloses` | P3 |
| X15 | `TestSupervisorNamesLeaderThread` | P3 |
| X16 | `TestSupervisorCommandLayout` | P3 |
| X17 | the P1, P2, P3 plant logs | P1-P3 |
| X18 | the P4 plant log | P4 |
| X19 | gate: `go list -m -f '{{.GoVersion}}'` prints `1.27.5` | P0, P2 |
| X20 | the P4 consumer log | P4 |
| L1 | `TestDecodeExit` | P3 |
| L2 | `TestLineBounds` | P3 |
| L3 | out of scope (the package doc states it) | — |
| L4 | `TestIfAskedRefusesSentinelOffUnix` | P3 |
| L5 | ~~`TestSupervisorQuitDumpsToLog`~~ `TestSupervisorFatalSignalsLadder` (pass 3, D4; *fourth pass:* the macOS SIGILL leg checks the crash; *fifth pass:* gate: `go doc ./proctree` and `go doc -u ./proctree fatalSignals`) | P3 |
| L6 | `TestWatchNeverOpensByPid` | P2 |
| L7 | `TestTerminalBreakawayKept` | P2 |
| L8 | `TestKillTerminalNotBlockedByEnd` | P2 |
| L9 | `TestLineReaderEnds` | P3 |
| L10 | `TestSupervisorCommandRefuses`, `TestConfigValidated` | P3 |
| L11 | `TestSupervisorStartTimeUnavailable` | P3 |
| L12 | `TestSupervisorSecondEndIgnored` | P3 |
| L13 | `TestWatchRefusesUnstarted` (P2); `TestStartLockedRefusesStarted` (P3) | P2, P3 |
| L14 | `TestStopAfterReapReturnsNil` | P2 |
| L15 | `TestSupervisorHookEventsOnLog` | P3 |
| L16 | `TestReportErrorText` | P3 |
| L17 | gate: `go doc ./agentproc Process.StderrTail` | P3 |
| L18 | ~~`TestReleaseClosesJobOnce`'s allowance of 5~~ *(third pass)* `TestReleaseClosesJobOnce`'s job-handle counter, an allowance of 0 (the test's line is X4's) | P3 |
| L19 | the 5 s read deadline of `TestAgentLeftoverIgnoringTermDies`, `TestCloseInputEndWithStubbornLeftover`, `TestTerminalLeftoverIgnoringTermDies` (the tests' lines are X1's) | P3 |
| L20 | `TestNoteExitAttach_0087/zombie-survivor` (the test's line is S3's) | P3 |
| L21 | `TestReapFirstStopsSignals`; X5's vets | P3 |
| L22 | `TestWatchErrorReportedOffCall`, `TestCloseUnknownStatusWithSurvivor` | P3 |
| L23 | `TestEndGroupRefusesOwnGroup` | P3 |
| L24 | ~~open (the owner's)~~ *(decided 2026-12-22)* `TestWaitSameErrorAfterOffCallReap` | P3 |
| L25 | ~~open (the owner's)~~ *(decided 2026-12-22)* `TestTerminalUnknownExit` | P3 |
| L26 | `TestHostPipesStartedClosesEnds` | P3 |
| L27 | `TestHostPipesStartedTwice` | P3 |
| L28 | `TestHostPipesStartedBeforeStart` | P3 |
| L29 | `TestHostPipesWithoutStarted` | P3 |
| L30 | `TestSupervisorSigchldBeforeWatch`, `TestAdoptedReaperSkipsWithoutLeader` (Linux) | P3 |
| L31 | `TestGraceBoundRoundTrip` | P3 |
| L32 | `TestLineReaderCloseLeavesNoDescriptor` | P3 |
| L33 | `TestLineReaderCloseThenNext` | P3 |
| L34 | `TestLineReaderCloseTwice` | P3 |
| L35 | `TestLineReaderCloseWhileNextBlocks` | P3 |
| L36 | `TestLineReaderCloseAfterFailedStart` | P3 |
| U3 | `TestSupervisedTreeShape` | P3 |
| U4 | `TestJobEndsGrandchild_0087`, `TestJobDiesWithGobble_0087` | P2 |
| U5 | `TestJobHoldsEarlyGrandchild` | P2 |
| U6 | `TestWithSessionLeadsSession` | P1 |
| U16 | `TestSupervisorRelaysStatus` | P3 |
| U18 | `TestEndGroupProvenLadder`, `TestEndGroupProofFails`, `TestEndGroupRefuses` | P2 |
| U54 | `TestSupervisorGraceFromArgs` | P3 |
| U57 | `TestSupervisorProtocolOrder`, `TestSupervisorPassesArgvEnvDir` | P3 |
| U61 | `TestSupervisorSignals` | P3 |
| U63 | `TestSubreaperNeverReapsLeaderEarly` | P3 |
| U65 | `TestToolInheritsNoSupervisorPipe`, `TestSupervisorClosesToolStdio` | P3 |
| U69 | `TestSupervisorStripsSentinel` | P3 |
| U71 | `TestStartLockedSetsPdeathsig`, `TestStartLockedSurvivesThreadExit`, `TestSupervisorHasNoPdeathsig` | P3 |
| U71b | `TestStartLockedCallerReturnsBeforeReap` | P3 |
| U85 | `TestSubreaperReapsAdoptedDuringTree` | P3 |
| U90 | `TestSupervisorSetupRefused` | P3 |
| R91' | `TestSurvivorStatusReported` (P2); `TestSupervisorExitBeforeSurvivorsReaped` (P3) | P2, P3 |
| R92' | `TestWindowsEndBoundedAfterTerminate` | P2 |

The ten ported ladder tests of S3: `TestGroupSignalsBeforeReap_0087`, `TestLadderContinuesStoppedMember_0087`,
`TestLadderSeesZombieOnlyGroupAsEmpty_0087`, `TestLadderUnlistableGroupFailsSafe_0087`, `TestSurvivorOfSIGKILLReported_0087`,
`TestStopAfterEndIsNoop_0087`, `TestSignalNeverAfterReap_0087`, `TestLinuxGroupSignalRefusedFallback_0087`,
`TestEPERMPerMemberFallback_0087`, `TestNoteExitAttach_0087`.

### P5's rows (2026-12-22)

| Row | Tests | Plants | Host |
| :--- | :--- | :--- | :--- |
| L37 | `TestProcessEndedRule`, `FuzzReadStat` seeds, `TestLadderZombieLeaderWithThreadsIsLive_0087`, `TestEndGroupZombieLeaderWithThreadsIsLive`, `TestPerMemberSignalsZombieLeaderWithThreads` | PL-L37a, PL-L37b, PL-L37c | the Linux machine |
| L38 | `TestJobEndWaitsForMembers_0087`, `TestJobFreezeRefusesLateChild`, `TestWindowsMemberSurvivorNamed` | PL-L38a, PL-L38b | the Windows laptop |
| L37 *(record pass 10, M5, M2)* | `TestSubreaperReapsAdoptedDuringTree/zmain_adopted`; `TestProcessEndedRule`'s `Z`/0 and `X`/0 cases | PL-L37d, PL-L37e | the Linux machine |
| L38 *(record pass 10, M5)* | `TestJobEndWaitsBeyond64`; PL-L38d is caught by `TestWindowsMemberSurvivorNamed`, above | PL-L38c, PL-L38d | the Windows laptop |
| L39 | `TestLadderUnreadableMemberFailsSafe`; `TestProcessEndedRule`'s error cases | PL-L39a, PL-L39b | the Linux machine |
| L40 | `TestJobPidListGrows`, `TestJobEnumerationFailsSafe`, `TestJobMemberNoHandleNamed` | PL-L40a, PL-L40b, PL-L40c | the Windows laptop |
| L41 | `TestAttachEndWaitsForMembers`, `TestEndAfterReleaseWaitsLeaderOnly` | PL-L41a, PL-L41b | the Windows laptop |

## Verification

* `make check-records` and `make markdownlint` exit 0; `make api` reports 0 incompatible *(pass 3: in the gated packages,
  `proctree` listed as reported, S12)*.
* Every test above green on its hosts, the repeat rule met for the new timing tests.
* Every plant of P1, P2 and P3 caught in its phase and again at the tag candidate, each log line naming its row.
* `FuzzSupervisorProtocol` 60 s clean ~~on this machine and the Linux host~~ *(pass 3, D6: on the phase host)*.
* The X5 vets exit 0; X20's consumer runs exit 0; *(pass 3, D6)* P4's three-host full-module `-race` run exits 0.

## Rollout and Rollback

Additive exported API *(pass 3: in the gated packages; `proctree` beta, its breaks listed, S12)*; `agentproc` and
`clienthost` change behaviour as X1 and X1b record, named in the release notes. Rollout is the
owner's tag. Until it, gobble is untouched. If a defect escapes, the fix is the next minor — never a re-tag; gobble stays on
the last good minor. If a phase fails mid-way, the owner reverts that phase's commit; the records amend in place with dated
notes, never rewritten.

## Execution record

*(One entry per pass per phase, numbered: base sha, host, command, exit code, log location. Deviations dated, with the ruling
that settled them. The plant runs print their failing line here.)*

### Owner rulings at acceptance (2026-12-21)

* **X4b**, the owner: **"Release waits for End (Recommended)"**. `Release` waits under the tree's lock for an in-flight `End`
  or `Kill`; a later `End` still reaps. MADR X4 amended, X4b decided; P2 gains `TestReleaseConcurrentWithEnd`,
  `TestEndAfterReleaseReaps`, PL-X4b and PL-X4c (Windows). Plants: 99 → 101 (P1 4, P2 49, P3 48).
* **Acceptance**, the owner: **"Accept; build it (Recommended)"**. MADR `accepted`, this PLAN `in-progress`. The 18 rows
  decided by the record or the review (S1, S12, S13, S14, S19, L1, L2, L4, L6 to L15) accepted as written, with the five
  writer's calls (L10, L14, X1b, L5's SIGSTKFLT, X5's accepted risks); the MADR's "Owner rulings at acceptance, 2026-12-21"
  quotes them.

### P1, pass 1 (2026-12-21)

Base `9f34f17`; tree dirty only with this pair, `docs/README.md` and 0063's records (not this phase's). `go version`
go1.27.5; `go list -m -f '{{.GoVersion}}'` prints `1.26.12` (0063 Phase 3 not committed; P1 may run, P2 may not, X19).
gobble-cli at `15865bc`, go-shared at `f415f1c` (recorded for P2; P1 needs only go-shared's `plant.py`).

Re-ground at HEAD, read only: `internal/proctree/` (six files, 316 lines) as the MADR describes; `git grep -n
'internal/proctree' -- '*.go'` lists the seven files of P1's Files (`agentproc/abandon_test.go:11`, `agentproc.go:22`,
`tree.go:7` and its comment at `:11`, `tree_test.go:3`, `tree_windows_test.go:5` and its comment at `:7`,
`clienthost/terminals.go:15`, `terminals_test.go:17`); `scripts/check_api.py:60` `PACKAGES`, `:65` `REPORTED`
(`("unstable", "remote")`); `make help` lists `pre-add-check`, `api`, `check-records`, `lint`, `markdownlint`. X5's nine
GOOS vets over `./internal/proctree/ ./agentproc/ ./clienthost/` at base: 9 of 9 exit 0 on this macOS machine.

**Stopped before the first code edit (deviation, for the owner).** P1's Files name one new test file,
`proctree/prepare_test.go`, for `TestPrepareKeepsCallerFields` and `TestWithSessionLeadsSession` (both Unix) and
`TestPrepareRefusesSuspended` (Windows). One file cannot build on both: the session check needs `getsid`
(`golang.org/x/sys/unix.Getsid`; `syscall` has no `Getsid` on Linux), which does not exist on Windows, and the Windows test
needs `SysProcAttr.CreationFlags` and `windows.CREATE_SUSPENDED`, which do not exist on Unix; `Pdeathsig` exists only on
Linux and FreeBSD, so X5's vets of test files on the other Unix systems also rule out a direct field reference. Splitting
the file is a second test file outside P1's Files list, so the pass stopped with no code written. Nothing changed outside
the records; nothing staged.

### Deviation, P1's test files (2026-12-21)

* **Found:** pass 1's stop above: no one Go file holds both Unix tests and the Windows test of P1's step 4.
* **Decided:** the owner, **"Split into _unix/_windows tests (Recommended)"**. `proctree/prepare_test.go` becomes
  `proctree/prepare_unix_test.go` (`//go:build unix`; `golang.org/x/sys/unix.Getsid`; `Pdeathsig` set by reflection) and
  `proctree/prepare_windows_test.go` (`TestPrepareRefusesSuspended`, with `CREATE_SUSPENDED`).
* **Files added to P1:** `proctree/prepare_windows_test.go` (the Unix file replaces `prepare_test.go` under a new name).
  No row, test or plant changes; the MADR asserts no file name here, so it is not amended. `golang.org/x/sys/unix` is
  already imported (`clienthost/exit_unix.go:10`), so no dependency is added.
* **Also corrected:** step 7's wording, which predated pass 3's two `scripts/` files.

### P1, pass 2 (2026-12-21)

Base `dd3b220`. The working tree also held another phase's uncommitted work (0063 Phase 3: `go.mod`, CI, `Makefile`,
scripts and its records), so every gate and plant below ran on a scratch clone holding `dd3b220` plus P1's files alone,
byte-identical to the tree's (checked file by file). `go version` go1.27.5; `go.mod`'s go line `1.26.12` at the base.

**Built.** `internal/proctree/` moved to `proctree/` (a filesystem move, nothing staged; `git grep -n 'internal/proctree'
-- '*.go'` empty). `proctree/doc.go` carries the package comment (beta, the three layers, rows cited as `0087 R<n>`), and
`proctree.go` keeps the two errors. `proctree/options.go`: `Option`, `WithBreakaway()`, `WithSession()`. `Prepare(cmd,
opts...)` in `tree_unix.go` (`WithSession` sets `Setsid`, so `Setpgid` is left unset; the `Pgid` refusal comes first and
leaves the `Cmd` unchanged), `tree_windows.go` and `tree_other.go` (options accepted, nothing changed). The `Tree` keeps
acp's shapes. The seven importing files changed their import path; `agentproc/tree.go:11` and
`agentproc/tree_windows_test.go:7` changed their comments; `gofmt` re-sorted `clienthost/terminals.go`'s import block,
since the new path sorts after `internal/tailbuf`. `scripts/check_api.py`: `REPORTED` gains `"proctree"`, with its
comment citing this pair. `scripts/test_check_api.py` gains `test_proctree_is_reported_and_not_gated`.

**Red at base.** These are the tests written before the code, run on the moved package:

* `go test ./proctree/` (this macOS machine) exits 1. It does not build: `proctree/prepare_unix_test.go:53:19: undefined:
  proctree.Option`.
* `GOOS=windows go vet ./proctree/` exits 1: `vet: proctree/prepare_windows_test.go:41:19: undefined: proctree.Option`.
* `python3 -B -m unittest scripts/test_check_api.py -k test_proctree_is_reported_and_not_gated` exits 1:
  `AssertionError: 'proctree' not found in ('unstable', 'remote')`.

X3's preserving contract predates this record, so its tests are red at base only by the build. The plants below are the
behavioural red.

**Green.** Every failure message carries its rows (`[X3]`, `[U6]`, `[X3,U6]`), so the plant tool judges a failure by
its row.

| Row | Test or gate | Host | Exit |
| :--- | :--- | :--- | :--- |
| S1 | `git grep -n 'internal/proctree' -- '*.go'` empty; `go list ./proctree` | this macOS machine | 1 (no match), 0 |
| S12 | `make api` against `v1.38.0`: 0 incompatible, 11 compatible (`proctree`'s names, added); "reported packages unstable, remote, proctree: 0 incompatible, not gated" | this macOS machine | 0 |
| S12 | `python3 -B -m unittest scripts/test_check_api.py`: 16 tests, OK | this macOS machine | 0 |
| S19 | `go doc -short ./proctree` per GOOS class (linux, darwin, freebsd, windows, js/wasm, wasip1/wasm) against P1's list: 11 names, and `AttachDelay` on windows; `Tree`'s methods `Terminate`, `Kill`, `End` | this macOS machine | 0 |
| X3 | `TestPrepareKeepsCallerFields` (6 subtests) | the Linux machine (phase host); this macOS machine | 0 |
| X3 | `TestPrepareRefusesSuspended` (4 subtests), `run-on-host --need windows -- go test -count=1 -v -run TestPrepareRefusesSuspended ./proctree/` | a Windows laptop | 0 |
| X5 | the nine GOOS vets of `./proctree/ ./agentproc/ ./clienthost/` | this macOS machine | 0 (9 of 9) |
| U6 | `TestWithSessionLeadsSession` (`WithSession`; without) | the Linux machine (phase host); this macOS machine | 0 |
| — | `go build ./...`, `go vet ./...` | this macOS machine | 0, 0 |
| — | `run-on-host --need linux --no-wsl --race --with-git -- make pre-add-check FILES=<P1's 20 files>`: "17 file(s) gofmt-clean; both modules linted, vetted and tested (-race -shuffle=on, uncached), tidy, govulncheck" | the Linux machine (phase host) | 0 |
| — | `run-on-host --host <that machine> --no-wsl --race -- go test -race -count=1 -shuffle=on ./proctree/ ./agentproc/ ./clienthost/`: three packages `ok` | the Linux machine (phase host) | 0 |
| — | `python3 scripts/check_records.py --check-all` | this macOS machine | 0 |

The repeat rule does not apply: neither new test waits on a goroutine or a timer. Each starts a process and reads its
output synchronously.

**Plants**, each on a scratch clone of P1's head made by `<go-shared>/scripts/plant.py` at `f415f1c`. On another host,
the tool and the plants file went with the copy (`run-on-host --extra`).

| Plant | Row | File | Host | Exit | First failing line |
| :--- | :--- | :--- | :--- | :--- | :--- |
| PL6 | U6 | `proctree/tree_unix.go` (`Setpgid` in place of `Setsid` under `WithSession`) | the Linux machine (phase host) | 0, caught | `prepare_unix_test.go:146: [U6] the helper's getsid(0) = 3034708, want its pid 3034877: it does not lead a session` |
| PL-X3 | X3 | `proctree/tree_unix.go` (`Prepare` replaces `SysProcAttr`) | the Linux machine (phase host) | 0, caught | `prepare_unix_test.go:76: [X3] Prepare replaced the caller's SysProcAttr` |
| PL-X3b | X3 | `proctree/tree_windows.go` (the `CREATE_SUSPENDED` refusal removed) | a Windows laptop | 0, caught | `prepare_windows_test.go:33: [X3] Prepare = <nil>, want ErrSuspended` |
| PL-S12 | S12 | `scripts/check_api.py` (`"proctree"` left out of `REPORTED`) | this macOS machine | 0, caught | `AssertionError: 'proctree' not found in ('unstable', 'remote')` |

`plants: 4 run, 4 caught, 0 not caught` (2 + 1 + 1).

**Gates seen failing.** The light gate script failed three times on its first runs, each a real break found before
the gate's final run:

* X5's solaris and illumos vets: the helper's `unix.Getpgrp()` returns two values there. The helper now uses
  `unix.Getpgid(0)`.
* S19: the script's method pattern missed a receiver with no name.
* Step 7: the check flagged the moved `internal/proctree/proctree.go`.

A development lint run (not a gate) found `apply` unused under `GOOS=windows`, so it moved into `tree_unix.go`, and found
an unused `//nolint:gosec`, which was removed. The first launch of the phase-host and Windows runs was stopped before any
result, because the test messages then gained their row tags; only the runs above count.

**Step 7.** No line changed outside `proctree/` but:

* the seven import paths;
* the two comments;
* `clienthost/terminals.go`'s import order;
* the two `scripts/` files;
* this PLAN.

The diff stat of `agentproc/` and `clienthost/` against `dd3b220` is 7 files changed, 9 insertions and 9 deletions.

**Not done in P1 (for the owner).** Step 2 lists two items for `doc.go` that are not in it: the test seams and the
host's `init` contract (L3). The names they describe (`SetClock`, `SetHook`, `IfAsked`) arrive in P2 and P3. A doc that
named them now would describe an API the package does not have.

**Hosts.** The phase host was the Linux machine pick-host chose for a race run. The Windows test and the Windows plant
went to the two Windows laptops, one each. Nothing ran in WSL.

Nothing staged. The staging list is in the builder's report.

### P2, pass 1 (2026-12-21)

Base `0e0aaee` (P1), tree clean. `go version` go1.27.5; `go list -m -f '{{.GoVersion}}'` prints `1.27.5` (X19 met;
0063 Phase 3 is `03bbf60`). gobble-cli at `da376b9`: `git diff --stat 1a9ae0f HEAD -- internal/proctree` is empty, so
the merge source is the recorded one. go-shared at `f415f1c`.

Re-ground at HEAD, read only: `agentproc/agentproc.go:249` (`attachTree`), `:270`-`:288` (`run`), `:294`,
`:327`-`:358` (the `agent` interface, `childAgent`, `watch`), `:415`-`:445` (`Wait`, `agentError`), `:655`-`:712`
(Close's steps); `agentproc/agentproc_test.go:225`-`:283` (`TestCloseLadder`, `TestStderrHeldByDescendant` at `:271`);
`agentproc/agentproc_unix_test.go:88`-`:160`; `agentproc/abandon_test.go:25`-`:27`; `clienthost/terminals.go:120`-`:334`
(`wait` at `:286`-`:303`); gobble-cli's `internal/proctree/*.go` in full. Each is as the MADR describes. The S9 grep over
gobble-cli's non-test files counts 13 hits (`tree_unix.go` 9; `tree_linux.go`, `tree_darwin.go`, `tree_other.go`,
`tree_windows.go` 1 each).

**Stopped before the first code edit (deviation, for the owner).** Two tests of P2 cannot be written as the record
specifies them, and two of P2's new test files cannot build on every GOOS their tests need:

* **X1b's caller tests.** MADR row X1b specifies `TestCloseReturnsWithSurvivor` (`agentproc`) and
  `TestTerminalExitWithSurvivor` (`clienthost`) with "a fake survivor through the `sys` seam, on the fake clock". The `sys`
  seam is unexported and stays so ("What is exported", Layer 2: "this package's own tests replace it"); `agentproc` and
  `clienthost` are other packages, and Go gives a test no way into another package's unexported variable. The repository
  has no `internal/` route to it (`internal/` holds only `tailbuf`), and exporting a seam would add a name S19's exact list
  does not have. A real survivor of SIGKILL (a process in uninterruptible sleep) cannot be made portably by a test. So
  neither test, nor PL-X1c and PL-X1d, which kill them, can be built inside P2's Files as written.
* **Test files that must build where `sys` does not exist.** `proctree/status_test.go` is to hold R91''s
  `TestSurvivorStatusReported` and L14's `TestStopAfterReapReturnsNil` (both Unix, through `sys`) and L13's
  `TestWatchRefusesUnstarted` ("every GOOS with a tree", so Windows too). `proctree/group_test.go` is to hold U18's two Unix
  tests and `TestEndGroupRefuses` ("every GOOS": its Unix legs through `sys`, its Windows and wasip1 legs
  `ErrUnsupported`). `sys`, `sysOps` and `member` exist only in the Unix files, and X5's vets compile test files on js,
  wasip1 and the rest, so neither file builds on all of its GOOS. This is P1 pass 1's stop in another file.

Nothing changed outside this entry; nothing staged. The resolutions are put to the owner in the builder's report.

### Deviation, P2's test seams and test files (2026-12-21)

* **Found:** P2 pass 1's stop above: X1b's caller tests cannot reach `proctree`'s unexported `sys` seam, and
  `status_test.go` and `group_test.go` cannot build on every GOOS their tests need.
* **Decided, D-A:** the owner, **"Callers get their own tree seam (Recommended)"**. `agentproc`'s `childAgent` and
  `clienthost`'s `terminal` hold an unexported interface in place of `*proctree.Tree`. `TestCloseReturnsWithSurvivor` and
  `TestTerminalExitWithSurvivor` swap in a fake tree whose `End` returns `Report.Status` exit 3 with `Survivors` set, and
  whose `Reaped` stays open. PL-X1c and PL-X1d still apply. `proctree`'s own `TestSurvivorStatusReported` proves
  `Status` through `sys`. The MADR's X1b test column is amended, with a dated section "Owner ruling at P2, 2026-12-21". No
  exported name changes.
* **Decided, D-B:** the owner, **"Split like P1 (Recommended)"**. `proctree/status_unix_test.go` and
  `proctree/group_unix_test.go` (new, `//go:build unix`) hold the legs that use `sys`, `sysOps` or `member`. The untagged
  or `!unix` legs stay in `status_test.go` and `group_test.go`: L13's `TestWatchRefusesUnstarted`, and
  `TestEndGroupRefuses`'s legs on every GOOS.
* **Files added to P2:** `proctree/status_unix_test.go`, `proctree/group_unix_test.go`, in P2's Files row. No row, test or
  plant changes; P2 keeps its 49 plants.

### P2, pass 2 (2026-12-21)

Base `0e0aaee`; the tree held only this PLAN's pass 1 entry. gobble-cli at `da376b9` (`internal/proctree` as at
`1a9ae0f`), go-shared at `f415f1c`, `go version` go1.27.5, `go list -m -f '{{.GoVersion}}'` `1.27.5`.

**Recorded first:** D-A and D-B, above, and the MADR's X1b test column and its section "Owner ruling at P2, 2026-12-21".

**Stopped before the first code edit (deviation, for the owner).** Walking the ruled design through every P2 file before
writing tests found three changes P2's outcome needs in files that no phase lists:

* **`clienthost/exit_unix.go` and `clienthost/exit_other.go`.** X1b: when the reap goes off the call, "the terminal's
  `ExitCode` and `Signal` come from `Report.Status`". The terminal names a signal as `unix.SignalName` gives it
  (`exit_unix.go:21`, "SIGKILL"), from an `*os.ProcessState`, which only `cmd.Wait` makes. A `proctree.WaitStatus` needs
  the same naming, and `golang.org/x/sys/unix` builds only in a `unix` file; `terminals.go` builds on every GOOS, and
  `syscall.Signal.String` gives "killed", not "SIGKILL".
* **`proctree/options.go`.** `WithBreakaway`'s comment says "until Watch takes the options (…, P2), Attach's job allows
  breakaway whether or not this is given" (`options.go:16`-`:18`), false once P2 lands. `apply`, which every GOOS's
  `Watch` now needs, is in the Unix-only `tree_unix.go:45`.
* **`proctree/doc.go`.** The package comment says the ladder "arrives with the record's second phase" (`doc.go:24`), false
  once P2 lands. The MADR states the hook's `Event.Op` vocabulary is "a contract, stated in the package doc", and P1
  deferred the test seams' paragraph to the phases that add them; no later phase lists `doc.go`.

Also solved within the rows, for the next pass: Linux `si_status` is read from `unix.Siginfo`'s union (x/sys exposes only
`Signo`, `Errno`, `Code`); darwin's `NOTE_EXITSTATUS` is `0x4000000` and a zombie met at attach reads `P_xstat`;
`GetProcessHandleCount` is loaded from kernel32 by the Windows test; `tree_watch_test.go` is `unix`-tagged, with S20's and
X3's Windows legs in `job_windows_test.go`; `tree_test.go` is tagged `unix || windows`, since `alive` has no js or wasip1
form; `TestEndGroupRefuses` (`group_test.go`, every GOOS) installs the recording `sys` through a hook that
`group_unix_test.go` sets; the plants run as command plants (`go test -run '^<test>$'`), since a package run judges every
test's failures.

No code written, nothing staged. The resolutions are put to the owner in the builder's report.

### Deviation, P2's unlisted files and its third pass (2026-12-21)

* **Found:** P2 pass 2's stop above: `clienthost/exit_unix.go`, `clienthost/exit_other.go`, `proctree/options.go` and
  `proctree/doc.go` need changes P2's outcome requires, and no phase lists them.
* **Decided:** the owner, **"Add all four to P2 (Recommended)"**. The four files join P2's Files row, with a dated note
  there. No row, test or plant changes; P2 keeps its 49 plants. The MADR asserts no file list here, so it is not amended.
* **Third build pass, owner-ruled.** The next attempt is P2's third pass, which the program's rules count as a deviation;
  the owner ruled it by ordering pass 3 with this ruling. The earlier rulings D-A and D-B stand as recorded.

### P2, pass 3 (2026-12-21)

Base `0e0aaee` (P1); the tree held only this pair's uncommitted records. gobble-cli at `da376b9` (`git diff --stat 1a9ae0f
HEAD -- internal/proctree` empty), go-shared at `f415f1c`, `go version` go1.27.5, `go list -m -f '{{.GoVersion}}'`
`1.27.5` (X19). Every gate and plant ran on a scratch clone of `0e0aaee` plus P2's files, never in the tree.

**Recorded first:** the deviation entry above and the dated note in P2's Files row (the four files).

**Re-ground at HEAD, read only:** `agentproc/agentproc.go` (whole), `agentproc/inprocess.go`, `agentproc/tree.go`,
`agentproc/abandon_test.go:25`-`:27`, `agentproc/agentproc_test.go:225`-`:283`, `agentproc/agentproc_unix_test.go`,
`agentproc/child_*_test.go`, `clienthost/terminals.go` (whole), `clienthost/exit_*.go`, `clienthost/terminals_test.go`,
`proctree/*` at P1, and gobble-cli's `internal/proctree/*.go` in full. Each is as the MADR and passes 1 and 2 describe;
the S9 grep over gobble-cli's non-test files counts 13 hits.

**Built** (P2's Files as amended; no other file). `proctree`: the ladder merged into `tree_unix.go` (`Watch`, `Attach(*os.Process)`,
`Exit`, `Reaped`, `Terminate() error`, `Kill() error`, `End(grace) Report`, `Release`, the `sys` seam with the pidfd
open); `tree_linux.go` (the `WNOWAIT` siginfo's `si_status`, read from the union after `si_code`), `tree_darwin.go`
(`NOTE_EXITSTATUS`; a zombie met at attach reads `P_xstat`), `tree_unix_other.go` (gobble's `tree_other.go`: reap first,
the whole ladder with the listing unsupported), `tree_none.go` (acp's `tree_other.go`, the full API), `tree_windows.go`
(the job's breakaway an option, the wait handle duplicated from `WithHandle`, `End` bounded by `WaitDelay`, `Release`
under the tree's lock), `seams.go` (clock, hook; no `KillGrace`), `report.go` (`Report.Status`, `NoHandle`,
`WaitStatus`), `group_unix.go` and `group_none.go` (`EndGroup`, `ErrProofFailed`), `options.go` (`apply` moved here;
`WithBreakaway`'s comment made true), `doc.go` (the ladder's layer, the test seams, the `Event.Op` vocabulary). The 13 S9
hits are rewritten. `agentproc`: `procTree` and `watchTree` (`Watch` with `WithBreakaway`) in `tree.go`; the `agent`
interface's `exited` and `reap`; `run` unlocks at `Exit`; `exitedWithin` reads `exited`; a survivor's status becomes an
error with `os.ProcessState`'s wording (`reportError`). `clienthost`: `procTree` and `watchTree`; `wait` marks `ended`
under `term.mu` and calls `End(0)` outside it; with survivors the exit is `Report.Status`'s (`waitStatus` in
`exit_unix.go` and `exit_other.go`). The diff over the three packages against `0e0aaee`: 38 files changed, 4145
insertions, 244 deletions.

**Red at base.** The new and changed test files, laid over `0e0aaee`'s production code: `GOOS=darwin`, `linux` and
`windows` `go vet` of each of the three packages exit 1, 9 of 9, by the build: `proctree/ladder_0087_unix_test.go:67:9:
undefined: Event`; `agentproc/watch_test.go:121:21: undefined: proctree.Event`; `clienthost/terminals_test.go:307:21:
undefined: proctree.SetHook`; on Windows `proctree/group_test.go:25:11: undefined: EndGroup`. Behaviourally, with only
`agentproc/agentproc_test.go` laid over the base, `TestStderrHeldByDescendant` fails: `agentproc_test.go:289: [X1] Close
= exec: WaitDelay expired before I/O complete after 3.001413583s, want neither exec.ErrWaitDelay nor a signal, within the
first step, 6s`. The rest of the behavioural red is the plants below.

**Green.**

| Row | Test or gate | Host | Exit |
| :--- | :--- | :--- | :--- |
| S2, U4, U5, L6, X2, X3, X4, X4b, R92', S20 (Windows) | `job_windows_test.go`, `job_0087_windows_test.go`; the three packages, `go test -count=1` | a Windows laptop | 0 |
| X4b, R92', S20, L6 (Windows) | `env GOMAXPROCS=2 go test -race -count=50` of `TestReleaseConcurrentWithEnd`, `TestWindowsEndBoundedAfterTerminate`, `TestEndAfterReleaseReaps`, `TestAttachEndTerminatesOnly`, `TestWatchNeverOpensByPid` | the other Windows laptop | 0 |
| S3, S20, X1, X1b, X3, X6, X7, X8, X9, L8, L13, L14, U18, R91', S19 | `go test -race -count=1 -shuffle=on -v ./proctree/ ./agentproc/ ./clienthost/` (177 tests and subtests pass) | the Linux machine (phase host) | 0 |
| S3 (darwin), R91' (darwin) | `go test -race -count=1 -run '^(TestEPERMPerMemberFallback_0087\|TestNoteExitAttach_0087\|TestSurvivorStatusReported)$' ./proctree/` | this macOS machine | 0 |
| L7, X1 (Windows legs) | `TestTerminalBreakawayKept`, `TestAgentLeftoverIgnoringTermDies`, `TestStderrHeldByDescendant`, `TestCloseLadder` in the Windows run above | a Windows laptop | 0 |
| S9 | `git grep -n -iE 'gobble\|ledger\|registry' -- 'proctree/' ':!proctree/*_test.go'` empty | this macOS machine | 1 (no match) |
| S12 | `make api` against `v1.38.0`: 0 incompatible, 24 compatible; "reported packages unstable, remote, proctree: 0 incompatible, not gated" | this macOS machine | 0 |
| S19 | `go doc -short ./proctree` per GOOS class (linux, darwin, freebsd, windows, js/wasm, wasip1/wasm): 24 names, 25 with `AttachDelay` on windows; `Tree`'s `End`, `Exit`, `Kill`, `Reaped`, `Release`, `Terminate`; `Report.String` | this macOS machine | 0 |
| X5 | the nine GOOS vets of `./proctree/ ./agentproc/ ./clienthost/` | this macOS machine | 0 (9 of 9) |
| X19 | `go list -m -f '{{.GoVersion}}'` prints `1.27.5` | this macOS machine | 0 |
| — | `go build ./...`, `go vet ./...` | this macOS machine | 0, 0 |
| — | `run-on-host --need linux --no-wsl --race --with-git -- make pre-add-check FILES=<P2's 37 Go files>`: "37 file(s) gofmt-clean; both modules linted, vetted and tested (-race -shuffle=on, uncached), tidy, govulncheck" | the Linux machine (phase host) | 0 |

**The repeat rule** (`env GOMAXPROCS=2 go test -race -count=50`, `run-heavy`, this macOS machine): `./proctree/` 23 tests
(the ported ladder tests but the Linux one, `TestLadderGraceIsCallerProvided_0087`, `tree_watch_test.go`'s,
`status_unix_test.go`'s, `group_unix_test.go`'s, `TestTerminateReachesGrandchild`, `TestKillReachesGrandchild`), ok in
228 s; `./agentproc/` 6 (`watch_test.go`'s five and `TestStderrHeldByDescendant`), ok in 159 s; `./clienthost/` 3, ok in
5 s. The Windows-only concurrency tests ran 50 times under `-race` on a Windows laptop (above). The Linux leg runs in
P4's pre-push run (the program rule of 2026-12-20).

**Plants**, 49, each a command plant (`go test -count=1 -timeout 120s -run '^<test>$' <pkg>`, the row's tagged failure
line its `want`, or `panic: test timed out` where the break holds the test), on a scratch clone made by
`<go-shared>/scripts/plant.py` at `f415f1c`; `plant.py` takes no row id with a prime, so PL91 and PL92 are labelled
`R91` and `R92` there and their `want` is the test's `[R91']` or a timeout.

| Host | Plants | Result |
| :--- | :--- | :--- |
| the Linux machine (phase host) | PL39a, PL40, PL54b, PL62, PL67, PL82, PL84a, PL83a, PL83b, PL-X1a, PL-X1b, PL-X6, PL-X7, PL-X8, PL-X9, PL91, PL18a, PL18b, PL-U18c, PL-X1c, PL-X1d, PL-L13, PL-L14, PL-S3a, PL-S3b, PL-S3c, PL-S19, PL-S20, PL-X3c, PL-X8b, PL-L8 | `plants: 31 run, 31 caught, 0 not caught` |
| this macOS machine | PL39b (`-race -count=50`: `WARNING: DATA RACE`), PL41, PL66a, PL66b, PL-X5 (`vet: proctree/group_test.go:21:6: undefined: HasGroups`), PL91 | `plants: 6 run, 6 caught, 0 not caught` |
| the Windows laptops | PL4, PL5, PL-S2a, PL-S2b, PL-L6, PL-L7, PL-X1b, PL-X2, PL-X4, PL92, PL-S20, PL-X3d, PL-U4b, PL-X4b (`-race`: `WARNING: DATA RACE`), PL-X4c | 15 of 15 caught (14 in one run; PL-X3d in a second, below) |

A sample of first failing lines: PL40 `[R40] the group's SIGKILL is not before the reap (-1, reap 1)`; PL91 `[R91']
Report.Status = &{Code:0 ...} with a survivor, want the leader's exit status 3`; PL-X9 `[X9] the member with no pidfd is
not named in NoHandle`; PL18a `[U18] no recheck right before the group's SIGKILL`; PL-S19 `[S19] the op "re-check" is not
in the hook's vocabulary`; PL5 `[U5] the grandchild 20500 the leader started at once is outside the job assigned late`;
PL-X4 `[X4] 50 released trees left 92 handles open (106 before, 198 after)`; PL-X4c `[X4b] End after Release returned
without the reap`; PL-X2 `Close = agentproc: agent terminated: exit status 1 after 3.0048394s, want ErrKilled after the
grace`. Every plant's full line is in the builder's plant logs.

**Found and fixed in the pass, within P2's Files (no row, test or plant changed):**

* The `grouptail` helper could take SIGTERM before it ignored it; it now says "ready" after `signal.Ignore`, and the
  orphan-group helper waits for that (first seen on this macOS machine: `[U18] EndGroup's Err = <nil>`).
* An immediate read deadline cannot show a pipe's end of file (Go's poller refuses the read first); the X1 leftover checks
  read to end of file, so a leftover that is not ended holds the test to `go test -timeout`.
* Windows: `TestAgentLeftoverIgnoringTermDies` now checks that the beat wrote rather than that it still beats (the job's
  end at the agent's exit stops it first, as `TestDescendantsEnded` already does); `TestReleaseClosesJobOnce` waits for
  each tree's own exit before `End` and runs `cmd.exe` with no test pipes (a pipe per tree would be counted, and starting
  the test binary 51 times met `Access is denied` once); `TestPrepareWithoutWatchStaysSuspended` reads a sleeping helper,
  since a helper that ran and exited leaves no thread to read (PL-X3d was first not caught for that reason, and was
  caught on the second run). The Windows suite and PL-X3d ran again on the final content; those edits touch Windows-only
  test files, which the Linux and macOS binaries do not build.
* Development lint flagged `//nolint:gosec` and `//nolint:errcheck` directives unused in test files and in four Linux
  lines; they are removed.

**Gates seen failing.** The light-gate script, on a scratch copy with an extra exported name and a host name in a comment
added to `proctree/report.go`: S19 failed on all six GOOS classes (`extra ['Extra']`) and S9 failed
(`proctree/report.go:71:// Extra is a name S19 does not list; gobble.`); `light_gates: 7 failed`.

**Hosts.** The phase host was the Linux machine pick-host chose for a race run; the Windows runs went to both Windows
laptops; the darwin-only tests, the macOS plants and the repeat runs ran on this macOS machine under `run-heavy`. Nothing
ran in WSL.

Nothing staged. The staging list is in the builder's report.

### Owner rulings on P2's review (2026-12-22)

P2 was committed as `8ff47a4` after its full code review said commit. The owner ruled on what the review left over;
the MADR's "Owner rulings on P2's review, 2026-12-22" quotes each ruling:

* **A**, **"Fold into P3 (Recommended)"**: rows L16 to L20. P3's Files gain `proctree/doc.go` and `proctree/seams.go`.
  Their `Event.Op` vocabularies gain `unlock`, and `doc.go`'s "arrives with the record's third phase" goes. P3's Files
  also gain each file the five minors touch.
* **B**, **"Name them in S19, beta (Recommended)"**: S19 names `FakeClock`'s methods. Its gate checks them, and
  `LineReader`'s, beside `Tree`'s and `Report`'s.
* **C**, **"Set reaped there too (Recommended)"**: row L21.
* **D**, **"Report the watch error (Recommended)"**: row L22.
* **E**, **"Refuse the caller's pgid (Recommended)"**: row L23.

These add ten P3 plants and re-run PL-X1b with its new `want`. That makes 58 P3 plants. The MADR names two of its own
readings for the owner: L21 leaves `End`'s ladder by X5, and L22 makes an unknown status an error.

### P3, pass 1 (2026-12-22)

Base `8ff47a4` (P2), tree clean before this entry. `python3 scripts/check_records.py --check-all` and
`npx --yes markdownlint-cli2@0.23.2` over this pair exit 0 after the rulings were recorded.

**Record review** (read only, one fresh reviewer, not committed): no blocker, four majors, five minors. Both of the
MADR's readings were found supported. Majors 1 and 4 and every minor are folded into their rows and into P3's Files,
step 4 and plant table. The MADR's "The record review of the rulings, 2026-12-22" lists each. Majors 2 and 3 are
recorded as rows L24 and L25, **open**: no record text decides them.

**Stopped before the first code edit (for the owner).** P3 does not start while L24 and L25 are open (the MADR's
counts). No code written; nothing staged. The options are put to the owner in the builder's report.

### Owner rulings on L24 and L25 (2026-12-22)

The MADR's "Owner rulings on L24 and L25, 2026-12-22" quotes each:

* **L24**, **"Keep the first error (Recommended)"**: `agentproc`'s `Wait` keeps the error of its first return. Test
  `TestWaitSameErrorAfterOffCallReap`; plant PL-L24.
* **L25**, **"Report unknown exit (Recommended)"**: off the call, a nil `Status` or a set `Err` leaves the terminal's exit
  unknown; on the call, `ProcessState`'s status stands whatever `Err` joins. `clienthost/terminals.go` joins P3's Files.
  Test `TestTerminalUnknownExit`; plants PL-L25a, PL-L25b.

P3 now has 61 plants. The MADR has no open row.

### P3, pass 2 (2026-12-22)

Base `8ff47a4` (P2); the tree held only this pair's uncommitted records (pass 1's rows L16 to L25, S19 amended, the 58
P3 plants).

**Recorded first:** L24 and L25 as decided rows with their tests and plants, the MADR's "Owner rulings on L24 and L25,
2026-12-22", the entry above, and the rows, Files and plant tables here. `python3 scripts/check_records.py --check-all`
exits 0, and `npx --yes markdownlint-cli2@0.23.2` over this pair exits 0 (this macOS machine).

**L18's measurement, then a stop (for the owner).** Row L18 fixes `TestReleaseClosesJobOnce`'s margin "only after the
delta is measured on a Windows laptop over 20 runs at base; a largest delta above 2 stops the pass". On a scratch clone
of `8ff47a4` whose test only logs the delta (the assertion unchanged), on a Windows laptop:

* `run-on-host --need windows -- go test -count=20 -v -run '^TestReleaseClosesJobOnce$' ./proctree/`, one test
  process, exit 0: the deltas, in order, 42, 6, 0, 0, 0, 6, then 0 fourteen times. The largest is 42.
* To see each process's first run, the test binary built once and run in 20 fresh processes (a Python script outside
  the tree, `run-on-host --need windows --extra <script>`), the test also logging a second batch of 50 trees counted
  after the first: every run exit 0. The first batch's deltas are 36 in 18 runs and 42 in 2. The second batch's,
  counted once the runtime is warm, are 0 to 12: 0 twice, 1 eight times, 6 once, 7 eight times, 12 once.

The largest delta is above 2, so the pass stopped as L18 says. The first batch in a process counts the handles of the
runtime's own threads, which the trees' blocking waits start; a margin of 5 would fail every fresh run of the test, and
even a warm second batch moves by up to 12. A count of the whole process's handles cannot carry a margin of 5.

Code was begun beside the measurement and taken back out when it stopped: the tree holds this pair's records only. The
begun work (L16, L19, L22, L24 and L25's tests, L21 and L22's watch seam, the protocol and `StartTime` files) is kept
outside the tree for the next pass, not reviewed and not gated. No test, gate or plant ran on it. Nothing staged.

### Owner rulings at P3's third pass (2026-12-22)

The MADR's "Owner rulings at P3's third pass, 2026-12-22" quotes each:

* **L18**, **"Count job handles exactly (Recommended)"**: an unexported counter in `proctree/tree_windows.go` counts the
  tree's own job handles; `TestReleaseClosesJobOnce` asserts it back where it began (allowance 0) and logs the process's
  delta. `proctree/tree_windows.go` joins P3's Files. PL-L18 is kept.
* **The pipe ends**, **"A Started() method closes them (Recommended)"**: `(*HostPipes).Started() error` (rows L26 to
  L29). `proctree/host_unix.go` and `proctree/supervisor_test.go`, already P3's, carry it and its four tests. S19 and its
  gate name it. Plants PL-L26 to PL-L29.

P3 now has 65 plants. The MADR has no open row (88 rows; 86 decided, 2 out of scope).

### Deviation, P3's third pass (2026-12-22)

Passes 1 and 2 stopped before code, pass 1 on open rows L24 and L25 and pass 2 on L18's measurement and the pipe-end case.
A third build pass on one phase is a deviation under the owner's standing rule; the owner ruled this one, with the rulings
above. Found: L18's margin could not be fixed on a whole-process count, and no row decided who closes the supervisor's
ends. Decided: the rulings above. Files added to P3's scope: `proctree/tree_windows.go`. Pass 2's begun code, kept outside
the tree, may seed this pass, and meets the red-first rule as new code does.

### P3, pass 3 (2026-12-22)

Base `8ff47a4` (P2); the tree held only this pair's uncommitted records (passes 1 and 2).

**Recorded first:** the owner's rulings at the third pass (L18 amended, L26 to L29, S19's `Started`), the MADR's "Owner
rulings at P3's third pass, 2026-12-22", the two entries above, P3's Files, step 6, the plant table, the rows and tests,
and the exit. `python3 scripts/check_records.py --check-all` exits 0, and `npx --yes markdownlint-cli2@0.23.2` over this
pair exits 0 (this macOS machine).

**Built, in part, then stopped before the gates (for the owner).** Code was written in P3's Files only: the supervisor
(`supervisor_unix.go`, `supervisor_linux.go`, `supervisor_other.go`), `host_unix.go` with `Started`, `start_unix.go`, the
protocol and `StartTime` files, L16 to L25's changes, L18's counter, the doc and seam texts, `TestMain`'s dispatch, and
`supervisor_test.go`. Not yet written: `supervisor_inproc_test.go`, `supervisor_linux_test.go`,
`supervisor_windows_test.go`, `protocol_test.go`, `fuzz_test.go`. No red-at-base run, gate, plant or repeat run was made.
The code is unreviewed.

**The stop: row L5 on macOS.** `TestSupervisorFatalSignalsLadder` (L5; "both Unix"), run on this macOS machine in a
development run: five of the six signals ladder, and SIGILL sent with `kill` does not. The supervisor exits 2 with no
ladder and no `exit` line, its log beginning `SIGILL: illegal instruction` and `PC=0x… m=0 sigcode=2`. macOS delivers a
`kill`-sent SIGILL with a fault's `si_code` (2), not `SI_USER`, so the Go runtime treats it as a synchronous fault and
crashes before `signal.Notify` can deliver it; no Go code can catch it. On the Linux machine (the phase host), on a
scratch clone of the same code, the same test passes for all six (SIGQUIT, SIGABRT, SIGSYS, SIGTRAP, SIGILL, SIGSTKFLT),
exit 0. Row L5 decides that each of the set ladders when sent with `kill` on both Unix systems; on macOS that is false
for SIGILL, and no row decides it. Nothing staged.

### Deviation, row L5 on macOS and P3's fourth pass (2026-12-22)

* **Found:** pass 3's stop above. On macOS a SIGILL sent with `kill` is the Go runtime's crash (its log begins
  `SIGILL: illegal instruction` and `PC=0x… m=0 sigcode=2`, exit 2, no ladder, no `exit` line), and L5 said all six
  ladder on both Unix systems. On the Linux machine all six laddered, exit 0.
* **Decided:** the owner, 2026-12-22, **"Amend L5 for macOS (Recommended)"**. On macOS the SIGILL leg of
  `TestSupervisorFatalSignalsLadder` checks the documented crash (the dump on fd 2, exit 2, no ladder); on Linux it
  still expects the ladder. MADR L5 and the run's step 1 are amended in place, with a dated section "Owner ruling at
  P3's fourth pass, 2026-12-22". The same ruling confirms L28's sub-case: after a failed `Start`, `Started` returns an
  error and closes nothing, and the host closes the three files itself; the row carries a dated note.
* **Fourth build pass, owner-ruled.** The next attempt is P3's fourth pass, a deviation under the owner's standing rule;
  the owner ruled it by approving the continuation with this ruling. No file, row, test or plant is added; P3 keeps its
  65 plants and PL-X1b's re-run. Pass 3's code, in the tree and unreviewed, seeds this pass and meets the red-first rule
  as new code does.

### P3, pass 4 (2026-12-22)

Base `8ff47a4` (P2). The tree held this pair's records and pass 3's begun code. Every gate and plant ran on a scratch
clone of `8ff47a4` with the tree's changes laid over it, never in the tree. go-shared's `plant.py` was used as in P2.

**Recorded first:** the deviation entry above, MADR L5 and the run's step 1 amended for macOS, L28's dated
confirmation, the MADR's "Owner ruling at P3's fourth pass, 2026-12-22", and the notes in step 6 and the rows table.

**Built** (P3's Files only). Pass 3's code was kept, and the tests it lacked were written:

* `protocol_test.go`: S17, S6, L1, L2, L9.
* `fuzz_test.go`: `FuzzSupervisorProtocol`, with step 7's seeds.
* `supervisor_inproc_test.go`: X11b and R91', driving `supervise` in-process on the fake clock with a fake survivor.
* `supervisor_linux_test.go`: X15, U63, U71's three tests, U85, U90, U71b and L13's `StartLocked` test.
* `supervisor_windows_test.go`: `SupervisorTestConfig` and L4.
* Added to `supervisor_test.go`: X11 (a sleeping process of the test's, listed as the survivor by a seam), U54 (a
  seam that logs each ladder timer) and S18.

`TestSupervisorFatalSignalsLadder` gained its macOS SIGILL leg (L5 as amended). `TestConfigValidated` moved to
`tree_test.go` (`unix || windows`), so the one test runs on both, as L10 says. S18's kernel read is set per system: a
separate `/proc` parse on Linux, and `kern.proc.pid` in `ladder_0087_darwin_test.go` on darwin.

**Found and fixed in the pass, within P3's Files:**

* *The protocol (S17).* `decodeReady` and the supervisor's own argv took a grace of up to 47 bits of milliseconds,
  which overflows a `time.Duration`: `ready 1 id 140737488355327` decoded to a negative grace. The bound is now 43
  bits (`graceBits`), and the line is a fuzz seed. Seen failing on a scratch clone at 47 bits: `fuzz_test.go:50: [S17]
  encoding the decoded line {Verb:ready … Grace:-1899017h50m34.349412928s …}: proctree: a negative grace`.
* *X14's test.* It demanded that the descriptor set be equal before and after the marking. On Linux the runtime's
  poller opens two descriptors at the listing's first `os.Open`. The assertion is now the row's own: none open before
  is closed, and none from 3 up is unmarked. PL-X14 still kills it.
* *L21's test, found by the repeat.* It counted Watch's `exit` event, which is emitted after `Exit` closes, as a send.
  It now counts the signal events only (`group`, `leader`, `member`). This was 3 failures in 50 runs on this macOS
  machine; after the fix, 50 of 50 passed.
* *Lint.* gofmt on `supervisor_unix.go` and `tree_unix.go`. An `errcheck` nolint on the run's log write. Two G115
  nolints on bounded conversions. G304 on the `/proc` glob read. `bytes.FieldsSeq`. Unused nolints removed.
  `HostPipes.lines` renamed `linesR`, and the test helper `supervisorCommand` renamed `newSupervisorCmd` (revive's
  confusing-naming).

**Red at base.** The new and changed test files were laid over `8ff47a4`'s code.

* `proctree` is red by the build on all three systems:
  * `GOOS=darwin` and `linux`: `go vet ./proctree/` exits 1 with `proctree/supervisor_inproc_test.go:22:10: undefined:
    LineReader` and `proctree/supervisor_test.go:29:28: undefined: Config`.
  * `GOOS=windows`: `proctree/supervisor_windows_test.go:14:28: undefined: Config` and
    `proctree/job_windows_test.go:177:34: undefined: jobHandles`.
* `agentproc` and `clienthost` build at base, and their new tests fail (this macOS machine):
  * `tree_test.go:41: [L16] reportError(SIGQUIT, core dumped) = "signal: quit", want "signal: quit (core dumped)"`
  * `watch_test.go:320: [L22] Close = nil with a survivor and no status, want an error`
  * `watch_test.go:353: [L24] the second Wait = "exit status 3\n…\nlater", want the first's …`
  * `terminals_test.go:456: [L25] WaitForTerminalExit's ExitCode = 3, want none: the exit is unknown` and
    `terminals_test.go:458: [L25] … want the command's own exit code 0`
* L19's three tests are green at base: L19 changes only their read. PL-X1b's re-run and PL-L19 are their red.
* L17's gate at base: `FAIL L17 go doc ./agentproc Process.StderrTail: … final once Wait has returned`.

**Green.**

| Row | Test or gate | Host | Exit |
| :--- | :--- | :--- | :--- |
| every P3 row of both Unix and Linux, and P1's and P2's | `go test -race -count=1 -shuffle=on -v ./proctree/ ./agentproc/ ./clienthost/` (289 `--- PASS` lines) | the Linux machine (phase host) | 0 |
| — | `make pre-add-check FILES=<P3's 33 Go files>`: "33 file(s) gofmt-clean; both modules linted, vetted and tested (-race -shuffle=on, uncached), tidy, govulncheck" | the Linux machine (phase host) | 0 (second run; the first exited 2 on revive's confusing-naming, fixed above) |
| S17 | `go test -run '^$' -fuzz '^FuzzSupervisorProtocol$' -fuzztime 60s ./proctree/`: 2,291,402 execs, no failure | the Linux machine (phase host) | 0 |
| L5 (darwin), L20, S3 (darwin), R91' (darwin), S18 (darwin) | `go test -race -count=1 -run '^(TestEPERMPerMemberFallback_0087\|TestNoteExitAttach_0087\|TestSurvivorStatusReported\|TestSupervisorFatalSignalsLadder\|TestStartTimeMatchesKernel)$' ./proctree/`, SIGILL's crash leg included | this macOS machine | 0 |
| L4, L10 (Windows), L18, and P2's Windows rows | `go test -count=1 ./proctree/ ./agentproc/ ./clienthost/` | a Windows laptop | 0 |
| S12 | `make api` against `v1.38.0`: 0 incompatible, 42 compatible; "reported packages unstable, remote, proctree: 0 incompatible, not gated" | this macOS machine | 0 |
| S19, X5, S9, L17, X19 | the light gates: `go build ./...`, `go vet ./...`; the nine X5 vets (9 of 9); S19 per GOOS class (42 names and 12 methods on linux, darwin and freebsd, `HostPipes.Started` and `LineReader.Next` included; 28 and 10 on windows; 27 and 10 on js and wasip1); the S9 grep empty; L17's `go doc` | this macOS machine | 0 |

**The repeat rule** (`env GOMAXPROCS=2 go test -race -count=50`, `run-heavy`, this macOS machine):

* `./proctree/`, every new test that waits on a goroutine, a signal or a timer and builds on darwin: the supervisor
  tests, `TestIfAskedServesAndExits`, `TestHookRefusesSentinelWithoutPipes`, `TestToolInheritsNoSupervisorPipe`,
  `TestHostPipes*`, `TestReapFirstStopsSignals`, `TestWatchErrorReportedOffCall`, `TestHookOpVocabulary`,
  `TestNoteExitAttach_0087` and `TestLineBounds`. It exited 1 in 2257 s, only on L21's three failures above. After the
  fix, `TestReapFirstStopsSignals` ran 50 of 50, exit 0.
* `./agentproc/` (L19, L22, L24): exit 0.
* `./clienthost/` (L19, L25): exit 0.

The Linux-only timing tests, `TestStartLocked*`, `TestSubreaper*` and `TestSupervisorSetupRefused`, do not build on
darwin. They ran once under `-race` in the phase host's suite; their repeat is the Linux leg of P4 step 3b, as the host
plan says.

**Plants:** 66 of 66 caught, P3's 65 and PL-X1b's re-run, each a command plant.

| Host | Plants | Result |
| :--- | :--- | :--- |
| the Linux machine (phase host) | the 61 phase-host and Linux plants | 60 caught on the first run. PL-X14's first break did not compile (`declared and not used: flags`); corrected to `unix.Close(fd + 0*flags)`, it was caught on the second run. PL-L21 ran again on its corrected test and was caught: `status_unix_test.go:107: [L21] … sent [{group … SIGTERM} {group … SIGKILL} {leader … SIGKILL}]` |
| this macOS machine | PL-L20, PL-L17, PL-S19b | `plants: 3 run, 3 caught` |
| a Windows laptop | PL-L4, PL-L18 | `plants: 2 run, 2 caught`. PL-L18: `job_windows_test.go:188: [X4,L18] 50 released trees left 10 job handles open` |

Breaks that the plant table does not spell out:

* PL-X15 writes `/proc/thread-self/comm`. That names the calling thread alone, as `prctl(PR_SET_NAME)` does, and needs
  no `unsafe` import in a one-file edit.
* PL71b makes the start on the caller's own thread.
* PL71d moves the unlock and its event before `StartLocked` returns.
* PL-L13b drops the refused start's unlock and its event.
* PL-L29 makes `Log` with `cmd.StderrPipe`.

A sample of first failing lines:

* PL63: `supervisor_linux_test.go:155: [U63] the supervisor wrote [{Verb:ready …} {Verb:started …} …`, not ready,
  started and exit alone.
* PL71b: `[U71] … the tool ended with &{… Signal:killed …}, want End's SIGTERM`.
* PL85b: `[U85] the adopted process … outlived the supervisor's end`.
* PL-X11b: `[X11b] with the clock at grace + WaitDelay after the end the supervisor wrote …, read |0: i/o timeout`.
* PL-L5: `[L5] after quit no ladder: … its log beginning "SIGQUIT: quit…"`.

Every plant's line is in the builder's plant logs.

**Seen failing, beyond the plants:**

* The macOS SIGILL leg could not be made to fail by a code break. Even `signal.Ignore(syscall.SIGILL)` leaves the
  runtime's crash, as L5 now says. Under `GOTRACEBACK=crash` it fails: `supervisor_test.go:688: [L5] on macOS after a
  kill-sent SIGILL the supervisor exited -1, want the runtime's 2`. Under `GOTRACEBACK=none` it still passed, so its
  dump check is not shown failing by that input.
* The light gates' L17 at base, and S19 under PL-S19b: `FAIL S19 go doc linux/amd64: … methods missing [('FakeClock',
  'WaitTimers')]`.

**Hosts.** The Linux machine that pick-host chose for a race run was the phase host. The Windows suite and the Windows
plants went to the two Windows laptops, one each. The darwin-only tests, the repeat runs, `make api`, the light gates
and the macOS plants ran on this macOS machine. Nothing ran in WSL.

**Not done here.** P3's code review is the coordinator's. Nothing staged; the staging list is in the builder's report.

### Deviation, P3's fifth pass, owner-ruled (2026-12-22)

* **Found:** P3's code review of passes 1 to 4 (the coordinator's, not committed) returned FIX REQUIRED.
  * Critical, Linux: the supervisor's SIGCHLD handler (`proctree/supervisor_unix.go:318`) passed a leader of 0 to the
    adopted-children reaper until the tool's pid was stored (`:379`), after `Start`, `duringStart`, `Watch` and the lock.
    So `reapZombieChildren` (`proctree/supervisor_linux.go:52`) could reap the tool itself.
  * Minor: `EncodeReady` and `SupervisorCommand` took a grace of 2^43 ms or more, which `decodeReady` and `parseArgs`
    refuse.
  * Minor: `proctree/doc.go:41`-`:44` and `proctree/supervisor_unix.go:113`-`:115` said the supervisor ladders on every
    signal the runtime would dump on, false for macOS's `kill`-sent SIGILL (L5 as amended).
  * A gap no row covered: nothing in the public API closed the lines pipe's read end (`proctree/host_unix.go:34`,
    `:120`), so each supervisor leaked one descriptor.
* **Decided:** the owner, 2026-12-22, **"Pass 5: critical + 2 minors (Recommended)"** and **"Add a Close to LineReader
  (Recommended)"**. The MADR's "Owner rulings at P3's fifth pass, 2026-12-22" quotes both. It adds rows L30 to L36 and
  amends S19 and L5 in place.
* **Fifth build pass, owner-ruled.** A third or later build pass on one phase is a deviation under the owner's standing
  rule; the owner ruled this one. No file is added to P3's Files: `LineReader` lives in `proctree/protocol_unix.go`,
  already P3's. P3 gains ten plants (75, with PL-X1b's re-run 76). Pass 4's code, in the tree and reviewed, is the base
  this pass changes; each new test is shown red against it.

### P3, pass 5 (2026-12-22)

Base `8ff47a4` (P2). The tree held this pair's records and pass 4's code, uncommitted. Every gate and plant ran on a
scratch clone of `8ff47a4` with the tree's changes laid over it, never in the tree. go-shared's `plant.py` was used as in
P2.

**Recorded first:** the deviation entry above; MADR rows L30 to L36; S19 and L5 amended in place; the MADR's "Owner
rulings at P3's fifth pass, 2026-12-22", which names two readings for the owner (a reader that is not an `io.Closer`,
L33 and L35; L35 against X4b's wait); and here P3's Files, step 6, the plant table, the exit and the rows table.
`python3 scripts/check_records.py --check-all` exited 0.

**Built** (P3's Files only):

* L30: `proctree/supervisor_unix.go` records the tool's pid right after `Start`, before `duringStart` and `Watch`.
  `reapZombieChildren` (`proctree/supervisor_linux.go`) returns at once for a leader of 0.
* L31: `EncodeReady` and `SupervisorCommand` refuse a grace whose `Milliseconds()` is `1<<graceBits` (2^43) or more.
* L5: `proctree/doc.go` and `fatalSignals`' comment name macOS's `kill`-sent SIGILL as the runtime's crash.
* L32 to L36: `(*LineReader).Close() error` in `proctree/protocol_unix.go`, with a once guard (an `atomic.Bool`), the
  reader kept as an `io.Closer` when it is one, and `Next` returning `os.ErrClosed` after it. `HostPipes`' doc names the
  host's closes, and its unexported `linesR` is gone. The tests no longer reach through it: `TestSupervisorOutlivesHost`
  calls `Lines.Close`, and `TestHostPipesStartedClosesEnds` bounds its `Lines` read by a timer that calls `Lines.Close`
  (L35). The tests' cleanup closes `Lines`.
* Tests: `TestSupervisorSigchldBeforeWatch` (a seam in `supervisor_linux_test.go` that wraps the reaper to see each
  SIGCHLD's handling), `TestAdoptedReaperSkipsWithoutLeader`, `TestGraceBoundRoundTrip`,
  `TestLineReaderCloseLeavesNoDescriptor`, `TestLineReaderCloseThenNext`, `TestLineReaderCloseTwice`,
  `TestLineReaderCloseWhileNextBlocks`, `TestLineReaderCloseAfterFailedStart`.

L30's two plants exist because each fix masks the other: with the pid recorded early, the skip is never reached by the
supervisor's run, so `TestAdoptedReaperSkipsWithoutLeader` calls the reaper directly.

**Red at base.**

* With the new tests laid over pass 4's code, `go vet ./proctree/` exits 1 on darwin and Linux:
  `protocol_test.go:269:18: piped.Close undefined (type *LineReader has no field or method Close)`, and seven more lines
  like it.
* At pass 4's code, the light gates fail:
  * `FAIL L5 go doc ./proctree names macOS's kill-sent SIGILL as the runtime's crash`, and the same for `fatalSignals`.
  * `FAIL S19 go doc linux/amd64: … methods missing [('LineReader', 'Close')]`, and the same on darwin and freebsd.
* L30 and L31 in behaviour, each row's changes taken out together on the Linux machine: `plants: 3 run, 3 caught`.
  * `RED-L30`: `supervisor_linux_test.go:151: [L30] lines [{Verb:ready …} {Verb:started … Pid:3272387 …} {Verb:wa…`, a
    warn line in place of `exit` (plant.py cuts the line there).
  * `RED-L30-reaper`: `supervisor_linux_test.go:172: [L30] with no leader recorded the reaper of adopted children reaped
    the zombie child 3272524 (waitid: no child processes)`.
  * `RED-L31`: `supervisor_test.go:1188: [L31] EncodeReady at 2^43 ms = "ready 1 id 8796093022208\n", which no
    LineReader reads back; want an error`.

**Green.**

| Row | Test or gate | Host | Exit |
| :--- | :--- | :--- | :--- |
| every P3 row of both Unix and Linux, and P1's and P2's | `go test -race -count=1 -shuffle=on -v ./proctree/ ./agentproc/ ./clienthost/` (297 `--- PASS` lines) | the Linux machine (phase host) | 0 |
| — | `make pre-add-check FILES=<P3's 33 Go files>`: "33 file(s) gofmt-clean; both modules linted, vetted and tested (-race -shuffle=on, uncached), tidy, govulncheck" | the Linux machine (phase host) | 0 (second run; the first exited 2 on errcheck, `protocol_unix.go:173:8`, the discarded result of `r.(io.Closer)`, rewritten as a comma-ok `if`) |
| S17, L31 | `go test -run '^$' -fuzz '^FuzzSupervisorProtocol$' -fuzztime 60s ./proctree/`: 884,082 execs, no failure | the Linux machine (phase host) | 0 |
| L5 (darwin), L20, S3 (darwin), R91' (darwin), S18 (darwin), L32 and L36 (darwin) | `go test -race -count=1 -run '^(TestEPERMPerMemberFallback_0087\|TestNoteExitAttach_0087\|TestSurvivorStatusReported\|TestSupervisorFatalSignalsLadder\|TestStartTimeMatchesKernel\|TestLineReaderCloseLeavesNoDescriptor\|TestLineReaderCloseAfterFailedStart)$' ./proctree/` (7 `--- PASS`) | this macOS machine | 0 |
| L31, L33, L34, L35 (darwin) *(2026-12-22, the delta review)* | the builder's development run, `go test -count=1 -v -run '^(TestLineReaderClose.*\|TestGraceBoundRoundTrip\|TestSupervisorOutlivesHost\|TestHostPipes.*\|TestProtocolRoundTrip)$' ./proctree/`, log `dev-mac1.log` (12 `--- PASS`: `TestGraceBoundRoundTrip`, `TestLineReaderCloseThenNext`, `TestLineReaderCloseTwice`, `TestLineReaderCloseWhileNextBlocks` among them), on this pass's code before the errcheck rewrite, which does not change behaviour; L35 also in the Mac race repeat below | this macOS machine | 0 |
| L4, L10 (Windows), L18, and P2's Windows rows | `go test -count=1 ./proctree/ ./agentproc/ ./clienthost/` (148 `--- PASS`) | a Windows laptop | 0 |
| S12 | `make api` against `v1.38.0`: 0 incompatible, 42 compatible; "reported packages unstable, remote, proctree: 0 incompatible, not gated" | this macOS machine | 0 |
| S19, X5, S9, L17, X19, L5 | the light gates: `go build ./...`, `go vet ./...`; the nine X5 vets (9 of 9); S19 per GOOS class (42 names and 13 methods on linux, darwin and freebsd, `LineReader.Close` included; 28 and 10 on windows; 27 and 10 on js and wasip1); the S9 grep empty; L17's `go doc`; L5's two `go doc` checks | this macOS machine | 0 |

The errcheck fix came after the suite, the fuzz run, the repeat, the plants and the Mac and Windows runs. It changes
`NewLineReader`'s body only, with the same result. The second pre-add run, which lints and runs both modules' tests
under `-race -shuffle=on`, ran on it. The tree is byte-identical to that run's clone (`diff -rq` of `proctree/`,
`agentproc/` and `clienthost/`, exit 0).

**The race repeat** (`env GOMAXPROCS=2 go test -race -count=50`):

* The Linux machine, for the changed SIGCHLD path and the new goroutine tests: `TestSupervisorSigchldBeforeWatch`,
  `TestAdoptedReaperSkipsWithoutLeader`, `TestSubreaperReapsAdoptedDuringTree`, `TestSubreaperNeverReapsLeaderEarly`,
  `TestLineReaderCloseWhileNextBlocks` and `TestLineReaderCloseLeavesNoDescriptor`. `ok … 339.097s`, exit 0.
* This macOS machine (`run-heavy`): `TestLineReaderCloseWhileNextBlocks`, `TestLineReaderCloseLeavesNoDescriptor` and
  `TestLineReaderCloseAfterFailedStart`. `ok … 54.741s`, exit 0.

**Plants:** 76 of 76 caught, P3's 75 and PL-X1b's re-run, re-run in full on this pass's code.

| Host | Plants | Result |
| :--- | :--- | :--- |
| the Linux machine (phase host) | the 70 phase-host and Linux plants | `plants: 70 run, 70 caught, 0 not caught` |
| this macOS machine | PL-L20, PL-L17, PL-S19b, PL-L5b | `plants: 4 run, 4 caught, 0 not caught` |
| a Windows laptop | PL-L4, PL-L18 | `plants: 2 run, 2 caught, 0 not caught` |

The new plants' first failing lines:

* PL-L30a: `supervisor_linux_test.go:172: [L30] with no leader recorded the reaper of adopted children reaped the zombie
  child 3283660 (waitid: no child processes)`.
* PL-L30b: `supervisor_linux_test.go:151: [L30] lines [… {Verb:started … Pid:3283741 …} …`.
* PL-L31a: `[L31] EncodeReady at 2^43 ms = "ready 1 id 8796093022208\n" …`.
* PL-L31b: `[L31] SupervisorCommand at 2^43 ms made ["proctree-sup" "--grace-ms=8796093022208" "--" "tool"] …`.
* PL-L32: `[L32] … descriptors [14] are still open`.
* PL-L33: `[L33] Next after Close on a pipe whose exit line was read ahead = {Verb:exit …}, <nil> …`.
* PL-L34: `[L34] the second Close = the reader's close fails, want nil`.
* PL-L35: `[L35] Close did not return within 5s while Next blocked: it waits for the read`.
* PL-L36: `[L36] after a failed Start and the host's closes, descriptors [14] are still open`.
* PL-L5b: `FAIL L5 go doc ./proctree names macOS's kill-sent SIGILL as the runtime's crash`.

Breaks that the plant table does not spell out:

* PL-L35 adds a `sync.Mutex` that both `Next` and `Close` hold for their whole call.
* PL-L36 makes `Lines` `NewLineReader(io.MultiReader(linesR))`.
* PL-L5b restores the package doc's sentence of pass 4.

**Hosts.** The Linux machine that pick-host chose for a race run was the phase host. The Windows suite and the Windows
plants went to the two Windows laptops, one each. The darwin-only tests, the Mac repeat, `make api`, the light gates
and the macOS plants ran on this macOS machine. Nothing ran in WSL.

**Not done here.** P3's code review is the coordinator's. Nothing staged; the staging list is in the builder's report.

**After the delta review (2026-12-22).** The coordinator's review of this pass said commit, after three edits, with
text only:

* The owner confirmed the two readings, **"Confirm both (Recommended)"**. L33 and L35 carry dated notes, and so does the
  MADR's fifth-pass section.
* L35's outcome and `Close`'s doc comment were corrected. `Close` ends a blocked `Next` only on a pollable `*os.File`,
  such as `HostPipes.Lines`' pipe end. On an `*os.File` in blocking mode the read goes on until it returns. The code
  is unchanged.
* The macOS passes of L31, L33, L34 and L35 are cited from `dev-mac1.log` (the row above).

Re-checked once each on this macOS machine: gofmt, `go vet ./proctree/`, the S19 and L5 doc gates, check_records and
markdownlint.

### P4, pass 1 (2026-12-22)

Base `3fed9d4` (P3), clean tree, `origin/main` at `9f34f17` (`git ls-remote` agrees). The outgoing commits, which the
pre-push run covers: `dd3b220` (this pair), `bbbb38e` and `03bbf60` (0063 Phase 3), `0e0aaee` (P1), `8ff47a4` (P2),
`3fed9d4` (P3). Every run below ran on a fresh clone of `3fed9d4`, never in the tree; the edits of steps 1 and 2 are
docs only, so a candidate commit that adds them to `3fed9d4` meets m11's docs-only rule against the runs here.

**Re-grounded.** `git tag --list 'v1.3*'` ends at `v1.38.0`, so the next free minor is `v1.39.0`. `make api` against
`v1.38.0`: 42 lines "compatible: proctree: …: added", "against v1.38.0: 0 incompatible, 42 compatible", "reported
packages unstable, remote, proctree: 0 incompatible, not gated", exit 0. The gated packages have no exported change, so
the release is a minor by the new package and the floor (S12). `python3 scripts/check_records.py --next` printed
`0065`. Go is `go1.27.5` on each of the three hosts (`go version`, logged).

**Steps 1 and 2, the edits** (docs only, unstaged):

* `CHANGELOG.md` `Unreleased`: three entries above 0063's: `proctree` added and beta, with its three layers and
  `make api`'s 42 names (S12); `agentproc`'s and `clienthost`'s ladder at the leader's exit (X1); the return past a
  survivor of SIGKILL, whose error is not an `*exec.ExitError`, the unknown status, `Wait`'s one error and the
  terminal's unknown exit (X1b, L16, L22, L24, L25). The floor's entry from 0063 stays. The heading stays `Unreleased`
  as step 1 says; `RELEASING.md` has the release's PLAN turn it into `## v1.39.0 — <date>` with the report's link, at
  the tag.
* `docs/architecture.md`: a section "The process tree" (the three layers per platform file, beta and reported, the
  consumers, the wire format in one line, the test seams and the checks, the MADR linked); the stale
  `internal/proctree` references in "What it is", "The agent process helper", "The client hosts" and "Tree" made
  `proctree`; and what P2 and P3 made false there: the `agent` interface's `exited` and `reap`, the thread unlocked at
  the exit, the watcher's reap through `End(0)`, `Wait`'s one error, the terminal's `End` outside its lock, and its
  exit status from `Report.Status` or unknown.
* The dated notes of step 2, which the bootstrap commit did not carry: 0041's "Not chosen" entry and 0029's
  supervising-process passage, "(Amended 2026-12-19: … superseded by 0064-MADR-export-the-process-tree-and-supervisor.md;
  see there.)".
* `docs/reports/0065-REPORT-release-notes-v1-39-0.md`, the release notes, with its row in `docs/README.md`.
* `docs/README.md`: this pair's two rows (the MADR's row counts now 95 rows, 93 decided, 2 out of scope, 0 open), and
  0029's and 0041's rows naming the dated notes.

**Step 3b, the three-host run** (`go test -race -count=1 -shuffle=on -timeout 1800s ./...`, then the same in
`cmd/generate` with `go -C cmd/generate`; `-shuffle=on` on every host and `-race` on Windows cover 0063's pre-push list
too):

| Host | Suite | Exit |
| :--- | :--- | :--- |
| the Linux machine, `run-on-host --need linux --no-wsl --race` | root module: 12 packages `ok`, 1 with no test files (137 s) | 0 |
| the Linux machine | `cmd/generate`: 7 packages `ok` (170 s) | 0 |
| this macOS machine, `run-heavy` | root module: 12 packages `ok` (`proctree` 55.1 s) | 0 |
| this macOS machine | `cmd/generate`: 7 packages `ok` | 0 |
| a Windows laptop, `run-on-host --need windows --race` | root module: 12 packages `ok` (`proctree` 19.1 s) | 0 |
| a Windows laptop | `cmd/generate`: 7 packages `ok` (200 s) | 0 |

No `--- FAIL`, `FAIL`, `panic` or `DATA RACE` line in any log.

**The repeat rule's Linux leg** (`env GOMAXPROCS=2 go test -race -count=50 -timeout 7000s -v`, the Linux machine,
`--race`), at the full count of 50:

* `./proctree/`: every timing test of P2 and P3 that builds on Linux, 73 tests: the ported ladder tests and
  `TestLadderGraceIsCallerProvided_0087`, `tree_watch_test.go`'s, `status_unix_test.go`'s, `group_unix_test.go`'s,
  `TestTerminateReachesGrandchild`, `TestKillReachesGrandchild`, `TestSupervisor*` (with `supervisor_linux_test.go`'s
  and `supervisor_inproc_test.go`'s), `TestIfAskedServesAndExits`, `TestHookRefusesSentinelWithoutPipes`,
  `TestToolInheritsNoSupervisorPipe`, `TestHostPipes*`, `TestStartLocked*`, `TestSubreaper*`,
  `TestAdoptedReaperSkipsWithoutLeader`, `TestStartTimeMatchesKernel`, `TestLineBounds`, `TestLineReaderClose*`.
  `ok … 3174.822s`, exit 0; 3,650 `--- PASS` lines, 50 for each of the 73.
* `./agentproc/` and `./clienthost/`: `watch_test.go`'s seven, `TestStderrHeldByDescendant`,
  `TestTerminalLeftoverIgnoringTermDies`, `TestKillTerminalNotBlockedByEnd`, `TestTerminalExitWithSurvivor`,
  `TestTerminalUnknownExit`, `TestTerminalEndsTree`: `ok … 158.771s` and `ok … 51.271s`, exit 0; 650 `--- PASS`
  lines, 50 for each of the 13.

The per-test count was read by a scratch counter, which was first seen to fail when asked for 49 (`FAIL
TestAgentLeftoverIgnoringTermDies: {'PASS': 50}`, exit 1).

**Gates** (this macOS machine, on the tree with the edits): `make pre-add-check FILES=<the seven edited files>`
("only docs-safe files named; no Go check runs"), `make check-records`, `make markdownlint` (61 files, 0 issues),
`make check-tools`, `make disclosure-check` (919 tracked files, 0 findings): exit 0 each. S11: no `replace` line in
either `go.mod` and no `go.work`. `make api` as above.

**The disclosure guard** (`python3 scripts/push_guard.py`, which feeds `~/.global-git-hooks/github-disclosure.py
pre-push origin <url>` the line `refs/heads/main 3fed9d4… refs/heads/main 9f34f17…`): **exit 1, the push refused.**
`bbbb38e` added to `0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md:377` the Linux machine's host name, which the guard's
deny list holds. The redact helper's dry run finds that one line and no other in the tracked tree; the files of this
pass hold none. A fix committed on top does not clear the guard, since it reads every outgoing commit; the fix
rewrites unpushed history, which is the owner's. Not ready to push.

**Not done in this pass.** Step 3's commit of the candidate (the owner's), X18's plant re-run (step 4) and X20's
consumer run (step 5), which this pass's brief did not include; the PLAN stays `in-progress`. The tag (step 7) is the
owner's.

**Found, outside P4's Files** (follow-ups unless the owner pulls them in): `tools/platforms.py` (`PKGS`) and
`tools/README.md` still name `./internal/...`, so the per-platform lint and vet no longer reach `proctree`, which P1
moved out of `internal/`; the X5 vets of this PLAN cover it until then.

### Owner ruling on the guard's refusal, and the rewritten history (2026-12-22)

Found in P4 pass 1: the disclosure guard refused the push because `bbbb38e` wrote the Linux machine's host name at
`0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md:377`, and `bbbb38e` was not the newest outgoing commit. The owner's
ruling, quoted: **"Redact and fold into bbbb38e (Recommended)"**. The coordinator rewrote the unpushed history so that
line reads `<linux-host>`; nothing pushed was rewritten (`origin/main` stays `9f34f17`). The old shas map to the new:

| Old | New | Commit |
| :--- | :--- | :--- |
| `bbbb38e` | `ad2ed57` | 0063: the amendment raising the floor |
| `03bbf60` | `34ffa87` | 0063 Phase 3: Go 1.27.5 required |
| `0e0aaee` | `54a4490` | 0064 P1 |
| `8ff47a4` | `16a0fad` | 0064 P2 |
| `3fed9d4` | `ca8d539` | 0064 P3 |

`dd3b220` (this pair) came before `bbbb38e` and keeps its sha. `git diff --stat <old> <new>` for each pair lists one
file, `0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md`, one line changed: the trees are otherwise identical. Pass 1's
runs (the three-host run, the Linux repeat leg, `make api`) ran on `3fed9d4`, whose tree differs from `ca8d539` only
in that docs line, so they stand for `ca8d539` under m11's docs-only rule. Every sha this record cites before this entry
is the old one; read it through the table. No row, test, plant or phase file changes.

### P4, pass 2 (2026-12-22)

Base `ca8d539`, the edits of steps 1 and 2 unstaged in the tree (docs only). Every run below ran on a fresh scratch
clone of `ca8d539`, never in the tree; the candidate commit adds docs only, so m11's rule carries these runs to it.

**Step 4, X18.** Every plant of P1, P2 and P3, each on its own scratch clone of `ca8d539` made by
`<go-shared>/scripts/plant.py`, merged into one plants file per host from the phases' own files:

| Host | Plants | Result |
| :--- | :--- | :--- |
| the Linux machine, `run-on-host --need linux --no-wsl --with-git` | P1's 2, P2's 30, P3's 70 (with PL-X1b's re-run) | `plants: 102 run, 102 caught, 0 not caught`, exit 0 (1,207 s) |
| this macOS machine, `run-heavy` | PL-S12; PL39b (`-race -count=50`), PL41, PL66a, PL66b, PL-X5, PL91; PL-L20, PL-L17, PL-S19b, PL-L5b | `plants: 11 run, 11 caught, 0 not caught`, exit 0 |
| a Windows laptop, `run-on-host --need windows --race --with-git` | PL-X3b; P2's 15 (PL-X4b under `-race`: `WARNING: DATA RACE`); PL-L4, PL-L18 | `plants: 18 run, 18 caught, 0 not caught`, exit 0 |

131 of 131 caught. Before the run each plant's text was checked against `ca8d539` (each `old` must occur once in its
file); five of P2's did not apply, since P3 had changed the lines they cut. They were re-anchored on `ca8d539`'s text
with the break their table row states, unchanged: PL84a (the survivors, the status, L22's watch error and the off-call
reap cut, so the ladder falls through to the reap), PL91 (twice: the Linux machine and this macOS machine; the same
line, re-aligned by gofmt), PL-L13 (the nil check cut from `Watch`; the watcher's function is now `watchLeader`),
PL-X4 (`closeJob` cut from `Release`; its `want` is `[X4,L18]`, since L18 retagged that failure line:
`job_windows_test.go:188: [X4,L18] 50 released trees left 50 job handles open`). P2's phase-host PL-X1b ran once, as
P3's re-run of the same break (the P3 table's "PL-X1b (re-run)", `want` `[X1]`); its Windows leg ran as P2's.

**Step 5, X20.** `<scratch>/consumers/` holds shallow clones of `ca8d539`, of gobble-cli at `72064a9` and of
magic-cli-remote at `f3d10ea7` (each at its local checkout's HEAD), and `<scratch>/consumers/go.work` with `go 1.27.5`
and `use` lines for the three; `go list -m` in gobble-cli's clone resolves `acp-go-sdk2` to the candidate's clone.
Each run with `GOWORK` set to that file:

| Host | Command | Exit | Last lines |
| :--- | :--- | :--- | :--- |
| this macOS machine, `run-heavy` | gobble-cli: `go test -race -count=1 ./acpclient/... ./acpserver/...` | **1** | `ok …/acpclient`, `ok …/acpclient/acptest`; `--- FAIL: TestGobbleACPBinary`; `FAIL …/acpserver 95.941s` |
| this macOS machine, `run-heavy` | magic-cli-remote: `go test -race -count=1 ./internal/provider/acpagent/... ./internal/wirecap/...` | 0 | `ok …/acpagent/acptest`, `ok …/wirecap` |
| the Linux machine, `run-on-host --need linux --no-wsl --race` | gobble-cli, as above | **1** | the same one failure; `FAIL …/acpserver 134.944s` |
| the Linux machine, as above | magic-cli-remote, as above | 0 | every package `ok` |

**Deviation, X20 (found 2026-12-22, open for the owner).** `TestGobbleACPBinary` alone fails, on both hosts, at
`acpserver/binary_test.go:130`: `go build: chdir <scratch>/consumers/acp-go-sdk2`, then on the next lines
`<scratch>/consumers/gobble-cli` and `<scratch>/consumers/magic-cli-remote: no such file or directory`. Its
`buildGobble` takes the module's directory from `go list -m -f '{{.Dir}}'`, which under step 5's `go.work`
prints the three workspace modules, one per line, and `chdir`s to the joined text (`go list -m` in the clone
with `GOWORK` set prints the three directories). Every other test in both packages passed. The failure comes from
X20's workspace meeting an assumption of gobble-cli's test, not from a change of this record, but step 5 makes any
failure a deviation, so the tag waits and the owner chooses the route. *(Resolved 2026-12-22 by the owner's ruling,
below, and re-run in "P4, pass 3".)*

**Step 3's gates, on the tree with the edits** (this macOS machine): `make api` (the 42 `proctree` names "added";
"against v1.38.0: 0 incompatible, 42 compatible"; "reported packages unstable, remote, proctree: 0 incompatible, not
gated"), `make check-tools` (93 and 65 tests `OK`; `check-ci-filters: 0 problem(s)`), `make check-records`,
`make markdownlint`: exit 0 each. **The disclosure guard** (`python3 scripts/push_guard.py`, the line
`refs/heads/main ca8d539… refs/heads/main 9f34f17…`): "6 outgoing commit(s), 9f34f17..ca8d539", "the guard passed",
exit 0.

**Not done.** Step 3's commit of the candidate (the owner's); the PLAN stays `in-progress`; the release notes'
heading stays `Unreleased`; the push, CI and the tag wait on X20's deviation and the owner's word.

**Follow-up, not in P4's Files** (unchanged from pass 1, not edited): `tools/platforms.py` (`PKGS`) and
`tools/README.md` name `./internal/...`, which now holds only `tailbuf`, so the per-platform lint and vet do not
reach `proctree`; no row and no phase's Files cover them.

### Owner ruling on X20's deviation (2026-12-22)

The owner ruled, quoted: **"Change the check, not gobble (Recommended)"**. Step 5 and rows X20 and S11 are amended in
place (struck and annotated; the MADR's "Owner ruling on X20's check"): no `go.work`; each scratch consumer clone gets
`go mod edit -replace github.com/maccavelli/acp-go-sdk2=<candidate's clone>`. Nothing enters any repository tree.
**Follow-up for gobble-cli, not this record's scope:** `buildGobble` in `acpserver/binary_test.go` assumes a
single-module `go list -m -f '{{.Dir}}'`; under a workspace it prints one directory per module.

### P4, pass 3 (2026-12-22)

Base `ca8d539`, the docs edits unstaged in the tree. Only step 5 (X20) re-ran; X18's 131 of 131 and step 3's gates
stand from pass 2 (the tree's source is unchanged; this pass edits this pair only).

**Setup.** In `<scratch>/consumers/`, pass 2's `go.work` was moved out. In each of gobble-cli's and magic-cli-remote's
clones `go mod edit -replace github.com/maccavelli/acp-go-sdk2=../acp-go-sdk2` wrote one `replace` line into the clone's
`go.mod`, pointing at the candidate's clone (`ca8d539`); a relative path, so the same clone tree runs on the Linux
machine. `find` shows no `go.work` in the scratch tree, and every run set `GOWORK=off`. `go list -m -f '{{.Dir}}'` in
gobble-cli's clone now prints one directory, and `go list -m -f '{{.Replace}}' github.com/maccavelli/acp-go-sdk2` prints
`../acp-go-sdk2`.

| Host | Command | Exit | Last lines |
| :--- | :--- | :--- | :--- |
| this macOS machine, `run-heavy` (queued 874 s behind another run) | gobble-cli: `go test -race -count=1 ./acpclient/... ./acpserver/...` | 0 | `ok …/acpclient`, `ok …/acpclient/acptest`, `ok …/acpserver 103.231s` |
| this macOS machine, `run-heavy` | magic-cli-remote: `go test -race -count=1 ./internal/provider/acpagent/... ./internal/wirecap/...` | 0 | `ok …/acpagent`, `ok …/acpagent/acptest`, `ok …/wirecap` |
| the Linux machine, `run-on-host --need linux --no-wsl --race` | gobble-cli, as above | 0 | `ok …/acpclient`, `ok …/acpclient/acptest`, `ok …/acpserver 149.955s` |
| the Linux machine, as above | magic-cli-remote, as above | 0 | `ok …/acpagent`, `ok …/acpagent/acptest`, `ok …/wirecap` |

`TestGobbleACPBinary` passes on both hosts. The failing input of pass 2 (the `go.work`) is the broken input that showed
the check could fail: it failed there and passes without it.

**P4's exit criteria.** No blocker; X18 re-run catches every plant (131 of 131, pass 2); X20's runs exit 0 (this pass);
S11 and S13's gates, step 3's `make api`, `make check-tools`, `make check-records`, `make markdownlint` and the
disclosure guard exit 0 (pass 2 and this pass's re-run below). All met on `ca8d539`.

**Not done (the owner's).** The candidate docs commit; the push; reading CI; the `v1.39.0` tag with the m11 sha check.
The PLAN stays `in-progress` and the release notes' heading stays `Unreleased` until then.

### Record amendment, 2026-12-22 (L37, L38; records only, no phase ran)

gobble-cli's CI run 51222947904 failed `TestMCPStopEndsTree_0087` on Linux; the cause, a `Z` main thread read as a process
that has exited, is in this package too (`proctree/tree_linux.go:80`, `:121`, `:165` at `10a8056`). The owner ruled
**"Thread-aware rule, SDK + gobble (Recommended)"**. The MADR gains L37 and L38 and returns to `proposed` until the owner accepts them after their review; this
PLAN gains P5, the `v1.39.1` patch, whose tag is the owner's. The Windows freeze that L38 relies on was probed first on the
Windows laptop: 500 trials, 0 failures, every start into the frozen job refused with `ERROR_NOT_ENOUGH_QUOTA` (1816); the MADR's
section holds the numbers. Nothing staged.

### Record pass 10, 2026-12-22 (records only; no phase ran)

**Why.** The missing-case review of L37 and L38 found six gaps, M1 to M6. The owner ruled them in one prompt: M1 **"Live, and
report it (Recommended)"**, M3 **"Fail safe and name them (Recommended)"**, M4 **"Members on Attach, leader after Release
(Recommended)"**, and M2, M5, M6 and the darwin evidence **"Apply all four"**. The MADR's section "Owner rulings on the missing
cases of L37 and L38, 2026-12-22" quotes them.

**What changed.**

* The MADR adds three rows: L39 (an unreadable member counts as live and sets `ListErr`), L40 (the Windows enumeration's
  failures: the buffer grown, `ListErr` and a full `WaitDelay`, `NoHandle`) and L41 (an `Attach` tree's `End` waits on its
  members; after `Release`, `End` waits on the leader only).
* It puts dated notes on L37 (M2's `reapZombieChildren`, M5's `Z`/0 and `X`/0), L38 (more than 64 handles), U85, S20 and X4b.
  It strikes the sentence saying `reapZombieChildren` "stands", and cites the reviewer's darwin probe.
* This PLAN: P5 gains those rows' files, tests and eleven plants (PL-L37d, PL-L37e, PL-L38c, PL-L38d, PL-L39a, PL-L39b,
  PL-L40a to PL-L40c, PL-L41a, PL-L41b); its size is now M. gobble-cli's PL13d arrives here at its P3 as PL-L37a.

**Re-grounded at `10a8056`.** `proctree/tree_linux.go:79`-`:86` (the stat and `readUID` errors dropped), `:163`-`:165` (the
re-check); `proctree/supervisor_linux.go:54`-`:65` (`reapZombieChildren`, the read at `:59`); `proctree/tree_windows.go:135`-`:152`
(`assign`'s optional wait handle), `:242`-`:251` (`Attach`), `:291`-`:318` (`End`; the released check `:294`, S20's return
`:301`); `proctree/report.go:31`-`:32` (`NoHandle`, `ListErr`).

**Counts.** The MADR: 100 rows; 98 decided, 2 out of scope, 0 open. It stays `proposed` until the owner accepts it. P5 needs
that and the owner's word.

**Gates.** `make check-records markdownlint` on an rsync copy of the tree: in the builder's report. Nothing staged.

### Phase P5, pass 1 (2026-12-23)

**Base.** `ce1c09a` (the records), `git status` clean at the start; the owner's word, quoted: **"Accept both, build P1b then
SDK P5 (Recommended)"**. gobble-cli's P1b (`cfabac2`) was read for parity of behaviour; the SDK's seams are its own. P5 has
no stop rule of its own: P0's "a difference is a deviation: stop" governs step 1, and step 6 runs as X20 does, "A failure
is a deviation: stop and report; the tag waits."

**Step 1, re-grounded at `ce1c09a`** (`git diff --stat 10a8056 ce1c09a -- proctree` is empty, so every cite of `10a8056`
holds): `proctree/tree_linux.go:80` (`listGroup` drops `st.zombie`), `:121` (the `Z`/`X` state read), `:163`-`:165`
(`signalMember`'s re-check); `proctree/supervisor_linux.go:59` (`reapZombieChildren` reads `st.zombie`);
`proctree/tree_windows.go:291`-`:318` (`End`; L38's `:291`-`:320` runs two lines past `End` into `reapWhenGone`'s comment,
which this phase removes); `EndGroup`'s listing is `waitEmpty` and `survivorsOf` in `proctree/tree_unix.go`, called from
`proctree/group_unix.go:53`-`:61`. No cite moved.

**What was built** (uncommitted; 11 files under `proctree/`, +1,579 -153 against `ce1c09a`):

* L37: `readStat` parses state, group, `num_threads` (field 20) and start time from one read (`parseStat`); `ended` is
  `Z` or `X` with `num_threads <= 1`; `listGroup`, `signalMember`'s re-check and `reapZombieChildren` use it. `/proc` is
  read through a seam, `procFS`.
* L39: a stat or status read that fails other than with `ENOENT` or `ESRCH` keeps the pid in the listing with an error
  naming it (`member.err`); `emptyInGrace`, `emptyAfterKill` and `perMember` put it in `ListErr` (the first reason is
  kept, as R82's group error is) and count it live; it is never signalled by pid and holds neither `Survivors` nor the
  off-call reap.
* L38, L40, L41 (Windows): `End` freezes the job (its own limits ORed with `JOB_OBJECT_LIMIT_ACTIVE_PROCESS`, limit 1),
  lists it (the buffer grown on `ERROR_MORE_DATA` to the reported count), opens each pid and keeps it only while
  `IsProcessInJob` says it is the job's, terminates, and waits on every handle in batches of 64 and on the leader, up to
  `WaitDelay`; what is unsignalled is named in `Survivors`, and the wait, the handles' close and a `Watch` tree's reap go
  on off the call. `Attach` now keeps the `SYNCHRONIZE` handle `assign` duplicates; after `Release` `End` waits on the
  leader only. End's calls go through a seam, `jobSys`; the existing `terminateJob` seam stays.
* The brief's three gobble P1b review points, each avoided within L40: an `IsProcessInJob` failure, and an `OpenProcess`
  failure other than denied or no-such-process, name the pid in `ListErr` and make the wait fail safe; only
  `ERROR_ACCESS_DENIED` goes in `NoHandle`, and `ERROR_INVALID_PARAMETER` (the pid has exited) drops the pid; the
  survivor test, `TestWindowsMemberSurvivorNamed`, releases the job and waits for `Reaped` before its seam is restored
  (`TestJobEndWaitsBeyond64/held_past_WaitDelay` likewise). The extra legs are in `TestJobMemberNoHandleNamed`
  (`exited`, `open_fails`, `membership_check_fails`).
* Docs: the doc comments of `End`, `Attach`, `Release`, `EndGroup` and `Report` (`NoHandle`, `ListErr`, `Survivors`),
  `proctree/doc.go`; `CHANGELOG.md` (below); `docs/architecture.md`'s "The tree and its ladder", which the change made
  false, as `RELEASING.md`'s rule for a code change asks; the release notes
  [0066-REPORT-release-notes-v1-39-1.md](../reports/0066-REPORT-release-notes-v1-39-1.md) with its `docs/README.md` row.
  No exported name changes.

**Deviations, dated 2026-12-23 (placement only; no row, test or plant changes):**

* The `zmain` helper and the `EndGroup` leg, `TestEndGroupZombieLeaderWithThreadsIsLive`, are in
  `proctree/ladder_0087_linux_test.go`, not `tree_test.go` and `group_unix_test.go`: the helper is Linux-only and must run
  in the internal package's `init` while the main goroutine holds the main thread, beside the package's other helper
  modes; `tree_test.go` is the external package.
* `FuzzReadStat` did not exist; it is new, seeded with `TestProcessEndedRule`'s stat lines.
* The Windows leg of `TestAttachEndTerminatesOnly` is replaced by `TestAttachEndWaitsForMembers`, which keeps its checks
  (`Exit` and `Reaped` nil, no `Err`, `Status` or `Survivors`, the caller's reap reading exit status 1).
* The hook's vocabulary (S19) has no freeze or list step, so `TestEndAfterReleaseWaitsLeaderOnly` reads those through the
  `jobSys` seam and the terminate through the hook's `job`; `TestJobFreezeRefusesLateChild` reads the snapshot through
  the seam's `snapped`.
* `CHANGELOG.md`: `v1.39.0` was tagged with its entries still under `Unreleased`; they now sit under
  `## v1.39.0 — 2026-12-22` with the release-notes link, as `RELEASING.md` asks, and `Unreleased` holds P5's two entries.
* `TestSubreaperReapsAdoptedDuringTree/zmain_adopted`: PL-L37e was not caught on its first run (the break also stops the
  reap of the adopted `sleep`, whose `t.Fatalf` [U85] ended the subtest before L37's check). That check is now
  `t.Errorf`, so both rows' checks run; caught on the re-run.

**Rows red to green.** Red is each row's plants, which restore the behaviour as built (PL-L37a, PL-L39a, PL-L39b,
PL-L41a) or break one decided part; green is the same test on the tree.

| Row | Tests (green on its host) |
| :--- | :--- |
| L37 | `TestProcessEndedRule` (15 cases), `FuzzReadStat` (15 seeds), `TestLadderZombieLeaderWithThreadsIsLive_0087`, `TestEndGroupZombieLeaderWithThreadsIsLive`, `TestPerMemberSignalsZombieLeaderWithThreads`, `TestSubreaperReapsAdoptedDuringTree/zmain_adopted` |
| L38 | `TestJobEndWaitsForMembers_0087`, `TestJobFreezeRefusesLateChild`, `TestWindowsMemberSurvivorNamed`, `TestJobEndWaitsBeyond64`; U4's and R92''s tests green |
| L39 | `TestProcessEndedRule`'s six L39 cases, `TestLadderUnreadableMemberFailsSafe` |
| L40 | `TestJobPidListGrows`, `TestJobEnumerationFailsSafe`, `TestJobMemberNoHandleNamed` |
| L41 | `TestAttachEndWaitsForMembers`, `TestEndAfterReleaseWaitsLeaderOnly`; `TestEndAfterReleaseReaps` (X4b) green |

**Step 4, the plants** (go-shared `scripts/plant.py`, each a command plant running only its catching test on its own
scratch clone):

| Host | Plants | Result |
| :--- | :--- | :--- |
| the Linux machine, `run-on-host --host <linux> --no-wsl --with-git` | PL-L37a to PL-L37e, PL-L39a, PL-L39b | run 1: 6 of 7 (PL-L37e not caught, above); run 2, after the test fix: `plants: 7 run, 7 caught, 0 not caught` |
| the Windows laptop, `run-on-host --host <windows> --with-git` | PL-L38a to PL-L38d, PL-L40a to PL-L40c, PL-L41a, PL-L41b, and PL-L38a against `TestJobEndWaitsBeyond64` (evidence, not counted) | run 1: `plants: 10 run, 10 caught, 0 not caught`; run 2, on the tree after the lint fix (a rename and two comments, no behaviour): `plants: 10 run, 9 caught, 1 not caught`, PL-L38a "nothing failed" at `-count=50` |

**PL-L38a is not caught reliably by its test (stop).** Run 1 caught it, "[L38] a member's pipe is open once End
returned"; run 2 did not, 50 of 50 passing, as gobble-cli's P1b found for its PL97a. Its break, a wait for the job's
`ActiveProcesses` to read 0, is caught every time by `TestJobEndWaitsBeyond64` ("[L38] End returned without waiting on
the 70th member", runs 1 and 2). The other fifteen plants are caught on every run; 15 of 16 as the PLAN names them. First failing lines: PL-L37a "[L37] want the grace, SIGKILL, then the
reap"; PL-L37b and PL-L37d "[L37] listed true, want false"; PL-L37c "[L37] … not signalled after its re-check"; PL-L37e
"[L37] the adopted zmain helper … still holds the tool's output"; PL-L39a and PL-L39b "[L39] listed false, want true";
PL-L38b "[L38] a start after the snapshot said \"started …\", want \"refused 1816\""; PL-L38c "[L38] End returned without
waiting on the 70th member"; PL-L38d "[L38] the member … still running is not named"; PL-L40a "[L40] member 165 was not
listed (64 listed)"; PL-L40b "[L40] End returned before WaitDelay after a failed freezing"; PL-L40c "[L40] the member
whose opening was denied is not named alone in NoHandle"; PL-L41a "[L41] a member's pipe is open once an Attach tree's End
returned"; PL-L41b "[L41] End after Release took the step \"freeze\" first".

~~*Open, for the owner (2026-12-23).*~~ *Ruled 2026-12-23, the owner: "Catch it with the 64-handle test (Recommended)". This ruling takes option (1) below: PL-L38a's catch moves to `TestJobEndWaitsBeyond64`, with the honest note that its plant's real `QueryInformationJobObject` call fails at once on fake handle 1, so `End` never waits on any handle ("waited []"): a valid catch of the bug class, not behavioural proof. `TestJobEndWaitsForMembers_0087 -count=50` stays the real-process guard. Options (2) and (3) are not part of this ruling.* PL-L38a's catch, as gobble-cli's PL97a was put (gobble-cli
`0087-PLAN-identify-and-clean-up-stuck-and-orphaned-tool-runs-with-a-registry-and-supervisors.md`, where the owner ruled
**"Catch it with the 64-handle test (Recommended)"** for the same break): (1, recommended) re-home PL-L38a's catch to
`TestJobEndWaitsBeyond64`, which fails under it on every run through the wait seam, and keep
`TestJobEndWaitsForMembers_0087 -count=50` as the real-process guard: a dated note on L38's plant cell in the MADR and on
PL-L38a's row above, no code, no new run. (2) Add to `TestJobEndWaitsForMembers_0087` a check, through the `jobSys`
seam, that every snapshot handle was waited on before `End` returned: one test change, a note on L38's test cell, and a
Windows plant run. (3) Probe a slower member teardown on the Windows laptop until the pipe stays open under PL-L38a:
cost unknown, outcome uncertain. Doing nothing leaves P5's exit criterion unmet (a plant its named test does not catch),
so the tag waits.

**Step 5, the gates.**

| Gate | Host | Exit |
| :--- | :--- | :--- |
| `make api` against `v1.39.0`: "0 incompatible, 0 compatible"; "reported packages unstable, remote, proctree: 0 incompatible, not gated" | this macOS machine; the Linux machine (CI step); this macOS machine again on the tree after the lint fix (resumed pass) | 0, 0, 0 (the same two lines) |
| `go doc -short` and `go doc -all`'s declarations of `./proctree` equal `v1.39.0`'s under `linux`, `darwin`, `freebsd`, `windows`, `js`, `wasip1` (a scratch check, seen to fail 12 of 12 against `v1.38.0`) | this macOS machine | 0 |
| ci.yml's Linux job: go line, `go mod download`, `make api`, `go test -shuffle=on ./...` (both modules), `go build ./example/...`, `-race` (both modules), `GOEXPERIMENT=nojsonv2`, `govulncheck` (both), `go vet` (both), `gofmt -l`, `go mod tidy -diff` (both), `make markdownlint`, actionlint, `make check-records`, `make disclosure-check` | the Linux machine | 0 each |
| `make lint` | the Linux machine | run 1: 2 (`GOOS=windows`: two unused `//nolint:gosec` and revive's confusing-naming on `end`), fixed (the two directives removed, `end` renamed `runEnd`); run 2: 0, `0 issues.` for each of the four runs |
| `make check-tools` | the Linux machine; this macOS machine | in run-on-host's work root: 2, twice (`test_schema_version_guard` timed out at 300 s; the cause below, not P5's); on a fresh clone of the tree, as ci.yml's checkout has it: 0, `Ran 93 tests … OK`, `Ran 65 tests … OK`, `check-ci-filters: 0 problem(s)`; this macOS machine: 0 |
| ci.yml's macOS job: `go mod download`, `go test -shuffle=on ./...` (both modules), `go build ./example/...` | this macOS machine, `run-heavy` | 0 each |
| ci.yml's Windows job: the same and `-race` (both modules) | the Windows laptop | run 1 and run 2 (the tree after the lint fix): 0 each |
| `golangci-lint` v2.15.0 over `./proctree/...` for `darwin`, `linux`, `windows` | this macOS machine | 0, 0, 0 |
| `make check-records`, `make markdownlint`, actionlint, `make disclosure-check` | this macOS machine | 0 each |

**`test_schema_version_guard`'s timeout on the Linux machine is the work root's file times, not P5** (resumed pass,
2026-12-23, after a usage stop). Its command, `make -n -B release ACP_VERSION= VERSION=9.9.9`, ran release's sub-makes'
recipes there rather than printing them; a plain two-level makefile does pass `-n` down on that host, so why release's
do not is not isolated. Which recipes run then depends on file times. run-on-host's rsync keeps this machine's times,
under which `README.md` is newer than `schema/version`, so `version`'s recipe (the generator, `gofmt -w`) and then
`make test`, the whole suite, ran past the 300 s timeout. A fresh checkout's times put `README.md` first, its recipe
fails at once on "mdsh not found", and the test reads only the printed lines. Evidence, each under a 90 s timeout: HEAD's
bytes with the work root's times, timed out (`go test` output in the log); HEAD's bytes with fresh times, exit 2 in
0.3 s; the tree's bytes with this macOS machine's GNU make 4.4.1, 0.8 s, and the test `ok` on HEAD's and the tree's
bytes. ci.yml's `make check-tools` on a fresh clone of the tree: 0 (above). A follow-up, outside P5's rows: the guard
test can run the generator, `gofmt -w` and the suite in the tree it runs in.

**The race repeats** (`GOMAXPROCS=2 -race -count=50`): the Linux machine, the seven Linux tests above with
`TestLinuxGroupSignalRefusedFallback_0087`, 50 `--- PASS` each, `ok`, no `DATA RACE`; this macOS machine, the Unix ladder
and `EndGroup` tests over the shared `tree_unix.go` (`ok … 164.807s`); the Windows laptop, the thirteen Windows tests of
L38, L40, L41, R92', X4b and U4, `TestJobEndWaitsForMembers_0087` among them, 50 `--- PASS` each, `ok … 90.673s`, no
`DATA RACE`.

**Step 6, the consumer run** (X20's form: a scratch copy of this tree and a scratch clone of gobble-cli at `cfabac2`, `go
mod edit -replace github.com/maccavelli/acp-go-sdk2=../acp-go-sdk2`, `GOWORK=off`, no `go.work`): `go test -race
-count=1 ./internal/proctree/... ./mcpclient/... ./tool/builtin/...`, exit 0 on this macOS machine (`ok` ×3, `run-heavy`)
and on the Linux machine (`ok` ×3, `run-on-host --no-wsl --race`). gobble-cli's tree was not touched.

**Not done (the owner's).** Staging, the commit, the push, reading CI, and the tag `v1.39.1` with P4 step 7's m11 sha check.
P4's three-host `-race` run before the push is the coordinator's. The PLAN stays `in-progress`. P5's exit waits on the
owner's ruling on PL-L38a (above); every other plant is caught on its host.

**Follow-ups, outside P5's rows:** `Report.String`'s `NoHandle` text says "no pidfd could be opened", which is wrong on
Windows; `Attach`'s handle on its leader is held until `End` runs, so an `Attach` tree that is released and never ended
keeps one handle.
