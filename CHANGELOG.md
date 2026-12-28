# Changelog

## Unreleased

## v1.40.0 — 2026-12-27

Release notes: [0068-REPORT-release-notes-v1-40-0.md](docs/reports/0068-REPORT-release-notes-v1-40-0.md).

- **Added**, `agentproc`: `Process.Abandon`, which gives up waiting on the agent. `Close`'s and `Kill`'s steps, in
  progress or to come, wait no more, send no SIGTERM, and kill, as under `Kill`; for an `InProcess` agent it also ends
  the abandonment's grace, so a `Serve` that has not returned once killed is abandoned at once, with `ErrKilled` and
  `ErrAbandoned` joined, while a `Serve` that has already returned keeps its own error. `Abandon` starts no stop: `Close`,
  `Kill` or their `Context` forms stop the agent, and a connection's end after it kills at once. For a child agent it
  is `Kill`'s hurry alone. A program that never calls it behaves as before, `Kill`'s abandonment grace included
  ([0067-MADR](docs/decisions/0067-MADR-abandon-an-in-process-agent-on-demand.md), A1 to A17 and A20). `make api` against
  `v1.39.1`: 0 incompatible, 1 compatible.

## v1.39.1 — 2026-12-23

Release notes: [0066-REPORT-release-notes-v1-39-1.md](docs/reports/0066-REPORT-release-notes-v1-39-1.md).

- **Fixed**, `proctree` on Linux: a process whose main thread has exited while its other threads run (its
  `/proc/<pid>/stat` state `Z`, `num_threads` above 1) is live, not ended. `End`'s ladder, `EndGroup` and the
  supervisor's reaping of adopted children now count a process as ended only when its stat reads `Z` or `X` with
  `num_threads` 1 or less, both from one read, so such a process gets the whole grace and SIGKILL, where before it was
  read as gone and left running with the descriptors it held. A process whose stat or status cannot be read for a
  reason other than its end (`EACCES` under `hidepid=1`, a field that does not parse) now counts as live and is named
  in `Report.ListErr`, where before it was dropped; on a host where such reads fail, every stop waits the whole grace
  and `WaitDelay` ([0064-MADR](docs/decisions/0064-MADR-export-the-process-tree-and-supervisor.md), L37, L39).
- **Fixed**, `proctree` on Windows: `End` waits for every process of the job, not only the leader. It freezes the job
  so that nothing starts in it, lists its members, holds a handle on each, terminates the job and waits, up to
  `WaitDelay`, for every one; what remains is named in `Report.Survivors` and waited for off the call. A failed freeze
  or listing goes in `Report.ListErr` and `End` then waits the whole `WaitDelay`; a member it may not open goes in
  `Report.NoHandle`. An `Attach` tree's `End` now waits for its members too, and still never reaps the leader; after
  `Release`, `End` waits for the leader alone (0064-MADR L38, L40, L41). No exported name changes: `make api` against
  `v1.39.0` reports 0 incompatible, 0 compatible.

## v1.39.0 — 2026-12-22

Release notes: [0065-REPORT-release-notes-v1-39-0.md](docs/reports/0065-REPORT-release-notes-v1-39-0.md).

