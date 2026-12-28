---
status: accepted
date: 2026-12-27
decision-makers: the owner
consulted: "this repository at `a315363` (`v1.39.1`), `agentproc/agentproc.go`, `agentproc/inprocess.go` and their tests read in full where cited; gobble-cli at `2f61aa9` with its uncommitted amendments of `0095-MADR-wall-clock-free-tests.md` and `0095-PLAN-wall-clock-free-tests.md` (rows R19, R30, R35, R41; F4, F7, F12; P4 step 12; P0 pass 1 step 7); gobble-cli `acpclient/conn.go` and `acpclient/close_test.go` at `2f61aa9`; the coordinator's fleet rulings (no wall-clock deadline decides a test; generators are Go standard library)"
informed: "gobble-cli (0095 P4 step 12 bumps its pin to the release this record cuts), magic-cli-remote (a consumer of agentproc), the coordinator"
---

# Let a caller end agentproc's abandonment grace on demand, so a test of the abandon path waits on no clock

## Context and Problem Statement

gobble-cli's `0095-MADR-wall-clock-free-tests.md` (in gobble-cli `docs/decisions/`) removes every wall-clock deadline that
decides a gobble test. One site cannot be fixed in gobble: `acpclient/close_test.go:86-108`,
`TestCloseAbandonsAStuckAgent`, which asserts at `:105` that `Close` abandoned a stuck in-process agent within 2 s (0095 F4,
F12). The owner's ruling O4 on 0095's rows R19 and R30, verbatim: **"acp-go-sdk2 MADR + release"**. The bound becomes a seam,
S5, in this repository, under this record, then a release, then gobble bumps its pin (0095 P4 step 12). Until then that one
gobble site stays as it is, and the gobble `v0.14.0` re-tag waits for it (0095 R35).

### The wait

gobble starts its agent as `agentproc.InProcess{Serve: serve, Grace: closeTimeout / 2, ...}` (gobble `acpclient/conn.go:154`)
and closes it through `Process.CloseContext` under a context of `closeTimeout` (`conn.go:203`). The test sets `closeTimeout` to
200 ms (`close_test.go:87`), so the grace is 100 ms. `Close` then runs `Process.stop` (`agentproc/agentproc.go:704-720`):

1. The input is closed, and `exitedWithin(p.grace)` waits (`:709`, `:726-737`).
2. `terminate` cancels `Serve`'s context with `ErrTerminated`, and `exitedWithin` waits again (`:710`).
3. `kill` cancels it with `ErrKilled`, closes `Serve`'s pipes and closes `killed` (`agentproc/inprocess.go:139-145`), and
   `stop` waits on `done` (`agentproc.go:713`). `inProcessAgent.awaitEnd` (`inprocess.go:152-168`) then starts
   **`time.NewTimer(g.grace)` (`inprocess.go:160`)** and records `ErrAbandoned` when it fires before `Serve` returns
   (`:165-166`).

Steps 1 and 2 can already be cut short without a clock: `hurryUp` (`agentproc.go:679`), run by `Kill`, `KillContext` and the end of
`CloseContext`'s context (`:645`), makes `exitedWithin` return at once (`:732`) and skips SIGTERM (`:710`). The abandonment's
timer at `inprocess.go:160` cannot be cut short by anything. That is by contract: "Kill runs the steps without their waits, the
abandonment's grace excepted" (`inprocess.go:35-36`), and "For an InProcess agent, Kill waits up to the grace for Serve to return
before it abandons it" (`agentproc.go:659-661`). `TestInProcessKillAtOnce` (`agentproc/inprocess_test.go:179-189`) pins why: a
`Serve` that returns as soon as its pipes close, after a `Kill`, must report `ErrKilled` and not `ErrAbandoned`.

So the abandon path ends only when a real timer of one grace fires. A test of it either measures elapsed time against a bound,
as gobble's `:105` does, or sets the grace to an hour and hangs. 0095's technique T2 sets the bound to an hour so that only the
wrong path hangs; for the abandon path that needs an event that ends the abandonment's grace, and today there is none.

### Why gobble needs it

