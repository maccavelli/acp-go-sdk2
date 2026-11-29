---
status: accepted
date: 2026-11-29
decision-makers: the repository owner
consulted: "this tree at `4fd5628` (`v1.37.0-1-g4fd5628`), its `schema/` files at the `schema-v1.35.0` pin; the upstream specification at `schema-v1.35.0` (`065b579`), the read-only copy 0059 took; the tags of the upstream repository on 2026-11-29; a scratch clone of this tree for the probes; gobble-cli's 0076-MADR (Amendment 8, in its working copy on 2026-11-29) and magic-cli-remote at `5ace399`, read as data"
informed: gobble-cli, magic-cli-remote, the coordinator
---

# Carry the error object on an idle state, allow `minItems` wherever `Validate` checks it, and close 0059's count

## Context and Problem Statement

The owner ruled on 2026-11-29, in the owner's own words: "Do them all now, one record per repo". This record clears
the three items listed under "acp-go-sdk2" in the fleet's follow-up list (`<gitrepos>/go/docs/follow-ups.md`, outside
any repository):

1. **The error object on an idle state.** gobble-cli's 0076-MADR, Amendment 8, item A5, ruled by the owner as "In
   gobble metadata now; fix the SDK later (Recommended)": "Carry the error in `_meta.gobble.error` now and open an
   acp-go-sdk2 record to add the spec's error object." Its row R149 names this record
   `0061-MADR-carry-the-error-object-on-an-idle-state-update.md`; this file carries number 0061, from
   `python3 scripts/check_records.py --next` on 2026-11-29, under a slug that covers all three items.
2. **`minItems` placement.** The generator refuses `minItems` on a property of an inline variant or of a nested inline
   object, though `Validate` checks those fields.
3. **0059-PLAN's count.** Its pass-3 entry says two `PlanFile` lines left the encodings golden; it was three.

### Findings

Each finding is marked **Read** (text or code read at the cited place) or **Probe** (a run whose output is quoted).
Probes ran in `<scratch>/fu-acp-go-sdk2/`, on a clone of this tree; nothing in this tree was changed by them.

#### The error object

* **F1. The pinned stable schema carries the error object on the idle state.** Read. `schema/version` is `1.35.0`, and
  the four schema files match 0059-MADR D1's SHA-256 sums. In `schema/schema.json`, `StateUpdate` (`:4827`) has an
  `idle` variant that is `allOf` of one `$ref` to `IdleStateUpdate` (`:4858`). `IdleStateUpdate` (`:4983-5159`) is a
  union discriminated by `stopReason`, with its own properties `_meta` and `stopReason` and eight members: `end_turn`,
  `max_tokens`, `max_turn_requests`, `refusal`, `cancelled`, `error`, the catch-all `other` (`additionalProperties`
  `true`) and `none`. The `error` member is `allOf` of one `$ref` to `ErrorStopReason` (`:5067`), whose one property
  is `error`, an `Error` or `null`: "The failure, as a JSON-RPC error object. Optional. Omitted or `null` both mean the
  agent is not reporting failure details. Agents SHOULD include it." (`:4965-4982`). `schema.unstable.json` has the
  same shape, plus the unstable `usage` property. No later or unstable-only schema is needed.
* **F2. No newer stable schema.** Probe. On 2026-11-29 the upstream repository has 27 `schema-v1.*` tags, none above
  `schema-v1.35.0` (no `schema-v1.4*` tag; the `schema-v1.3*` tags end at `1.35.0`). The pin is the newest.
* **F3. The specification's rules.** Read, `docs/protocol/v1/subagents.mdx` at `065b579`. `:380`: "A failure that ends
  the child's foreground work is `idle` with `stopReason: "error"` and, when available, the failure as a JSON-RPC error
  object in `error`. … This snapshot is the only place the Client learns that the child's work failed", with the
  example at `:382-402` (`"state": {"state": "idle", "stopReason": "error", "error": {"code": -32000, "message":
  "Authentication required"}}`). `:378`: "Clients keep a state or stop reason they do not recognize, together with its
  payload."
* **F4. The SDK drops both.** Probe (`<scratch>/fu-acp-go-sdk2/probe-idle.log`). Decoding the specification's example
  into `acp.StateUpdate` and encoding it again gives `{"state":"idle","stopReason":"error"}`: the `error` object is
  gone, with no error. So does a whole `session/update` `subagent_update`. `{"state":"idle","stopReason":"_x",
  "detail":"kept?"}` comes back as `{"state":"idle","stopReason":"_x"}`, against F3's second rule. Decoded on its own,
  `acp.IdleStateUpdate` keeps both: `{"error":{"code":-32000,"message":"Authentication required"},"stopReason":"error"}`
  and, through `IdleStateUpdateOther.Extra`, `"detail":"kept?"`.
