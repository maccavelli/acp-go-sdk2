# Release notes for v1.39.0, against v1.38.0

Observed 2026-12-22 on the working tree over `3fed9d4`, for
[0064-PLAN-export-the-process-tree-and-supervisor.md](../decisions/0064-PLAN-export-the-process-tree-and-supervisor.md),
P4. This report drafts the text of the GitHub release for `v1.39.0`, as `RELEASING.md` describes it. It decides
nothing. It is committed before the tag, so the tagged tree holds it. `make api` is run again on the release commit
before the tag.

Each statement names its source: a record, the changelog, or a command whose output is quoted here.

Summary:

- 42 compatible additions, 0 incompatible. `make api` against `v1.38.0`: "0 incompatible, 42 compatible", all 42 in
  the new package `proctree`; packages `unstable`, `remote` and `proctree`: 0 incompatible, not gated. The gated
  packages, the root, `agentproc`, `acptest` and `clienthost`, have no exported change. `scripts/api_breaks.json` is
  unchanged.
- The release is a minor, `v1.39.0`: it adds a package, and it raises the `go` line. `git tag --list 'v1.3*'` ends at
  `v1.38.0`, so `v1.39.0` is the next free minor
  ([0064-MADR-export-the-process-tree-and-supervisor.md](../decisions/0064-MADR-export-the-process-tree-and-supervisor.md),
  "Versioning").
- The ACP schema pin stays `1.35.0`.

The section "Release text" is what goes into the GitHub release.

## Release text

### v1.39.0

The process-tree code that `agentproc` and `clienthost` shared is now an exported package, `proctree`, for a host
that starts tools of its own and must end each tool's whole process tree: a tree start, a ladder that ends the tree at
any end, and, on Unix, a supervisor process that runs that ladder for the host. `agentproc` and `clienthost` now run on
it, which changes how a leftover process of an agent or a terminal is ended. The module needs Go 1.27.5. The records
are [0064-MADR-export-the-process-tree-and-supervisor.md](../decisions/0064-MADR-export-the-process-tree-and-supervisor.md)
and [0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md](../decisions/0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md). `make
api` reports 0 incompatible and 42 compatible changes against `v1.38.0`, all in `proctree`.

#### Added

- Package `proctree`, **beta**: its API may change in a minor release, with a record that lists the change, so a host
  pins the exact module version. `make api` reports it and does not gate it. Its three layers:
  - The tree start: `Prepare`, with the options `WithSession` and `WithBreakaway`, `SetDeathSignal`, and on Unix
    `StartLocked`, which starts and watches a command from a goroutine locked to its thread until the leader has
    exited, as a Linux `Pdeathsig` needs.
  - The tree and its ladder: `Watch` and `Attach` return a `Tree` whose `Exit` closes at the leader's exit, unreaped,
    and whose `End(grace)` ends the tree in one ladder: on Unix SIGTERM and SIGCONT to the group, the grace while
    members remain, SIGKILL, and only then the reap; on Windows the job terminated, then the reap. It returns a
    `Report`: the leader's `WaitStatus`, what survived SIGKILL, after which the leader is reaped off the call and
    `Reaped` closes, and what could not be signalled. `EndGroup` runs the ladder on a group whose leader is not this
    process's child, while the caller's proof holds.
  - The supervisor, on Unix: the host's `main` calls `IfAsked` first; the host builds the supervisor's command with
    `SupervisorCommand`, starts it, calls `HostPipes.Started`, and reads its lines with a `LineReader`, which `Close`
    ends. The protocol is one line each, `ProtocolVersion` 1: `ready`, `started` or `failed`, `warn`, `stuck` and
    `exit`, with the encoders and `DecodeExit`.
  - Test seams, beta and process-wide: `SetClock` with a `FakeClock`, `NewTimer`, and `SetHook` with an `Event` whose
    `Op` is one of a fixed vocabulary.

#### Changed

- **`agentproc` and `clienthost` end a leftover process differently.** When an agent or a terminal's command exits,
  what is left of its process group gets SIGTERM and SIGCONT and then SIGKILL, and the leader is reaped after the last
  group signal; before, the leader was reaped first and the group was sent SIGKILL alone. A leftover that ignores
  SIGTERM still dies. A descendant in the group that holds `Cmd.Stderr` is now killed before the reap, so `Wait` no
  longer returns `exec.ErrWaitDelay` for it; a descendant that left the group and holds the writer still makes it.
- **A process that survives SIGKILL no longer holds `Wait`, `Close` or a terminal's exit.** With a process of the
  tree in uninterruptible sleep, the reap goes on off the call. `Wait`'s error is then the agent's own status, worded
  as `os.ProcessState.String` words it (`exit status 3`, `signal: killed`, `signal: <name> (core dumped)`), but it is
  not an `*exec.ExitError`, which only `Cmd.Wait` makes; with no status known, the error says the status is unknown.
  `Wait` returns the same error on every call. A terminal's exit in that case is the command's own status, or
  unknown, neither `ExitCode` nor `Signal`, when no status was read.
- **Go 1.27.5 is required.** Both modules' `go` line is `1.27.5` and the `toolchain` lines are gone; CI tests one Go,
  `1.27.5`. The Go security release of 2026-12-11 fixes three `net/http` advisories (GO-2026-7049, GO-2026-7051,
  GO-2026-7052), and `proctree`'s ladder needs Go 1.27's standard library.

#### What changes on the wire

- Nothing. No ACP type, method or encoding changes (`testdata/encodings.golden` is unchanged).

#### For maintainers

- `scripts/check_api.py` reports `proctree` beside `unstable` and `remote`, and does not fail on its incompatible
  changes.
- `scripts/check_go_pins.py` checks that the Go pins of both modules and CI agree.
- **Tests.** Each decided row of 0064's state table has a test, and each test was seen to fail on a planted break in
  a copy of the tree; the PLAN's execution record lists each plant and its failure, by phase and host.

## Sources not in the release text

- **`make api`,** run on this Mac in a clone of `3fed9d4` against `v1.38.0`, exit 0: 42 lines of the form
  "compatible: proctree: `<name>`: added", for `Attach`, `Clock`, `Config`, `DecodeExit`, `EncodeExit`,
  `EncodeFailed`, `EncodeReady`, `EncodeStarted`, `EncodeStuck`, `EncodeWarn`, `EndGroup`, `ErrLineTooLong`,
  `ErrPgidSet`, `ErrProofFailed`, `ErrSuspended`, `Event`, `FakeClock`, `HasGroups`, `HasTree`, `HostPipes`,
  `IfAsked`, `Line`, `LineReader`, `NewLineReader`, `NewTimer`, `Option`, `Prepare`, `ProtocolVersion`, `Report`,
  `SetClock`, `SetDeathSignal`, `SetHook`, `StartLocked`, `StartTime`, `SupervisorCommand`, `Timer`, `Tree`,
  `WaitDelay`, `WaitStatus`, `Watch`, `WithBreakaway`, `WithSession`; then
  - "against v1.38.0: 0 incompatible, 42 compatible";
  - "reported packages unstable, remote, proctree: 0 incompatible, not gated".
- **The changelog:** `CHANGELOG.md`, `Unreleased`.
- **The records:** the MADR and PLAN 0064, with the owner's rulings in the MADR and the PLAN's execution record, which
  holds every pass, the plants and the gate tables; the MADR and PLAN 0063 for the Go floor.
- **Tag and publish** are the owner's, by `RELEASING.md`'s "Tag and Publish": the annotated tag, the GitHub release whose
  body `tools/release_body.py` extracts from this report, and the checks after it.