0095 R19: "The test then sets the bound to an hour and the abandon path returns when the stuck agent is dropped." gobble cannot
reach `awaitEnd`'s timer: `InProcess`, `inProcessAgent` and `Process` hold it unexported. 0095 F12 records that a `synctest`
bubble might hold it, "but only if the SDK's goroutines and pipes stay in the bubble, which is not proven", and O4 rules the
seam into this repository instead.

### What this repository's tests do today

`agentproc`'s tests bound their waits with `within` (`agentproc/agentproc_test.go:138`), which fails a test when the call
takes longer than its bound, at graces of `testGrace` (300 ms, `:20`), `exitGrace` and `slack` (3 s, `:24`, `:38`), as
[0057-MADR-agentproc-test-graces-on-a-loaded-runner.md](0057-MADR-agentproc-test-graces-on-a-loaded-runner.md) set them.
`TestInProcessAbandon` (`inprocess_test.go:144-174`) asserts that `Close` took at least three graces. This record does not
change those tests; it adds tests that wait on no clock (the state table).

## Decision Drivers

* **No wall-clock deadline decides a test** (the fleet ruling; 0095's program rule). The new seam must let a test reach the
  abandon path on an event, with `go test -timeout` as the only hang guard.
* **No API break.** `make api` must report 0 incompatible changes against `v1.39.1` (`RELEASING.md`, "Tag and Publish" step 1).
* **The smallest seam.** One exported name, no new type, no new field on `Command` or `InProcess`, and no product change in
  gobble: gobble's hook must fit in its `acpclient/export_test.go`.
* **The default is unchanged.** A program that never uses the seam behaves exactly as at `v1.39.1`, `Kill`'s and `Close`'s
  abandonment grace included.

## Considered Options

* O1. An exported method, `(*Process).Abandon()`: it hurries `Close`'s and `Kill`'s steps, as `Kill` does, and ends an
  `InProcess` agent's abandonment grace at once.
* O2. A field on `InProcess`, `Abandon <-chan struct{}`, whose close ends the abandonment's grace.
* O3. An injectable clock or timer, a `Clock` interface (or `NewTimer func(time.Duration) ...`) field on `Command` and
  `InProcess`, used by every grace wait.
* O4. A context-carried bound: a context value that makes the end of `CloseContext`'s or `KillContext`'s context also end the
  abandonment's grace.
* O5. An exported package-level test hook, such as `var AbandonNow func()` or `SetAbandonTimer`.
* O6. No SDK change: gobble runs `TestCloseAbandonsAStuckAgent` inside a `synctest` bubble.

## Decision Outcome

Chosen option: "O1, `(*Process).Abandon()`", because it is the one option that gives gobble's test an event to end the abandon
path with no clock, needs only gobble's `export_test.go` (which already reaches `Conn`'s unexported fields, as `SetCloseTimeout`
does at gobble `acpclient/export_test.go:9`), adds one compatible name, and changes nothing for a program that does not call it.

### What `Abandon` does

* `Abandon()` runs `hurryUp` (`agentproc.go:679`), so `Close`'s and `Kill`'s steps, in progress or to come, wait no more, send
  no SIGTERM, and kill; the watcher closes the connection at the agent's exit at once (`:402`). This is what `Kill` already does
  to the steps.
* It closes, once, a new channel of the `Process`, `abandonNow`. For an `InProcess` agent, `awaitEnd`'s second `select`
  (`inprocess.go:162-167`) gains a case on it: when it is closed, a `Serve` that has already returned keeps its error (a
  non-blocking re-read of `returned`), and otherwise `ErrAbandoned` is recorded at once, without waiting the grace.
* It starts no stop by itself and returns nothing. `Close`, `Kill`, `CloseContext` or `KillContext` stop the agent, and `Wait`
  returns the error, as now. The hurry it leaves behind (rows A12 and A20) means that a later end of the connection, which
  runs the same `stop`, kills at once (the 2026-12-27 rulings). It is safe for concurrent use and idempotent, like every `Process` method (`agentproc.go:104-105`).
