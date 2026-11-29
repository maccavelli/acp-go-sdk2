# Release notes for v1.38.0, against v1.37.0

Observed 2026-11-29 on the working tree over `4fd5628`, for
[0061-PLAN-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](../decisions/0061-PLAN-carry-the-idle-error-object-and-close-the-0059-follow-ups.md),
phase 6. This report drafts the text of the GitHub release for `v1.38.0`, as `RELEASING.md` describes it. It decides
nothing. It is committed before the tag, so the tagged tree holds it. `make api` is run again on the release commit
before the tag.

Each statement names its source: a record, the changelog, or a command whose output is quoted here.

Summary:

- 3 compatible additions, 0 incompatible. `make api` against `v1.37.0`: "0 incompatible, 3 compatible", all three in
  the root package; package `unstable` and `remote`: 0 incompatible. `scripts/api_breaks.json` is unchanged; its one
  entry, base `v1.36.0`, does nothing against `v1.37.0`.
- The release is a minor, `v1.38.0`, at the owner's ruling recorded in 0061 ("Generator flattens the fields
  (Recommended)").
- The ACP schema pin stays `1.35.0`.

The section "Release text" is what goes into the GitHub release.

## Release text

### v1.38.0

An idle subagent state now carries what ACP puts on it. The schema `1.35.0` gives an idle state whose `stopReason` is
`error` a JSON-RPC error object, `error`, and the specification calls that snapshot the only place a client learns that
a child's work failed. The SDK dropped it; it now keeps it. The record is
[0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](../decisions/0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md).
`make api` reports 0 incompatible and 3 compatible changes against `v1.37.0`.

#### Added

- `StateUpdateIdle.Error`: the failure's error object. A received one is decoded only under `stopReason` `error`, as
  `IdleStateUpdate` decodes it; a send writes it as set.
- `StateUpdateIdle.Extra`: under a `stopReason` no member of `IdleStateUpdate` names, the empty string included, the
  keys the struct does not declare, kept as received and sent back, as the specification asks of a client.
- `StateUpdateIdle.MarshalJSON`, which writes `Extra` back.

#### What changes on the wire

- A `subagent_update` whose `state` is `idle` with `stopReason` `error` and an `error` object is relayed with it, where it
  lost it before.
- An idle state with an unknown `stopReason` keeps its other keys, an `error` among them. Under a named `stopReason`, or
  with none, unknown keys are dropped, as `IdleStateUpdate` drops them. Nothing is refused that was accepted before.
- An idle state whose `stopReason` is not a string decodes as before: no stop reason, no error object, no kept keys.
- Nothing else about existing encodings changes (`testdata/encodings.golden` is unchanged).

#### For maintainers

- **The generator** gives a union variant that is an `allOf` of a union with inline members those members' properties,
  each decoded under its member's discriminator value, and the catch-all's kept keys; it refuses a member it cannot
  hold. At schema `1.35.0` this changes `StateUpdateIdle`, and `StateUpdate.UnmarshalJSON`, whose `idle` case decodes
  the variant from the payload (`json.Unmarshal`) instead of from its folded keys, with the same result for every other
  key.
- **The generator** accepts `minItems` 1 on a property of an inline variant, of a nested inline object and of a union
  definition, where `Validate` checks it; it still refuses it where nothing checks it. No generated file changes.
- **The non-empty check** (`RuleMinItems`) passes an absent or `null` array where the schema lets it be absent or null,
  and fails a present empty one, and a `null` or unset array that is required and not nullable; an optional array's
  `null` passes, as absent, nullable or not. Through `v1.37.0` it failed every nil array. At
  schema `1.35.0` both arrays under it, `SystemPrompt.content` and `unstable.PromptSuggestion.prompt`, are required and
  not nullable, so `v1.37.0` refused no ACP message for this, and no generated file changes.
- **Tests.** Each new rule has a test that fails with its change undone in a copy of the tree; the PLAN's execution record
  lists each planted break and its failure.

## Sources not in the release text

- **`make api`,** run through `run-heavy` on this Mac against `v1.37.0`, exit 0:
  - "compatible: StateUpdateIdle.Error: added";
  - "compatible: StateUpdateIdle.Extra: added";
  - "compatible: StateUpdateIdle.MarshalJSON: added";
  - "against v1.37.0: 0 incompatible, 3 compatible";
  - "reported packages unstable, remote: 0 incompatible, not gated".
- **The records:** the MADR and PLAN 0061, with the owner's rulings in the MADR's amendment of 2026-11-29 and the PLAN's
  execution record, which holds the pass, the plants and the gate table.
- **Tag and publish** are the owner's, by `RELEASING.md`'s "Tag and Publish": the annotated tag, the GitHub release whose
  body `tools/release_body.py` extracts from this report, and the checks after it.
