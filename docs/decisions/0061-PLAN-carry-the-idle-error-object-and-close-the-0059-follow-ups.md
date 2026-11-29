---
status: complete
date: 2026-11-29
associated-madr: "0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md"
---

# Implement 0061: the idle state's error object, `minItems` placement, and 0059's count

Associated MADR: [0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md)

## Goal

Ship the MADR as `v1.38.0`. At the end of it:

* the specification's idle-error example, and an unknown stop reason's payload, round-trip through `acp.StateUpdate`
  and a `subagent_update` unchanged (S1, S2), in the shape the owner's Q1 answer picks;
* `minItems` 1 is accepted on every property `Validate` checks and refused everywhere else (S11, S12), with the
  generated files at the pin byte-identical (S13);
* 0059-PLAN's count stays as `4fd5628` corrected it (S14; nothing to do);
* `make api` against `v1.37.0` gives what S10 says for the Q1 answer.

This PLAN cannot be approved while Q1 or Q2 of the MADR is open. Steps marked "(Q1 = 1)" are written for O1; the
answers drop or swap them, and this PLAN is amended before approval.

## Scope

In: `cmd/generate/internal/model` (`schema.go`, `model.go`, `fields.go`, `validate.go` as the rule needs) and its
tests; one engine case under `cmd/generate/testdata/engine/`; the regenerated `types_gen.go` (and `helpers_gen.go` if
the generator writes there); root tests; `testdata/encodings.golden` (S9 only); `tools/plants.py` specs in scratch;
the docs of Phase 5. Under Q1 option 2 also `scripts/api_breaks.json`; under Q2 option 2 or 3 also the protocol table
(`model/acp.go`).

Out: gobble-cli and magic-cli-remote (S16); a helper for an idle error state (S15); `docs/README.md`'s stale 0059 rows
(S17, a follow-up); package `unstable`'s `usage` on the idle state (stays unstable and unemitted, as 0059 left it).

## Implementation Steps

Every heavy run goes through `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- <cmd>` or
`~/.agents/skills/available-dev-hosts/scripts/run-on-host`, one at a time per host: a module's `go test ./...`, every
`-race` run (a single package or a `-run` filter included; `-race` on Linux runs on the Linux machine, never WSL),
`make pre-add-check`, `make test`, `make api`, `make check-tools`. Long output is redirected to a scratch file and the
exit code taken before any filter. Scratch is `<scratch>/0061/`.

### Phase 0: re-ground (no write)

1. At HEAD, re-read every file:line the MADR cites (F1, F3, F5, F8 to F11, D2's `validate.go` lines, S6's
   `types_gen.go:7074`, S9's golden lines) and record drift in the execution record.
2. Check `schema/version` is `1.35.0` and the four schema files match 0059-MADR D1's SHA-256 sums.
3. Rerun the MADR's probes on a scratch clone at HEAD (`<scratch>/fu-acp-go-sdk2/`'s test files and scripts): F4's
   round-trips, F6's search (one variant), F10's placements (three refused).
4. Record the owner's Q1 and Q2 answers in the MADR as an amendment with rows, and amend this PLAN to them.

Exit: no drift, or drift recorded and judged by the owner; S1 to S7, S10 decided.

### Phase 1: `minItems` on every checked property (D2; S11 to S13)

Red first, on the base:

1. `TestMinItemsOnEveryCheckedProperty` in `cmd/generate/internal/model/conditional_test.go`: `minItems` 1 on a
   property of an inline variant, of a nested inline object, of a union definition with inline variants, and of a
   union definition with referenced members each builds, and the struct that holds the field has one `CheckNonEmpty`
   on it (F10's names: `TA.p`, `TO.p`, `TA.p` and `TB.p`, `T.p`). Red on the base on its assertion: "err = model:
   …: minItems is checked on a property only, not here, want nil".
2. Engine case `accept-min-items-on-inline-properties.txtar`: an inline variant's and a nested object's array property
   with `minItems` 1; the generated `Validate` fails an empty array with `RuleMinItems` naming the field and passes one
   item. Red on the base: the generator refuses the schema.
3. `TestMinItemsOnlyOnAProperty` gains a case: `minItems` on a property under a catch-all's `not` (a `not` the model
   otherwise accepts) is refused naming `minItems`. Passes on the base; its red is plant P7.

Then the change: `checkKeywords` (`schema.go:269-322`) learns whether a node is a property of a node the model builds a
struct from (a definition, an inline variant, an inline object property), separately from `childPlace`, which
`checkTypable` and `checkDeprecated` keep using unchanged; the refusal at `:288-290` keys on that; its comment and the
function's doc say where `minItems` is accepted.

Exit: `cd cmd/generate && go test ./...` through `run-on-host` passes; `go run ./cmd/generate` leaves every generated
file byte-identical (`git status --porcelain` empty but for the changed sources and tests); every new test was seen red.

### Phase 2: the idle state's members (D1; S1 to S4, S6 to S9) (Q1 = 1)