* Its doc comment, `InProcess`'s (`inprocess.go:35-36`), `Kill`'s (`agentproc.go:659-661`) and `ErrAbandoned`'s
  (`inprocess.go:12-16`) say that `Abandon` is the one way to cut the abandonment's grace short.

### How gobble uses it (0095 P4 step 12, gobble's work, not this record's)

gobble's `acpclient/export_test.go` gains a test-only hook that calls `c.proc.Abandon()`. `TestCloseAbandonsAStuckAgent` sets
`closeTimeout` to an hour, calls the hook (that is R19's "the stuck agent is dropped"), calls `Close`, and asserts
`errors.Is(err, agentproc.ErrAbandoned)`, with no elapsed-time check. With `Abandon` ignored, steps 1 and 2 wait 30 minutes each
and the test hangs until `-timeout` names it, which is 0095's planted case for R19. gobble's product code does not change.

### State table

Each row is the condition, its status, the outcome, and the test that pins it (named for the PLAN). A test named "new" waits on
no clock: it calls the method under test directly, with `go test -timeout` as its hang guard, and sets `Grace` to `time.Hour`
wherever a broken seam must hang rather than pass late.

| Row | Condition | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| A1 | `Abandon` never called (absent; every program today) | decided | identical to `v1.39.1`: the abandonment comes one grace after the kill; `Kill` keeps the abandonment's grace; a `Serve` that returns after the kill and within the grace reports its own error, not `ErrAbandoned` | existing, unchanged: `TestInProcessAbandon`, `TestInProcessKill`, `TestInProcessKillAtOnce`, `TestWaitErrorSaysTheCauseOnce`; the phase's diff adds test functions and changes none |
| A2 | `Abandon` before `Close`; `Serve` ignores its input, its context and its pipes (gobble's case) | decided | `Close` returns at once with `ErrKilled` and `ErrAbandoned` (both by `errors.Is`); `Done` is closed; no grace is waited | new: `TestAbandonEndsTheGrace` |
| A3 | `Abandon` while `Close` waits in step 1 or step 2 | decided | the step stops waiting, the kill follows at once, and the abandonment is recorded at once: as A2 | new: `TestAbandonDuringClose`, ~~two subtests~~ one subtest. `step1`: the test calls `Abandon` once `Serve` has seen its input end, a channel it closes, not after a delay. ~~`step2` (ruling 3, 2026-12-27): `Serve` sees `ErrTerminated` (the context's cause) and closes a channel, and only then does the test call `Abandon`; `Serve` ignores its input and its pipes, `Grace` an hour~~ (dropped by ruling 4, 2026-12-27: step 2 is reached only after one real grace, and step 1 already covers the `hurry` case of `exitedWithin`, `agentproc.go:732` at `6a28d7f`, that step 2's wait uses) |
| A4 | `Abandon` while `Kill` waits in the abandonment's grace | decided | `Kill` returns at once with `ErrKilled` and `ErrAbandoned` | new: `TestAbandonDuringKill` (the test calls `Abandon` once `Serve` has seen its context cancelled with `ErrKilled`) |
| A5 | `Abandon` after the agent has ended (`Serve` returned, `Wait` returned) | decided | no effect: `Wait` returns the same error as before, `Serve`'s own (L24 of [0064-MADR-export-the-process-tree-and-supervisor.md](0064-MADR-export-the-process-tree-and-supervisor.md): Wait's error is made once) | new: `TestAbandonAfterTheEnd` |
| A6 | `Serve` returns as `Abandon` lands, after the kill | decided | `ErrKilled` joined with exactly one of `Serve`'s error and `ErrAbandoned`; a return already recorded when the abandonment is read wins, by the re-read of `returned`. Which one is a race the caller cannot order, and both are correct by the contract | new: `TestAbandonRacingServeReturn` (`Serve` returns on its first failed read, `readUntilFailure`; 50 rounds in the test, each asserting the contract), and the race repeat; new (pass 3): `TestAwaitEndKeepsAReturnedServesError` (white-box: `returned`, `killed` and `abandonNow` already closed, `Grace` an hour, `awaitEnd` called 200 times, each wanting `Serve`'s own error; it pins the re-read alone, which the racing test cannot, because that test also passes without it); plants PL-A6 and PL-A6b |
| A7 | `Grace` zero or negative | decided | resolves to the 5 s default, as today (`inprocess.go:78-81`; `agentproc.go:214-217`); `Abandon` ends it as any other grace | new: `TestAbandonGraceDefault` (reads the resolved grace, `defaultGrace`, for 0 and -1, then A2's case at that grace) |
| A8 | `Grace` very large (`time.Hour`; `math.MaxInt64` nanoseconds) | decided | accepted as today (`time.NewTimer` takes any duration); `Abandon` ends it at once | new: `TestAbandonEndsTheGrace`, a case for each value |
| A9 | `CloseContext` with a context already cancelled, or `Kill`, and no `Abandon` | decided | unchanged: the steps hurry, and the abandonment's grace is still waited ("CloseContext returns at most the kill's own bound, a grace, after ctx ends", `agentproc.go:638-639`), so a `Serve` that returns once its pipes close reports its own error, not `ErrAbandoned`. The hurry must not close `abandonNow` (ruling 3, 2026-12-27: asserted directly, so the plant is caught every run and not by a lost race) | existing, unchanged: `TestInProcessKillAtOnce` (`inprocess_test.go:179`); new: `TestCloseContextKeepsTheAbandonmentGrace` (in-process, `Grace` an hour, `Serve` returning on its first failed read; `TestCloseContextHurriesTheSteps`, `closecontext_test.go:222`, runs a child and does not pin this). Both it and a `Kill` case, right after the call returns, white-box (the tests are `package agentproc`) do a non-blocking receive on `p.abandonNow` and fail if it is closed |
| A10 | `CloseContext` with a context already cancelled, after `Abandon` | decided | returns at once; its error has `context.Canceled`, `ErrKilled` and `ErrAbandoned` by `errors.Is`, as its contract joins them (`agentproc.go:630-641`) | new: `TestAbandonWithCloseContext` |
| A11 | Concurrent use: `Abandon` from several goroutines at once, beside `Close`, `Kill`, `CloseContext` and `Wait` | decided | no panic, no data race; `abandonNow` closes once (`sync.Once`); every caller gets the same `Wait` error | new: `TestAbandonConcurrent`, under `GOMAXPROCS=2 go test -race -count=50` |
| A12 | `Abandon` alone, never followed by `Close` or `Kill`, and the connection stays up | decided | starts no stop: `Serve` runs and its context is not cancelled; when it returns of itself, `Wait` returns its own error with no sentinel joined; the connection is closed at the exit at once, as after `Kill`. ~~"stops nothing"~~ reworded 2026-12-27: `Abandon` leaves the steps hurried, so A20 applies if the connection ends | new: `TestAbandonAloneStopsNothing` |
| A13 | `Abandon` on a child agent's `Process` (`Command`) | decided (ruling 1, 2026-12-27, "Skip waits like Kill") | `Abandon` skips the grace waits exactly as `Kill` does, and nothing more: no SIGTERM, the kill at once, the end bounded by `Cmd.WaitDelay`; `abandonNow` has no reader for a child; `ErrKilled`, no `ErrAbandoned`, no `ErrTerminated`; the doc says that for a child `Abandon` is `Kill`'s hurry alone | new: `TestAbandonChildHurriesAsKill` (a `stubborn` child, `agentproc/child_test.go:51`, `Grace` an hour, `Abandon`, `Close`); plant PL-A13 |
| A14 | The taps' drain after an abandonment (`drainTaps`, `agentproc.go:579-598`) | decided | unchanged: the drain keeps its own grace, which bounds the copy of bytes already read, not the agent; `Abandon` does not shorten it. A test that needs no drain wait sets no tap, as gobble's does not (`conn.go:154`) | existing, unchanged: `TestTapDrainBoundedByGrace`, `TestOutputTapVerbatim` |
| A15 | Generated code | decided | none: `agentproc` is hand-written, and nothing under `cmd/generate`, `schema/` or a `*_gen.go` file changes | existing, unchanged: `TestGeneratedFilesUpToDate` (`cmd/generate/main_test.go`); the phase's gate lists no generated file in `git diff --name-only` |
| A16 | The exported API | decided | one compatible addition, `(*agentproc.Process).Abandon()`; `make api` against `v1.39.1`: 0 incompatible, 1 compatible; so the release is a minor, `v1.40.0` (`RELEASING.md`, "Tag and Publish" step 1) | `make api` on the release commit, its output quoted in the release notes |
| A17 | gobble's use (0095 R19, R30) | decided | gobble's rewritten `TestCloseAbandonsAStuckAgent` (closeTimeout an hour, the hook, `Close`, `errors.Is` alone) passes against this tree, and hangs to `-timeout` with `Abandon` planted inert | the PLAN's consumer probe: a scratch clone of gobble-cli with a `replace` onto this tree; nothing committed in gobble |
| A18 | `remote`'s own abandonment (`remote/handler.go:378-397`) | out of scope | S5 is `agentproc`'s bound; no gobble site waits on `remote`'s grace | - |
| A19 | A nil `*Process` | out of scope | as for every `Process` method, a nil receiver panics; `Start` never returns a nil `Process` with a nil error | - |
| A20 | `Abandon`, then the connection ends while `Serve` still runs (ruling 2, 2026-12-27) | decided | the watcher's `monitor` (`agentproc.go:410-416`) runs the already-hurried `stop` (`:679`, `:710`, `:732`; `inprocess.go:162-167`): it kills at once, with no grace waited; `Wait` returns `ErrKilled` and `ErrAbandoned` at once (by `errors.Is`) | new: `TestAbandonThenConnectionEnds` (`Grace` an hour, a stuck `Serve` that ignores input, context and pipes, `Abandon`, then `conn.Close`); plant PL-A20 |

### Rulings of 2026-12-27

The owner's rulings, each a row above, no row open:

1. **A13**, "Skip waits like Kill (Recommended)": a child's `Abandon` is `Kill`'s hurry alone.
2. **Abandon, then the connection ends**, "Decided row + test (Recommended)": row A20; A12's "stops nothing" reworded to "starts no stop" (struck through there), since the hurry outlives the call.
3. **PL-A9 by chance, and A3 step 2**, "Deterministic + step-2 test (Recommended)": A9 asserts `abandonNow` still open after `Kill` and after `CloseContext` with a cancelled context, by a white-box non-blocking receive, so PL-A9 is caught every run and the PLAN's 10-of-10 stop is removed; A3 gains the `step2` subtest, in which `Serve` has seen `ErrTerminated` before the test calls `Abandon`. (Its step-2 part is superseded by ruling 4.)
4. **A3 step 2, Phase 1 pass 1's stop** (2026-12-27), "Drop step 2 (Recommended)": `TestAbandonDuringClose/step2` and plant PL-A3b are removed, and A3's test covers step 1 only. Step 2 is reached only after `stop`'s first `exitedWithin(p.grace)` returns false, which for a `Serve` that ignores its input happens only when one grace of real time has passed, since `hurry` makes `stop` skip SIGTERM altogether (`agentproc.go:709-710` at `6a28d7f`); with `Grace` an hour, no test can wait for it without a clock. Step 1 already covers the `hurry` case of `exitedWithin` (`agentproc.go:732` at `6a28d7f`, `:764` with the seam added), the same wait that step 2 makes.

### Consequences

* Good, because gobble's last D-class site (0095 R19, R30) can drop its elapsed-time check, and with it the wait for this
  repository that holds gobble's `v0.14.0` re-tag (0095 R35) ends at the pin bump.
* Good, because the new tests reach the abandon path with no clock: a broken seam hangs, and `-timeout` names the test.
* Good, because a host that must exit now, and cannot wait a grace for an in-process agent that ignores every step, gains a
  supported way to give it up: what gobble's test does is also a production use.
* Neutral, because the default is unchanged (A1): `Kill`'s abandonment grace stays for every caller that does not call
  `Abandon`, so `TestInProcessKillAtOnce`'s case keeps its answer.
* Neutral, because the unexported `(*Process).abandon` (`agentproc.go:307-318`, `Start`'s give-up of a child it cannot connect)
  ~~keeps its name; Go tells the two apart, and the new method's doc comment says it is not that one.~~ (2026-12-27, Phase 1
  pass 2: ~~`golangci-lint`'s `revive` `confusing-naming` rule does not tell them apart and flags `Abandon`; the method carries
  a `//nolint:revive // confusing-naming: ...` directive citing this record, as the repository's other `revive` directives do.~~
  Amended, Phase 1 pass 3, on the owner's rule "Follow the review": the unexported method is renamed `giveUp` (two callers in
  `Start`, no API effect), so no `//nolint:revive` directive is needed and the lint rule is satisfied. The method's doc comment
  still says `Abandon` is not that give-up.)