- **Added** package `proctree` (`github.com/maccavelli/acp-go-sdk2/proctree`), the process-tree code `agentproc` and
  `clienthost` shared as `internal/proctree`, exported for a host that supervises tools of its own
  ([0064-MADR](docs/decisions/0064-MADR-export-the-process-tree-and-supervisor.md)). It has three layers: the tree
  start (`Prepare` with `WithSession` and `WithBreakaway`, `SetDeathSignal`, and on Unix `StartLocked`); the tree and
  its ladder (`Watch`, `Attach`, and a `Tree` whose `End(grace)` ends the whole tree at any end, on Unix SIGTERM and
  SIGCONT to the group, a grace while members remain, SIGKILL and only then the reap, on Windows the job terminated and
  then the reap, and returns a `Report`; `EndGroup` for a group whose leader is not this process's child); and, on
  Unix, the supervisor, a process of the host's own binary that ends a tool's tree for it (`IfAsked`, `Config`,
  `SupervisorCommand`, `HostPipes`, and a line protocol at `ProtocolVersion` 1: `ready`, `started` or `failed`, `warn`,
  `stuck` and `exit`, read with `LineReader`). The package is **beta**: its API may change in a minor release with a
  record that lists the change, and a host pins the exact module version. `make api` reports `proctree` beside
  `unstable` and `remote` and does not gate it; against `v1.38.0` it lists its 42 names, all added.
- **Changed**, `agentproc` and `clienthost`, which now run on `proctree.Watch`. When an agent or a terminal's command
  exits, what is left of its process group gets SIGTERM and SIGCONT and then SIGKILL, and the leader is reaped only
  after the last group signal; before, the leader was reaped first and the group was sent SIGKILL alone. So a leftover
  that ignores SIGTERM still dies, and a descendant in the group that holds `Cmd.Stderr` is killed before the reap,
  which no longer ends in `exec.ErrWaitDelay`. A descendant that left the group and holds the writer still does.
- **Changed**, `agentproc` and `clienthost`: with a process of the tree that survives SIGKILL (one in uninterruptible
  sleep), `Wait`, `Close` and a terminal's exit no longer wait for it: the reap goes on off the call. `Wait`'s error is
  then the agent's own status, worded as `os.ProcessState.String` words it (`exit status 3`, `signal: killed`,
  `signal: <name> (core dumped)`), but it is not an `*exec.ExitError`, which only `Cmd.Wait` makes; with no status
  known, the error says so. `Wait` returns the same error on every call. A terminal's exit in that case is the
  command's own status, or unknown, neither `ExitCode` nor `Signal`, when no status was read.
- The `go` line of both modules moves to `1.27.5`, the `toolchain` lines go, and CI tests one Go, `1.27.5`. The Go
  security release of 2026-12-11 fixes three `net/http` advisories (GO-2026-7049, GO-2026-7051, GO-2026-7052) that
  `govulncheck` reports at go1.26.11, and the process-tree export of the next release needs Go 1.27's standard library
  ([0063-MADR](docs/decisions/0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md)). A consumer needs Go 1.27.5 or newer.
  `scripts/check_go_pins.py` checks that the pins agree.

## v1.38.0 — 2026-11-29

Release notes: [0062-REPORT-release-notes-v1-38-0.md](docs/reports/0062-REPORT-release-notes-v1-38-0.md).

- An idle state carries the failure's error object: `StateUpdateIdle.Error`, the specification's `error` beside
  `stopReason` `error`, which a `subagent_update` lost before
  ([0061-MADR](docs/decisions/0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md)). It is decoded
  only under `error`, as `IdleStateUpdate` decodes it, and sent as set.
- `StateUpdateIdle.Extra` keeps, as received, the keys an idle state with a stop reason no member names carries, an
  `error` among them, and sends them back, as the specification asks of a client; under a named stop reason, or with
  none, they are dropped, as `IdleStateUpdate` drops them.
- The generator gives a union variant that is an `allOf` of a union with inline members those members' properties,
  each decoded under its member's discriminator value, and the catch-all's kept keys; it refuses a member it cannot
  hold (two types for one key, a differing `_meta`, a union after its `allOf`, a member property without
  `x-deserialize-default-on-error`, one that would become `Extra`, a catch-all over such a union). At schema 1.35.0 it
  changes `StateUpdateIdle`, and `StateUpdate.UnmarshalJSON`, whose `idle` case decodes the variant from the payload
  (`json.Unmarshal`) instead of from its folded keys, with the same result for every other key.
- The generator accepts `minItems` 1 on a property of an inline variant, of a nested inline object and of a union
  definition, where `Validate` checks it; it still refuses it where nothing checks it. No generated file changes.
- A non-empty check (`RuleMinItems`) now passes an absent or `null` array where the schema lets it be absent or null,
  and fails a present empty one, and a `null` or unset array that is required and not nullable; an optional array's
  `null` passes, as absent, nullable or not. Through `v1.37.0` the generator's check failed
  every nil array, so an optional array under it was refused when omitted, on send and on receipt. At schema 1.35.0
  both arrays under the check, `SystemPrompt.content` and `unstable.PromptSuggestion.prompt`, are required and not
  nullable, so `v1.37.0` refused no ACP message for this, and no generated file changes. An idle state whose
  `stopReason` is not a string still decodes with no stop reason, error object or kept keys, as in `v1.37.0`.

## v1.37.0 — 2026-11-28

Release notes: [0060-REPORT-release-notes-v1-37-0.md](docs/reports/0060-REPORT-release-notes-v1-37-0.md).