Red first, on the base:

1. Root `idle_state_test.go`, JSON only so it compiles on the base:
   * `TestIdleStateKeepsTheErrorObject` (S1, S4, S6): the specification's example decoded as `acp.StateUpdate` and
     encoded gives the input's keys and values; the same inside a `session/update` `subagent_update`; `error` absent,
     `null` and `"x"` give no `error` key on encode. Red on the base on its assertion (F4: the `error` key missing).
   * `TestIdleStateKeepsAnUnknownStopReasonsPayload` (S2, S3): `{"state":"idle","stopReason":"_x","detail":"kept?"}`
     round-trips; `{"state":"idle","stopReason":"end_turn","detail":"x"}` encodes without `detail`. Red on the base on
     the first case.
2. `TestVariantOverAUnionRefusesWhatItCannotHold` in `cmd/generate/internal/model` (S7): fixtures where a referenced
   union's two members give one key two types, where a member's key collides with a variant property of another type,
   and where a member has an `anyOf` of its own; each is refused naming the variant and the key. Red on the base: each
   builds with no error.
3. The rule of D1 in the model (`model.go` inline variant construction, beside `flatMembers`; `fields.go`'s
   `plainFields` for the added optional fields), the `Extra` of a variant whose referenced union has a keeping
   catch-all, its conditional keep (a discriminator value no member names, or none), and the refusals of step 2.
4. Regenerate (`cd cmd/generate && go run .`); `gofmt`. The diff of `types_gen.go` touches `StateUpdateIdle` and its
   codec alone (S8); anything else stops the phase.
5. `TestEncodingsUnchanged -update`: the golden diff may change only `StateUpdate`'s `idle` lines (S9); count the
   lines out and in, and check each against the new fields. Any other line stops the phase.
6. A typed assertion beside the JSON ones: `StateUpdateIdle.Error` holds the example's code and message after a decode
   (new API: its red is plant P1).

Exit: both modules green through `run-on-host`; `-race` on the Linux machine (`run-on-host --need linux --race`).

### Phase 3: Q2 (only for Q2 option 2 or 3)

A value rule in the protocol table refusing `StateUpdateIdle.Error` beside a `stopReason` other than `error`: on send
(option 3), or on send and as `-32602` on receipt (option 2), with `TestValueGates` rows and plant P4. Under Q2
option 1, S5's test is a case of `TestIdleStateKeepsTheErrorObject`: `stopReason` `end_turn` with an `error` object
round-trips unchanged, and the doc comment of `StateUpdateIdle.Error` says the field belongs with `stopReason`
`error`.

### Phase 4: plants

Each plant is one production change on a scratch copy through `python3 tools/plants.py <spec>` (the spec under
`<scratch>/0061/`), caught only by its own row's test; the failing line is quoted in the execution record:

| Plant | Production change | Caught by |
| :--- | :--- | :--- |
| P1 | `StateUpdateIdle.Error`'s tag becomes `json:"-"` in `types_gen.go` | S1: `TestIdleStateKeepsTheErrorObject` |
| P2 | `StateUpdateIdle`'s `MarshalJSON` stops writing `Extra` back | S2: `TestIdleStateKeepsAnUnknownStopReasonsPayload`, unknown case |
| P3 | `StateUpdateIdle`'s decoder keeps `Extra` for a known stop reason | S3: the `end_turn` case |
| P4 | (Q2 option 2 or 3) the value rule's row removed | S5's `TestValueGates` row |
| P5 | the model's refusal of a key with two types removed | S7: `TestVariantOverAUnionRefusesWhatItCannotHold` |
| P6 | `checkKeywords` accepts `minItems` only at `placeProperty` again | S11: `TestMinItemsOnEveryCheckedProperty` |
| P7 | `checkKeywords` accepts `minItems` under `not` | S12: `TestMinItemsOnlyOnAProperty`'s `not` case |
| P8 | the model skips D1's rule (the variant built from its own properties, as today) | S8: `TestGeneratedFilesUpToDate` |

Exit: every plant caught, none by another row's test.

### Phase 5: docs

* `CHANGELOG.md:3`, "Unreleased": the idle state's `error` and unknown-payload keep (per Q1), the generator rule and its
  refusals, `minItems` on every checked property.
* `README.md:288-292`: the unknown-discriminator paragraph covers the idle state's stop reason; `README.md:413` or the
  subagent lines `:222-234`: one sentence that an `idle` state carries the failure's `error` object.
* `docs/architecture.md:377-386`: the `Extra` of a variant that flattens a union with a keeping catch-all, and the new
  refusals; `docs/architecture.md:499-503`: where `minItems` is accepted.
* Doc comments: `checkKeywords` (`schema.go:260-268`), the `minItems` comment (`schema.go:286-287`), the model's
  inline-variant construction.
* `docs/decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md`, row S31 (`:544`): a dated pointer to
  this record's D2 (S31's refusal stands; D2 adds where it does not apply).