* Bad, because the abandonment can now be reported earlier than one grace after the kill, by a caller's choice; a `Serve` that
  would have returned a moment later is then left running (A6), as an abandonment always leaves it.
* Bad, because `agentproc`'s existing tests still bound waits with `within`; this record adds clock-free tests beside them and
  does not convert them. Converting them is not S5's work and would need its own record.
* **The release:** a minor, **`v1.40.0`**, from `main` after `v1.39.1` (A16). A `v1.38.x` patch carrying the seam is not
  possible: a new exported name is a minor by `RELEASING.md`. The tag is the owner's word, in that turn, after the release
  commit's macOS CI jobs have run and passed.
* **gobble's pin bump:** gobble requires `v1.38.0` today (gobble `go.mod:15`). Its 0095 P4 step 12 moves it to `v1.40.0`, which
  also brings `v1.39.0`'s and `v1.39.1`'s changes (the `proctree` export and `agentproc` on `proctree.Watch`; Go 1.27.5,
  which gobble's `go 1.27.5` meets). gobble's 0087 P3 moves the pin to `v1.39.1` for its own reasons; if it lands first, step 12
  is a minor bump alone. Which lands first is gobble's sequencing.
* **gobble's step 12** also needs the test-only hook in gobble's `acpclient/export_test.go`; 0095's text names only the pin and
  the hour. That is a note for gobble's record, not a change made here.

### Confirmation

* Each new test of the state table seen to fail on its planted break, in a copy of the tree (`tools/plants.py`), never by
  dirtying the tree: the abandonment case ignored (the test hangs; `-timeout` names it); `Abandon` without the hurry (A3's test
  hangs in step 1); `abandonNow` closed without `sync.Once` (A11 panics); `Abandon` that runs the steps itself (A12 fails with
  `ErrKilled` joined); the abandonment recorded over a returned `Serve` (A5 fails); `awaitEnd`'s re-read of `returned` deleted
  (PL-A6b: A6's white-box test fails, which the racing test alone does not catch); a non-default grace for zero (A7 fails);
  `hurryUp` closing `abandonNow` too (A9's white-box receive fails every run; no race, so no repeat rule); `Abandon` without the
  hurry's effect on the connection's end, or `monitor`'s stop not hurried (A20 hangs to `-timeout`); a child's `Abandon` that
  does not hurry (A13 hangs).
* The new tests under `GOMAXPROCS=2 go test -race -count=50` on this Mac before the phase commit, and on the Linux machine in
  the pre-push host run (the fleet rulings of 2026-12-08 and 2026-12-20).
* A1's tests, A9's and A14's passing unchanged, and `make api` reporting exactly one compatible change.
* The consumer probe of A17 against a scratch gobble-cli clone, and its planted case hanging.
* The release's checks of `RELEASING.md`: `make api`, the release notes, `tools/watch_ci.py`, `tools/publication.py`,
  `tools/consumer.py v1.40.0`.

## Pros and Cons of the Options

### O1. `(*Process).Abandon()`

* Good, because it is one name on a type gobble already holds (`Conn.proc`), reached from gobble's `export_test.go` with no gobble
  product change.
* Good, because it is an event, not a duration: a test needs no clock to end the abandon path.
* Good, because it reuses `hurryUp` for the steps, so the only new mechanism is one channel and one `select` case.
* Neutral, because it is on `Process`, shared by child and in-process agents, so its meaning for a child had to be ruled (A13: `Kill`'s hurry alone).
* Bad, because it adds a public method whose first user is a test.

### O2. A field on `InProcess`, `Abandon <-chan struct{}`

* Good, because it is scoped to in-process agents, so A13 does not arise.
* Bad, because gobble builds its `InProcess` inside `acpclient.Start` (`conn.go:154`), so gobble would need a product-code
  variable to pass a channel in: a gobble seam beside the SDK's.
* Bad, because it does not hurry steps 1 and 2: with the grace at an hour they still wait an hour, unless the field also
  hurries, which a field on the agent's description cannot reach until `Start` copies it onto the `Process`.

### O3. An injectable clock or timer

* Good, because every grace wait of `agentproc` (the steps, the abandonment, the watcher, the drain) becomes controllable.
* Bad, because it is a new exported type and a field on both `Command` and `InProcess`, far more than S5 needs.
* Bad, because a consumer's fake must decide when each of several timers fires, which is harder to get right than one event.
* Bad, because gobble would again need a product-code variable to install the clock (O2's second point).

### O4. A context-carried bound

* Good, because `CloseContext` already takes a context.
* Bad, because changing what the end of `CloseContext`'s context does, without a flag, breaks its contract ("at most the kill's
  own bound, a grace, after ctx ends") and A1; with a flag in a context value, it is control flow hidden in a context.
* Bad, because gobble's `Close` takes no context and bounds its own with `closeTimeout` (`conn.go:203`), so a gobble product
  change would be needed, and ending that context is a timer again.

### O5. An exported package-level test hook

* Good, because it is small.
* Bad, because it is global, mutable state in a public package: parallel tests in a consumer race on it.
* Bad, because a test hook in the public API is one no production caller may use, and `make api` would carry it for ever.

### O6. No SDK change: a `synctest` bubble in gobble

* Good, because nothing changes here.
* Bad, because it is not the owner's ruling: O4 puts the seam in this repository with a release.
* Bad, because 0095 F12 records it unproven that the SDK's goroutines and pipes stay in a bubble, and 0095 R39 bars a bubble from
  any test that holds an OS pipe or a process.

## More Information

* **Implementation:** [0067-PLAN-abandon-an-in-process-agent-on-demand.md](0067-PLAN-abandon-an-in-process-agent-on-demand.md).
* **Relation to earlier records.** This record **extends**
  [0042-MADR-in-process-agent-runner.md](0042-MADR-in-process-agent-runner.md) (item 1, A4: the abandonment and
  `ErrAbandoned`) and the `Kill` contract of
  [0030-MADR-record-initialize-on-arrival.md](0030-MADR-record-initialize-on-arrival.md) (the amendment of 2026-10-21, question 7)
  without amending either: their default stands (A1), and `Abandon` is a new, opt-in way to end the abandonment's grace. It does
  not touch [0057-MADR-agentproc-test-graces-on-a-loaded-runner.md](0057-MADR-agentproc-test-graces-on-a-loaded-runner.md)'s
  test graces.
* **gobble-cli's records** (cited by repository and filename): `0095-MADR-wall-clock-free-tests.md` rows R19, R30, R35 and
  `0095-PLAN-wall-clock-free-tests.md` P4 step 12, which name this record as "the acp-go-sdk2 record, number to be assigned".
  This record's number is 0067.
* **Line numbers** are `a315363`'s in this repository and `2f61aa9`'s in gobble-cli; the PLAN's Phase 0 re-grounds them.
* **Re-grounded 2026-12-27 (Phase 0, pass 1), at `6ecb823`:** every cited line of `agentproc/agentproc.go`, `agentproc/inprocess.go`
  and the two tests holds as written (`agentproc` is unchanged since `a315363`). One citation moved, in gobble-cli: the
  `closeTimeout` context is made at `acpclient/conn.go:203` as cited, and `Process.CloseContext` is called at `:205`. No behaviour
  changed.
