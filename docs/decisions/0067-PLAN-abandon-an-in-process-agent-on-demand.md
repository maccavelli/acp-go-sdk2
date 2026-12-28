---
status: complete
date: 2026-12-28
associated-madr: "0067-MADR-abandon-an-in-process-agent-on-demand.md"
---

# Implement 0067: let a caller end agentproc's abandonment grace on demand

Associated MADR: [0067-MADR-abandon-an-in-process-agent-on-demand.md](0067-MADR-abandon-an-in-process-agent-on-demand.md)

*(Status: `proposed`. The MADR is `accepted` (2026-12-27, no row open; A13, A20 and the A3 and A9 changes ruled that day).
Phase 0 starts only when the owner approves this PLAN with `proceed`, `execute the plan` or `do phase N`. The tag in Phase 3
needs the owner's word in that turn.)*

*(2026-12-27: the owner approved this PLAN: "0067 in acp-go-sdk2 approved", then "build 0067 P0-P2". Status `in-progress` from
Phase 0, pass 1, the same day.)*

## Goal

Add `(*agentproc.Process).Abandon()`, seam S5 of gobble-cli's `0095-MADR-wall-clock-free-tests.md` (rows R19, R30), with a
clock-free test for every decided row of the MADR's state table, and release it as `v1.40.0`, so gobble's 0095 P4 step 12 can
bump its pin and drop the last elapsed-time check in `acpclient/close_test.go`.

## Scope

In scope:

* `agentproc/agentproc.go`: the `Process` fields `abandonNow chan struct{}` and `abandonOnce sync.Once`, made in `Command.Start`
  beside `hurry` (`:242`); the method `Abandon`; the doc comments of `Kill` (`:651-661`) and `Process` where they speak of the
  abandonment's grace.
* `agentproc/inprocess.go`: `abandonNow` made in `InProcess.Start` (`:89`) and handed to `inProcessAgent` (`:85-88`);
  `awaitEnd`'s second `select` (`:162-167`) gains the case; the doc comments of `InProcess` (`:35-36`) and `ErrAbandoned`
  (`:12-16`).
* A new test file, `agentproc/abandonnow_test.go`, holding every new test the MADR names.
* Docs in the same phase (the fleet ruling "Docs kept current", 2026-11-14): `README.md`'s in-process paragraph (`:1048-1060`),
  `docs/architecture.md`'s `InProcess` paragraph (`:1264-1273`), `CHANGELOG.md`, and `tools/consumer.py` with its row in
  `tools/README.md` (the consumer check of the release names the new method).
* `tools/test_tools.py:706-707`, which pins `tools/consumer.py`'s "VERSION is v1.36.0 or later": moved to `v1.40.0` in step with
  the docstring (added 2026-12-27, Phase 1 pass 2's deviation 2).
* The release: `CHANGELOG.md`'s headings, the release-notes report, the release checks.
* `docs/README.md`: this pair's rows and the release notes' row.

Out of scope:

* Any existing test's body, grace or bound: A1, A9 and A14's existing tests are the pins and stay as they are. Converting
  `agentproc`'s `within`-bounded tests to clock-free ones is not S5's work.
* `remote`'s abandonment (A18), the generator and the schema (A15), gobble-cli's files (its 0095 P4 step 12 does that work).
* ~~Renaming the unexported `(*Process).abandon` (`agentproc.go:307-318`).~~ (Amended, Phase 1 pass 3, deviation 3: renamed `giveUp`.)

## Row-to-test map

One test per decided row; a test named for two rows asserts both. "Existing" tests are not edited.

| Row | Test | File | Kind |
| :--- | :--- | :--- | :--- |
| A1 | `TestInProcessAbandon`, `TestInProcessKill`, `TestInProcessKillAtOnce`, `TestWaitErrorSaysTheCauseOnce` | `agentproc/inprocess_test.go` | existing |
| A2, A8 | `TestAbandonEndsTheGrace` (cases: `Grace` `time.Hour`; `Grace` `time.Duration(math.MaxInt64)`) | `agentproc/abandonnow_test.go` | new |
| A3 | `TestAbandonDuringClose` (subtest `step1`; ~~`step2`, where `Serve` has seen `ErrTerminated` before `Abandon`~~, dropped 2026-12-27, the deviation of Phase 1, pass 2) | `agentproc/abandonnow_test.go` | new |
| A4 | `TestAbandonDuringKill` | `agentproc/abandonnow_test.go` | new |
| A5 | `TestAbandonAfterTheEnd` | `agentproc/abandonnow_test.go` | new |
| A6 | `TestAbandonRacingServeReturn` (50 rounds in the test) | `agentproc/abandonnow_test.go` | new |
| A7 | `TestAbandonGraceDefault` (cases: 0, -1) | `agentproc/abandonnow_test.go` | new |
| A9 | `TestInProcessKillAtOnce`; `TestCloseContextKeepsTheAbandonmentGrace` (after `Kill` and after `CloseContext` with a cancelled context, a white-box non-blocking receive on `p.abandonNow` fails if it is closed) | `inprocess_test.go`; `abandonnow_test.go` | existing; new |
| A10 | `TestAbandonWithCloseContext` | `agentproc/abandonnow_test.go` | new |
| A11 | `TestAbandonConcurrent` | `agentproc/abandonnow_test.go` | new |
| A12 | `TestAbandonAloneStopsNothing` | `agentproc/abandonnow_test.go` | new |
| A13 | `TestAbandonChildHurriesAsKill` (a `stubborn` child, `Grace` an hour, `Abandon`, `Close`: `ErrKilled`, no `ErrAbandoned`, no `ErrTerminated`) | `agentproc/abandonnow_test.go` | new |
| A20 | `TestAbandonThenConnectionEnds` (`Grace` an hour, a stuck `Serve`, `Abandon`, `conn.Close`: `ErrKilled` and `ErrAbandoned` at once) | `agentproc/abandonnow_test.go` | new |
| A14 | `TestTapDrainBoundedByGrace`, `TestOutputTapVerbatim` | `agentproc/tap_test.go` | existing |
| A15 | `TestGeneratedFilesUpToDate`; `git diff --name-only` lists no `*_gen.go`, nothing under `schema/` or `cmd/generate/` | `cmd/generate/main_test.go` | existing; gate |
| A16 | `make api`: 0 incompatible, 1 compatible, `(*Process).Abandon` in `agentproc` | - | gate |
| A17 | the consumer probe (Phase 2) | scratch clone of gobble-cli | probe |

**Rules for every new test.** No `within`, no `time.Since`, no `time.After` that decides an outcome, no sleep. Each test calls
the method under test directly and asserts on its error with `errors.Is`; a wait for the code's own event is a channel the
test's `Serve` closes. Every `Grace` is `time.Hour` (or A8's maximum) unless the row is about the grace's value (A7), so a broken
seam hangs. The hang guard is `go test -timeout`, set explicitly in every gate command. Each stuck `Serve` is released in
`t.Cleanup`, registered after `startInProcess`'s, as `TestInProcessAbandon` does (`inprocess_test.go:153-155`), so no goroutine
outlives the package's tests and `leak_test.go` stays green.

## Plants

Each plant is one product edit in a scratch copy through `python3 tools/plants.py <scratch>/0067/plants-0067.json`, never in
the tree. A hang plant sets `"timeout": "60s"` and wants `panic: test timed out`, and the dump must name the test. Plants run on
this Mac through `run-heavy` (one heavy run).

| Plant | The edit | Caught by | Want |
| :--- | :--- | :--- | :--- |
| PL-A2 | `awaitEnd` has no `abandonNow` case | `TestAbandonEndsTheGrace`, `TestAbandonDuringClose`, `TestAbandonDuringKill`, `TestAbandonWithCloseContext` | `panic: test timed out` naming each |
| PL-A3 | `Abandon` closes `abandonNow` and does not call `hurryUp` | `TestAbandonDuringClose`, `TestAbandonEndsTheGrace` | `panic: test timed out` (step 1 waits the hour) |
| PL-A5 | `Abandon` writes `ErrAbandoned` into the agent's result itself, over a returned `Serve`'s | `TestAbandonAfterTheEnd` | the test's message naming `Serve`'s error |
| PL-A6 | as PL-A2, run against `TestAbandonRacingServeReturn` | `TestAbandonRacingServeReturn` | `panic: test timed out` or its contract message |
| PL-A6b | `awaitEnd`'s inner select (the re-read of `returned`) is replaced by `g.result = ErrAbandoned` | `TestAwaitEndKeepsAReturnedServesError` | its message wanting `Serve`'s own error (a 200-round white-box test; no clock) |
| PL-A7 | a zero or negative `Grace` resolves to 0 instead of `defaultGrace` | `TestAbandonGraceDefault` | its message naming the resolved grace |
| PL-A9 | `hurryUp` closes `abandonNow` too | `TestCloseContextKeepsTheAbandonmentGrace` (its white-box receive, deterministic), `TestInProcessKillAtOnce` (may pass by chance) | the receive's message that `abandonNow` is closed, in every run; one run suffices, no repeat rule |
| PL-A11 | `abandonNow` closed without `abandonOnce` | `TestAbandonConcurrent` | `close of closed channel` |
| PL-A12 | `Abandon` runs `p.closeOnce.Do(p.stop)` | `TestAbandonAloneStopsNothing` | its message naming `ErrKilled` |
| ~~PL-A3b~~ | ~~`awaitEnd` or `stop` ignores an `Abandon` made after `ErrTerminated` (`Abandon` skips `hurryUp`)~~ | ~~`TestAbandonDuringClose/step2`~~ | dropped 2026-12-27 with `step2` (Phase 1, pass 2's deviation); PL-A3 is the same edit, caught by `step1` |
| PL-A13 | `Abandon` on a child does not hurry | `TestAbandonChildHurriesAsKill` | `panic: test timed out` |
| PL-A20 | `monitor`'s `stop` after an `Abandon` is not hurried (the grace waited) | `TestAbandonThenConnectionEnds` | `panic: test timed out` naming it |
| PL-A17 | `Abandon` is an empty method | gobble's rewritten `TestCloseAbandonsAStuckAgent` in the probe | `panic: test timed out` naming it |

## Gates

Light gates run on this Mac. Heavy runs go through the host queue: `run-on-host` lets `pick-host` choose one free host for a
phase gate; `run-heavy` keeps the darwin-run steps on this Mac. One heavy run per host at a time; never WSL.

* **G1, records:** `make check-records`, `make markdownlint`, `make disclosure-check`.
* **G2, pre-add:** `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --no-wsl --race -- make pre-add-check
  FILES="agentproc/agentproc.go agentproc/inprocess.go agentproc/abandonnow_test.go README.md docs/architecture.md CHANGELOG.md
  tools/consumer.py tools/README.md"` (it runs `gofmt`, `golangci-lint`
  for the host and Windows, `go vet`, `go test -race -shuffle=on` over both modules, `go mod tidy -diff` and `govulncheck`).
* **G3, the changed package:** `run-on-host --need any --no-wsl -- go test -count=1 -timeout 900s ./agentproc/`.
* **G4, the repeat-race rule:** `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- env GOMAXPROCS=2 go test -race
  -count=50 -timeout 1800s -run '^(TestAbandon|TestCloseContextKeepsTheAbandonmentGrace)' ./agentproc/` on this Mac before the
  phase commit; the Linux run of the same command is in Phase 3's pre-push run.
* **G5, plants:** `run-heavy -- python3 tools/plants.py <scratch>/0067/plants-0067.json`; every plant caught as the table says.
* **G6, API:** `make api` (needs the tags): 0 incompatible, exactly 1 compatible.
* **G7, tools:** `make check-tools` and `python3 tools/consumer_probe.py`, for the `tools/consumer.py` change.
* **G8, generated code:** `git diff --name-only` lists no `*_gen.go` and nothing under `schema/` or `cmd/generate/`.

A phase passes on: no blocker, every decided row's test passing, every plant caught.

## Implementation Steps

### Phase 0. Re-ground (read-only)

1. `git status --porcelain` is empty, or holds only files this PLAN does not touch; `git describe --tags` is `v1.39.1` or
   `v1.39.1-N-g...`; `git tag --sort=-v:refname --list 'v1.*'` shows `v1.39.1` newest. If a newer tag exists, the release
   version is re-derived from `make api` against it and this PLAN is amended.
2. Re-read every line the MADR cites at HEAD: `agentproc/agentproc.go` `:104-105`, `:214-217`, `:235-242`, `:307-318`, `:398-404`,
   `:579-598`, `:630-679`, `:704-737`; `agentproc/inprocess.go` `:12-16`, `:35-36`, `:78-89`, `:139-168`;
   `agentproc/inprocess_test.go` `:144-189`; `agentproc/closecontext_test.go:222`. A moved line is corrected in the MADR by a
   dated note; a changed behaviour stops the phase for the owner.
3. In gobble-cli, read-only: `go.mod` still requires `v1.38.0` or `v1.39.x`; `acpclient/conn.go:154` and `:203` and
   `acpclient/close_test.go:86-108` as the MADR quotes them. A change there is reported to the coordinator, not fixed here.
4. `CHANGELOG.md`: `## Unreleased` holds `v1.39.1`'s two entries (the tag came before its heading, as `v1.39.0`'s did; 0064-PLAN's
   P5 entry). Phase 1 moves them under `## v1.39.1 — 2026-12-23`, the tag's date, with the link to
   [0066-REPORT-release-notes-v1-39-1.md](../reports/0066-REPORT-release-notes-v1-39-1.md), as 0064's P5 did for `v1.39.0`.
5. Confirm A13 and A20 are decided rows of the MADR, with this PLAN's map and plants for them (the rulings of 2026-12-27).

Exit: every cited line confirmed or corrected by a dated note; no behaviour changed since `a315363`.

### Phase 1. The seam, its tests and its docs

1. `agentproc/agentproc.go`: add `abandonNow chan struct{}` and `abandonOnce sync.Once` to `Process`, beside `hurry`, each
   with a comment; make `abandonNow` where `Command.Start` makes `hurry` (`:242`). Add:

   ```go
   // Abandon gives up waiting on the agent ... (doc as the MADR's "What Abandon does")
   func (p *Process) Abandon() {
       p.abandonOnce.Do(func() { close(p.abandonNow) })
       p.hurryUp()
   }
   ```

   The doc comment says: the steps of `Close` and `Kill`, in progress or to come, wait no more, as under `Kill`; an
   `InProcess` agent's `Serve` that has not returned once killed is abandoned at once, `ErrAbandoned`; a `Serve` that has
   already returned keeps its error; `Abandon` starts no stop and returns nothing, and `Close`, `Kill` or their `Context` forms
   stop the agent (a connection's end after `Abandon` kills at once, A20); for a child it is `Kill`'s hurry alone (A13); it is
   not `Start`'s internal give-up.
2. `agentproc/inprocess.go`: make `abandonNow` in `InProcess.Start` and pass the same channel to `inProcessAgent` (a field
   `abandonNow <-chan struct{}`). In `awaitEnd`'s second `select`, add:

   ```go
   case <-g.abandonNow:
       select {
       case <-g.returned:
           g.result = g.err
       default:
           g.result = ErrAbandoned
       }
   ```

   The first `select` (`:154-159`) is unchanged: before the kill, `Abandon` ends nothing (A12).
3. Doc comments: `InProcess`'s last step (`:35-36`: "the abandonment's grace excepted, which only Abandon cuts short"),
   `Kill`'s (`:659-661`), `ErrAbandoned`'s (`:12-16`).
4. `agentproc/abandonnow_test.go`: the new tests of the map, under the rules above, including A13's, A20's, ~~A3's `step2`~~ (dropped,
   pass 2's deviation) and A9's white-box receives on `abandonNow` (the file is `package agentproc`).
5. Docs: `README.md`'s in-process paragraph gains one sentence on `Abandon`; `docs/architecture.md`'s `InProcess` paragraph
   says what `abandonNow` does in `awaitEnd`; `CHANGELOG.md` per Phase 0 step 4, then under `## Unreleased` an "**Added**,
   `agentproc`: `Process.Abandon` ..." entry linking this pair's MADR from the changelog (its path from there is
   `docs/decisions/0067-MADR-abandon-an-in-process-agent-on-demand.md`), citing rows A1 to A17, and ending "`make api` against
   `v1.39.1`: 0 incompatible, 1 compatible."
6. `tools/consumer.py`: its program also starts an `InProcess` agent whose `Serve` ignores every step, under a `Grace` of an
   hour, calls `Abandon`, then `Close`, and checks `errors.Is(err, agentproc.ErrAbandoned)`; its row in `tools/README.md` names
   `Process.Abandon` and raises the "or later" version to `v1.40.0`.
7. Gates G1, G2, G3, G4, G5, G6, G7, G8. Record each command, its host, its exit code and its log path in the execution record.
8. Stage by path from `git status --porcelain`; the coordinator commits with the owner's word.

Exit: no blocker; every decided row's test passing; every plant of the table caught; `make api` 0 incompatible, 1 compatible.

### Phase 2. The consumer probe (scratch only)

1. Clone gobble-cli into a scratch directory at its `HEAD`; add `replace github.com/maccavelli/acp-go-sdk2 => <this tree>` to the
   clone's `go.mod`. Nothing is written to gobble-cli's own tree.
2. In the clone, add the test-only hook to `acpclient/export_test.go` and rewrite `TestCloseAbandonsAStuckAgent` as the MADR's
   "How gobble uses it" says: `closeTimeout` an hour, the hook, `Close`, `errors.Is(err, agentproc.ErrAbandoned)`, no elapsed
   check.
3. `go test -count=1 -timeout 120s -run '^TestCloseAbandonsAStuckAgent$' ./acpclient/` in the clone passes; with PL-A17 applied
   to a scratch copy of this tree and the `replace` pointed at it, the same command fails with `panic: test timed out` naming the
   test.
4. Record both outputs. The clone's diff goes to the coordinator as input to gobble's 0095 P4 step 12, and the scratch clone is
   removed.

Exit: A17 confirmed both ways.

### Phase 3. Release `v1.40.0`

1. **Pre-push host run** (the fleet ruling of 2026-12-20: once, over everything outgoing): the module's race suite on this Mac
   through `run-heavy`, on the Linux machine through `run-on-host --need linux --no-wsl --race`, and on the native Windows laptop
   through `run-on-host --need windows`, each `go test -race -shuffle=on -timeout 3600s ./...` in both modules; G4's command on
   the Linux machine. Every result recorded with its host.
2. The release notes: `docs/reports/NNNN-REPORT-release-notes-v1-40-0.md`, its number from
   `python3 scripts/check_records.py --next` when written, with its row in `docs/README.md`: the addition, the default unchanged,
   `make api`'s output on the release commit against `v1.39.1` quoted, no wire change, and its "Release text" section.
3. `CHANGELOG.md`: `## Unreleased` becomes `## v1.40.0 — <the release commit's date>` with the release notes' link
   (`RELEASING.md`, "Release notes and the API").
4. `make api` on the release commit exits 0 with 0 incompatible and 1 compatible; `make push-guard` over the outgoing commits.
5. The owner pushes. `python3 tools/watch_ci.py <REV>` exits 0, with the macOS jobs run and passed. If a macOS job has no
   runner, it is re-run, staggered, and the tag waits.
6. **The tag is the owner's word, in that turn:** `git tag -a v1.40.0 -m v1.40.0`, pushed by the owner.
7. After the tag: `python3 tools/release_body.py v1.40.0 <REV>`, the GitHub release from that body,
   `python3 tools/publication.py v1.40.0 <REV> <BODY>` and `python3 tools/consumer.py v1.40.0`, each exit 0.
8. Tell the coordinator that `v1.40.0` is published, for gobble's 0095 P4 step 12, with Phase 2's probe diff.

Exit: `v1.40.0` published; every release check exits 0.

## Verification

* Every decided row of the MADR has its test passing, as the map lists, and A1, A9 and A14's existing tests unchanged.
* Every plant caught as its row says, PL-A9 by its white-box receive in one run.
* G4 green on this Mac before the phase commit and on the Linux machine before the push.
* `make api`: 0 incompatible, 1 compatible, at Phase 1 and on the release commit.
* Phase 2's probe: the rewritten gobble test passing, and hanging under PL-A17.

## Rollout and Rollback

* **Before the tag:** revert the phase commit(s); nothing is published, and gobble still requires its older version.
* **After the tag:** a published version is never moved or deleted. A defect in `Abandon` is fixed forward in `v1.40.1`. If the
  method itself must go, that is an incompatible change, which needs its own record and a listed break in
  `scripts/api_breaks.json` (0059-MADR D11) or a retraction by a record, as
  [0020-MADR-retract-accidental-v1-tag.md](0020-MADR-retract-accidental-v1-tag.md) did. A program that never calls `Abandon` is
  unaffected either way (A1).
* **gobble:** its pin bump is its own commit (0095 P4 step 12); reverting it restores its `v1.38.0` requirement and the old
  elapsed-time test.

## Execution record

### Phase 0, pass 1 (2026-12-27)

Read-only re-ground at `6ecb823` (`git describe --tags`: `v1.39.1-1-g6ecb823`), by a mainstream-tier agent. No stop.

1. **Tree and tags:** `git status --porcelain` empty at the start; newest `v1.*` tag `v1.39.1` (dated 2026-12-23); the only commit
   since `a315363` is `6ecb823`, the 0067 records. `git diff --name-only a315363 HEAD -- agentproc` lists nothing: no behaviour
   changed.
2. **Citations, all confirmed at HEAD, none moved:** `agentproc.go` `:104-105`, `:214-217`, `:235-242` (`hurry` made at `:242`),
   `:307-318`, `:398-404` (watcher's `select` on `conn.Done()`, `hurry`, the timer), `:410-416` (`monitor`), `:579-598`,
   `:630-679`, `:704-737`; `inprocess.go` `:12-16`, `:35-36`, `:78-89`, `:139-168` (`awaitEnd`'s two `select`s at `:154-159` and
   `:162-167`); `inprocess_test.go` `:144-189` (cleanup order at `:153-155`); `closecontext_test.go:222`
   (`TestCloseContextHurriesTheSteps`, a child); `child_test.go:51` (`stubborn`); `cmd/generate/main_test.go:46`
   (`TestGeneratedFilesUpToDate`).
3. **gobble-cli (read-only, `2f61aa9`):** `go.mod:15` requires `v1.38.0`; `acpclient/conn.go:154` builds the `InProcess` with
   `Grace: closeTimeout / 2`; `close_test.go:86-108` and its `:105` check as quoted; `export_test.go:9` `SetCloseTimeout` exists.
   One note, added to the MADR's More Information: the `closeTimeout` context is made at `conn.go:203`, and `CloseContext` is
   called at `:205`.
4. **API and toolchain premises (Go 1.27.5, `go.mod`):** a `select` with several ready cases picks one at random (Go spec), so
   the nested non-blocking re-read of `returned` in Phase 1's `awaitEnd` case is what A6 needs and `awaitEnd` cannot rely on case
   order; `testing/synctest` is not used by the design or the tests; `sync.OnceFunc` and `t.Context()` (used by the existing
   tests) exist. In the source: `hurryUp` is a `sync.Once` over `hurry` (`:679`); `exitedWithin` returns false at once on
   `hurry` (`:732`), `stop` skips SIGTERM when `hurried()` (`:710`) and kills; `kill` closes `killed` (`inprocess.go:143`), which
   moves `awaitEnd` to the second `select`; `monitor` runs `closeOnce.Do(p.stop)` on `conn.Done()` (`:414`), which A20 relies
   on; `ClientSideConnection.Close` exists (`client_gen.go:66`). For a child, `Abandon` is `hurryUp` alone (A13): `WaitDelay` is
   `grace/2` (`:238-240`), and the `stubborn` child dies to the kill, so `<-p.done` (`:713`) returns.
5. **Tests absent:** `agentproc/abandonnow_test.go` does not exist; no `TestAbandon*`, `TestCloseContextKeepsTheAbandonmentGrace`,
   `abandonNow`, `abandonOnce` or `Abandon` method exists anywhere in the module. The existing tests of A1, A9 and A14 named in
   the map exist (`TestInProcessAbandon`, `TestInProcessKill`, `TestInProcessKillAtOnce`, `TestWaitErrorSaysTheCauseOnce`,
   `TestTapDrainBoundedByGrace`, `TestOutputTapVerbatim`).
6. **Plant mechanism:** `tools/plants.py` exists; its spec keys (`name`, `edits` with `file`/`old`/`new`, `pkg`, `run`, `want`,
   optional `timeout`, `race`, `host`, `module`) cover every plant of the table; each `old` must occur once in its file, which
   Phase 1 checks when it writes `plants-0067.json`. `Makefile` has `check-records`, `markdownlint`, `disclosure-check`, `api`
   (`scripts/check_api.py`), `check-tools`, `pre-add-check` and `push-guard`; `tools/consumer.py`, `tools/consumer_probe.py`,
   `tools/watch_ci.py`, `tools/release_body.py` and `tools/publication.py` exist.
7. **Docs targets:** `CHANGELOG.md` `## Unreleased` holds `v1.39.1`'s two entries (`:5-19`), to move under
   `## v1.39.1 — 2026-12-23` in Phase 1 as step 4 says; `README.md:1048-1060` is the in-process paragraph; `docs/architecture.md`
   `:1264-1273` is the `InProcess` paragraph, which still names the old methods `wait` and `end` (now `awaitEnd` and `reap`):
   Phase 1 step 5's edit to that paragraph corrects them as it adds `abandonNow`. `tools/README.md:40` is the consumer row ("so
   `v1.36.0` or later"); `tools/consumer.py:243-263` start its `InProcess` agents.
8. **Row coverage:** A13 and A20 are decided rows with a test in the map and a plant (PL-A13, PL-A20); the MADR has 20 rows, 18
   decided, 2 out of scope, none open.

Exit met: every cited line confirmed, one gobble-cli citation noted; no behaviour changed since `a315363`. Phase 1 awaits its own
word.

### Phase 1, pass 1 (2026-12-27)

On the owner's word "build 0067 P0-P2", at `6a28d7f`, by a strong-tier agent. **Stopped by the PLAN's stop rule** at step 4: the
`step2` subtest of A3 cannot be reached without a clock as the MADR words it. Nothing staged or committed.

1. **Built (uncommitted):** steps 1 to 3 as written. `agentproc/agentproc.go` gains `abandonNow` and `abandonOnce` beside `hurry`,
   `abandonNow` made in `Command.Start`, the method `Abandon` with its doc comment, and the doc of `hurry` and of `Kill`;
   `agentproc/inprocess.go` makes one `abandonNow` for the `Process` and its `inProcessAgent`, adds `awaitEnd`'s case with the
   re-read of `returned`, and amends the doc of `InProcess` and of `ErrAbandoned`. Step 4: `agentproc/abandonnow_test.go` holds
   every test of the map.
2. **Red:** the test file on an export of `6a28d7f` fails to compile (`p.Abandon undefined (type *Process has no field or method
   Abandon, but does have method abandon)`, and `p.abandonNow undefined`).
3. **Green, this Mac, `go test -count=1 -timeout 300s -v -run '^(TestAbandon|TestCloseContextKeepsTheAbandonmentGrace)'
   ./agentproc/`:** `TestAbandonEndsTheGrace`, `TestAbandonDuringKill`, `TestAbandonAfterTheEnd`, `TestAbandonRacingServeReturn`,
   `TestAbandonGraceDefault`, `TestCloseContextKeepsTheAbandonmentGrace`, `TestAbandonWithCloseContext`, `TestAbandonConcurrent`,
   `TestAbandonAloneStopsNothing`, `TestAbandonChildHurriesAsKill` and `TestAbandonThenConnectionEnds` pass;
   `TestAbandonDuringClose/step1` passes alone (`-run '^TestAbandonDuringClose$/^step1$'`, exit 0);
   **`TestAbandonDuringClose/step2` hangs to `-timeout`** (`panic: test timed out after 5m0s`; its `Serve` blocked at
   `<-ctx.Done()`, `abandonnow_test.go:129`; the test blocked at `<-sawTerm`, `:136`).
4. **Why (a record defect, not a code fault):** A3's `step2` (ruling 3) has `Serve` ignore its input, under a `Grace` of an hour,
   and calls `Abandon` only once `Serve` has seen `ErrTerminated`. `stop` sends SIGTERM's stand-in only after step 1's
   `exitedWithin(p.grace)` returns false (`agentproc.go:709-710` at `6a28d7f`), which happens on the agent's exit, on `hurry`, or
   when the grace's timer fires (`:729-736`). A `Serve` that ignores its input does not exit, and `hurry` makes `stop` skip
   `terminate` altogether (`!p.hurried()`, `:710`), so step 2 is reached only when one grace of real time has passed: with
   `Grace` an hour, never within a test. The ruling cannot hold together with the program rule that no wall-clock deadline
   decides a test.
5. **Not done in this pass:** the plants (G5), the docs (step 5), `tools/consumer.py` (step 6), the gates G1 to G8, and G4's
   repeat. They wait for the owner's ruling on A3's `step2`.

### Phase 1, pass 2 (2026-12-27)

On the owner's ruling on pass 1's stop, "Drop step 2 (Recommended)", at `6a28d7f` with pass 1's work in the tree, by a
strong-tier agent. Every gate ran on this macOS machine through `run-heavy` or as a light gate there. Nothing staged or
committed.

**Deviations (dated 2026-12-27):**

1. **A3's `step2` and PL-A3b dropped** (the owner's ruling). `TestAbandonDuringClose/step2` is removed from
   `agentproc/abandonnow_test.go`, and PL-A3b from the plant table; the map and step 4 are struck through, and the MADR's A3
   row and its ruling 4 say why: step 2 is reached only after one real grace, and step 1 already covers the `hurry` case of
   `exitedWithin` (`agentproc.go:732` at `6a28d7f`, `:764` in the tree) that step 2's wait uses. The test's doc comment says the
   same.
2. **`tools/test_tools.py` added to the phase's scope.** Its `test_consumer_checks_the_system_prompt` pins `tools/consumer.py`'s
   docstring at `:706-707` ("VERSION is v1.36.0 or later"). The minimal change: `:706` now wants "VERSION is v1.40.0 or later"
   and `:707` refuses "v1.36.0 or later". No other line of the file changes.
3. **Three lint directives**, after G2's first run failed (`make pre-add-check` status 2, both GOOS): `errorlint` at
   `abandonnow_test.go:168` and `:309`, whose `!=` is the identity the rows assert (A5: `Wait`'s same error; A11: every caller's
   same error), and `revive` `confusing-naming` at `agentproc.go:704`, `Abandon` beside the unexported `abandon`, which this
   PLAN's scope keeps. Each takes the repository's existing form: `//nolint:errorlint // the same error value is the row`, as
   `agentproc/watch_test.go:352` has it, and `//nolint:revive // confusing-naming: ...` citing the MADR, as the module's other
   `revive` directives do. No assertion changed. The MADR's Consequences note it.
4. **Gate hosts.** The pass ran every gate on this macOS machine (the brief's rule for this pass), where G2 and G3 name
   `run-on-host`: G2 ran `make pre-add-check` through `run-heavy`, G3 likewise. The `FILES` list of G2 also names
   `tools/test_tools.py` (deviation 2).
5. **The CHANGELOG entry cites A1 to A17 and A20**, where step 5 says A1 to A17: the entry states A20's outcome (a connection's
   end after `Abandon` kills at once), so it cites that row too.

**Built:**

1. Step 3's doc comments were in pass 1's work (`Kill`, `InProcess`, `ErrAbandoned`, `hurry`, `Abandon`); unchanged here
   but for the directive of deviation 3.
2. Step 5: `README.md`'s in-process paragraph gains the sentence on `Process.Abandon()`; `docs/architecture.md`'s `InProcess`
   paragraph names `awaitEnd` and `reap` where it said `wait` and `end`, and says what `abandonNow` does in `awaitEnd`, that
   `Abandon` runs `hurryUp`, and that `hurryUp` never closes `abandonNow`; `CHANGELOG.md` moves `v1.39.1`'s two entries under
   `## v1.39.1 — 2026-12-23` with the link to `0066-REPORT-release-notes-v1-39-1.md`, and `## Unreleased` holds the **Added**
   `Process.Abandon` entry, ending "`make api` against `v1.39.1`: 0 incompatible, 1 compatible."
3. Step 6: `tools/consumer.py`'s program starts an `InProcess` agent whose `Serve` ignores every step, under a `Grace` of an
   hour, calls `Abandon`, then `Close`, and prints `abandon` and `errors.Is(err, agentproc.ErrAbandoned)`; `WANT_RUN` gains
   `abandon true`; its docstring says so and "VERSION is v1.40.0 or later". `tools/README.md`'s consumer row names
   `Process.Abandon` and `v1.40.0`.

**Gates** (logs in the pass's scratch directory, `sdk2-0067/`):

* **G1:** `make check-records` exit 0; `make markdownlint` exit 0, "Linting: 62 files ... 0 issues" (the tool's globs leave
  MADR and PLAN files out); `make disclosure-check` exit 0, "923 tracked file(s), 0 finding(s)" (it reads tracked files, so
  the untracked `abandonnow_test.go` was read by eye: no host, account or path). `make check-records` re-run after this line:
  exit 0.
* **G2:** `run-heavy -- make pre-add-check FILES="<the nine files>"`. First run status 2 (`g2-preadd.log`: 2 `errorlint`, 1
  `revive`, on both GOOS); after deviation 3, second run status 0 (`g2-preadd-2.log`: "3 file(s) gofmt-clean; both modules
  linted, vetted and tested (-race -shuffle=on, uncached), tidy, govulncheck").
* **G3:** `run-heavy -- go test -count=1 -timeout 900s ./agentproc/`: exit 0, `ok ... agentproc 9.794s` (`g3-agentproc.log`).
* **G4:** `run-heavy -- env GOMAXPROCS=2 go test -race -count=50 -timeout 1800s -run
  '^(TestAbandon|TestCloseContextKeepsTheAbandonmentGrace)' ./agentproc/`: exit 0, `ok ... agentproc 3.170s`
  (`g4-race50.log`).
* **G5:** `run-heavy -- python3 tools/plants.py <scratch>/sdk2-0067/plants-0067.json`: exit 0, "10/10 as required"
  (`g5-plants.log`, `plants-out/plants.log`). The spec is written by `make_plants.py` beside it. How each was caught:
  * PL-A2 (`awaitEnd` without the `abandonNow` case): `panic: test timed out after 1m0s`, the dump naming
    `TestAbandonDuringClose/step1`, `TestAbandonDuringKill`, `TestAbandonEndsTheGrace/an_hour`, `/the_maximum` and
    `TestAbandonWithCloseContext`.
  * PL-A3 (`Abandon` without `hurryUp`): `panic: test timed out after 1m0s`, naming `TestAbandonDuringClose/step1` and both
    `TestAbandonEndsTheGrace` cases.
  * PL-A5 (`Abandon` writes `ErrAbandoned` over `Wait`'s result): `abandonnow_test.go:169: Close after Abandon = agentproc:
    in-process agent abandoned, want Serve's own error, serve's own error, as Wait returned before`.
  * PL-A6 (PL-A2's edit, against `TestAbandonRacingServeReturn`): `panic: test timed out after 1m0s`, naming
    `TestAbandonRacingServeReturn/round_1`, an odd round, whose `Serve` holds its return until `Done`; a hang to `-timeout`
    counts as caught, as the brief's note on PL-A6 says.
  * PL-A7 (zero or negative `Grace` resolves to 0): `abandonnow_test.go:220: Grace -1ns resolved to 0s (the agent's 0s),
    want the default, 5s`.
  * PL-A9 (`hurryUp` closes `abandonNow` too): `abandonnow_test.go:249: abandonNow is closed after CloseContext with no
    Abandon: ...`, the white-box receive, in one run.
  * PL-A11 (`close` without `abandonOnce`): `panic: close of closed channel` in `TestAbandonConcurrent`.
  * PL-A12 (`Abandon` runs `closeOnce.Do(p.stop)`): `abandonnow_test.go:333: Wait = agentproc: agent killed: agentproc:
    in-process agent abandoned, want Serve's own error with no sentinel joined`.
  * PL-A13 (a child's `Abandon` does not hurry): `panic: test timed out after 1m0s`, naming `TestAbandonChildHurriesAsKill`.
    The timed-out binary left its `stubborn` child running, orphaned (it ignores SIGTERM); the agent that ran the plant
    stopped that one process by its id afterwards.
  * PL-A20 (`monitor` replaces `hurry` with an open channel before its `stop`): `panic: test timed out after 1m0s`, naming
    `TestAbandonThenConnectionEnds`.
* **G6:** `make api`: exit 0; "compatible: agentproc: (*Process).Abandon: added", "against v1.39.1: 0 incompatible, 1
  compatible" (`g6-api.log`).
* **G7:** `make check-tools`: exit 0, "Ran 65 tests ... OK", `check-ci-filters: 0 problem(s)` (`g7-check-tools.log`);
  `python3 tools/consumer_probe.py`: exit 0, "as required" (`g7-consumer-probe.log`). The consumer change seen failing, on
  scratch copies (`consumer_plants.py`): CP-1, `awaitEnd`'s `Abandon` case recording `Serve`'s error instead of
  `ErrAbandoned`, made `consumer_probe.py --tree <copy>` exit 1 with "run: the program did not print consumer.WANT_RUN";
  CP-2, the docstring left at "v1.36.0 or later", made `test_consumer_checks_the_system_prompt` fail with
  `AssertionError: 'VERSION is v1.40.0 or later' not found in ...`.
* **G8:** `git status --porcelain` lists no `*_gen.go` and nothing under `schema/` or `cmd/generate/`.
* **Order:** G3, G4 and G5 ran before deviation 3's three comment-only directives; G2's second run, which tests both modules
  under `-race -shuffle=on`, ran on the final tree.

**Notes:** the Go build cache on this machine is at 10 to 11% free; `run-heavy`'s trim could not reach its target.

Exit: no blocker; every decided row's test passing (A1, A9, A14 and A15's existing tests unchanged, inside G2 and G3); every
plant of the table caught; `make api` 0 incompatible, 1 compatible. Phase 1 is ready for the coordinator to stage and commit
with the owner's word. Phase 2 has not started.

### Phase 1, pass 3 (2026-12-27)

On the owner's word "0067 Phase 1 pass 3 (Recommended)" and the rule "Follow the review (Recommended)", at `6a28d7f` with passes 1
and 2 in the tree, by a standard-tier agent, on the review's three findings. Every gate ran on this macOS machine through
`run-heavy`. Nothing staged or committed.

**Deviations (dated 2026-12-27):**

1. **Review finding 1 (important): the re-read in `awaitEnd` was untested.** Deleting the inner `case <-g.returned` of the
   `abandonNow` case passed every test. Added `TestAwaitEndKeepsAReturnedServesError` to `agentproc/abandonnow_test.go`: it
   builds an `inProcessAgent` with `returned`, `killed` and `abandonNow` closed, `grace` an hour and `err` `errServe`, calls
   `awaitEnd` 200 times and wants `errServe` and not `ErrAbandoned` each time. A build without the re-read passes a round with
   probability 3/4, so all 200 with about 1e-25; no clock decides. New plant PL-A6b (the inner select replaced by
   `g.result = ErrAbandoned`). The MADR's A6 row and Confirmation say so. The Confirmation's description of PL-A5 was correct
   and is unchanged.
2. **Review finding 2 (minor): `RELEASING.md` added to the phase's scope.** Its `consumer.py` bullet said "`vX.Y.Z` must be
   `v1.36.0` or later"; it now says `v1.40.0`, the floor `tools/consumer.py` states since pass 2. That line only. The G2 `FILES`
   list gains `RELEASING.md` (a Markdown file the checks do not lint; it is read by G1's markdownlint).
3. **"Follow the review": the unexported `abandon` is renamed `giveUp`** (declaration, its doc comment and its two callers in
   `Command.Start`; the `tp.abandon()` call further down `agentproc.go` is another type's method and is untouched). The
   `//nolint:revive` directive on `Abandon` is gone, and the MADR's Consequences note is struck through and amended. The two
   `//nolint:errorlint` identity checks (`abandonnow_test.go`, rows A5 and A11) stay: the review upheld them. The Scope's
   out-of-scope line for the rename is struck through.
**Built:** the test, the plant, the rename and the `RELEASING.md` line of deviations 1 to 3; the records of this pass.

**Gates** (logs `p3-*.log` in the pass's scratch directory):

* **G1:** `make check-records`, `make markdownlint`, `make disclosure-check`: exit 0 each (re-run after this entry, below).
* **G2:** `run-heavy -- make pre-add-check FILES="<the nine files of pass 2> RELEASING.md"`: exit 0, "both modules linted, vetted
  and tested (-race -shuffle=on, uncached), tidy, govulncheck".
* **G3:** `run-heavy -- go test -count=1 -timeout 900s ./agentproc/`: exit 0, `ok ... agentproc 10.579s`.
* **G4:** `GOMAXPROCS=2 go test -race -count=50 -timeout 1800s -run '^(TestAbandon|TestAwaitEnd|TestCloseContextKeepsTheAbandonmentGrace)'
  ./agentproc/`: exit 0, `ok ... agentproc 13.985s`. The Mac's heavy queue held seven jobs behind a two-hour run, so this one
  gate ran on the Windows laptop through `run-on-host --need any --no-wsl --race` (the 2026-12-20 widening: one free host, named
  here); a first attempt queued on this Mac was stopped before it started.
* **G5:** `run-heavy -- python3 tools/plants.py <scratch>/plants-0067.json`: exit 0, "11/11 as required". New: PL-A6b, which
  failed as `abandonnow_test.go:405: round 4: awaitEnd recorded agentproc: in-process agent abandoned, want Serve's own error,
  as Serve had returned before the abandonment was read`. The ten plants of pass 2 are caught as before (hangs naming their
  tests; PL-A5, PL-A7, PL-A9, PL-A12 by message; PL-A11 by `close of closed channel`).
* **G6:** `make api`: exit 0; "against v1.39.1: 0 incompatible, 1 compatible".
* **G7:** `make check-tools`: exit 0 ("OK", `check-ci-filters: 0 problem(s)`). `tools/consumer.py` is unchanged this pass, so
  the consumer probe is not re-run.
* **G8:** `git status --porcelain` lists no `*_gen.go` and nothing under `schema/` or `cmd/generate/`.

**Notes:** the white-box test needs no repeat rule beyond its own 200 rounds; the Go build cache on this machine is at 5% free and `run-heavy`'s trim could not reach its target.

Exit: no blocker; every decided row's test passing; all eleven plants caught; `make api` 0 incompatible, 1 compatible. Phase 1
is ready for the coordinator to stage and commit with the owner's word. Phase 2 has not started.

### Phase 2, pass 1 (2026-12-27)

On the owner's word "build 0067 P0-P2", at `6154582` (Phase 1 committed, review APPROVE), by a standard-tier agent. Nothing in
this tree changed but this entry and the README row; gobble-cli's own tree was not touched, and nothing was staged or committed.

1. **The clone:** gobble-cli at `0ccc5c5`, cloned into the pass's scratch directory (`sdk2-0067/p2/gobble`), with
   `replace github.com/maccavelli/acp-go-sdk2 => <this tree>` added to the clone's `go.mod` only. It builds with no `go.sum`
   change.
2. **The test, as written:** `acpclient/export_test.go` gains `AbandonAgent(c *Conn)`, calling `c.proc.Abandon()`, beside
   `SetCloseTimeout`. `TestCloseAbandonsAStuckAgent` (`acpclient/close_test.go`) calls `SetCloseTimeout(t, time.Hour)`, starts
   the stuck agent, calls `acpclient.AbandonAgent(c)`, calls `Close`, and asserts `errors.Is(err, agentproc.ErrAbandoned)`; the
   `time.Now()` and elapsed check are gone. No product file of the clone changed. The diff is `sdk2-0067/p2/gobble-p4-step12.diff`
   (39 lines), the input to gobble's 0095 P4 step 12.
3. **Pass (A17):** `go test -count=1 -timeout 120s -v -run '^TestCloseAbandonsAStuckAgent$' ./acpclient/` in the clone: exit 0,
   `--- PASS: TestCloseAbandonsAStuckAgent (0.00s)` (`p2/pass.log`). Light, single package, run on this macOS machine.
4. **Plant PL-A17:** a scratch copy of this tree (no `.git`) with `Abandon`'s body emptied, the clone's `replace` pointed at
   it, the same command with `-timeout 60s`: exit 1, `panic: test timed out after 1m0s`, the dump naming
   `TestCloseAbandonsAStuckAgent` (blocked in the test's `Close`) (`p2/plant.log`). The `replace` was then pointed back at this tree.
5. **Records of gobble's 0095 that do not match what the probe needed** (none blocks; for the coordinator):
   * R19 and P4 step 12.1 say the bound is "set to an hour" and the agent's grace is then an hour; in gobble `Grace` is
     `closeTimeout / 2` (`acpclient/conn.go:154`), so 30 minutes. `Abandon` ends it either way, and the test passes; the wording
     "Grace an hour" belongs to 0067's own tests, not gobble's.
   * The hook's name is not given ("a test-only function beside `SetCloseTimeout`"); the probe used `AbandonAgent(c *Conn)`.
   * The test's doc comment still says Close abandons "within its bound (0035-MADR D12)"; with no bound asserted it should say
     Close abandons the agent once told to. P4 step 12 does not list that edit.
   * Step 12.1's `go get ...@v1.40.0` cannot be tried before the tag; the probe used `replace`, and builds without a `go.sum` edit.

**Checks:** `make check-records`, `make markdownlint`, `make disclosure-check` (results in the hand-back).

Exit: A17 confirmed both ways. Phase 2 is complete; Phase 3 (the three-host run and the release) is separate, and its tag needs
the owner's word in that turn. The scratch clone remains at the path above until the coordinator has taken the diff.

### Phase 3, pass 1 (2026-12-27)

On the owner's word "Phase 3 and tag v1.40.0 when CI passes", at `2e9f7fa`, by a standard-tier agent, each run from a scratch
clone of that commit (`git clone --no-local`). Nothing was pushed or tagged.

1. **The pre-push host run**, `go test -race -shuffle=on -timeout 3600s ./...` in the root module and in `cmd/generate`:
   * Native Windows (a Windows laptop, `run-on-host --host`): exit 0, 19 packages `ok`.
   * macOS (this Mac, `run-heavy`): exit 0, 19 packages `ok`. The first attempt was refused with exit 75 (41.1 GiB free under
     a 46.3 GiB floor, nothing run); it was run again after the coordinator freed the disk.
   * Linux (the Linux host, `run-on-host --need linux --no-wsl --race`): exit 0, both modules `ok`, then G4's repeat
     (`GOMAXPROCS=2 go test -race -count=50 -run '^(TestAbandon|TestCloseContextKeepsTheAbandonmentGrace)' ./agentproc/`)
     `ok`. The job waited about 3 h in the host's queue.
2. **Release prep:** `CHANGELOG.md`'s `Unreleased` entry moved under `## v1.40.0 — 2026-12-27`;
   `0068-REPORT-release-notes-v1-40-0.md` and its `docs/README.md` row. `make api` against `v1.39.1`: exit 0, 0 incompatible,
   1 compatible. `make check-records`, `make markdownlint`, `make disclosure-check`: exit 0.

Exit: the three-host run is green. The owner's push, macOS CI and the tag (step 5 onward) remain.

### Release (2026-12-28)

1. **The owner's word (2026-12-27):** "Phase 3 and tag v1.40.0 when CI passes".
2. **CI on `05014f1`:** attempt 1 got no macOS runner (the macOS job was cancelled with 0 steps). Attempt 2 passed: macos-15,
   ubuntu-24.04 and windows-2025 all `success`, 17 steps each.
3. **API check:** `make api` against `v1.39.1`: 0 incompatible, 1 compatible (`(*Process).Abandon`).
4. **Tag and release:** annotated tag `v1.40.0` on `05014f1`, pushed. The GitHub release `v1.40.0` is the latest release; its
   body was generated by `tools/release_body.py` (idscan: 0 matches).
5. **Post-release checks:** `watch_ci.py` exit 0 (all tag jobs `success`); `publication.py` exit 0; `consumer.py v1.40.0`
   exit 0.

Exit: the release is published and verified. Phase 3 is complete; the plan is `complete`.