* `docs/README.md`: this pair's two rows (added with the records) move to their new statuses.

Return docs rows `path:line — fixed` or `path:line — open: <reason>`, and `docs: searched <paths>`.

Exit: `make check-records`, `make markdownlint`, `make disclosure-check` exit 0.

### Phase 6: close and release

1. `make pre-add-check FILES="…"` over every changed file, through `run-heavy`; `make check-tools` through `run-heavy`
   if `scripts/` changed (Q1 option 2).
2. `make api` through `run-heavy`, against `v1.37.0`: S10's outcome, quoted.
3. The coordinator stages; the owner commits.
4. Release notes report, numbered by `python3 scripts/check_records.py --next`, with `make api`'s full output
   (`RELEASING.md`), indexed in `docs/README.md`; `CHANGELOG.md`'s "Unreleased" becomes `v1.38.0`.
5. Tag `v1.38.0` and push on the owner's word only. Tell the coordinator, so gobble-cli's R149 follow-up can move.

## Verification

| Row | Test or check | Phase |
| :--- | :--- | :--- |
| S1, S4, S6 | `TestIdleStateKeepsTheErrorObject`; P1 | 2, 4 |
| S2, S3 | `TestIdleStateKeepsAnUnknownStopReasonsPayload`; P2, P3 | 2, 4 |
| S5 | per Q2: a `TestIdleStateKeepsTheErrorObject` case, or a `TestValueGates` row and P4 | 3, 4 |
| S7 | `TestVariantOverAUnionRefusesWhatItCannotHold`; P5 | 2, 4 |
| S8 | `TestGeneratedFilesUpToDate`, the `types_gen.go` diff reviewed; P8 | 2, 4 |
| S9 | `TestEncodingsUnchanged`, the golden diff reviewed and counted | 2 |
| S10 | `make api` against `v1.37.0` | 6 |
| S11 | `TestMinItemsOnEveryCheckedProperty`, `accept-min-items-on-inline-properties`; P6 | 1, 4 |
| S12 | `TestMinItemsOnlyOnAProperty`; P7 | 1, 4 |
| S13 | regeneration byte-identical after Phase 1 | 1 |
| S14 | none: closed by `4fd5628` (MADR F11) | 0 |
| S15 to S17 | out of scope | |

A phase passes on: no blocker, every row it names tested, its plants caught. A third build pass of one phase stops the
PLAN.

## Rollout and Rollback

Rollout: one minor, `v1.38.0`. gobble-cli then sends the specification's `error` in place of `_meta.gobble.error`,
in its own record (its 0076 R149); magic-cli-remote meets the new fields on its next bump and needs nothing.

Rollback: before the tag, revert the phase commits. After it, a tag is not withdrawn: a `v1.38.1` restores what a fault
broke. Under O1 and O3 no caller of `v1.37.0` breaks, so a consumer can stay there meanwhile.

## Amendment 2026-11-29: the answers applied, and record pass 2

The MADR's amendment of 2026-11-29 records Q1 = "Generator flattens the fields (Recommended)" and Q2 = "Decode it only
under 'error', keep it as extra data otherwise (Recommended)", and decides D5 to D8 and rows S1' to S23. They settle
this PLAN:

* Every "(Q1 = 1)" step is in; Q1 options 2 and 3 drop, and with them `scripts/api_breaks.json` and `make check-tools`
  from scope. S10': `make api` against `v1.37.0` reports 0 incompatible.
* Phase 3 drops: under the Q2 ruling nothing is refused, so no value rule and no plant P4. S5' is a send case of
  `TestIdleStateKeepsTheErrorObject`: `StopReason` `end_turn` with `Error` set encodes the `error` key as set.
* Phase 2, step 1, `TestIdleStateKeepsAnUnknownStopReasonsPayload` holds these cases (S2', S3', S18 to S20): an unknown
  `stopReason` with `"error"` and `"detail"` (both kept in `Extra`, `Error` nil, round-trip unchanged); `end_turn` with
  the same keys (both dropped); `stopReason` absent, `null` (dropped, the `None` case); `""` (kept, as an unknown value).
* Phase 2, step 2, `TestVariantOverAUnionRefusesWhatItCannotHold` holds D7's fixtures: two members typing one key
  differently; a member whose `_meta` differs from the definition's; a member whose `allOf` expands to an `anyOf`; a
  member that is not an object; and the pin's shape (`StateUpdate` over `IdleStateUpdate` with `ErrorStopReason`,
  members declaring `stopReason` and the same `_meta`), which builds (S22). The discriminator and an equal `_meta`
  are not compared.