* **F5. Why: the variant flattens the union away.** Read. `StateUpdateIdle` (`types_gen.go:17698-17710`) has `Meta`,
  `State` and `StopReason *string`, and nothing else. The model builds an inline variant from `expandAllOf` of it
  (`cmd/generate/internal/model/schema.go:28`), which merges the referenced definition's own properties and copies its
  `anyOf` (`schema.go:88-93`); `inlineOf` then builds fields from the properties alone (`model/fields.go:719-741`), and
  `flatMembers` reads a referenced union only when every member is a reference (`model/model.go:1179-1188`,
  `:1193-1229`). Nothing reads the copied `anyOf`, so the members' own properties and the catch-all's extra keys are
  dropped without a refusal, where `checkKeywords` exists to refuse what the model "would drop or loosen silently"
  (`schema.go:260-268`).
* **F6. It happens once at the pin.** Probe (`<scratch>/fu-acp-go-sdk2/flattened.txt`). Over both schema files, the
  only union variant that reaches, through `allOf`, a union whose members are not all references is `StateUpdate`'s
  `idle` variant. What it loses: the `error` member's `error`, and the catch-all's extra keys.
* **F7. Who is affected.** Read. gobble-cli (`12240d6`, untracked files included) and magic-cli-remote (`5ace399`) name
  none of `StateUpdate`, `StateUpdateIdle`, `IdleStateUpdate` or `NewStateUpdateIdle` (`git grep --untracked -n -w`,
  exit 1 for both; the control word `module` in `go.mod` found 1). gobble-cli's 0076 R149 will send `idle` with
  `stopReason: error` and its own `_meta.gobble.error` (`acpext.MinionError{Code, Message}`) until this record ships,
  then move to the specification's `error`.
* **F8. The release gate.** Read. `make api` compares against the newest `v1.X.Y` tag, now `v1.37.0`
  (`scripts/check_api.py:94-100`). `scripts/api_breaks.json` holds one entry, base `v1.36.0`, for 0059's 17 removals;
  against `v1.37.0` it does nothing (0059-MADR D11).

#### `minItems` placement

* **F9. Still as listed.** Read. `checkKeywords` refuses `minItems` unless the node's placement is `placeProperty`
  (`cmd/generate/internal/model/schema.go:286-290`), and `childPlace` gives `placeProperty` only to a property of a
  definition that is not a union (`schema.go:404-414`); a property of an inline variant, of a nested inline object, or
  of a union definition is `placeOther`. `validationShapes` lists nested structs and inline variant structs beside
  object types (`model/validate.go:173-179`), and `ownChecks` turns `minItems` 1 on any of their fields into a
  non-empty check (`validate.go:218-231`); `plainFields` gives those fields their facts (`model/fields.go:703`).