- **Removed**, an accepted break of the `v1` promise
  ([0059-MADR](docs/decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md), listed for the API gate in
  `scripts/api_breaks.json`): 17 names. The 16 ACP schema 1.34.0's stable shape dropped when it made subagents and
  plan operations stable, and `PlanFile`, which only the dropped `file` plan type used. `IdleStateUpdateCancelled.Usage`, `IdleStateUpdateEndTurn.Usage`, `IdleStateUpdateError.Usage`,
  `IdleStateUpdateMaxTokens.Usage`, `IdleStateUpdateMaxTurnRequests.Usage`, `IdleStateUpdateNone.Usage`,
  `IdleStateUpdateOther.Usage`, `IdleStateUpdateRefusal.Usage` and `StateUpdateIdle.Usage`; `PlanUpdateContent.File`,
  `PlanUpdateContentFile`, `NewPlanUpdateContentFile` and `PlanFile`; `SessionMessageChunk.RecipientSessionId`,
  `SessionMessageChunk.SenderSessionId`, `SessionUpdateSessionMessageChunk.RecipientSessionId` and
  `SessionUpdateSessionMessageChunk.SenderSessionId`. Migration: a plan held in a file, a `PlanFile` before, is a `markdown` plan whose new
  `Path` names the file (`NewPlanUpdateContentMarkdown`, then set `Markdown.Path`), as the stable schema replaced the
  `file` plan type; a chunk's sender and recipient are the `session_message`'s, which carries them; an idle state's
  token usage has no stable place at schema 1.35.0, where it is still unstable.
  `PlanUpdateContent.Kind` no longer returns `"file"`.
- Promoted to stable, on ACP schema 1.35.0 (from 1.31.0): `subagent_update`, `session_message`,
  `session_message_chunk`, the `StateUpdate` family, `plan_update`, `plan_removed`, the plan types, and the client's
  `subagents` and `plan` capabilities. They no longer carry the deprecation notice or the schema's UNSTABLE text, so
  staticcheck's SA1019 stops reporting their use. `ToolCallContent.Session`, `ToolCallContentSession` and
  `SessionReference` moved from package `unstable` to `acp`; `unstable.SessionReference` and
  `unstable.ToolCallContentSession` stay as deprecated aliases of `acp`'s types, and
  `unstable.DecodeToolCallContentSession` as a deprecated function.
- Added the stable fields: `SubagentUpdate.Cwd` and `.AdditionalDirectories` (`Patch`, absolute paths, and, as the
  schema gives them no default, a malformed value fails the message), `SessionMessage.SenderMessageId` and
  `.RecipientMessageId` (`Patch`), and `PlanMarkdown.Path` (an absolute path); and the helpers `UpdatePlanContent`,
  `UpdatePlanRemoved`, `UpdateSubagent`, `UpdateSessionMessage`, `UpdateSessionMessageChunk` and `ToolSessionRef`.
  A tool call's `session` content is refused unless the client advertised `subagents`. `ToolCallContent.Kind`
  returns `"session"` for it.
- The generator reads schema 1.35.0: `minItems` 1 is checked as a non-empty array, `if` and `then` are refused where
  a type is built, a `not` that excludes a sibling variant's discriminator value is accepted, and a value the unstable
  schema adds to a stable open enumeration, `SessionConfigOptionCategory`'s `speed`, is skipped and named. A new mode,
  `go run ./cmd/generate -promote-stable`, narrows the manifest to what is still unstable.
- `scripts/check_api.py` reads `scripts/api_breaks.json`, the recorded break list: against an entry's base the gate
  passes only when the incompatible lines are exactly the entry's; against any other base an entry does nothing.

- Made `agentproc`'s tests that need an agent's exit seen within a grace run under a grace of 3 s (`exitGrace`), and
  rescaled five bounds that are not a grace (`burstWait` 35 s, `tapErrorWait` 39 s, `tappedFramesGrace` 28 s,
  `lastOutputGrace` 42 s, `releasedWait` 35 s), so a loaded runner under `-race` no longer fails them; tests only.
