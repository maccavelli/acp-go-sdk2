# Release notes for v1.37.0, against v1.36.0

Observed 2026-11-28 on `3d8a796`, for
[0059-PLAN-promote-stable-subagents-and-plan-operations.md](../decisions/0059-PLAN-promote-stable-subagents-and-plan-operations.md),
phase 7. This report drafts the text of the GitHub release for `v1.37.0`, as `RELEASING.md` describes it. It decides
nothing. It is committed before the tag, so the tagged tree holds it. The API it tags is the tree at the release commit,
which holds this report and the changelog's version heading and no other change to the exported API.

Each statement names its source: a record, the changelog, or a command run on `3d8a796` whose output is quoted here.

Summary:

- 57 compatible additions and 17 incompatible removals. `make api` against `v1.36.0`: "17 incompatible, 57 compatible",
  21 of the compatible ones in the root package and 36 in package `unstable`, which is reported and not gated. The 17
  removals are an accepted break of the `v1` promise, listed in `scripts/api_breaks.json` by
  [0059-MADR-promote-stable-subagents-and-plan-operations.md](../decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md)
  (D11), so the gate passes only because the incompatible lines are exactly the listed ones.
- The release is a minor, `v1.37.0`, at the owner's ruling recorded in 0059, and not a `/v2`.
- The ACP schema pin moves from `1.31.0` to `1.35.0` (upstream tag `schema-v1.35.0`).
- Subagents and plan operations are stable in the SDK, as they are in the schema.

The section "Release text" is what goes into the GitHub release.

## Release text

### v1.37.0

The ACP schema is now `1.35.0` (upstream tag `schema-v1.35.0`), up from `1.31.0`. Subagents and plan operations are
stable in ACP at that schema, and now in this SDK: no deprecation notice, no "UNSTABLE" text. This release removes 17
names, an accepted break of the `v1` promise that the record
[0059-MADR-promote-stable-subagents-and-plan-operations.md](../decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md)
decided, and that the API gate lists in `scripts/api_breaks.json`. `make api` reports 17 incompatible and 57 compatible
changes against `v1.36.0`. Read "Removed" before upgrading.

#### Removed: 17 names (an accepted break)

The stable schema dropped shapes the unstable one had. The SDK follows it:

- `IdleStateUpdateCancelled.Usage`, `IdleStateUpdateEndTurn.Usage`, `IdleStateUpdateError.Usage`,
  `IdleStateUpdateMaxTokens.Usage`, `IdleStateUpdateMaxTurnRequests.Usage`, `IdleStateUpdateNone.Usage`,
  `IdleStateUpdateOther.Usage`, `IdleStateUpdateRefusal.Usage` and `StateUpdateIdle.Usage`. An idle state's token usage
  has no stable place at schema `1.35.0`, where it is still unstable.
- `PlanUpdateContent.File`, `PlanUpdateContentFile`, `NewPlanUpdateContentFile` and `PlanFile`. The stable schema
  replaced the `file` plan type. `PlanUpdateContent.Kind` no longer returns `"file"`.
- `SessionMessageChunk.RecipientSessionId`, `SessionMessageChunk.SenderSessionId`,
  `SessionUpdateSessionMessageChunk.RecipientSessionId` and `SessionUpdateSessionMessageChunk.SenderSessionId`. A chunk's
  sender and recipient are the `session_message`'s, which carries them.

Migration for a plan held in a file: a `PlanFile` before is a `markdown` plan whose new `Path` names the file. Build it
with `NewPlanUpdateContentMarkdown`, then set `Markdown.Path` to the file's absolute path.

#### Promoted to stable

On schema `1.35.0`: `subagent_update`, `session_message`, `session_message_chunk`, the `StateUpdate` family,
`plan_update`, `plan_removed`, the plan types, and the client's `subagents` and `plan` capabilities. staticcheck's SA1019
stops reporting their use. `ToolCallContent.Session`, `ToolCallContentSession` and `SessionReference` moved from package
`unstable` to `acp`; `unstable.SessionReference` and `unstable.ToolCallContentSession` stay as deprecated aliases of
`acp`'s types, and `unstable.DecodeToolCallContentSession` as a deprecated function.

#### Added

- The stable fields `SubagentUpdate.Cwd` and `.AdditionalDirectories`, `SessionMessage.SenderMessageId` and
  `.RecipientMessageId`, and `PlanMarkdown.Path`.