* **F10. The refusal is the only obstacle.** Probe (`<scratch>/fu-acp-go-sdk2/probe-minitems.log`,
  `probe-minitems-relaxed2.log`). At HEAD, `minItems` 1 on a property of an inline variant, of a nested inline object
  and of a union definition is refused: "minItems is checked on a property only, not here". With the refusal removed
  in the clone, each builds and gets its non-empty check: `TA.p` (variant), `TO.p` (nested object), `TA.p` and `TB.p`
  (a union's own property, on each inline variant), `T.p` (a union with referenced members). No schema file at the pin
  puts `minItems` in any of these places (0059-PLAN, pass 3: "the `minItems` placement rule fired nowhere at the pin").

#### 0059-PLAN's count

* **F11. Already corrected.** Read. `git show 3d8a796 -- testdata/encodings.golden` removes three `PlanFile` lines
  (`PlanFile {"_meta":{"k":"v"},"planId":"s","uri":"s"}` twice and `PlanFile {"planId":"s","uri":"s"}`); the golden
  at `3d8a796^` holds three, HEAD none. 0059-PLAN `:344-346` (`3d8a796`) says two; `:347`, added by `4fd5628`, reads
  "Correction (2026-11-28): the line above says two `PlanFile` lines left the golden; it was three, found on review."

#### Found while re-grounding, outside this record's items

* **F12.** `docs/README.md:180-181` still describe 0059 by its first Q2 answer ("kept deprecated") and its PLAN as
  `in-progress`; 0059-PLAN is `complete` and the second Q2 answer removed the names. Recorded as a follow-up, not
  built here.

## Decision Drivers

* The specification puts the failure on the idle state, and calls that snapshot the only place a client learns of it
  (F3); the stable schema at the pin already carries it (F1).
* A message the SDK decodes and sends on must not lose what the schema and the specification say it carries (F4); the
  generator refuses rather than drops (F5).
* `acp`'s `v1` promise: a minor adds API and removes none, `make api` gates it, and a break needs a listed entry
  (F8; 0059-MADR D11).
* Generated, not hand-edited: the fix lives in the generator, and the generated files follow from it.
* The owner is the only consumer, and neither consumer uses the names a change here could touch (F7).

## Considered Options

For item 1 (items 2 and 3 have one right answer each, D2 and D3):

* O1. The generator gives a variant that flattens a union the members' properties as optional fields, and the
  catch-all's extra keys as an `Extra`: `StateUpdateIdle` gains `Error *Error` and `Extra`. Additive.
* O2. The generator gives such a variant a field holding the referenced union itself (`StateUpdateIdle.Stop
  IdleStateUpdate`), in place of the flattened `Meta` and `StopReason`. Typed, and a recorded break.
* O3. A protocol-table rule adds the one property, `StateUpdateIdle.Error`, and nothing else.
* O4. Wait for upstream, or carry the object as unstable.

O4 is not open: the error object is in the pinned stable schema (F1), and no newer one exists (F2). It is listed so the
question asked of this record is answered.

## Decision Outcome

Chosen option for item 1: **open, pending the owner's Q1** *(decided 2026-11-29: O1, see the amendment)*; the
recommendation is "O1", because it carries both things
the specification says the idle state carries (F3) with no break, through the generator's existing flattened shape,
and fixes the one variant F6 finds without a type-specific rule. O2 is Q1 option 2, O3 Q1 option 3.

Items 2 and 3 are decided (D2, D3).

### D1. The idle state's error object (per Q1; O1 described)

Under O1, when an inline variant is `allOf` of one `$ref` to a union definition whose members are not all references:

* each member's own properties, after its own `allOf` is expanded, that the referenced definition does not declare
  become optional fields of the variant's struct, decoded and encoded under their schema names, whatever the
  discriminator holds (`StateUpdateIdle.Error *Error`, `json:"error,omitempty"`, with the description of F1);
* when the union has a catch-all member that keeps extra keys, the variant's struct keeps the keys it does not declare
  in `Extra` when the discriminator holds a value no member names, or is absent, and writes them back, a declared field
  winning, as `IdleStateUpdateOther` does; with a value a member names, unknown keys are dropped, as that member's own
  type drops them;
* the generator refuses, naming the variant and the key, a member property whose type differs between two members, or
  from a property the variant already has, and any member shape this rule does not hold (a member with `anyOf` or
  `oneOf` of its own, a member that is not an object);
* everything else about the variant stays: `Meta`, `State`, `StopReason *string`, the decode of `stopReason`, and the
  constructors.

What a sender may pair is Q2.

### D2. `minItems` on every property `Validate` checks (decided)

`checkKeywords` accepts `minItems` on a property of any node the model builds a struct from: a definition (object or
union), an inline variant, or an inline object property. Everywhere else it keeps refusing it: on a definition or a
variant itself (row S31 of 0059), under `items` or `additionalProperties`, and on anything under `not`,
`unevaluatedProperties` or a node the model builds no struct from. `minItems` other than 1, or on a non-array, keeps
`ownChecks`' refusals (`validate.go:221-228`). This is mechanical: the validator already checks these fields (F10),
and the refusal's comment says why it exists, "Validate checks minItems on a property's field alone"
(`schema.go:286`). Nothing at the pin changes: the generated files are byte-identical.

### D3. 0059-PLAN's count (closed)

Closed by `4fd5628`, which added the dated correction at 0059-PLAN `:347` (F11). The count it gives, three, matches the
golden's history. Nothing further is written in 0059's records.

### D4. The release

`v1.38.0`, a minor, tagged and pushed on the owner's word only. Under O1 and O3, `make api` against `v1.37.0` reports
additions only and `scripts/api_breaks.json` gains nothing. Under O2 it gains an entry, base `v1.37.0`, this record, and
the exact incompatible lines the PLAN's probe takes. D2 changes no generated file and ships in the same release.
gobble-cli moves from `_meta.gobble.error` to `error` in its own record (its R149).

### State table

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S1 | the specification's example (`idle`, `stopReason` `error`, an `error` object) decoded as `StateUpdate`, and as a `subagent_update`, then encoded | open (Q1) *(decided 2026-11-29: see the amendment)* | the `error` object round-trips unchanged | `TestIdleStateKeepsTheErrorObject`, red on the base; plant P1 |
| S2 | `idle` with an unknown `stopReason` and extra keys | open (Q1) *(decided 2026-11-29: see the amendment)* | the keys round-trip (F3, `:378`) | `TestIdleStateKeepsAnUnknownStopReasonsPayload`, red on the base; plant P2 |
| S3 | `idle` with a known `stopReason` and an extra key | open (Q1) *(decided 2026-11-29: see the amendment)* | under O1, dropped as the member's own type drops it | `TestIdleStateKeepsAnUnknownStopReasonsPayload` case; plant P3 |
| S4 | `idle` with `stopReason` `error` and `error` absent or `null` | open (Q1) *(decided 2026-11-29: see the amendment)* | decodes with no error object; encodes without the key | `TestIdleStateKeepsTheErrorObject` cases |
| S5 | an `error` object on an `idle` state whose `stopReason` is not `error`, or absent | open (Q2) *(decided 2026-11-29: see the amendment)* | per Q2 | per Q2; plant P4 under Q2 option 2 or 3 |
| S6 | an `error` value that is not an object (`"error":"x"`) | open (Q1) *(decided 2026-11-29: see the amendment)* | under O1, absent, as `IdleStateUpdateError` reads it (`x-deserialize-default-on-error`, `types_gen.go:7074`) | `TestIdleStateKeepsTheErrorObject` case |
| S7 | a variant over a union whose members give one key two types, or a member the rule cannot hold | open (Q1) *(decided 2026-11-29: see the amendment)* | refused, naming the variant and the key | model test `TestVariantOverAUnionRefusesWhatItCannotHold`, red on the base; plant P5 |
| S8 | the other union variants of the schema | decided | unchanged: F6 finds no other | `TestGeneratedFilesUpToDate`; the generated diff touches `StateUpdateIdle` alone |
| S9 | the encodings of existing types | decided | unchanged but for `StateUpdate`'s `idle` instance lines (`testdata/encodings.golden:853-861`), which may gain the new field | `TestEncodingsUnchanged`, golden diff reviewed and counted |
| S10 | `make api` against `v1.37.0` | open (Q1) *(decided 2026-11-29: see the amendment)* | O1, O3: 0 incompatible; O2: exactly the listed lines | `make api` |
| S11 | `minItems` 1 on a property of an inline variant, a nested inline object, a union definition (inline or referenced members) | decided | accepted; `Validate` fails an empty array with `RuleMinItems` | `TestMinItemsOnEveryCheckedProperty`, red on the base; engine case `accept-min-items-on-inline-properties`; plant P6 |
| S12 | `minItems` on a definition, a variant, under `items` or `additionalProperties`, under `not` or `unevaluatedProperties` | decided | refused, as today | `TestMinItemsOnlyOnAProperty` (S31 of 0059) gains the `not` case; plant P7 |
| S13 | the generated files at the pin after D2 | decided | byte-identical | `TestGeneratedFilesUpToDate` |
| S14 | 0059-PLAN's `PlanFile` count | decided (closed) | three, corrected at `:347` by `4fd5628` | `git show 3d8a796 -- testdata/encodings.golden` (F11) |
| S15 | a helper that builds an idle state with an error | out of scope | a struct literal holds it; no consumer asked for one | |
| S16 | gobble-cli's move off `_meta.gobble.error`, magic-cli-remote's bump | out of scope | their own records | |
| S17 | F12, the stale 0059 rows of `docs/README.md` | out of scope | a follow-up | |

### Decisions needed

1. **Q1. How the idle state carries the members' fields.**
   1. O1, flattened fields and the catch-all's `Extra` (recommended). Cost: one generator rule with its refusals; on
      `StateUpdateIdle`, an `Error` field a sender can set beside any stop reason (Q2), and an `Extra` that holds keys
      only for an unknown stop reason. Additive; no break.
   2. O2, a field holding `IdleStateUpdate`. Cost: `StateUpdateIdle.Meta` and `.StopReason` removed, a recorded break
      in a minor through a new `scripts/api_breaks.json` entry (nobody uses them, F7); a decoder that reads one object
      as two types; the deepest Go path for a sender (`StateUpdate.Idle.Stop.Error.Error`). Q2 does not arise.
   3. O3, one protocol-table rule for `StateUpdateIdle.Error`. Cost: a rule naming one type where the defect is the
      generator's; an unknown stop reason's payload stays dropped, against F3's second rule; the next union a variant
      flattens is lost again without a refusal.
2. **Q2. An `error` object beside a stop reason other than `error` (O1 only).**
   1. Send and accept it as given (recommended): the schema's members do not forbid extra keys, and the SDK checks what
      the schema states. Cost: a sender can pair them meaninglessly; the doc comment says the field belongs with
      `stopReason` `error`.
   2. Refuse it on send and on receipt (`-32602`), as a value rule. Cost: refuses messages the schema accepts; a new
      rule kind for one field; `WithInboundValidation` is the only way round for a peer that sends it.
   3. Refuse it on send only. Cost: a sender-only rule, which no other rule of this SDK is; a received pairing passes
      and is sent on unchanged.

### Consequences

* Good, because the failure the specification puts on the idle state reaches the client (S1), and gobble-cli can drop
  its metadata stand-in.
* Good, because an unknown stop reason's payload is kept, as the specification requires (S2), under O1 and O2.
* Good, because `minItems` is refused only where nothing checks it (S11, S12).
* Neutral, because nothing at the pin uses D2's placements; the change matters at a later pin.
* Bad, because the generator grows a rule for one variant at the pin, with refusals for the shapes it does not hold.

### Confirmation

* The rows' tests, each red first on the base where it tests existing behaviour, and the plants caught by their own
  rows' tests only.
* `go test ./...` in both modules through `run-on-host`, `-race` on the Linux machine; `make api` against `v1.37.0`
  per S10; `TestGeneratedFilesUpToDate` and the golden diff per S8, S9, S13; CI green.

Implementation is
[0061-PLAN-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](0061-PLAN-carry-the-idle-error-object-and-close-the-0059-follow-ups.md).

## Pros and Cons of the Options

### O1. Flattened fields and the catch-all's extra keys

* Good, because it is additive and keeps the shape `StateUpdateIdle` has today.
* Good, because one rule covers the defect wherever it appears, and refuses what it cannot hold.
* Bad, because the flattened struct cannot say which fields go with which stop reason (Q2).

### O2. A field holding the referenced union

* Good, because each stop reason's fields sit on its own type, and every payload is kept by the union's own decoder.
* Bad, because it removes two fields in a minor, and a sender's path is long.

### O3. One protocol-table rule

* Good, because it is the smallest change.
* Bad, because the payload of an unknown stop reason stays lost, and the generator keeps dropping without a refusal.

### O4. Wait for upstream, or carry it as unstable

* Bad, because the object is already stable at the pin; there is nothing to wait for.

## More Information

* Upstream: `schema/v1/schema.json` and `docs/protocol/v1/subagents.mdx:372-402` at `065b579`.
* gobble-cli: `docs/decisions/0076-MADR-minion-sub-agents-on-any-model-over-in-process-acp.md`, Amendment 8, A5
  (`:1242`) and R149 (`:1358`), read as data, not edited.
* Records: [0059-MADR-promote-stable-subagents-and-plan-operations.md](0059-MADR-promote-stable-subagents-and-plan-operations.md)
  (D4, D11, S31), [0059-PLAN-promote-stable-subagents-and-plan-operations.md](0059-PLAN-promote-stable-subagents-and-plan-operations.md)
  (pass 3, `:344-347`).
* Probe evidence in `<scratch>/fu-acp-go-sdk2/`: `idle-pin.txt` (F1), `tags.txt` (F2), `probe-idle.log` (F4),
  `flattened.txt` (F6), `probe-minitems.log` and `probe-minitems-relaxed2.log` (F10); the scripts beside them.

## Amendment 2026-11-29: the owner's rulings, and record pass 2

The owner answered Q1 and Q2 on 2026-11-29, relayed by the coordinator, in the owner's own words:

| Question | Answer (quoted) | Option text (quoted) | Outcome |
| :--- | :--- | :--- | :--- |
| Q1 | "Generator flattens the fields (Recommended)" | "`StateUpdateIdle` gains `Error` plus `Extra` for unknown stop reasons; API additions only, v1.38.0, no break." | O1, as D1 states it and as narrowed below |
| Q2 | "Decode it only under 'error', keep it as extra data otherwise (Recommended)" | "Matches how the schema's own union already decodes; nothing is refused or lost." | D5: the decode follows `IdleStateUpdate`'s own decoder; Q2's original options (send and accept as given, refuse both ways, refuse on send) are replaced by this ruling |

The missing-cases review of record pass 1 came back "not yet"; its mechanical findings are decided below (D5 to D8).

### D5. Decoding and encoding the flattened idle state (Q2; replaces D1's second item)

`StateUpdateIdle`'s decoder picks its case as `IdleStateUpdate.UnmarshalJSON` does (`types_gen.go:7233-7296`), from
`stopReason` read under folding:

* **`error`:** the `error` key, in any spelling, decodes into `Error` (absent, `null` or not an object leaves it nil,
  as `x-deserialize-default-on-error` reads it); `Extra` stays nil.
* **A value no member names, `""` included** (present and not `null`, as `types_gen.go:7283` routes it to `Other`):
  `Error` stays nil, and `Extra` keeps every key but those the catch-all and the outer variant declare (`_meta`,
  `stopReason`, `state`, matched under folding), with their spelling and value as received; an `error` key, in any
  spelling, is one of the kept keys. This is "keep it as extra data otherwise".
* **A value a member names other than `error`, `stopReason` absent, or `null`** (the `None` case,
  `types_gen.go:7291-7296`): `Error` and `Extra` stay nil, and an `error` or other unknown key is dropped, as that
  member's own type drops it. The ruling's "nothing is … lost" holds where the union itself keeps the key.
  *(2026-11-29: told that this option text was partly wrong, the owner ruled "Keep it: match the schema's union
  (Recommended)", option text "Dropped under known stop reasons, kept under unknown ones; the SDK decodes the way the
  schema defines." This item stands as written.)*

A typed send (S5): `MarshalJSON` writes the declared fields as set, `Error` under any `StopReason`, and `Extra`'s keys
that no declared field writes. Nothing is refused: the schema's members do not forbid an extra key. A receiver that
decodes as D5 reads such an `error` back as `Error` only under `error`, as `Extra` under an unknown stop reason, and
drops it under a known one; the field's doc comment says so.

### D6. Keys and folding (0019-PLAN-idioms-performance.md, D2)

`Extra` decodes from the payload, not from the folded map, so it keeps keys as received, as `TestCatchAllExtraKeepsSpelling`
requires of every catch-all. No key ever lands both in a declared field and in `Extra`: `State`, `StopReason`,
`_META` and the like are declared under folding and never kept; `ERROR` is `Error` under `error` and kept as received
under an unknown stop reason, never both.

### D7. The refusal rule, narrowed so the pin builds (replaces D1's third item)

Comparing a member's properties with each other and with the variant's:

* the discriminator (`stopReason`, each member's `const`) is left out;
* a key the referenced definition declares (`_meta`) is left out when the member's schema for it equals the
  definition's, and refused, naming the variant, the member and the key, when it differs;
* a key two members declare with different schemas is refused, naming both;
* a member that, after its `allOf` is expanded (`ErrorStopReason` for `error`), holds an `anyOf` or `oneOf`, or is not
  an object, is refused.

At the pin none fires: every member declares only `stopReason`, and `ErrorStopReason` adds `error` alone (F1).

### D8. The release steps (replaces D4's first sentence)

`v1.38.0` follows `RELEASING.md`: the release-notes report and the dated heading `## v1.38.0 — YYYY-MM-DD` with its
report link (`:177-180`); the annotated tag, `git tag -a v1.38.0 -m v1.38.0` (`:119-124`); the GitHub release whose
body is `python3 tools/release_body.py v1.38.0 REV`'s output (`:127-144`); after the tag, `tools/watch_ci.py REV`,
`tools/publication.py v1.38.0 REV BODY` and `tools/consumer.py v1.38.0` (`:146-152`). Tag and push on the owner's word
only.

### Rows decided

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S1' | S1 | decided (Q1) | the `error` object round-trips unchanged through `StateUpdate` and a `subagent_update` | `TestIdleStateKeepsTheErrorObject`, red on the base; plant P1 |
| S2' | `idle` with an unknown `stopReason` and extra keys, `error` among them | decided (Q2) | kept in `Extra` as received, `Error` nil; re-encoded unchanged | `TestIdleStateKeepsAnUnknownStopReasonsPayload`, red on the base; plant P2 |
| S3' | `idle` with a known `stopReason` other than `error` and extra keys, `error` among them | decided (Q2) | dropped, `Error` and `Extra` nil | the same test's known case; plant P3 |
| S4' | `stopReason` `error` with `error` absent or `null` | decided (Q1) | `Error` nil; encoded without the key | `TestIdleStateKeepsTheErrorObject` cases |
| S5' | a typed send: `Error` set beside a `StopReason` other than `error` | decided (Q2) | encoded as set, not refused (D5) | `TestIdleStateKeepsTheErrorObject`'s send case |
| S6' | `stopReason` `error` with `"error":"x"` | decided (Q1) | `Error` nil, no error | `TestIdleStateKeepsTheErrorObject` case |
| S7' | a referenced union with a key two members type differently, a member's differing `_meta`, a member that is a union after `allOf` expansion | decided (D7) | refused, naming variant, member and key | `TestVariantOverAUnionRefusesWhatItCannotHold`, red on the base; plants P5, P10 |
| S8' | S8 | decided *(2026-11-29: corrected by S8'' of the third amendment: `StateUpdate.UnmarshalJSON` changes too)* | unchanged; the generated diff touches `StateUpdateIdle` alone in `types_gen.go`, and `unstable/unstable_gen.go` is byte-identical (it names none of `StateUpdate`, `StateUpdateIdle`, `IdleStateUpdate` today) | `TestGeneratedFilesUpToDate`; plant P8 |
| S10' | `make api` against `v1.37.0` | decided (Q1) | 0 incompatible; `scripts/api_breaks.json` unchanged | `make api` |
| S18 | `stopReason` absent | decided (mechanical) | the `None` case: `Extra` nil, unknown keys dropped | `TestIdleStateKeepsAnUnknownStopReasonsPayload` case; plant P9 |
| S19 | `stopReason` `null` | decided (mechanical) | as S18 | the same test's case |
| S20 | `stopReason` `""` | decided (mechanical) | as an unknown value: `Extra` kept | the same test's case |
| S21 | keys in other spellings (`STOPREASON`, `State`, `ERROR`, `Detail`) | decided (D6) | the case picked from the folded `stopReason`; `Extra` keeps undeclared keys as received and never a declared one | `TestCatchAllExtraKeepsSpelling` row (`StateUpdate`, `Idle`); `TestStateUpdateIdleFoldsKeys` in `fold_keys_test.go`; plant P11 |
| S22 | the pin's `StateUpdate` and `IdleStateUpdate` under D7 | decided (D7) | builds | `TestVariantOverAUnionRefusesWhatItCannotHold` pin-shape case |
| S23 | the release | decided (D8) | `v1.38.0` by `RELEASING.md`'s steps; tag on the owner's word | Phase 6's gate table |

No row is open. The record waits for the owner's acceptance with the PLAN's approval. *(2026-11-29: accepted; every row
is owner-decided, and the owner wrote "0061 plan approved. Proceed", relayed by the coordinator.)*

### Hand-off to gobble-cli

gobble-cli's 0076-MADR R149 and its PLAN cite `0061-MADR-carry-the-error-object-on-an-idle-state-update.md`. The record
is `0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md` (number from `scripts/check_records.py --next`).
After `v1.38.0`, gobble sends `StateUpdateIdle{StopReason: "error", Error: &acp.Error{…}}` in place of
`_meta.gobble.error`, in its own record.

## Amendment 2026-11-29 (second): two cases build pass 1 found, ruled

Build pass 1 found two cases outside the rows (0061-PLAN, execution record). The owner ruled on both on 2026-11-29,
relayed by the coordinator, in the owner's own words:

| Case | Answer (quoted) | Option text (quoted) | Outcome |
| :--- | :--- | :--- | :--- |
| a non-string `stopReason` on an idle state | "Keep today's behaviour (Recommended)" | "Decode it with no stop reason, no error and no extra data, as the schema allows and v1.37.0 does; pinned by a test." | D9 |
| an absent optional array under a non-empty check | "Pull it into 0061 for v1.38.0 (Recommended)" | "Amend 0061: an absent optional array passes; only a present empty one fails. Test + plant; ships in the same release." | D10 |

### D9. A non-string `stopReason`

`{"state":"idle","stopReason":5,…}` decodes with `StopReason` nil (the property's `x-deserialize-default-on-error`),
`Error` nil and `Extra` nil, and no error, as `v1.37.0` decodes it; D5's cases read only a string `stopReason`.

### D10. The non-empty check

**Where it applies (re-grounded at `4fd5628`).** The generator emits one check, `CheckNonEmpty`
(`model/validate.go:214-231`, `emit/types.go:1429-1434`, `if len(v.F) == 0`), from two sources: a protocol-table
non-empty rule (0054-MADR D6; `model/acp.go:264-266`, `SystemPrompt.content` alone) and `minItems` 1 (0059-MADR D4; at
the pin, `unstable.PromptSuggestion.prompt` alone). D2 of this record adds the placements of an inline variant, a nested
inline object and a union's own property; the check is the same one on every struct, and `Validate` is the same method
on send and on receipt (`-32602`), so one emitted condition covers every path. At the pin the check is emitted twice,
`types_gen.go:18650` and `unstable/unstable_gen.go:1857` (at `4fd5628`), both on a **required, non-nullable** array (`SystemPrompt`'s
`required` holds `content`; `PromptSuggestion`'s holds `prompt`, "Required and non-null"). No optional array carries the
check at the pin, so `v1.37.0` refused no message for an absent one: the fault was in the generator, met only by fixtures
(`TestMinItemsOneIsNonEmpty`'s `q`) and by this record's engine case. The elicitation answer check
(`elicitation.go:658-682`) is a different rule, on the requested schema's `minItems`, and skips an absent answer already
(`elicitation.go:320-324`).

**The rule.** `null` follows the property's schema: minItems constrains an array, and `null` is not one.

* An optional array, nullable or not: nil, absent or `null`, passes; a present empty array fails with `RuleMinItems`.
  (A `null` on an optional non-nullable array decodes as absent, as every optional typed field of the SDK does; whether
  that `null` is refused is the SDK's type reading, which 0061 does not change.)
* A required, nullable array: nil, which is `null`, passes; an empty array fails.
* A required, non-nullable array: nil or empty fails, as today: a `null` the schema forbids, or a sender's unset field
  (encoded as `[]`, the field's fill).

The emitted condition is `v.F != nil && len(v.F) == 0` where nil passes, `len(v.F) == 0` otherwise. At the pin both
arrays are required and non-nullable, so the generated files are byte-identical.

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S24 | idle with `stopReason` a number | decided (D9) | `StopReason`, `Error`, `Extra` nil; no error | `TestIdleStateNonStringStopReason`; plant P15 |
| S25 | an optional array under the check, absent | decided (D10) | `Validate` passes, both ways | engine case `accept-min-items-on-inline-properties`, red on the base; model test `TestNonEmptyAllowsNil`; plant P16 |
| S26 | the same, `null` | decided (D10) | passes | the engine case's decode cases |
| S27 | the same, `[]` | decided (D10) | fails, `RuleMinItems` | the engine case |
| S28 | a required nullable array, `null`; `[]` | decided (D10) | passes; fails | the engine case; `TestNonEmptyAllowsNil` |
| S29 | a required non-nullable array, `null`, unset, `[]` (`SystemPrompt.content`) | decided (D10) | fails, as today | `TestSystemPromptContentNonEmpty`; plant P17 |
| S30 | a `session/new` that omits `systemPrompt`, and one whose `systemPrompt` carries `content` | decided | passes, as today | `TestSystemPromptContentNonEmpty` |
| S31' | the generated files at the pin after D10 | decided | byte-identical | `TestGeneratedFilesUpToDate` |

Records corrected with dated pointers: 0054-MADR D6 and 0059-MADR D4's `minItems` row.

## Amendment 2026-11-29 (third): the code review's findings, ruled

The code review of pass 2 said ready, with findings outside the rows. The owner ruled, relayed by the coordinator, in the
owner's own words: "Fix all in a third pass, then commit (Recommended)".

### D11. What a flattened variant refuses, completed

* **A gated field must be lenient.** The variant decodes every field into its alias before it reads the discriminator
  (`emit/types.go`, `emitObjectUnmarshal`; the gate runs after, `emit/flat.go`). A gated field without
  `x-deserialize-default-on-error` would fail the whole decode on a malformed value under a stop reason that does not
  name its member, against D5. Chosen of the two remedies the review offered: `flattenVariant` refuses an added property
  without `x-deserialize-default-on-error`, naming the variant and the key. The other, decoding a gated field from its
  raw value only when its gate holds, is a second decode path for a shape no schema has: at the pin the one gated
  property, `ErrorStopReason.error`, has the keyword.
* **`Extra` is checked after the added fields.** A member property that becomes the field `Extra` (key `extra`) is
  refused by name when the variant keeps the catch-all's keys.
* **A catch-all variant over such a union is refused.** A variant that keeps its own undeclared keys (its union's
  catch-all) and is an `allOf` of a union with inline members would need two `Extra` rules; it is refused, naming it.

### D12. Words corrected

* S8' and the release texts: `StateUpdate.UnmarshalJSON` changed too, at its two `idle` decodes, which call
  `json.Unmarshal` instead of `decodeKeys` (a struct that keeps an `Extra` decodes from the payload; behaviour unchanged
  for every other key).
* The CHANGELOG and the release notes: an optional non-nullable array's `null` passes (D10); only a present empty array,
  and a `null` or unset required non-nullable one, fail.
* The generated doc of a flattened variant's `Extra`: under a value no member names it keeps a gated field's key too
  (`error`), as received.

| Row | Input or state | Status | Outcome | Pinned by |
| :--- | :--- | :--- | :--- | :--- |
| S32 | a member adds a property without `x-deserialize-default-on-error` | decided (D11) | refused, naming variant and key | `TestVariantOverAUnionRefusesWhatItCannotHold` case, red on pass 2's tree; plant P19 |
| S33 | a member adds `extra` and the union's catch-all keeps its keys | decided (D11) | refused, naming the property | the same test's case, red on pass 2's tree; plant P20 |
| S34 | the outer union's catch-all is an `allOf` of such a union | decided (D11) | refused, naming the variant | the same test's case, red on pass 2's tree; plant P21 |
| S35 | the referenced union has no discriminator | decided (D7) | refused | the same test's case; plant P22 |
| S36 | a member with no discriminator value adds a property | decided (D7) | refused | the same test's case; plant P23 |
| S37 | a flattened variant over a union whose catch-all keeps nothing | decided (D1) | gated fields, no `Extra`; the generated code decodes and gates | engine case `accept-flat-variant-without-extra`; plant P24 |
| S38 | a property two members declare alike | decided (D1) | one field gated under both values | engine case `accept-flat-variant-multi-value-gate`; plant P25 |
| S8'' | S8' | decided (D12) | `types_gen.go` changes at `StateUpdateIdle` and `StateUpdate.UnmarshalJSON`'s two `idle` decodes; `unstable/unstable_gen.go` byte-identical | `TestGeneratedFilesUpToDate`; plant P8 |
