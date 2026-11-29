---
status: accepted
date: 2026-11-28
decision-makers: the repository owner
consulted: "this tree at `a6495a5` (`v1.36.0-28-ga6495a5`); the specification repository at tag `schema-v1.35.0` (`065b579`), shallow-cloned read-only, and the `schema-v1.34.1` and `schema-v1.35.0` release assets; three scratch clones of this tree regenerated from `1.34.1` and `1.35.0`; gobble-cli at `31d4624` and magic-cli-remote at `5ace399`, read as data"
informed: gobble-cli, magic-cli-remote, the coordinator
---

# Promote the subagent and plan-operation API to stable, on the newest stable ACP schema

## Context and Problem Statement

The owner asked, in the owner's own words: "assess what needs to be changed/updated in acp-go-sdk2 since the ACP schema
now has stable support for subagents (and also assess any other experimental named functionality that has since become
stable) and ensure all stable supported values are updated to stable from experimental."

The SDK is pinned to ACP schema `1.31.0`
([0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md](0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md)).
Upstream `schema-v1.34.0` (2026-11-20) moved subagent sessions and plan operations into the stable schema. The SDK
exports both today, but as unstable-origin API: frozen from the `1.25.0` unstable schema by
[0039-MADR-five-adopter-additions-on-schema-1-25-0.md](0039-MADR-five-adopter-additions-on-schema-1-25-0.md), item 1,
each declaration carrying a `Deprecated:` notice so that staticcheck's SA1019 reports every use. Two later pieces of the
same feature, `SessionReference` and the `session` variant of `ToolCallContent`, sit in package `unstable`.

The owner decided to promote. This record decides how, and puts to the owner the cases the request does not decide.

### Findings

Each finding is marked **Read** (text or code read at the cited place) or **Probe** (a run whose output is quoted).
Probes ran in `<scratch>/acpstable/`; nothing in this tree was changed by them.

#### Upstream

* **F1. The pin compared against.** Read and Probe. `agentclientprotocol/agent-client-protocol`, tag `schema-v1.35.0`,
  commit `065b57951b6b2a91ac5eddd249e145d1f6d54545` (2026-11-23), the newest `schema-v1.*` tag on 2026-11-28 (the
  `schema-v2.0.0-*` tags are the preview v2 protocol). Its release assets are byte-identical to `schema/v1/*.json` at
  the tag:

  | File | SHA-256 at `1.35.0` | Same as this tree's `1.31.0` copy |
  | :--- | :--- | :--- |
  | `meta.json` | `061edb6efa8fb2aa2792459a86ec7268de5fe665bba48b2ffe7939df01481f88` | yes: no new stable method |
  | `meta.unstable.json` | `99f1b10aca5c1cf516bc1eb330e980e2fafd4029249bbe4c8557119ae1800ffc` | yes |
  | `schema.json` | `d3ddaefbee593abf74beeda91bdf57b58ef99bf90219dc1cb4ae90be3ba18518` | no (`e747a7be…`) |
  | `schema.unstable.json` | `81846e35ea03368ab78d7f5eebaa2f6638329ac98fa10b216de2e881ee5429ed` | no (`0aa22eba…`) |