* Phase 2 gains step 7 (S21, D6): a `TestCatchAllExtraKeepsSpelling` row for union `StateUpdate`, field `Idle`, payload
  `{"state":"idle","stopReason":"_x","Detail":1}`, key `Detail`; and `TestStateUpdateIdleFoldsKeys` in
  `fold_keys_test.go`: `{"State":"idle","STOPREASON":"error","ERROR":{"code":1,"message":"m"}}` gives `Error` set and
  `Extra` nil; `{"state":"idle","StopReason":"_x","ERROR":1,"Detail":2}` gives `Extra` `{"ERROR":1,"Detail":2}` and no
  `StopReason`, `State` or `stopReason` key in it; `{"state":"idle","STOPREASON":"end_turn","Detail":1}` gives `Extra`
  nil. Red on the base: `Extra` does not exist, so the row and the test compile only after step 3; their red is plants
  P2 and P11.
* Phase 2, step 4 adds: `unstable/unstable_gen.go` is byte-identical after the regeneration (S8').
* Phase 4's plants change: P4 drops. P3 becomes "`StateUpdateIdle`'s decoder keeps `Extra` for a known stop reason"
  (S3'). Added: P9, the decoder keeps `Extra` when `stopReason` is absent (caught by S18's case); P10, D7's `_meta`
  comparison removed, so a differing `_meta` builds (caught by S7''s `_meta` fixture); P11, `Extra` decoded from the
  folded map instead of the payload (caught by S21's `TestCatchAllExtraKeepsSpelling` row).
* Phase 6 follows the MADR's D8, replacing its steps 4 and 5:
  4. The release-notes report, numbered by `python3 scripts/check_records.py --next`, with `make api`'s full output,
     indexed in `docs/README.md`; `CHANGELOG.md`'s "Unreleased" becomes `## v1.38.0 — YYYY-MM-DD` linking it
     (`RELEASING.md:177-180`).
  5. On the owner's word only: `git tag -a v1.38.0 -m v1.38.0` on the release commit and its push
     (`RELEASING.md:119-124`); the GitHub release, its body from `python3 tools/release_body.py v1.38.0 REV`
     (`:127-144`); then `python3 tools/watch_ci.py REV`, `python3 tools/publication.py v1.38.0 REV BODY` and
     `python3 tools/consumer.py v1.38.0` (`:146-152`), each exit recorded.
  6. Tell the coordinator, so gobble-cli's R149 follow-up can move, naming this record's real filename (the MADR's
     hand-off).

| Row | Test or check | Phase |
| :--- | :--- | :--- |
| S1', S4', S5', S6' | `TestIdleStateKeepsTheErrorObject`; P1 | 2, 4 |
| S2', S3', S18 to S20 | `TestIdleStateKeepsAnUnknownStopReasonsPayload`; P2, P3, P9 | 2, 4 |
| S7', S22 | `TestVariantOverAUnionRefusesWhatItCannotHold`; P5, P10 | 2, 4 |
| S8' | `TestGeneratedFilesUpToDate`, `types_gen.go` and `unstable/unstable_gen.go` diffs; P8 | 2, 4 |
| S10' | `make api` against `v1.37.0` | 6 |
| S21 | `TestCatchAllExtraKeepsSpelling` row, `TestStateUpdateIdleFoldsKeys`; P11 | 2, 4 |
| S23 | Phase 6's gate table | 6 |

## Execution record

### Approval (2026-11-29)

Relayed by the coordinator, the owner's words: "0061 plan approved. Proceed". The MADR is `accepted`. Build pass 1 runs
every phase up to, not including, the tag; nothing is staged, tagged or pushed.

Before the approval: nothing executed. The records were drafted on 2026-11-29 at `4fd5628`; the probes the MADR cites ran on a scratch clone.

### Build pass 1 (2026-11-29)

**Phase 0.** HEAD `4fd5628`; the MADR's cited lines and the four schema sums hold (re-ground at drafting the same day);
no drift.

**Phase 1 (D2).** Red on the base, on their assertions: `TestMinItemsOnEveryCheckedProperty` ("an inline variant's
property: err = model: T.anyOf[0].properties.p: minItems is checked on a property only, not here, want nil", and the
same for the other three placements); engine case `accept-min-items-on-inline-properties` ("model:
N.properties.inner.properties.tags: minItems is checked on a property only, not here"). `TestMinItemsOnlyOnAProperty`'s
new `not` case passed on the base (it pins a refusal the base has; its red is P7). Change: `checkKeywords` takes
`field`, true on a property of a node `buildsStruct` names (`schema.go`). The regeneration left every generated file
byte-identical (S13).

**Phase 2 (D1, D5 to D7).** The model pass `flattenReferencedUnions` (`model/flatten.go`), set up by the inline-variant
build (`model.go`, `Inline.base`), adds `Inline.Flat`; the emitter's `flatDecode` (`emit/flat.go`, threaded through
`emitStruct`, `emitObjectCodec`, `emitObjectUnmarshal`) gates the added fields and the conditional `Extra`. Red on a
base clone at `4fd5628` with the new test files, on their assertions: `TestIdleStateKeepsTheErrorObject` (the
specification's example and the `subagent_update` "encodes as {"state":"idle","stopReason":"error"}"),
`TestIdleStateKeepsAnUnknownStopReasonsPayload` (unknown and empty "encodes as {"state":"idle","stopReason":"_x"}"),
`TestVariantOverAUnionRefusesWhatItCannotHold` ("the idle variant's fields _meta,k,s, want _meta,err,k,s", "keeps no
Extra", and each refusal "err = <nil>"). New API took its red from plants: `TestIdleStateErrorField`,
`TestStateUpdateIdleFoldsKeys` (`fold_keys_test.go`), the `TestCatchAllExtraKeepsSpelling` row (`StateUpdate`, `Idle`),
`TestFlatVariantGates` (`model/flatten_gates_test.go`).

* S8': the regeneration changes `types_gen.go` alone: `StateUpdateIdle` gains `Error`, `Extra`, a `MarshalJSON` and the
  gated decode, and `StateUpdate`'s two `idle` decodes call `json.Unmarshal` instead of `decodeKeys` (a struct that
  keeps an `Extra` decodes from the payload, 0019 D2). `unstable/unstable_gen.go` and the other generated files are
  byte-identical.
* S9: `testdata/encodings.golden` is unchanged; `TestEncodingsUnchanged` passes without `-update` (0 lines out, 0 in).
* The member "that is not an object" of D7 is refused before the variant meets it, by the union's own rule ("B variant
  5: a variant of a union discriminated by "k" must be an object"); the test pins that message, and `flattenVariant`'s
  check stays behind it.
* Deviation, recorded for the coordinator: D7's refusal "an added field that has no nil value" was not in the MADR, was
  first written and then dropped: a gated scalar field is reset to its zero value (`*new(T)`) instead.

**Phase 3** dropped, as the amendment says.

**Phase 4, plants** (`tools/plants.py`, `<scratch>/0061/plants-0061.json`), each caught by its own row's test:

| Plant | Production change | Caught by, the failing line |
| :--- | :--- | :--- |
| P1 (S1') | `StateUpdateIdle.Error`'s tag `json:"-"` | `TestIdleStateKeepsTheErrorObject`: "the specification's example: … encodes as {"state":"idle","stopReason":"error"}" |
| P2 (S2') | `StateUpdateIdle.MarshalJSON` never writes `Extra` back | `TestIdleStateKeepsAnUnknownStopReasonsPayload`: "unknown: … encodes as {"state":"idle","stopReason":"_x"}" |
| P3 (S3') | `Extra` kept under a named stop reason | the same test: "named: … encodes as {"detail":"kept?",…"stopReason":"end_turn"}" |
| P9 (S18) | `Extra` kept with the stop reason absent | the same test: "absent: … encodes as {"detail":"kept?",…}, want {"state":"idle"}" |
| P11 (S21) | the gated key `error` folded in `decodeKeys` | `TestStateUpdateIdleFoldsKeys`: "unknown, kept as received: Extra = map[Detail:2 error:1], want map[Detail:2 ERROR:1]" |
| P12 (S21) | the keep block never runs | `TestCatchAllExtraKeepsSpelling`: "StateUpdate: … kept Extra map[], want "Detail" holding 1 as received" |
| P14 (S6') | `Error` decoded strictly | `TestIdleStateKeepsTheErrorObject`: "decode {"state":"idle","stopReason":"error","error":"x"}: … cannot unmarshal string" |
| P5 (S7') | the two-types refusal removed | `TestVariantOverAUnionRefusesWhatItCannotHold`: "a key two members type differently: err = <nil>" |
| P10 (S7') | the `_meta` comparison removed | the same test: "a member's differing _meta: err = <nil>" |
| P13 (S22) | `Flat.Named` misses a member's value | `TestFlatVariantGates`: "Flat &{Disc:k Base:B Named:[a] …}" |
| P8 (S8') | the variant's `base` never set | `TestGeneratedFilesUpToDate`: "types_gen.go is out of date with schema/; … first difference at line 17702" |
| P6 (S11) | `minItems` accepted only at `placeProperty` again | `TestMinItemsOnEveryCheckedProperty`: "an inline variant's property: err = model: … not here, want nil" |
| P7 (S12) | every property counted a field, under `not` included | `TestMinItemsOnlyOnAProperty`: "a property under not: err = <nil>, want minItems refused" |

13 of 13 caught. P14's first run failed for the spec's `want` text, not the catch (the test's `Fatalf` names the input);
rerun with the line's text, caught. The PLAN's amendment named P11 "`Extra` decoded from the folded map" and P4 a value
rule: P4 was dropped with phase 3, and P11 became the gated-key fold, the fault D6 names; P12 to P14 were added.

**Pass 1 failures, fixed within the pass.**

* The engine behaviour run (`TestEngineBehaviour`, on the Windows laptop and the Linux machine) failed the new case's
  "nested, absent: Validate = N: inner: NInner: tags: must not be empty, want nil". The assertion was the test's own and
  outside S11 (an empty array fails, one item passes): the non-empty check fails an absent optional array everywhere it
  applies, on a definition's property too, since 0054. The case was removed; the behaviour is a follow-up (below).
* `make pre-add-check`, first run, exit 2: golangci-lint `errcheck` (an unchecked type assertion, `flatten.go`),
  `goconst` (`"Extra"` three times; the constant `fieldExtra`, used at `model.go`'s two existing sites too) and `unparam`
  (`gatedFields`' unused parameter). Fixed; second run exit 0.

**Phase 5, docs.** `CHANGELOG.md:3-21`, `README.md:292-297`, `docs/architecture.md:389-403` and `:517-521`, the doc
comments of `checkKeywords`, `buildsStruct`, `flattenReferencedUnions`, `flatDecode`, the generated `StateUpdateIdle.Error`
and `.Extra`; a dated pointer at 0059-MADR's S31; `docs/README.md`'s 0061 and 0062 rows.

**Phase 6, release prep.** Release notes `docs/reports/0062-REPORT-release-notes-v1-38-0.md` (numbered by
`check_records.py --next`); `CHANGELOG.md`'s heading `## v1.38.0 — 2026-11-29` with its link, and an empty `Unreleased`.
`tools/release_body.py` reads the report from git at the release commit, so it runs after the owner's commit. Not done,
on the owner's word only: the tag, the push, the GitHub release, `watch_ci.py`, `publication.py`, `consumer.py`.

**Gates** (logs in `<scratch>/0061/`):

| Command | Host | Exit |
| :--- | :--- | :--- |
| `make pre-add-check FILES=<the 22 changed paths>` through `run-heavy` (gofmt; golangci-lint v2.15.0 host and `GOOS=windows`, both modules; vet; `go test -race -shuffle=on` both modules; tidy; govulncheck), pass 1 | this Mac | 2: the three lint findings above |
| the same, pass 2 | this Mac | 0 |
| both modules, `go test -race -shuffle=on -count=1 ./...`, `run-on-host --need linux --race` | the Linux machine | 0 |
| both modules, `go test -shuffle=on -count=1 ./...`, `run-on-host --need windows` | the Windows laptop | 0 |
| `make api BASE=v1.37.0` through `run-heavy`, on the final tree | this Mac | 0: "0 incompatible, 3 compatible" (`StateUpdateIdle.Error`, `.Extra`, `.MarshalJSON`); `unstable`, `remote`: 0 incompatible |
| `make check-tools` through `run-heavy` | this Mac | 0 |
| `go test -run 'TestEngineBehaviour|TestEngineCases'` in `cmd/generate`, through `run-heavy`, after the engine-case fix | this Mac | 0 |
| on clones with the changed files copied and the new ones `git add -N`: `check_records.py --check-all`, markdownlint-cli2 0.23.2 (the repository's config; it has no strict profile), `check_disclosure.py`, `tools/idscan.py`, the guard's `redact` dry run | this Mac | 0, 0, 0, 0, "would edit 0 file(s)" |
| the same with a planted fault each: a broken record link; a `*` list in `CHANGELOG.md`; a home path in `CHANGELOG.md` | this Mac | records 1; markdownlint 1 (MD004); disclosure 1, idscan 1 ("identifier at CHANGELOG.md:5"), redact "would edit 1 file(s)"; every other gate 0 |

The first Linux and Windows runs failed the engine case (above). Their reruns fell back to this Mac ("the copy to … failed
(copy check failed: target has 12367 files …, cwd has 12368)", a file written during the copy); a fallback does not
count for the other host, so both were run a third time, on their hosts, with no edit in flight.

**Found, outside the record's rows (follow-ups, not built).**

* An idle state whose `stopReason` is present but not a string (`5`) decodes as before, `StopReason` nil by the
  property's `x-deserialize-default-on-error`, with no `Error` and no `Extra`; `IdleStateUpdate` itself fails such a
  payload. The MADR does not decide it; put to the owner.
* The non-empty check (`CheckNonEmpty`) fails an absent optional array, where `minItems` constrains only a present one.
  Pre-existing (0054, 0059); no optional `minItems` array at the pin.
* `docs/README.md:180-181`, 0059's stale rows (S17).

### Deviation 1, the owner's rulings on pass 1's two findings (2026-11-29)

The MADR's second amendment records them: D9 (a non-string `stopReason`, today's behaviour pinned) and D10 (the
non-empty check passes nil where the array is optional or nullable), rows S24 to S31'. Build pass 2 adds, to phase 2:

1. Red first: the engine case `accept-min-items-on-inline-properties` regains its absent case and gains an optional
   nullable array on a definition, a required nullable one, and decode cases (`{}`, `null`, `[]`); its absent cases fail
   on the base. `TestIdleStateNonStringStopReason` (S24) and `TestSystemPromptContentNonEmpty` (S29, S30) pin behaviour
   the base has; their red is plants P15 and P17. `TestNonEmptyAllowsNil` (model) is new API; its red is plant P16.
2. The change: `model.Check` gains `AllowNil`, set on a non-empty check of a field that is optional or admits `null`;
   `checkStmt` emits `v.F != nil && len(v.F) == 0` for it.
3. Docs: `CHANGELOG.md`, `docs/architecture.md`'s `Validate` paragraph, dated pointers at 0054-MADR D6 and 0059-MADR D4.

Plants added: P15, `StopReason` read strictly (S24); P16, `AllowNil` ignored by the emitter (S25); P17, `AllowNil` set
on every non-empty check (S29). Files added to the scope: `cmd/generate/internal/model/validate.go` (the `Check`
type), the root's `nonempty_test.go`, and the 0054 record.

### Build pass 2 (2026-11-29)

**Re-ground.** The non-empty check applies at the pin to `SystemPrompt.content` (`types_gen.go`, the protocol-table rule
of 0054 D6) and `unstable.PromptSuggestion.prompt` (`minItems`, 0059 D4), both required and not nullable; one emitted
condition serves send and receipt. No optional array carries it at the pin, so no real ACP message omitting such an
array exists to test: the live tests pin the required array (`SystemPrompt`, `content` null, unset, `[]`) and a
`session/new` that omits `systemPrompt`; the optional and nullable cases run through the engine case's generated code.
The CHANGELOG says that `v1.37.0` refused no ACP message for this, which is what the re-grounding found.

**Red, then green.** Before the D10 change, the engine behaviour run failed the case on its assertions ("nested, absent:
Validate = N: inner: NInner: tags: must not be empty, want nil", "required nullable, null: Validate = R: req: must not be
empty, want nil", and the decoded `null` cases). `TestIdleStateNonStringStopReason` and `TestSystemPromptContentNonEmpty`
pass on the base (they pin its behaviour); `TestNonEmptyAllowsNil` is new API. After the change all pass; the
regeneration leaves the generated files as pass 1 left them (S31').

**Pass 2 failure, fixed within the pass.** The first Windows run failed `TestSystemPromptContentNonEmpty`: "cwd: "/w" is
not an absolute path" (not absolute on Windows). The test now takes its `cwd` from `absPath`, as
`toolstream_test.go` does; every suite was rerun on the final tree.

**Plants**, all 17 rerun (`<scratch>/0061/plants-0061-p2.json`), each caught by its own row's test: P1 to P3, P5 to P14 as
in pass 1, and P15 (S24, `TestIdleStateNonStringStopReason`: "decode {"state":"idle","stopReason":5,…}: … cannot
unmarshal"), P16 (S25, `TestNonEmptyAllowsNil`: "AllowNil by key map[p:false q:false r:false s:false]"), P18 (S25,
`TestEngineBehaviour`: the case's tests fail, "nested, absent"), P17 (S29, `TestSystemPromptContentNonEmpty`: "unset:
Validate = <nil>, want a RuleMinItems error on content"; rerun after the `cwd` fix, caught). P16 is the model's flag,
P18 the emitter's use of it; the amendment's P16 wording named the emitter.

**Gates, the final tree:**

| Command | Host | Exit |
| :--- | :--- | :--- |
| `make pre-add-check FILES=<the 26 changed paths>` through `run-heavy` | this Mac | 0 |
| both modules, `go test -race -shuffle=on -count=1 ./...`, `run-on-host --need linux --race` | the Linux machine | 0 |
| both modules, `go test -shuffle=on -count=1 ./...`, `run-on-host --need windows` | the Windows laptop | 0 (first run 1, the `cwd` above) |
| `make api BASE=v1.37.0` through `run-heavy` | this Mac | 0: "0 incompatible, 3 compatible" |
| `make check-tools` through `run-heavy` | this Mac | 0 |
| records, markdownlint, disclosure, idscan, redact dry run on clones (intent-to-add), clean and planted | this Mac | as in pass 1: clean all 0; each plant caught by its gate |

**Docs.** `CHANGELOG.md` (the non-empty check, and the non-string `stopReason`), `docs/architecture.md:517-522`,
`docs/reports/0062-REPORT-release-notes-v1-38-0.md`, dated pointers at 0054-MADR D6 and 0059-MADR D4, the doc comments of
`Check.AllowNil` and `checkStmt`.

### Deviation 2, the code review's findings; build pass 3 (2026-11-29)

The owner's words, relayed by the coordinator: "Fix all in a third pass, then commit (Recommended)". The MADR's third
amendment records D11, D12 and rows S32 to S38, S8''. Pass 3:

1. Red first on pass 2's tree: `TestVariantOverAUnionRefusesWhatItCannotHold` gains S32 to S36's cases (S32 to S34 fail
   on pass 2's tree on their assertions; S35 and S36 pin refusals pass 2 has, their red the plants P22, P23). The pin's
   fixture `flatE` gains `x-deserialize-default-on-error`, as `ErrorStopReason.error` has it.
2. The change: `flattenVariant` refuses a non-lenient added property, refuses a catch-all variant, and checks `Extra`
   over the variant's fields and the added ones.
3. Engine cases `accept-flat-variant-without-extra` (S37) and `accept-flat-variant-multi-value-gate` (S38), each with a
   behaviour test of the generated decode.
4. Docs (D12): the MADR's S8'', `CHANGELOG.md`, the 0062 report, and the `Extra` doc template in `emit/types.go`,
   regenerated.
5. Plants added: P19 (the lenient check removed), P20 (`Extra` checked before the added fields again), P21 (the catch-all
   refusal removed), P22 (the discriminator-less refusal removed), P23 (the no-value refusal removed), P24 (the
   Flat-without-`Extra` decode skips the gate), P25 (a multi-value gate keeps only its first value). Every plant is rerun.

### Build pass 3 (2026-11-29)

**Red, then green.** On pass 2's code, `TestVariantOverAUnionRefusesWhatItCannotHold` failed its new cases on their
assertions: "an added key that is not lenient: err = <nil>", "an added key that becomes Extra: err = <nil>" (pass 2
built it, a struct with two `Extra` fields in waiting), "a catch-all over the union: err = <nil>". S35 and S36 passed (the
refusals existed, untested); their red is P22 and P23. The engine cases `accept-flat-variant-without-extra` (S37) and
`accept-flat-variant-multi-value-gate` (S38) exercise code pass 2 already emitted; their red is P24 and P25. After the
change every one passes. Finding 1, the latent strict decode, took the refusal remedy (MADR D11); the pin is unaffected,
`ErrorStopReason.error` being lenient.

**Docs (D12).** The `Extra` doc template (`emit/types.go`), regenerated into `types_gen.go:17718-17721`; `CHANGELOG.md`
and the 0062 report on `StateUpdate.UnmarshalJSON` and on an optional array's `null`; the MADR's S8' annotated.

**Plants**, all 24 rerun on the final code (`<scratch>/0061/plants-0061-p3.json`): 24 of 24 caught, each by its own row's
test. P24's first spec made the generated code fail to type-check (it skipped the gate and left `_disc` unused): a spec
fault, not the catch; rewritten to keep the code compiling and make the gate never fire without an `Extra`, it was caught
by `TestFlatVariantWithoutExtra`: "{"s":"idle","k":"a",…}: X "v", Err …; want X "v", Err <nil>".

**Pass 3 failure, fixed within the pass.** `make pre-add-check`, first run, exit 2: gocognit, "cognitive complexity 52
of func `(*Model).flattenVariant` is high (> 50)". The member scan moved to `memberProperties`; every gate and plant was
then rerun.

**Gates, the final code:**

| Command | Host | Exit |
| :--- | :--- | :--- |
| `make pre-add-check FILES=<the changed paths>` through `run-heavy` | this Mac | 0 (first run 2, gocognit above) |
| both modules, `go test -race -shuffle=on -count=1 ./...`, `run-on-host --need linux --race` | the Linux machine | 0 |
| both modules, `go test -shuffle=on -count=1 ./...`, `run-on-host --need windows` | the Windows laptop | 0 |
| `make api BASE=v1.37.0` through `run-heavy` | this Mac | 0: "0 incompatible, 3 compatible" |
| `make check-tools` through `run-heavy` | this Mac | 0 |
| records, markdownlint, disclosure, idscan, redact dry run on clones (intent-to-add), clean and planted | this Mac | see the hand-back; clean all 0, each plant caught |

### Release execution (2026-11-29)

The owner's word relayed, Phase 6 step 5 ran. The release commit is `0e11912`.

* Tag `v1.38.0`, annotated, on `0e11912`, pushed by the owner.
* The GitHub release was created by the owner; its body is the extracted text of
  `docs/reports/0062-REPORT-release-notes-v1-38-0.md`.
* `watch_ci.py` on `0e11912`: three runs, all completed success (the tag's `validate` matrix on ubuntu-24.04,
  macos-15 and windows-2025 with Go 1.26.11 and 1.27.4; the two `main` runs, `validate` and `docs`); watch exit 0.
* `consumer.py v1.38.0`: exit 0 (`go get`, `go mod tidy`, build, run, `go test` and a windows/amd64 build of an
  external consumer module, all exit 0).
* `publication.py`: 10 of 10 checks hold (release exists and is not a draft or prerelease; its body is the release
  text; marked latest; the tag is annotated and names `0e11912`; that commit is on origin's `main`; CI on `main`'s head
  and on the tag; the proxy serves the `.info` at that commit; `go list -m @latest` gives `v1.38.0`; `go mod download`
  of the tag with the checksum database on).

Acceptance: every row of the Verification table holds (S1 to S13 tested with their plants, S10 by `make api` "0
incompatible, 3 compatible", S14 closed by `4fd5628`; S15 to S17 out of scope). `docs/README.md`'s stale 0059 rows
(S17) stay a follow-up. Status set to `complete`.