- Made the four `agentproc` tests that read 24 to 56 MiB through the connection (`TestBlockedTapDetached`,
  `TestDetachedTapIsPrefix`, `TestInProcessDetachedTapIsPrefix`, `TestTapDrainBoundedByGrace`) read them one test at a
  time, under a test-only lock, so that the Windows laptop's package run and a four-CPU Linux host beside the module no
  longer wait past their 30 s bound for each other's reads under `-race`, and the two 56 MiB tests hold it until their
  `Close` has returned, so that no other of the four reads beside `Close`'s first step, which ended at its 5 s grace without
  the agent's exit seen in 4 of 100 module rounds with the lock released earlier; tests only. `agentproc`'s time in CI's step
  without `-race` rose from about 8 s to about 20 s with the graces of the item above: seventeen tests and subtests each
  sit a grace out by design, and the grace went from 300 ms to 3 s
  ([0057-MADR](docs/decisions/0057-MADR-agentproc-test-graces-on-a-loaded-runner.md)).
- Added the documentation defect list,
  [0056-REPORT-documentation-defect-list.md](docs/reports/0056-REPORT-documentation-defect-list.md): every statement
  in the repository's docs that the code contradicts, every feature no doc describes, and every exported member with no
  doc comment, each with the phase of the docs plan that fixes it. It changes no doc and no code.
- Corrected four statements: `docs/architecture.md` named `output.go` for the terminal output's file (it is
  `terminals.go`) and gave the wrong test counts for `stderr_test.go` (seven) and package `remote` (64);
  `README.md` said every example client advertises the file-system capability, but `example/remote`'s `dial` advertises
  no capability.
- Added this file. `RELEASING.md` now names it as the changelog, beside the release-notes reports, and describes the
  release tools as they are used.
- Documented what no doc described: `README.md` now covers the connection's logging (`WithLogger`, `SetLogger`), the
  drop handler, the `ConnectionOptions` of `agentproc`, the five remaining error constructors, `ToolCallStream.Entity`
  and `ErrToolCallStreamFinished`, and the example programs' flags; `docs/architecture.md` the Make targets and
  variables, the generator's, the mutation tool's and the scripts' flags, and `opencode.json`; `tools/README.md` the
  tools' flags, with their defaults.
- Rewrote `docs/README.md`'s "I want to…" table as one row per task a reader comes with, each pointing to the doc or
  record that answers it now; the Records table stays the index of every record. `tools/README.md` now describes
  `consumer_probe.py --tree` and `remote.py --host`.
- Made this file docs-safe: a change to `CHANGELOG.md` alone now runs the Docs workflow and not CI's Go suite, and
  `make check-records` checks its links with the other unnumbered docs.
- Documented the exported fields and interface methods of the hand-written public code that had no doc comment:
  `CompactionEntity`, `ToolCallEntity`, `RequestError`, `ProtocolVersionError`, `ElicitationField`, `ElicitationURL`,
  `Observation`, `acptest`'s `TerminalHost`, `Pair`, `Record` and `Turn`, and `agentproc`'s `Command` and `InProcess`.
  The package comment's list of the connection's error sentinels now names `ErrShutdown`, `ErrHandlersRunning`,
  `ErrSendingMiddleware` and `ErrNotificationQueueOverflow`. Comments only: no code and no API changes. The generated
  types are the next phase's.
- Documented the generated discriminator fields: each union variant type's comment now names the field that holds its
  discriminator and the value the schema fixes it at, such as `Its Type field holds the "type" discriminator, which the
  schema fixes at "terminal".` (69 types, 2 of them in `unstable`), and `IdleStateUpdateNone`'s says the schema leaves
  `StopReason` absent or null. `Negotiation`'s comment names `Request` and `Response`. The generator writes them:
  comments only, no API change.

## v1.36.0 — 2026-11-11

57 compatible additions and nothing incompatible against v1.35.0, so a minor release. The ACP schema pin moves from
`1.25.0` to `1.31.0`. It adds the client system prompt, stable since schema `1.30.0`, with its capability gates and
its check, and one change on the wire, limited to session requests that carry `systemPrompt`. The `go` line moves to
`1.26.11`. Details are in
[the release-notes report](docs/reports/0054-REPORT-release-notes-v1-36-0.md).

---

Releases before v1.36.0 are described by the release-notes reports listed in [docs/README.md](docs/README.md)
(`docs/reports/*-REPORT-release-notes-v*.md`). v1.14.0's notes are filed as `0019-REPORT-release-notes-v0-18-0.md`,
v1.13.0 was retracted (`go.mod`), and tags before v0.15.0 have no notes.