- The helpers `UpdatePlanContent`, `UpdatePlanRemoved`, `UpdateSubagent`, `UpdateSessionMessage`,
  `UpdateSessionMessageChunk` and `ToolSessionRef`. `ToolCallContent.Kind` returns `"session"` for the new variant.
- In package `unstable`, outside the `v1` promise, 36 names: the cursor and prompt-suggestion types of schema `1.32.0`
  and later.

#### What changes on the wire

- A tool call's `session` content, in `session/update`'s `tool_call` and `tool_call_update` and in
  `session/request_permission`'s `toolCall`, is sent only when the client advertised `subagents`. A typed send without it
  returns the error and writes nothing; a received one is answered `-32602`, and `acp.WithInboundValidation` is the way
  round.
- `SubagentUpdate.Cwd`, each `AdditionalDirectories` entry and `PlanMarkdown.Path` must be absolute paths. A relative one
  is refused on send and on receipt. As the schema gives these properties no default, a malformed value fails the whole
  message.
- `SubagentUpdate.Cwd`, `.AdditionalDirectories` and `SessionMessage`'s two message ids are `Patch` fields: omitted
  leaves the value, `null` clears it, a value replaces it.
- A `session_message_chunk` no longer carries `senderSessionId` and `recipientSessionId`, and a `file` plan is no longer a
  plan type of the SDK. Nothing else about existing encodings changes
  (`testdata/encodings.golden` moves only for the removed `PlanFile`).

#### For maintainers

- **The generator** reads schema `1.35.0`: `minItems` 1 is checked as a non-empty array, `if` and `then` are refused where
  a type is built, a `not` that excludes a sibling variant's discriminator value is accepted, and `speed`, a value the
  unstable schema adds to the stable `SessionConfigOptionCategory`, is skipped and named. `go run ./cmd/generate
  -promote-stable` narrows `schema/unstable-v1.json` to what is still unstable, and a schema bump never widens it.
- **The API gate** reads `scripts/api_breaks.json`, the recorded break list: against an entry's base the gate passes only
  when the incompatible lines are exactly the entry's; against any other base an entry does nothing. `RELEASING.md` says
  an incompatible change needs a listed record.
- **Tests.** Each new rule has a test that fails with its change undone in a copy of the tree; the PLAN's execution record
  lists each planted break and its failure.

## Sources not in the release text

- **`make api`,** run through `run-heavy` on `3d8a796`, exit 0. Its summary lines:
  - "against v1.36.0: 17 incompatible, 57 compatible";
  - "reported packages unstable, remote: 3 incompatible, not gated";
  - "break list of 0059-MADR-promote-stable-subagents-and-plan-operations.md against v1.36.0: 17 of 17 listed break(s)
    occur, 0 unlisted".

  The 17 incompatible lines are the 17 names under "Removed". The 21 compatible lines of the root package:
  `(*PlanMarkdown).Validate`, `(*PlanUpdateContentMarkdown).Validate`, `PlanMarkdown.Path`,
  `PlanUpdateContentMarkdown.Path`, `SessionMessage.RecipientMessageId`, `SessionMessage.SenderMessageId`,
  `SessionReference`, `SessionSubagentUpdate.AdditionalDirectories`, `SessionSubagentUpdate.Cwd`,
  `SessionUpdateSessionMessage.RecipientMessageId`, `SessionUpdateSessionMessage.SenderMessageId`,
  `SubagentUpdate.AdditionalDirectories`, `SubagentUpdate.Cwd`, `ToolCallContent.Session`, `ToolCallContentSession`,
  `ToolSessionRef`, `UpdatePlanContent`, `UpdatePlanRemoved`, `UpdateSessionMessage`, `UpdateSessionMessageChunk` and
  `UpdateSubagent`. The other 36 begin "compatible: unstable:". The three reported, not gated, are
  `unstable.DecodeToolCallContentSession`, `unstable.SessionReference` and `unstable.ToolCallContentSession`, which
  became aliases of `acp`'s names (or, for the function, a deprecated wrapper) when the types moved.
- **The records:** the MADR and PLAN 0059, with the owner's rulings in the amendments of 2026-11-28 and the PLAN's
  execution record, which holds the passes, the deviations, the plants and the gate tables.
- **The gates of the phase,** phase 7 and pass 3 of the execution record: `make test`, `make lint`, `make api`,
  `make check-tools`, `make pre-add-check` on this Mac; both modules under `-race` on the Linux machine and on the Windows
  laptop; records, markdownlint and disclosure checks.
- **Tag and publish** are the owner's, by `RELEASING.md`'s "Tag and Publish".