* **F2. Where upstream marks stability.** Read. Stability is membership: a definition in `schema/v1/schema.json` is
  stable, one only in `schema/v1/schema.unstable.json` (methods: `meta.unstable.json`) is not, and its description
  opens "**UNSTABLE**". The Rust schema crate gates unstable code behind Cargo features
  (`agent-client-protocol-schema/Cargo.toml:29-44`, the `unstable` umbrella). At `1.35.0` it lists no subagent or plan
  feature; it still lists `unstable_end_turn_token_usage`, `unstable_session_fork`, `unstable_mcp_over_acp`,
  `unstable_prompt_suggestions`, `unstable_session_cursors`, `unstable_speed_config_category` and others. The RFDs
  record the moves: `docs/rfds/subagents.mdx:1720` ("2026-11-20: Moved to Completed. Subagent sessions are part of the
  default v1 and v2 schemas … v1 keeps the Client's `subagents` capability") and `docs/rfds/plan-operations.mdx:211`
  ("2026-11-20: Moved to Completed. Stabilized plan operations for opt-in v1 Clients"). The v1 rules are on
  `docs/protocol/v1/subagents.mdx` and `docs/protocol/v1/agent-plan.mdx`.
* **F3. What became stable since this tree's pin.** Read and Probe. `schema/v1/CHANGELOG.md` lists two stable
  additions after `1.31.0`, both in `1.34.0`: "stabilize subagent sessions (#2939)" and "stabilize plan operations
  (#2898)". `1.35.0` adds one stable fix, "reject string payloads for v1 boolean config setters (#2981)". A structural
  diff of `schema.json`, `1.31.0` against `1.35.0` (`<scratch>/acpstable/stable-diff.txt`):
  * 183 to 203 definitions, none removed. Added: `ErrorStopReason`, `IdleStateUpdate`, `PlanCapabilities`, `PlanId`,
    `PlanItems`, `PlanMarkdown`, `PlanRemoved`, `PlanUpdate`, `PlanUpdateContent`, `RequiresActionStateUpdate`,
    `RunningStateUpdate`, `SessionCancelCapabilities`, `SessionMessage`, `SessionMessageChunk`, `SessionReference`,
    `StateUpdate`, `SubagentCapabilities`, `SubagentSessionCapabilities`, `SubagentUpdate`, `UnknownStateUpdate`.
  * `ClientCapabilities` gains `plan` and `subagents`; `SessionUpdate` gains `plan_update`, `plan_removed`,
    `subagent_update`, `session_message` and `session_message_chunk`; `ToolCallContent` gains `session`.
  * `SetSessionConfigOptionRequest`'s `value_id` entry gains `"not": {"properties": {"type": {"const": "boolean"}},
    "required": ["type"]}` (#2981).
  * `1.34.1` and `1.35.0` differ in the stable file by that one entry only.
* **F4. Already stable before this pin, and already unmarked here.** Probe. `usage_update`, the session config options
  (`boolean` included), notices, compaction, elicitation, terminal authentication, the tool call name and the client
  system prompt were stable at or before `1.31.0`. None of their declarations carries the frozen notice in this tree
  (`<scratch>/acpstable/frozen-now.txt`, 273 notices, none on those names). They need nothing.
* **F5. The unstable file grew keywords the loader does not model.** Probe. `schema.unstable.json` at `1.34.1` holds
  `minItems` once (`PromptSuggestion.prompt`); at `1.35.0` also `if` and `then` (`MessageMcpRequest`, #2988) and a
  second `not` on a non-catch-all variant (`InitialSessionConfigOption`'s `value_id`). The unstable file at `1.32.0`
  added the value `speed` to the stable open enum `SessionConfigOptionCategory`.

#### This SDK

* **F6. How the SDK marks instability.** Read.
  * The manifest `schema/unstable-v1.json`, frozen from `1.25.0`: 102 kept definitions, 8 replaced definitions
    (`changes`), 16 frozen methods. `load.MergeManifest` builds `acp` from `schema.json` plus the manifest
    (`cmd/generate/internal/load/manifest.go:134-210`).
  * `model.applyFrozenDeprecations` marks every declaration built from the manifest (`model/frozen.go:24-91`), and the
    emitter writes `frozenNotice`, "Deprecated: this declaration comes from the unstable ACP schema; it stays under v1
    for compatibility only (0039-MADR-five-adopter-additions-on-schema-1-25-0.md)." (`emit/types.go:207`). 273
    declarations carry it: `types_gen.go` 214, `helpers_gen.go` 27, `constants_gen.go` 16, `client_gen.go` 15,
    `agent_gen.go` 1.
  * The schema's own "**UNSTABLE**" text survives in doc comments (151 in `types_gen.go`, 25 in
    `unstable/unstable_gen.go`).
  * Package `unstable` (`unstable/unstable_gen.go`, `unstable/doc.go`) holds what the live unstable schema adds beyond
    the manifest; `make api` reports it without gating (`Makefile:115-122`).
  * The `Unstable` name prefix on an unstable-only method's types, and the `AgentExperimental` / `ClientExperimental`
    interfaces (`types_gen.go:25187`, `:25421`).
  * The protocol table quotes the unstable schema for two gates (`model/acp.go:378-379` `srcSubagents`,
    `:386-387` `srcPlan`) and gates the five update variants (`model/acp.go:224-226`, `:233-234`).
  * No build tag, no `//lint:ignore` in this tree, and no capability flag beyond the protocol's own.
* **F7. The generator refuses every newer pin as it stands.** Probe, in scratch clones.
  * `1.35.0` as downloaded: `parse schema.unstable.json: definition "MessageMcpRequest": json: unknown field "if"`
    (the strict loader, `load/load.go:48-100`; the keyword table, `model/keywords.go:28-63`).
  * With `if`, `then` and `minItems` removed from the scratch copy: `unstable-v1.json: definition "ErrorStopReason" is
    kept as unstable, but the stable schema has it` (`load/manifest.go:178-179`). Every promotion meets this.
  * With the manifest promoted (F9): `model: SetSessionConfigOptionRequest variant 2: not or unevaluatedProperties on a
    variant that is not the union's catch-all, which nothing reads`, then the same for the unstable
    `InitialSessionConfigOption`.
  * `1.34.1` with the manifest promoted: `SessionConfigOptionCategory: the live unstable schema adds an entry, index 3,
    that the generated SessionConfigOptionCategory, with 0 variants, cannot hold` (`emit/unstable.go:42-56`, G15).
* **F8. Following the stable shape exactly removes 16 names.** Probe. A manifest with the 19 now-stable definitions,
  `ClientCapabilities.plan`/`.subagents` and the five frozen `SessionUpdate` entries dropped, on `1.34.1`: the
  hand-written `PlanUpdateContent.Kind` stops compiling (`helpers.go:549`, `c.File undefined`). With that case removed,
  `python3 scripts/check_api.py v1.36.0` reports "16 incompatible, 49 compatible": `IdleStateUpdate*.Usage` and
  `StateUpdateIdle.Usage` (9), `PlanUpdateContent.File`, `PlanUpdateContentFile`, `NewPlanUpdateContentFile`,
  `SessionMessageChunk.RecipientSessionId`/`.SenderSessionId` and the same two on `SessionUpdateSessionMessageChunk`.
* **F9. Keeping the dropped shapes as frozen changes removes none.** Probe. The same manifest, plus three `changes`
  entries that keep what the stable schema dropped (`IdleStateUpdate` property `usage`; `SessionMessageChunk`
  properties `senderSessionId`, `recipientSessionId`; `PlanUpdateContent` frozen entry `type=file`): generation, `go
  build ./...` and `check_api.py v1.36.0` pass, "0 incompatible, 49 compatible"
  (`<scratch>/acpstable/api-c.log`). `1.35.0` with the same manifest and the probe-only keyword removals of F7 gives the
  identical report. The additions in `acp`: `ToolCallContent.Session`, `ToolCallContentSession`, `SessionReference`,
  `SubagentUpdate.Cwd`/`.AdditionalDirectories`, `SessionMessage.SenderMessageId`/`.RecipientMessageId`,
  `PlanMarkdown.Path`, and their copies on the inline variant types. Package `unstable` loses
  `SessionReference`, `ToolCallContentSession`, `DecodeToolCallContentSession` (reported, not gated) and gains the
  cursor and prompt-suggestion API.
* **F10. 92 notices drop, 4 move.** Probe (`<scratch>/acpstable/frozen-drop-c.txt`). Under F9 the frozen notice leaves
  92 declarations, the inventory below, and appears on the four sender/recipient fields of the two chunk types, which
  lost it as part of a wholly frozen type. One defect: the nine `Usage` fields of `IdleStateUpdate`'s inline variants
  and `StateUpdateIdle` carry no notice, and `TestUnstableManifestComplete` fails with "IdleStateUpdate.usage is in the
  manifest and not generated": a frozen property of a replaced union definition reaches the variants' fields unmarked.
* **F11. The tests that move.** Probe, F9's clone, on the Windows laptop through `run-on-host`. Root module, four:
  `TestStableSessionUpdateConstructors` ("stable variant \"plan_update\" has no constructor", and the other four),
  `TestKindCoversKeyedStableUnions` (`PlanUpdateContent` becomes a keyed stable union), `TestUnionKinds`
  (`ToolCallContent.Session: Kind() = ""`), `TestEncodingsUnchanged` (with `-update`: 24 lines removed, 28 added; each
  is a generated instance moving to the stable shape, none changes an existing type's encoding). Generator module,
  three: `TestUnstableManifestComplete` (F10), `TestUnstableEntriesOfCommittedSchema` (its three want-lists), and
  `TestProtocolTableAppliesToCommittedSchema`: "SessionMessage.senderMessageId / recipientMessageId,
  SubagentUpdate.cwd / additionalDirectories: its description gives null a meaning of its own, and no patch rule names
  it", and "SubagentUpdate.cwd: its description asks for an absolute path, and no path rule names it".
* **F12. The boolean-setter fix is already this tree's behaviour.** Probe. `{"type":"boolean","value":"true"}` decodes
  to an error today ("cannot unmarshal string into Go struct field .value of type bool"); `{"value":"v"}` decodes as
  `value_id`. #2981's `not` adds no new refusal here; only the generator's refusal of the keyword (F7) stands in the way.
* **F13. Stable rules the SDK does not enforce yet.** Read. `ToolCallContent` `session`: "Agents send it only when the
  Client advertised the `subagents` Client capability." `SubagentUpdate.cwd`: "Must be an absolute path"; its
  `additionalDirectories`: "Each path MUST be absolute"; `PlanMarkdown.path` "**MUST** be an absolute path"
  (`docs/protocol/v1/agent-plan.mdx:113`). The `cwd`, `additionalDirectories`, `senderMessageId` and
  `recipientMessageId` descriptions say "Omitted … unchanged. `null` clears it."

#### Downstream (read as data)

* **F14. gobble-cli at `31d4624`** requires `v1.36.0` (`go.mod:15`). Its 12 `//lint:ignore SA1019` lines on this SDK
  cover `PromptResponse.Usage` (`acpserver/agent.go:995`, `acpserver/prompt.go:326`, `:328`,
  `acpserver/prompt_test.go:270`, `:272`, `acpclient/conn.go:361`, `acpclient/acptest/script.go:206`, `:208`,
  `acpclient/acptest/script_test.go:49`), `SessionCapabilities.Fork` (`acpserver/agent_test.go:155`),
  `McpCapabilities.Acp` (`acpserver/agent_test.go:160`) and `McpServer.Acp` (`acpserver/mcp_test.go:208`). All stay
  unstable at `1.35.0`. It uses no promoted name.
* **F15. magic-cli-remote at `5ace399`** requires `v1.36.0` (`go.mod:11`). Eight of its nine SA1019 suppressions cover
  promoted names: `internal/provider/acpagent/acpagent.go:1403` (`PlanCapabilities`), `advertise_test.go:68`
  (`SubagentCapabilities`), `plans.go:4` and `plans_test.go:4` (file-wide), `session.go:2126`, `:2128`, `:2130`,
  `:2133` (`PlanUpdate`, `PlanRemoved`); `turnusage.go:26` (`PromptResponse.Usage`) stays. Its `.golangci.yml:74-76`
  sets `nolintlint` `allow-unused: false`, so the paired `//nolint:staticcheck` lines become findings on its next bump.
  `plans_test.go:216-221` pins the exact field tags of the plan types by reflection; `PlanUpdateContentMarkdown` gains
  `Path`, so that test changes on the bump whichever way Q2 is answered.

## Decision Drivers

* The owner's request: every stable item is stable here, with no experimental marker left on it.
* `acp`'s `v1` promise (README "Stability"; 0039 item 1): a minor release adds API and removes none, and `make api`
  gates it.
* Generated, not hand-edited: the manifest and the generated files come from tools and the pinned schema files.
* Every stable rule the SDK can check is checked, as 0054 decided for the system prompt.
* The owner is the only consumer (gobble-cli, magic-cli-remote).

## Considered Options

* O1. Pin the newest stable schema; promote by a generator mode that rewrites the manifest from the stable schema; keep
  what the stable schema dropped as frozen leftovers; add the stable rules and helpers.
* O2. As O1, but follow the stable shape exactly and remove the 16 names (F8).
* O3. Hand-edit `schema/unstable-v1.json` and leave the generator unchanged.
* O4. Let the loader promote at merge time, leaving the manifest as frozen in `1.25.0`.
* O5. Strip only the notices (a list of names the emitter skips), with no pin move.

## Decision Outcome

Chosen option: "O1", because it is the only option that gives the stable shapes their stable status, keeps `make api`
green, and keeps the manifest a generated, checked description of `acp`'s unstable-origin API. O2 is the answer to Q2
option 2 below; O3 leaves the manifest unverifiable; O4 breaks `TestUnstableManifestComplete`'s premise that the
manifest names what `acp` exports from it; O5 leaves the newer stable fields (F9) out and marks stable-schema types by a
hand list.

### D1. The pin

`schema/version` moves to the release the owner picks in Q1; the four files are its release assets byte for byte, the
manifest excepted (D2). The PLAN's first step re-checks the four SHA-256 sums of F1, or those of `1.34.1`:

| File | SHA-256 at `1.34.1` |
| :--- | :--- |
| `meta.json` | `061edb6efa8fb2aa2792459a86ec7268de5fe665bba48b2ffe7939df01481f88` |
| `meta.unstable.json` | `99f1b10aca5c1cf516bc1eb330e980e2fafd4029249bbe4c8557119ae1800ffc` |
| `schema.json` | `79fbeccc5cb5668259ee35ff7440ffd79eaf813742366ac06f707b98bbf789db` |
| `schema.unstable.json` | `fae41cc0d11b89001cf129c68c37c9c7233068a6f3cc7d08fbb54b6d9d8c5688` |

### D2. Promotion: `go run ./cmd/generate -promote-stable`

A new generator mode rewrites `schema/unstable-v1.json` once per pin move, and the record that moves the pin commits
the result. For the pinned stable schema it:

* drops each kept definition the stable schema now defines (`manifest.go:178` stops refusing them: they are no longer
  kept);
* drops each changed property and each frozen entry the stable schema now defines with the same shape, and a change
  left with neither;
* for a dropped definition whose frozen shape has a property or entry the stable one lacks, writes a `changes` entry
  that keeps it (Q2 option 1), or keeps nothing (Q2 option 2);
* refuses a kept or changed item the stable schema defines with another type (the G3 rule of `applyChange`, reused);
* leaves `version`, `schema` (`1.25.0`, the freeze) and every unstable-only item as they are, and writes in sorted
  order so a rerun is a no-op.

`-write-unstable-manifest` keeps refusing an existing manifest. `RELEASING.md:79-85` changes with it: a pin move may now
rewrite the manifest, only through `-promote-stable`, only removing or narrowing.

### D3. What is promoted

| # | Item | SDK marker now (file:line, `a6495a5`) | Upstream at the pin | Action |
| :--- | :--- | :--- | :--- | :--- |
| I1 | `subagent_update`: `SessionUpdate.SubagentUpdate`, `SessionSubagentUpdate`, `SubagentUpdate` | frozen notice, `types_gen.go:16749`, `:16415`, `:18789` | stable; gains `cwd`, `additionalDirectories` | promote; add both fields as patches with path rules (D5) |
| I2 | `clientCapabilities.subagents`: `ClientCapabilities.Subagents`, `SubagentCapabilities` | `types_gen.go:1711`, `:18674` | stable, same shape | promote |
| I3 | `SubagentSessionCapabilities`, `SessionCancelCapabilities` | `types_gen.go:18721`, `:13496` | stable, same shape | promote |
| I4 | `session_message`: `SessionUpdate.SessionMessage`, `SessionUpdateSessionMessage`, `SessionMessage` | `types_gen.go:16760`, `:16522`, `:14685` | stable; gains `senderMessageId`, `recipientMessageId` | promote; add both as patches (D5) |
| I5 | `session_message_chunk`: `SessionUpdate.SessionMessageChunk`, `SessionUpdateSessionMessageChunk`, `SessionMessageChunk` | `types_gen.go:16770`, `:16607`, `:14766` | stable; drops `senderSessionId`, `recipientSessionId` | promote; the two fields per Q2 |
| I6 | `StateUpdate` and its five variants and members; `RunningStateUpdate`, `RequiresActionStateUpdate`, `UnknownStateUpdate`, `ErrorStopReason`; constructors `NewStateUpdate*` | `types_gen.go:18198`, `:17935-18233`, `:13364`, `:13033`, `:20302`, `:6695`; `helpers_gen.go:424-462` | stable, same shape | promote |
| I7 | `IdleStateUpdate` and its eight inline variants; `NewIdleStateUpdate*` | `types_gen.go:7310`, `:6863-7362`; `helpers_gen.go:166-231` | stable; drops `usage` (still unstable: `unstable_end_turn_token_usage`) | promote; `Usage` per Q2, and marked (D6) |
| I8 | `plan_update` / `plan_removed`: `SessionUpdate.PlanUpdate`, `.PlanRemoved`, `SessionPlanUpdate`, `SessionUpdatePlanRemoved`, `PlanUpdate`, `PlanRemoved`, `PlanId`, `PlanItems` | `types_gen.go:16701`, `:16711`, `:15766`, `:15836`, `:11535`, `:11484`, `:11331`, `:11344` | stable, same shape | promote |
| I9 | `PlanMarkdown`, `PlanUpdateContent` (`Items`, `Markdown`), `NewPlanUpdateContentItems`, `NewPlanUpdateContentMarkdown` | `types_gen.go:11431`, `:11794-11812`; `helpers_gen.go:303`, `:329` | stable; `PlanMarkdown` gains `path`; the `file` variant is gone | promote; `path` with a path rule (D5); `File`, `PlanUpdateContentFile`, `PlanFile`, `NewPlanUpdateContentFile` (`types_gen.go:11687`, `:11278`; `helpers_gen.go:316`) per Q2 |
| I10 | `clientCapabilities.plan`: `ClientCapabilities.Plan`, `PlanCapabilities` | `types_gen.go:1681`, `:11073` | stable, same shape | promote |
| I11 | `ToolCallContent` `session` variant: `unstable.ToolCallContentSession`, `unstable.DecodeToolCallContentSession` | `unstable/unstable_gen.go:1596`, `:1640` | stable | move to `acp` as `ToolCallContent.Session` (generated); gate it (D5) |
| I12 | `unstable.SessionReference` | `unstable/unstable_gen.go:1027` | stable | move to `acp` (generated) |
| I13 | the gate sources `srcSubagents`, `srcPlan`, `srcSubagentPatch`, commented "from the unstable schema" | `model/acp.go:378-379`, `:386-387`, `:299-300` | the sentences are in the stable schema, reworded ("the Client") | re-quote from `schema.json`; comment "from the schema" |

Everything else the SDK marks unstable stays as it is: the NES, document and provider methods, `session/fork`,
`mcp/message` and `McpServer`'s `acp`, `positionEncoding(s)`, `Usage` and `PromptResponse.Usage`,
`SessionCapabilities.Fork`, `McpCapabilities.Acp`, and package `unstable`'s other names. Nothing stable upstream is
missing from the SDK after the regeneration; before it, the five fields of I1, I4 and I9 are emitted nowhere (0039: a
new field of a stable type is not emitted).

### D4. The generator's keyword treatments

| Keyword or case | Where at the pin | Decision |
| :--- | :--- | :--- |
| `minItems` | unstable `PromptSuggestion.prompt` (`1.32.0`+) | load it; `TreatValidate` with the existing `RuleMinItems`; `unstable.PromptSuggestion` with an empty `prompt` fails `Validate` |
| `not` on a non-catch-all variant | stable `SetSessionConfigOptionRequest` `value_id`, unstable `InitialSessionConfigOption` `value_id` (`1.35.0` only) | accept it when it negates exactly the discriminator `const` of a sibling variant, which dispatch already routes there (F12); refuse every other such `not` as today |
| `if` / `then` | unstable `MessageMcpRequest` (`1.35.0` only) | load them; refuse them on any definition rendered into `acp` or `unstable`; at the pin they reach neither (`UnstableMessageMcpRequest` is built from the manifest), as 0054 D3 treated `proxyMethods` |
| a value the live unstable schema adds to a stable open enum | `SessionConfigOptionCategory` `speed` (`1.32.0`+) | per Q3 |

Rows for `not` and `if`/`then` apply only if Q1 picks `1.35.0`.

*(2026-11-29: the `minItems` row's check failed any nil array, an absent optional one too; `PromptSuggestion.prompt` is
required and not nullable, so nothing changed for it.
[0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md),
D10, passes nil where the array is optional or nullable.)*

### D5. Protocol-table rules (`model/acp.go`)

* `PatchFields`: `SubagentUpdate.cwd`, `SubagentUpdate.additionalDirectories`, `SessionMessage.senderMessageId`,
  `SessionMessage.recipientMessageId`, each quoting its stable description (F13). Their Go types are then `Patch[…]`,
  like the other `SubagentUpdate` fields; they land in the same release as the fields, so no `*T` is ever published.
* `AbsolutePaths`: `SubagentUpdate.cwd`, each `SubagentUpdate.additionalDirectories` entry, `PlanMarkdown.path`.
* Gate: `ToolCallContent` variant `session` needs the client's `subagents`, `GateVariant`, on what the agent sends
  wherever a `ToolCallContent` travels (`session/update` `tool_call` and `tool_call_update`,
  `session/request_permission`'s `toolCall`), source "Agents send it only when the Client advertised the `subagents`
  Client capability.". A send without the capability is refused; a receipt is answered as every other gated variant,
  `-32602`, with `WithInboundValidation` as the way round (0015 H1).

### D6. Hand-written code

* Constructors, one per newly stable `SessionUpdate` variant, in `helpers.go`, beside `UpdateCompaction`:
  `UpdatePlanContent(content PlanUpdateContent) SessionUpdate`, `UpdatePlanRemoved(id PlanId) SessionUpdate`,
  `UpdateSubagent(child SessionId) SessionUpdate`, `UpdateSessionMessage(id MessageId) SessionUpdate`,
  `UpdateSessionMessageChunk(id MessageId, content ContentBlock) SessionUpdate`; and
  `ToolSessionRef(id SessionId) ToolCallContent` beside `ToolTerminalRef`.
* `ToolCallContent.Kind` returns `"session"` for the new variant; `PlanUpdateContent.Kind`'s doc stops calling the type
  unstable, and keeps its `file` case only under Q2 option 1.
* Under Q2 option 1, the generator marks a frozen property of a replaced union definition on every inline variant's
  field (F10's defect), so all nine `Usage` fields carry the notice.

### D7. Docs and changelog

`README.md` (`:235`, `:409-410`, `:608-610`, the "Stability" section `:1941-1962`), `docs/architecture.md` (`:15-16`,
`:94`, `:1048-1108`, `:1532`), `RELEASING.md:79-85`, `unstable/doc.go:11-14`, `CHANGELOG.md` "Unreleased", and the
`docs/README.md` index and "I want to…" row. Records already committed stay as written.

### D8. The release

A minor, `v1.37.0`: it adds API and, under Q2 option 1, removes none from a gated package. Tag and push on the owner's
word only. The release notes list package `unstable`'s removals (I11, I12) and additions.

### State table

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S1 | the pinned stable schema defines a kept manifest definition | decided | `-promote-stable` drops it; generation reads it from `schema.json` | generator test on a fixture manifest; the committed manifest lists none of I1-I12 |
| S2 | a frozen property or entry the stable shape lacks | open (Q2) (decided 2026-11-28: see the amendment) | kept as a frozen change, or removed | `check_api` exit; plant P1 |
| S3 | a kept item the stable schema types differently | decided | `-promote-stable` refuses, naming it | generator test, planted type change |
| S4 | `-promote-stable` rerun on its own output | decided | no change | generator test: byte-identical second run |
| S5 | a promoted declaration | decided | no `Deprecated:` notice, no "**UNSTABLE**" text | root test over the I1-I12 names; plant P2 |
| S6 | a frozen property of a replaced union (`IdleStateUpdate.usage`) | decided if Q2 = 1 (decided 2026-11-28: see the amendment) | every inline variant's field carries the notice | `TestUnstableManifestComplete`; plant P3 |
| S7 | `ToolCallContent` `session` sent without `subagents` | decided | refused on send; `-32602` on receipt | gate test; plant P4 |
| S8 | `ToolCallContent` `session` with `subagents` advertised | decided | passes, round-trips, `Kind() == "session"` | `TestUnionKinds`, gate test |
| S9 | `SubagentUpdate.cwd` / `additionalDirectories` / `PlanMarkdown.path` relative | decided | refused on send and receipt | path-rule test; plant P5 |
| S10 | the four patch fields omitted, `null`, a value | decided | unchanged, cleared, replaced, each round-tripping | patch test |
| S11 | `{"type":"boolean","value":"<string>"}` | decided | decode error, as today (F12) | root test pinning it |
| S12 | `unstable.PromptSuggestion` with `prompt: []` | decided | `Validate` error | unstable test; plant P6 |
| S13 | `if`/`then` on a rendered definition | decided if Q1 = `1.35.0` (decided 2026-11-28: see the amendment) | generator refuses | model test on a fixture |
| S14 | `not` negating something other than a sibling's discriminator | decided if Q1 = `1.35.0` (decided 2026-11-28: see the amendment) | generator refuses, as today | model test |
| S15 | an unstable value added to a stable open enum (`speed`) | open (Q3) (decided 2026-11-28: see the amendment) | per Q3 | per Q3 |
| S16 | each newly stable `SessionUpdate` variant | decided | has a constructor that validates and round-trips | `TestStableSessionUpdateConstructors` |
| S17 | `PlanUpdateContent` as a keyed stable union | decided | listed with its `Kind()` | `TestKindCoversKeyedStableUnions` |
| S18 | the encodings of existing types | decided | unchanged apart from F11's instance moves | `TestEncodingsUnchanged`, golden diff reviewed |
| S19 | `make api` against `v1.36.0` | decided if Q2 = 1 (decided 2026-11-28: see the amendment) | 0 incompatible in gated packages | `make api` |
| S20 | the schema pin | open (Q1) (decided 2026-11-28: see the amendment) | per Q1 | `schema/version`, SHA-256 check |

### Questions for the owner

1. **Q1. Which pin?**
   1. `1.35.0`, the newest stable (recommended). Cost: D4's `not` and `if`/`then` treatments besides `minItems` and Q3;
      gains #2981's stable text, a behaviour the SDK already has.
   2. `1.34.1`. Cost: `minItems` and Q3 only; the next bump meets `not` and `if`/`then` anyway.
   3. `1.34.0`, the release that stabilized both features. Same cost as `1.34.1`, one more documentation-only release
      behind.
2. **Q2. The shapes the stable schema dropped (16 names, F8).**
   1. Keep them as frozen, deprecated members of the now-stable types (recommended): `make api` stays green, `v1`'s
      promise holds, magic-cli-remote's `File` uses compile. Cost: the D6 generator fix, and four leftovers on stable
      types that the stable schema no longer names.
   2. Remove them, following the stable shape exactly, as a recorded break of the `v1` promise in a minor. Cost: `make
      api` fails and needs a recorded exception; magic-cli-remote's `plans_test.go:103`, `:219` stop compiling; the
      README "Stability" section changes its promise.
   3. Remove them in a `/v2` module path. Cost: every importer's path changes, for 16 names nobody but magic-cli-remote's
      test uses.
3. **Q3. An unstable value on a stable open enum (`speed`).**
   1. Emit it in package `unstable` as a constant of `acp`'s type,
      `unstable.SessionConfigOptionCategorySpeed acp.SessionConfigOptionCategory = "speed"` (recommended); the value
      already decodes in `acp` through the open enum's string. Cost: a generator change to G15 for open enums only.
   2. Emit nothing, and let G15 skip a value on an open enum with a generator note. Cost: the value has no name in Go.
   3. Keep refusing: no newer pin is possible until upstream stabilizes `speed`.

### Consequences

* Good, because subagents, plan operations and their capabilities are stable here, with no SA1019 on their use.
* Good, because the newer stable fields arrive (I1, I4, I9) with the stable rules checked (D5).
* Good, because under Q2 option 1 no caller breaks, and `make api` keeps gating.
* Neutral, because magic-cli-remote must delete eight suppressions and update one reflection test on its bump, and
  gobble-cli needs nothing.
* Bad, because the generator grows a mode and up to four keyword treatments, and under Q2 option 1 stable types keep
  four deprecated leftovers.

### Confirmation

* `schema/version` and the four files match D1's sums; `-promote-stable` run twice gives one manifest.
* `make api` against `v1.36.0`: 0 incompatible in gated packages (Q2 option 1).
* No declaration of D3 carries `Deprecated:` (S5); `go test ./...` in both modules through `run-on-host`; the plants of
  the PLAN caught; CI green.

Implementation is [0059-PLAN-promote-stable-subagents-and-plan-operations.md](0059-PLAN-promote-stable-subagents-and-plan-operations.md).

## Pros and Cons of the Options

### O1. Newest pin, generated promotion, frozen leftovers

* Good, because the manifest stays tool-written and checked, and `v1` holds.
* Bad, because the generator grows a mode and the leftovers stay deprecated on stable types.

### O2. O1 without the leftovers

* Good, because the types match the stable schema exactly.
* Bad, because 16 names go in a minor, against the README promise and the `make api` gate.

### O3. Hand-edit the manifest

* Good, because no generator change.
* Bad, because nothing checks the edit, and the next pin move repeats it by hand.

### O4. Promote at merge time

* Good, because the manifest never changes.
* Bad, because the manifest then names definitions `acp` no longer builds from it, and `TestUnstableManifestComplete`
  must be weakened.

### O5. A skip list for the notices

* Good, because no pin move.
* Bad, because the newer stable fields stay out, and a hand list overrides the schema.

## More Information

* Upstream: `schema/v1/CHANGELOG.md` at `065b579`; `docs/rfds/subagents.mdx:1336-1346`, `:1720`;
  `docs/rfds/plan-operations.mdx:209-211`; `docs/protocol/v1/subagents.mdx`, `docs/protocol/v1/agent-plan.mdx:104-113`;
  `agent-client-protocol-schema/Cargo.toml:23-44`.
* Records: [0039-MADR-five-adopter-additions-on-schema-1-25-0.md](0039-MADR-five-adopter-additions-on-schema-1-25-0.md)
  (the manifest), [0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md](0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md)
  (the last pin move, D3's precedent), [0015-MADR-validate-absolute-protocol-paths.md](0015-MADR-validate-absolute-protocol-paths.md)
  (path rules), [0024-PLAN-api-gate-and-deprecation.md](0024-PLAN-api-gate-and-deprecation.md) (the gate).
* Probe evidence, kept in `<scratch>/acpstable/`: `stable-diff.txt`, `manifest-vs-stable.txt`, `gen-*.log`,
  `api-b.log` (F8), `api-c.log` (F9), `frozen-drop-c.txt` (F10), `test-c-root.log` and `test-c-gen.log` (F11),
  `golden-c.txt`, `probe-bool.log` (F12), `ds-gobble.txt`, `ds-mcr.txt` (F14, F15). The scripts that produced them are
  beside them.

## Amendment 2026-11-28: the owner's rulings

The owner answered the three questions and approved the PLAN on 2026-11-28, relayed by the coordinator. The answers,
in the owner's own words:

| Question | Answer (quoted) | Outcome |
| :--- | :--- | :--- |
| Q1. Which pin? | "1.35.0, the newest (Recommended)" | `schema-v1.35.0` (`065b579`); the generator learns D4's `not` and `if`/`then` treatments |
| Q2. The dropped shapes | "Keep them as deprecated (Recommended)" | the stable shapes added; the 16 dropped names kept as deprecated members; `make api` 0 incompatible | *(superseded 2026-11-28 by the second ruling on Q2, below)*
| Q3. The `speed` value | "Skip it" | nothing emitted for `speed`; the generator skips the value explicitly instead of refusing, and a test pins the skip |
| The PLAN | "Approve; build it (Recommended)" | [0059-PLAN-promote-stable-subagents-and-plan-operations.md](0059-PLAN-promote-stable-subagents-and-plan-operations.md) is in progress |

The coordinator's brief for the build adds two requirements, recorded here as rows: the names package `unstable` held
for I11 and I12 keep compiling, and the `IdleStateUpdate` defect of F10 is fixed with a test.

### D9. The old `unstable` names

`unstable.ToolCallContentSession`, `unstable.SessionReference` and `unstable.DecodeToolCallContentSession` move to
`acp` with the regeneration, and a hand-written file of package `unstable`, `unstable/promoted.go`, keeps the three
names: two aliases of `acp`'s types and the function, decoding a payload into `acp.ToolCallContentSession`. Each
carries "Deprecated: … use acp.<name>". `output.Write` keeps the file, whose first line is not the generated header.

### D10. The skipped value

For a value the live unstable schema adds to a stable **open** enum (`KindOpenEnum`), the generator emits nothing and
names the skip on standard error, "generate: unstable: SessionConfigOptionCategory: value \"speed\" skipped (an open
enum's unstable value; 0059-MADR Q3)". The value still decodes and re-encodes in `acp` through the open enum's string.
A new entry of any other kind of stable type keeps G15's refusal.

### Decided rows

Every row of the state table is now decided:

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S2 | a frozen property or entry the stable shape lacks | decided (Q2) | kept as a frozen change: `IdleStateUpdate.usage`, `SessionMessageChunk.senderSessionId`/`.recipientSessionId`, `PlanUpdateContent` `type=file` | `-promote-stable` test; `make api`; plant P1 | *(superseded 2026-11-28 by the second ruling on Q2, below)*
| S6 | a frozen property of a replaced union | decided (Q2) | every inline variant's field carries the notice | `TestUnstableManifestComplete`, model test; plant P3 | *(superseded 2026-11-28 by the second ruling on Q2, below)*
| S13 | `if`/`then` on a definition the model builds | decided (Q1) | refused, naming it; at the pin none is built | model test; plant |
| S14 | `not` on a non-catch-all variant that is not a sibling's discriminator negation | decided (Q1) | refused, as today; the sibling negation is accepted | model test; plant P7 |
| S15 | an unstable value added to a stable open enum | decided (Q3) | skipped and named; no Go name | emit test, committed-schema test; plant P8 |
| S19 | `make api` against `v1.36.0` | decided (Q2) | 0 incompatible in gated packages | `make api` | *(superseded 2026-11-28 by the second ruling on Q2, below)*
| S20 | the schema pin | decided (Q1) | `1.35.0`, D1's F1 sums | `schema/version`, SHA-256 check |
| S21 | a value added to a stable closed enum or a non-enum type | decided | G15's refusal stays | emit test |
| S22 | the old `unstable` names of I11, I12 | decided (coordinator's brief) | compile, deprecated, and decode as before | `unstable` test; plant P9 |

## Amendment 2026-11-28 (second): Q2 ruled again

The owner changed the answer to Q2 on 2026-11-28, relayed by the coordinator. The new answer, in the owner's own words,
replaces "Keep them as deprecated (Recommended)":

| Question | Answer (quoted) | Outcome |
| :--- | :--- | :--- |
| Q2. The dropped shapes | "Drop all 16; update magic-cli-remote (Recommended)" | the promoted types follow the stable shape exactly; the 16 names of F8 are removed in the minor; the three `changes` entries that kept them (`IdleStateUpdate`, `SessionMessageChunk`, `PlanUpdateContent`) are not written; `PlanUpdateContent.Kind` loses its `file` case |

The coordinator's evidence, read only: gobble-cli and magic-cli-remote are this module's only importers; gobble-cli uses
none of the 16 names; magic-cli-remote uses only the plan file variant (`internal/provider/acpagent/plans.go:40-42`,
`plans_test.go:103`, `:219`) and moves to the stable `path` in its own `v0.27.0` pin work. The owner's standing rule is no
backward-compatibility engineering, the owner being the sole user.

Consequences for this record:

* `make api` against `v1.36.0` reports the 16 names as incompatible. This is an accepted, recorded break of the `v1`
  promise in a minor, by this ruling.
* D6's inline-variant marking was built for the kept `IdleStateUpdate.usage`. With those fields removed it marks nothing
  at this pin; whether it stays as generator behaviour is part of the decision below.
* The README "Stability" section's promise changes with the break.

### Open: how the API gate accepts a recorded break

`scripts/check_api.py` (`:110-150`) fails on any incompatible change in a gated package and has no allowlist or
exception; `make api` and CI's "API compatibility (apidiff)" step (`.github/workflows/ci.yml:114-116`) run it against the
newest `v1` tag on every push, and `RELEASING.md:97-110` requires it to exit 0 on the release commit. No earlier record of
this repository accepted a gated break. The build stopped here, as the coordinator's brief requires, until the owner
decides the mechanism.

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S2' | a frozen property or entry the stable shape lacks | decided (second Q2) | removed; `-promote-stable` writes no change for it | `-promote-stable` test; plant |
| S6' | a frozen property of a replaced union | open *(decided 2026-11-28: see the third amendment)* | no such property at the pin; keep or drop the D6 marking | per the owner |
| S19' | `make api` against `v1.36.0` | open *(decided 2026-11-28: see the third amendment)* | 16 incompatible, accepted by a mechanism not yet decided | per the owner |
| S23 | each of the 16 names | decided (second Q2) | absent from the module | a test that fails to find each, or a plant |

## Amendment 2026-11-28 (third): the gate's break list; S6' and S19' closed

The owner chose how the API gate accepts the recorded break, relayed by the coordinator, in the owner's own words:

| Question | Answer (quoted) | Outcome |
| :--- | :--- | :--- |
| How the API gate accepts a recorded break | "A recorded break list in the gate (Recommended)" | `scripts/check_api.py` reads `scripts/api_breaks.json`: entries of a base, the record that accepted the break, and the exact incompatible lines of the gated packages. Against an entry's base the gate passes only when the incompatible lines are exactly the entry's; one more fails, and so does one listed that does not occur. Against any other base an entry does nothing. The 0059 entry is base `v1.36.0` and the 16 lines of F8. |

### D11. The break list

* The list is data beside the gate, checked when read: a `v1.X.Y` base, a MADR file name, a non-empty list of distinct
  lines, one entry per base. A flaw is a tool error (exit 2).
* CI's "API compatibility (apidiff)" step runs `make api`, which runs `check_api.py` with the list, so CI accepts the
  16 against `v1.36.0` and nothing else. After the `v1.37.0` tag the newest tag is the base and the entry does nothing;
  it stays as the record of the break.
* Tests in `scripts/test_check_api.py`, run by `make check-tools`: exactly the listed breaks pass; an unlisted break
  fails; a listed break that does not occur fails; the list does nothing against another base; malformed lists are tool
  errors; the committed list names 0059's 16 against `v1.36.0`.

### The open rows closed

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S6' | a frozen property of a replaced union | decided (second Q2) | no such property is kept at the pin, and D6's inline-variant marking existed only "Under Q2 option 1" (D6, last item); with Q2 answered "Drop all 16", the marking is not built, and the fix of F10's defect is moot: the nine `Usage` fields are removed, not marked | the generator's committed-schema tests (`TestUnstableManifestComplete`, `TestUnstableEntriesOfCommittedSchema`) at the pin |
| S19' | `make api` against `v1.36.0` | decided (this ruling) | exactly the 16 listed lines incompatible, accepted by the break list; exit 0 | `make api`; `scripts/test_check_api.py`; plants P10-P12 |
| S24 | an incompatible line not in the list, against its base | decided (this ruling) | the gate fails | `test_an_unlisted_break_fails`; plant P10 |
| S25 | a listed line that does not occur, against its base | decided (this ruling) | the gate fails | `test_a_listed_break_that_does_not_occur_fails`; plant P11 |
| S26 | the list against any other base | decided (this ruling) | it does nothing | `test_the_list_does_nothing_against_another_base`; plant P12 |

### Deviation 1's reach

The PLAN's deviation 1 lets a patch rule stand on a property without `x-deserialize-default-on-error`, which then decodes
strictly. Before it, the model refused such a rule, so every patch field in the generated code had the keyword, and the
emitter's lenient set (`emit/types.go`, `emitObjectCodec`) took a patch field through `DefaultOnError` as well as through
`Patch`; dropping the `Patch` reason changes no field that had the keyword. Of the 16 patch rules at the pin, 14 have the
keyword and 2 do not, `SubagentUpdate.cwd` and `.additionalDirectories`, both new (`<scratch>/acpstable/deviation1-evidence.txt`).
No existing generated type decodes differently.

With these, no row of the state table is open, and the record stays `accepted`.

## Amendment 2026-11-28 (fourth): `PlanFile` goes too; the 17th listed break

The code review of 0059 came back ready with notes, and the owner allowed a narrow third pass, in the owner's own words:
"Allow a narrow third pass for all of it (Recommended)".

* **`PlanFile` is removed.** It is a kept, unstable-only definition of the manifest that only the frozen `file` entry of
  `PlanUpdateContent` reached. With that entry dropped by the second Q2 answer it is reached by nothing, so it falls
  under "follow the stable shape exactly". `-promote-stable` gains the rule that removes it: a kept definition that a
  dropped part reached, and that nothing left reaches (the stable schema, a kept fragment, a change's fragment), is
  dropped with its fragment and named. No other kept definition meets it at the pin.
* **The break list holds 17 lines.** `PlanFile`'s apidiff line joins the 0059 entry of `scripts/api_breaks.json`, and
  `make api` against `v1.36.0` must show 17 of 17 listed, 0 unlisted. The CHANGELOG's Removed entry and its migration
  note name it; `TestRemovedNamesAreGone` checks it.
* The other notes change no decision: a test row for the `session` gate on `session/request_permission`'s `toolCall`,
  which D5 names; `SkipOpenEnumValues` refuses an added entry with no `const` (D10 skips a value, and an entry without
  one has none); `minItems` is refused anywhere but on a property (D4 decided it as a property's check).

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S27 | a kept definition only a dropped part reached | decided | dropped with its fragment, named | `TestPromoteStable`; plant |
| S28 | `PlanFile` | decided | absent; its apidiff line listed | `TestRemovedNamesAreGone`; `make api` 17 of 17 |
| S29 | `session` content in `session/request_permission`'s `toolCall` without `subagents` | decided | refused on send, `-32602` on receipt | `TestValueGates` row; plant |
| S30 | an entry the live unstable schema adds to a stable open enum with no `const` | decided | refused (G15), not skipped | engine case `refuse-unstable-open-enum-keyless-entry`; plant |
| S31 | `minItems` on a definition or a union variant | decided | refused | model test; plant |

*(2026-11-29: S31 stands; [0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md),
D2, accepts `minItems` on a property of an inline variant, a nested inline object or a union definition, where
`Validate` checks it.)*
