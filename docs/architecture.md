# Architecture

How this repository is put together, as it is now. This file carries no
history and no rationale — when you want to know *why* something is this
way, the decision records under [decisions/](decisions/) hold the argument,
and [README.md](README.md) points at the ones people ask for most.

## What it is

This repository is the Go module `github.com/maccavelli/acp-go-sdk2`, package
`acp`, at the repository root, package `agentproc` in `agentproc/`, which
starts an agent as a child process and stops it, package `clienthost` in
`clienthost/`, the terminal and file-system methods a client runs for the
agent, package `proctree` in `proctree/`, the process-tree code the two share,
exported, beta, for a host that supervises tools of its own, package `unstable` in `unstable/`, the API the unstable schema adds beyond the
frozen manifest, package `remote` in `remote/`, ACP over Streamable HTTP and
WebSocket (all below), and package `acptest` in `acptest/`, which stands
up a connection pair for a test
(0039-MADR-five-adopter-additions-on-schema-1-25-0.md, item 5;
0041-MADR-close-the-gaps-the-consumers-wait-on.md, item 8):

- `Connect` joins an `acp.Agent` and an `acp.Client` over two `io.Pipe`s
  through the public constructors, and the test's cleanup closes and waits for
  both, failing the test on an end that is not a close. The wait is bounded,
  10 s, through `Connection.WaitContext`, so a handler that ignores its context
  fails the test with the goroutines still running instead of hanging it.
  `ConnectRecorded` records the client side's streams into a `Recorder`.
- `Recorder` keeps each newline-ended frame, re-encoded by `encoding/json` v1,
  with its direction, `Sent` through `Writer` or `Received` through `Reader`,
  and forwards `Close` to what it wraps. `Wait(ctx, n)` waits for `n` frames.
- `ValidateGolden` (`golden.go`) checks recorded frames against the schema's
  types: each request and notification decoded into its method's params type,
  each response matched by id to a request that went the other way and decoded
  into its result type, and `Validate` run on each. Its table, by direction,
  holds the method constants of `constants_gen.go`, as `TestMethodTables`
  requires. It pairs in two passes: `requestsOf` first queues every request it
  can pass by way and id, so that a response recorded before its request, as
  two taps can record it, still pairs
  ([0042-MADR-in-process-agent-runner.md](decisions/0042-MADR-in-process-agent-runner.md),
  item 4).
- `records.go` reads and writes records one JSON object a line, the form
  `agentproc.Transcript` writes, and `Decode[T]` decodes the params of one
  way's method. `Golden` (`golden.go`) compares records with a golden file in
  the canonical form `Recorder` keeps, rewrites it under `ACPTEST_UPDATE=1`, an
  environment variable since a flag would collide with a test binary's own
  `-update`, and otherwise writes the records to `tb.ArtifactDir()`.
- `ReplayAgent` (`replay.go`)'s `Serve` method is a serve function. `planReplay` reads the
  Received records as steps, each response tagged, through the Sent requests'
  ids, with the method and position of the client request it answered. Its
  reader queues the client's live requests by method, answers one beyond the
  recorded `-32603`, and marks the agent's own requests answered; the player
  sends each step, a response under the matching live id and an agent's
  request under a fresh `"replay-N"` id. `Serve` returns the drift at the
  input's end. `ConnectReplay` runs it over two pipes and fails the test on
  drift.
- `ScriptAgent` embeds `AgentRefusals` and plays scripted turns, one that fails
  with `Err`, reports `Usage` or, with `WaitCancel`, waits for `session/cancel`.
- `MemoryClient` embeds `ClientRefusals` and serves files and permission
  outcomes from memory, elicitation answers from `SetElicitation`'s script,
  checked against the form, and terminals through `TerminalHost`, which a
  `*clienthost.Terminals` is. It is an interface so that `acptest` does not
  import `clienthost`, whose tests import `acptest`.
- `Abs` makes a fixture path absolute on the host.

Its tests run under a goroutine-leak guard of their own, a copy of the root's,
and `make api` gates it with the root, `agentproc` and `clienthost`.

- Hand-written: `connection.go` (JSON-RPC over a reader and a writer,
  `ChainRewrites`, `EndedCleanly`, which tells a clean end from another, and
  `WaitContext`, `Wait` bounded by a context, through the one goroutine
  `TestGoStatementsCounted` lets `Wait` not count; 0041, items 6 and 7; and
  `Shutdown`, the graceful close; 0042, item 2),
  `middleware.go` (`Middleware`, `WithReceivingMiddleware`,
  `WithSendingMiddleware`, `RequestIDFromContext`, and the sending chain's
  innermost step; 0046), `observer.go` (`WithObserver`, `Observation` and its
  kinds; 0046),
  `errors.go` (the error types and constructors, and `IsMethodNotFound`,
  `IsAuthRequired`, `IsCancelled`, `IsResourceNotFound` and `Reason`),
  `extensions.go` (`_`-prefixed methods, and `ExtensionMux`, `TraceMeta` and
  `AdvertiseMeta`, the typed extension mux and the reserved `_meta` keys of
  0039, item 4), `helpers.go` (the constructors of the
  three unions the protocol table names, `SessionUpdate.Kind`, `Ptr`, `Roots`,
  and the helpers of
  [0038-MADR-consumer-helpers-kind-and-agent-refusals.md](decisions/0038-MADR-consumer-helpers-kind-and-agent-refusals.md):
  `AllSessions`, `PickPermissionOption`, `MetaObject`, `DecodeMeta`,
  `ResolveStdioCommands`, `OfferedAuthMethods`, `ConfigOptionByCategory` and
  the methods beside them, and those of
  [0039-MADR-five-adopter-additions-on-schema-1-25-0.md](decisions/0039-MADR-five-adopter-additions-on-schema-1-25-0.md):
  `PresentNotice`, `PresentCompaction` and `PresentCompactionSummary`, which
  send a notice or a compaction's state as its variant to a client that
  advertised it and as the protocol's agent-message fallback to one that did
  not; and those of 0041: `Negotiation.AllowsValue`, which runs the method
  and value gates a send runs, without sending, and `Kind()` on the other
  stable unions and on `PlanUpdateContent`, a variant sent with no
  discriminator named by the schema's title; and those of 0050:
  `AuthMethod.ID()`, and `AuthenticateMethodIDs`, which returns the generated
  list of ids `authenticate`'s gate accepts, so the two cannot differ), `compaction.go` (`CompactionTimeline` and `CompactionEntity`, which
  apply a session's compaction updates by the protocol's rules, live or
  replayed, for a client; 0039, item 3), `elicitation.go` (an elicitation form's
  fields in the order it is sent, their kinds and their defaults, for a client;
  `CheckSchema`, what makes a form impossible or ambiguous to fill; `Check`, an
  answer against its form, for either side; `ParseValue`, `Float64` and
  `Int64`, text input and numeric answers; `ParseElicitationURL`, a URL-mode
  elicitation's URL; and `WithElicitationCheck`, which sets the connection's
  result check for `elicitation/create`;
  [0040-MADR-check-elicitation-forms-answers-and-urls.md](decisions/0040-MADR-check-elicitation-forms-answers-and-urls.md),
  items 1 to 6), `refusals.go` (`ClientRefusals` and
  `AgentRefusals`, which answer method-not-found for the `Client` and `Agent`
  methods a side may leave unadvertised), `tooltimeline.go` (`ToolCallTimeline`
  and `ToolCallEntity`, which apply a session's tool-call updates by the
  schema's rules, live or replayed, for a client; 0041, item 9),
  `toolstream.go` (`ToolCallStream` and `StartToolCallStream`, which send one
  tool call of an agent as it runs, its whole state at most once per interval
  through a sender started by `goIfLive`, an `io.Writer` for its live text
  kept by `internal/tailbuf`, and `Finish`, whose context is honoured but for
  the prompt turn's own end;
  [0052-MADR-agent-tool-call-snapshot-stream-and-message-size-default.md](decisions/0052-MADR-agent-tool-call-snapshot-stream-and-message-size-default.md),
  D1 to D5), `deepcopy.go`
  (`deepCopy`, the reflection copy through which both timelines keep and
  return their entities, so they share nothing with an update or a caller;
  0049, S4), `serve.go`
  (`ServeAgent`, an agent's main over a reader and a writer; 0042, item 2;
  its error wraps `ErrHandlersRunning` when its 5 s bound passes with
  handlers still running, at its input's end or, through `Shutdown`'s
  deadline, at its context's, as `TestServeAgentHandlersStillRun` requires;
  0042, the amendment of 2026-10-30, X2; at its context's end it then
  `WaitContext`s under the same bound, so a notification's handler is waited
  for too, as `TestServeAgentContextEndWaitsForHandlers` requires; 0049, R4),
  and
  `doc.go`.
  None of them holds protocol state, but for the compactions and tool calls
  the two timelines' callers feed, and the one tool call a `ToolCallStream`
  sends, with the agent connection it writes to; none holds a connection's. A helper that takes a side connection is a package-level
  function: every method of a side connection that takes a context is a
  protocol method, as `TestSideConnectionMethodsAreProtocolMethods` requires.
- Generated from `schema/`: `constants_gen.go`, `types_gen.go`, `agent_gen.go`
  and `client_gen.go` (the two connection types, `AgentSideConnection` and
  `ClientSideConnection`, with the state the protocol table's rules need:
  the agent's prompt turns, the client's pending permission requests, and
  on both the record of `initialize`; their dispatch, their outbound
  methods, and the gates each passes to `connection.go`. Each constructor
  assigns every field, the `Connection` from `buildConnection` included, and
  hands the agent or client its connection through `AgentConnAware` or
  `ClientConnAware`, declared in `connection.go`, when it implements them,
  before it calls `start`, so a message already waiting never reaches the
  dispatch with a field unset), and `helpers_gen.go`, which
  holds a constructor for every variant of every other union the schema
  documents, and the test file `schema_gen_test.go`, which lists every
  generated type, union, and method for the conformance test. They are never
  edited by hand.

`cmd/generate` is its own Go module with no requirements. `internal/load` reads
the schema files, `internal/model` resolves them into types, unions, and
protocol methods, `internal/emit` builds the files as `go/ast` and prints them
through `go/format` into memory, `internal/output` type-checks and writes them,
and `internal/util` holds naming helpers. `make version` downloads the schema
for the stamp in `schema/version` and runs the generator. The generator takes
`-schema DIR`, the directory that holds the schema files. It takes `-out DIR`,
the directory it writes the generated files to, by default the repository
root, which must exist and hold the hand-written package it type-checks them
with. A flag left out is found by walking up from the working directory to the
first directory that holds `schema/meta.json` and `schema/schema.json`: the
default `-schema` is that directory's `schema`, and the default `-out` the
directory itself, the repository root.

Every line of a generated comment, a schema description's included, is
written as a line comment, so no description can become code or a directive.

Every exported generated declaration has a doc comment
(0019-PLAN-examples-docs-tests-tooling.md, I12):

- a type, field or interface method has its schema description;
- an inline variant type's comment also names, after its first paragraph, the
  field that holds its union's discriminator, which the schema does not
  describe: with the value the schema fixes it at, or, for the key-less
  variant of a union with a catch-all, saying the schema leaves it absent or
  null (0056-PLAN-bring-the-docs-current-and-keep-them-current.md, phase 4b).
  The sentence states the schema: a variant decoded or built on its own holds
  what it was given, and only the union's `MarshalJSON` writes a fixed value;
- `Negotiation`'s comment names its `Request` and `Response` fields;
- `Agent` and `Client` say which side implements them and what serves them;
- an enum constant names its value, then gives the value's description;
- a codec or `Validate` names where its type's schema sits: a definition, by
  its own key; a union's variant; or a property's inline object;
- a typed outbound method says what it sends and to which side, then repeats
  the interface method's doc.

`TestExportedDeclarationsDocumented` parses the package's non-test files and
fails on each exported declaration without a doc comment.

The generator writes nothing until every file has rendered and the five files
type-check with `go/types` together with the hand-written files of the output
directory, at the language version of the `go.mod` that holds it, found walking
up as the go command finds it ([0049-MADR-remediate-the-2026-11-01-debugging-pass.md](decisions/0049-MADR-remediate-the-2026-11-01-debugging-pass.md), G28): first the package as
built, the hand-written files the go command would build there with the
generated files that are not tests, then the package as tested, which adds
the hand-written in-package test files and `schema_gen_test.go`, so a name
both declare is refused as `go vet` would refuse it. Output that does not
type-check is refused with the first 10 errors, those in generated files
first. The root's external test package is checked too, against the package
as tested, with each package of the module that it imports checked from source
against the same root (G27). For `linux/amd64` and `windows/amd64`, when the
files the go command would build or test there differ from the host's, the
package and its tests are compiled by the go command for that platform, the
generated files given through `-overlay`, as the in-process importer reads the
standard library for the host alone (G9). The output directory must exist; a missing one is refused, since the
generated code needs the hand-written runtime beside it. The tree checked is
the one the write leaves: a stale generated file, which the write removes, is
not read as hand-written. A file whose bytes
have not changed is left alone. Every other file is
staged in the output directory as `.<name>.*.tmp`, synced, and set to mode
`0644`; once all are staged, each is renamed into place.

The protocol behaviour the schema does not express lives in one table, `ACP`
in `cmd/generate/internal/model/acp.go`, which `main.go` passes to the model as
`Input.Protocol`. It holds:

- the optional `AgentLoader` interface, for `session/load`, whose variable must be
  a Go identifier the dispatch can declare beside its own locals (G26);
- the prompt turn: `AgentSideConnection` runs `session/prompt` under a
  per-turn context. `sessionCancels` holds each session's running turns, and
  `storeTurn` stores a new one as the connection's `WithPromptOverlapPolicy`
  has it: supersede, the default, cancels the stored turns with a cause that
  wraps `ErrPromptCancelled`; refuse answers the prompt `-32603` while a turn
  is stored, without calling the handler; concurrent adds it. An inbound
  `session/cancel` cancels the session's stored turns through `cancelTurns`,
  with `ErrPromptCancelled` as their cause. Every received request and
  notification has a receipt number from `connection.go`, and a cancel
  applies only to a turn received before it. Every cancel is also kept in
  `lateCancels` for its session, for a prompt received before it whose turn
  is not stored yet; `keepCancel` in `connection.go` first removes each kept
  receipt that no request in flight is older than, from the receipts it
  keeps of the requests in flight, and, under supersede, a prompt newer than
  the kept cancel removes it. `session/close` (the table's `ClosesSession`)
  runs the same cancel before its handler. The handler's context also carries
  the turn's `turnStreams`, from `connection.go`, with which each
  `ToolCallStream` started on it registers. When the handler returns, the case
  first writes the turn's unfinished streams, on the request's context without
  its cancellation and with no lock held, so the answer never overtakes a
  call's last state and a `session/cancel` is handled meanwhile (0052, D3).
  It then takes the lock, removes its own turn (`removeTurn`) and reads its
  cause once: a cancelled turn is answered `cancelled`, else the handler's
  answer stands.
  `ClientSideConnection.Prompt` sends `session/cancel` when its context ends
  with an error;
- the permission requests: the client's `session/request_permission` case
  registers each pending request by session in `pending`, and its
  `session/cancel`, and a `session/close` the agent answers with success,
  cancel them, so `answerUnlessCancelled` in
  `connection.go` answers each `cancelled` at once;
- `initialize`: its version and capabilities keys. Both sides keep the
  request and the answer as a `Negotiation` in an
  `atomic.Pointer[Negotiation]`, the JSON form of what was sent and received
  (`jsonCopy`), and `Negotiated` returns a copy of it; it is stored by the
  agent before its answer is
  written and by the client as the answer arrives, by the commit the
  generated `Initialize` gives `sendRequestCommit`, a zero version
  filled and another refused;
- the name `SessionUpdate` for the client's `session/update` handler;
- the unions whose constructors `helpers.go` writes;
- the capability that gates each of 28 methods, the 13 unstable
  `providers/*`, `nes/*` and `document/*` among them, resolved to its Go fields
  (`CapabilitySteps`);
- `CapabilityRules`, the 36 properties and variants a capability gates,
  each with the specification sentence it follows. The kinds are
  `GateNonEmpty`, an array; `GateVariant`, a variant of a union or of the
  union a property holds; `GateNotTerminalAuthMethod`, that an `authenticate`
  must not name a terminal auth method; `GateAdvertisedAuthMethod`, that it
  must name one the agent advertised, a known variant's id or the `"id"` of an
  entry kept in `Unknown` when that is a JSON string, which the generated
  `unknownString` reads. The ids it accepts are one generated list,
  `acceptedAuthenticateRequestMethodIds`, without the ids the terminal rule's
  variant holds: the gate reads it, names it in its refusal through
  `quotedIDs`, and `helpers.go`'s `AuthenticateMethodIDs` returns it
  (0050-MADR-auth-method-ids-and-the-prompt-result-for-issue-14.md, D1 and D2);
  and `GateUndeclaredVariant`, that a union's catch-all,
  a value the schema does not list, is set only under a capability no peer can
  advertise, so it is always refused, naming the rule's capability, `.` and
  the value. The catch-all is a variant, as an elicitation's mode, or the raw
  `Unknown` of a union without one, as a prompt's content block, whose value
  the generated `unknownKind` reads. Four more kinds serve the client system
  prompt
  ([0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md](decisions/0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md),
  D5): `GatePresent`, that an optional property held by pointer is set only
  with its capability, as `systemPrompt` on the three session requests;
  `GateValue`, that a string enumeration holds a value only with its
  capability, as the `override` mode; `GateUndeclaredValue`, that it holds
  only a value it lists, the empty string refused with the rest, as
  `GateUndeclaredVariant` refuses a union's; and `GateOnlyVariants`, that a
  union or an array of one holds only one variant, as a system prompt's
  content holds only `text`, every other declared variant, the raw `Unknown`
  and a catch-all refused by name. The prefix an only-variants refusal names
  ends in the property a future capability would sit under, so all of it but
  that last segment must resolve. `model/gates.go`
  resolves each on its definition and on each copy of it the merge made from
  the unstable schema under another name, and gives a `gates` method to every type
  that holds one, directly or through fields, members or variants, and that a
  method's params or result reach, as `dispatchReach` walks them: the dispatch
  calls `gates` on nothing else (0049-PLAN-tooling-fixes.md, phase 5); with no
  `initialize` rule, none applies. A union variant that is a named array or map
  calls the gates of each item (G19). The model refuses a rule whose property
  its definition holds but its fields do not, as a union's, or that another
  struct also holds, as an `allOf` copy in an inline variant, naming the copies
  the rule would not reach (G20);
- `AbsolutePaths`, the 17 properties the protocol requires to be absolute
  paths, each with the specification sentence it follows. A rule reaches every
  type that holds its definition's property, an inline variant built through
  `allOf` included, and `Validate` checks it;
- `PatchFields`, the 12 properties with patch semantics (omitted keeps the
  stored value, `null` clears it, a value replaces it), each with the
  specification sentence it follows. A rule reaches every type built from its
  definition, as `AbsolutePaths` does, and the model refuses one whose property
  is required, has a default, or lacks `x-deserialize-default-on-error`. The
  field's type becomes a `RefPatch` of its type without the pointer, emitted as
  `Patch[T]` and tagged `omitzero`;
- `NullRetained`, the optional raw properties whose explicit `null` the schema
  keeps apart from omission, each with the schema sentence it follows: the
  unstable `McpError.data`. A field built from one keeps `null` when decoded;
- `KeyLessFallbacks`, the unions whose key-less variant also takes a payload
  whose discriminator names no variant, each with the schema sentence that
  says so: `SetSessionConfigOptionRequest`. The model refuses a rule on a type
  that is not a discriminated union without a catch-all with one key-less
  variant, or whose variant's description lacks the sentence (0049, S1);
- `EmptyClears`, the optional arrays whose empty value replaces, and so
  clears, the collection: `ToolCallUpdate`'s `content` and `locations`. A
  field built from one is tagged `omitzero`, so nil is omitted and empty is
  sent as `[]`. The model refuses a rule on a required or non-array property,
  or whose description lacks the sentence (0049, S2);
- `NonEmptyArrays`, the arrays the protocol forbids to be empty, which the
  schema states only in prose: `SystemPrompt`'s `content`. `Validate` refuses
  an empty one with `RuleMinItems`, on what is sent and on what is received,
  unlike a closed enumeration, which it checks on what is sent alone. The
  model refuses a rule on a property that is not an array, or whose
  description lacks the sentence (0054, D6);
- `KeyOrders`, the typed maps whose key order the protocol gives meaning, each
  with the field that holds the order and the reason: `ElicitationSchema`'s
  `properties`, field `PropertyOrder`. The generated `UnmarshalJSON` reads the
  map's keys in order through `keyOrder`; `MarshalJSON` writes them in that
  order through `orderedObject` when an order is set, and as before when none
  is. The model refuses a rule on a property that is not a typed map of a
  struct, on a struct with flattened members or kept extra keys, or whose
  field the struct already has, is named as a generated method, or is another
  rule's field on the same definition (G26);
- `DocNotes`, the lines the table adds, after a blank line, to the doc comment
  of the type built from a definition and of each inline variant type of it,
  10 of them, `PromptResponse`'s rule for `stopReason` among them (G34).

The model applies a rule only where the schema carries its subject, and refuses
a subject whose shape the rule cannot use with an error that starts
`protocol table:`. The emitters take every protocol name from the model.
`constants_gen.go` has a constant for each method of the meta files, among them
`ProtocolMethodCancelRequest`, which `connection.go` uses.

The SDK uses `encoding/json` v1 only. The generated `MarshalJSON` methods send a
union's `Unknown` payload back when no variant is set, fail on a union with
neither, naming it, and send a nil required array or map as `[]` or `{}`,
except one that admits `null`, which keeps a relayed `null` (G23). A
union's generated `UnmarshalJSON` leaves the union unchanged on `null`
(`RequestId` sets its `Null` variant) and otherwise clears it first. A union
with a discriminator fails on one that is present and not a string, naming the
union and the key; decodes the variant a known value names, and, in a union
without a catch-all, the key-less variant its title names (`Variant.Title`);
sends an unknown value to the schema's catch-all variant (`Other`, which keeps
undeclared keys in `Extra`) or keeps it in `Unknown`, except in a union a
`KeyLessFallbacks` rule names, whose key-less variant takes a payload that fits
and decodes as it (`Variant.Fallback`; 0049, S1 and S7); and decodes a payload without the
discriminator into the schema's key-less variant, else into the one variant
whose own required keys it carries (not those the union requires of every
variant), else into `Unknown`, or fails in a union with a catch-all. A union
without a discriminator tries required keys, array items, and then each
variant in turn. A variant that is a `$ref` takes its keys, discriminator
value, and shape from the definition it names. A discriminator a variant fixes
with a one-value `enum` is read as its `const` (G21), and an `anyOf` of string
consts alone is a closed enumeration, as a `oneOf` of them is (G22). Decode
errors name the union
and, for a variant, the discriminator value or the variant. A struct with a
required key, a default, a lenient field, flattened members, or an `Extra`
gets a generated `UnmarshalJSON`. A struct gets a generated
`MarshalJSON` only when it does more than encode its fields: a nilable array
or object default it writes in, a nil required array or map, an `Extra`, or
flattened members. A catch-all has an `Extra`, and so does an object whose
`additionalProperties` is `true` (`Type.KeepExtra`): it keeps the keys it does
not declare, after folding, and writes them back, a declared field winning.
The model refuses an `additionalProperties` the struct would not keep: a typed
one on an object with properties, one beside flattened members, on a union
with keys of its own, on an inline object property, or on an inline variant
other than the catch-all, and a property that would take the field `Extra`.

An inline variant that is an `allOf` of one `$ref` to a union with inline
members, `StateUpdate`'s `idle` over `IdleStateUpdate`, holds those members'
own properties too (`model.flattenReferencedUnions`, `Inline.Flat`;
[0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](decisions/0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md)):
each is an optional field decoded only when the union's discriminator, read
under folding, holds the value of a member that declares it (`Error` under
`error`), and when the union's catch-all keeps its keys the variant has an
`Extra` that keeps them, as received, only under a value no member names, the
empty string included, as the union's own decoder does. Such a variant
decodes from the payload, not from its union's folded map. The model refuses
a member it cannot hold: two members typing one key differently, a member's
property the definition declares otherwise (`_meta`), a member that is a union
after its `allOf` is expanded, a property of a member without a discriminator
value, an added property the variant declares, and a union with no
discriminator.

Generated decoders read a key as `encoding/json` reads a struct field's name:
under Unicode case folding, the last matching key winning (`foldKeys` in
`types_gen.go`; `unknownKind` reads one key of a raw `Unknown` the same way,
for the gates and for `helpers.go`'s `Kind()` methods, through `unknownString`,
which reports whether the value is a JSON string, for an id), and the model refuses a
schema in which two keys one decoder
reads differ only in case. An object with properties of its own and an `anyOf`
or `oneOf` of references is a struct with one pointer field per member, whose
keys share its JSON object: decoding takes the first member whose required
keys are present, and `Validate` requires exactly one. An `anyOf` or `oneOf`
whose members are all integers, at least one a constant, is a named integer
type with a constant per value, named by the member's title; any integer
decodes. A definition the model gives no Go type is an alias of
`json.RawMessage`.

A definition with properties and no `type` is an object, as a variant with
properties is: it gets its decoder, `Validate` and gates, and refuses a value
that is not an object, which plain JSON Schema would allow. The model refuses,
naming the definition, the shapes no Go type holds as the schema states them
([0019-PLAN-generator-hardening.md](decisions/0019-PLAN-generator-hardening.md)):
an `enum` with a value that is not a string; a type list of two types other
than `null`; a named array definition; a union variant with no title, `$ref`,
properties or null type; a `const` on a union variant that is not an object,
which no generated code would check (a `oneOf` of string consts, or of titled
integer consts, is an enum kind); a discriminator const that is not a string;
a property key a json struct tag cannot carry; a field, union wrapper field or
flattened member named `MarshalJSON`, `UnmarshalJSON` or `Validate`; a
`required` key no property declares; and a definition linked by `x-method` and
`x-side` to a method no meta file lists. It also refuses, naming the path or the
rule ([0049-MADR-remediate-the-2026-11-01-debugging-pass.md](decisions/0049-MADR-remediate-the-2026-11-01-debugging-pass.md), F-G): `not` or `unevaluatedProperties`
anywhere but a union's catch-all variant; a `const` or `enum` on an object
property; a bound under `items` or `additionalProperties`; a keyword beside
`$ref` other than `description`, `title` and `deprecated`; a definition that is
only a `$ref`; a `type` JSON Schema does not name (G5); a property whose
`anyOf` or `oneOf` has two members, neither `null` (G17); a default that
recurses through itself (G2), or that sits below a nested object or in an
inline variant, where it would not be applied (G7); skip-invalid items that
admit `null`, through a type, a union member, an `allOf`, an `enum`, or no type
at all (G14, G37); and a method that becomes one of the connections' own
methods, such as `Close`, or the outbound method another of its side, of any
binding, becomes (G26). `Roots`, written by hand on four
request types and `SessionInfo`, is left to the type checker: a property named `roots` there
does not type-check.

Every keyword the schema loader accepts has one treatment, listed in
`cmd/generate/internal/model/keywords.go`; the loader refuses any other
keyword, and one written in another letter case, which `encoding/json` would
match, at any depth of the manifest too (G31); a key repeated in one object of
a schema, meta or manifest file, which decoding would drop (G5); a definition
whose value is `null` (G32); and a meta `version` below 1 (G8). A meta file
may hold `proxyMethods`, the proxy-chain methods of schema 1.29.0 and later.
The loader reads them, the merge puts them in no side, and so nothing of them
reaches `acp` or package `unstable`: their definitions are `allOf` aliases
and a wire with both a request and a notification, which the model does not
type. A stable `meta.json` that lists one is refused
([0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md](decisions/0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md),
its amendment). The model
refuses an integer or number `format` without a Go type.
`deprecated` is an annotation: the loader refuses it when it is `null`, and the
model refuses it on a node no Go declaration is built from, anything but a
definition, a property of an object definition, or a direct `anyOf` or `oneOf`
member of a definition, and on an enum's member without a `const`. Each Go
declaration built from a marked node gets a last paragraph, "Deprecated: the
ACP schema marks <place> deprecated.", then the protocol table's note naming
the replacement when it has one: a definition's type, and for a request or
notification its interface method and its side connection's; a property's
field and nested type; a variant's field, inline type and helper, or its
constant; a flattened member's field. A note on a node the schema does not
mark is refused.
A property's `default` is checked against its schema, through references,
union members, array items and object properties: its JSON kind, an integer's
range for its format, its `enum` and its `const`, so the generated decoding of
a default, which ignores the error, cannot fail. An optional property that is
not nullable, whose default is a scalar other than its zero value, is a pointer,
so an explicit zero value is sent; one whose enumeration or `const` excludes the
zero value keeps its type, as `ElicitationSchema.type` does (G6).
A number takes the Go type of its `format`; a typed `additionalProperties`
gives a typed map; a value the model gives no Go type is `json.RawMessage`; and
an optional struct value carries no `omitempty`. A generated `UnmarshalJSON`
requires the required keys through `objectKeys`, decodes each
`x-deserialize-default-on-error` field through `orDefault`, a closed
enumeration's unknown value taking the default too, in an array or a pointer
as in a value (G24), and each
`x-deserialize-skip-invalid-items` array through `skipInvalid`, which drops a
`null` item by its raw value as well as an item that does not decode, since
`null` decodes into most Go types as no change; the model refuses such an
array whose items admit `null`
([0049-MADR-remediate-the-2026-11-01-debugging-pass.md](decisions/0049-MADR-remediate-the-2026-11-01-debugging-pass.md),
G14). `x-deserialize-default-on-null`, which schema 1.27.0 and later put on
arrays and objects, asks that `null` decode as the empty value. The model
records it (`Facts.DefaultOnNull`) and refuses it on any other node, and no
emitter reads it: `encoding/json` already decodes `null` into a nil slice or
map, and `MarshalJSON` writes a nil required one as `[]` or `{}`. The engine
case `accept-default-on-null` and the root's `TestDefaultOnNullLists` hold the
decoders to that (0054, D2). It also empties
an optional raw value that is `null` through `absentIfNull`, so it is not
sent on, and reads a patch field through `patchOf`, or `patchItems` for an
array that skips invalid items: a missing key is absent, `null` is null, a
value that decodes is that value, and one that does not is absent; a patch
field without `x-deserialize-default-on-error`, `SubagentUpdate`'s `cwd` and
`additionalDirectories`, decodes strictly through `Patch`'s own
`UnmarshalJSON`, so a malformed value fails the message (0059-PLAN-promote-stable-subagents-and-plan-operations.md, deviation 1);
`types_gen.go` emits each helper once, and `Patch[T]` with its constructors
and methods once, when a patch field exists. A null raw value is an absent
one, as ACP v1 defines it for `rawInput` and `rawOutput`; a required one, such
as `result`, keeps `null`, and so does an optional one the protocol table's
`NullRetained` names, a property whose schema says explicit null is retained
(the unstable `McpError.data`): the model refuses such a rule on a required or
non-raw property, or one whose description does not state its source, and a
model test requires every committed property that says so to be named.
`Validate` checks what the schema states: a
union has exactly one variant set, a string meets its `minLength`, an array
with `minItems` 1 holds an item (on a property of a definition, of an inline
variant or of a nested inline object, the fields `Validate` checks; anywhere
else, under `not` included, the model refuses `minItems`,
[0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md](decisions/0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md),
D2; an optional or nullable array passes nil, absent or `null`, and only a
required non-nullable one fails it, `Check.AllowNil`, D10; any other `minItems`, and `if` or `then`,
the model refuses where it builds a type;
[0059-MADR-promote-stable-subagents-and-plan-operations.md](decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md),
D4), a number
meets a bound its Go type does not enforce, and every nested value validates,
a patch's through the value it holds, and each item of a union variant that is
a named array or map (G19); an integer bound is computed exactly from the
schema's text (G4): one with a fraction is rounded inward, a `uint64` one above
the `int64` range is written as such, and one the Go type cannot reach is
refused;
and it checks the table's absolute paths, and that a closed enumeration's
field, a `KindEnum` or `KindStringConstUnion` type's, holds one of its constants
(`known`, a method of each such type; 0049, S6). Each exported `Validate` calls
an unexported `validate(how validation)` with `validation{abs: filepath.IsAbs,
closed: true}`, and passes `how` to the nested values; a file of package
`unstable` declares its own `validation`, and checks one of acp's enumerations
with `slices.Contains` over its constants, since `known` is acp's; every check returns a
`*ValidationError` naming the type, the property and the rule. The elicitation
checks in `elicitation.go` return the same type, under rules of their own in
`errors.go`, each problem joined with `errors.Join`; their messages never quote
an answer's value, and a refused default also holds the rule it breaks.

`connection.go` applies that check in both directions. Before sending, the
params of a generated type, and a handler's result, are validated as `sending`
says: `isPortableAbs`, which accepts a path absolute in POSIX or Windows form,
and closed sets checked; nothing is written on failure, and a failing result is
answered `-32603`. On receipt, `checkInbound` runs on every decoded request,
notification and response: the `WithInboundRewrite` hook, then
`validate(validation{abs: filepath.IsAbs})`, which leaves closed sets alone, so
a peer's unknown value stays readable, and the gate, then the `WithInboundValidation` hook with the validation
error and, only if it accepts that, the gate's. The generated dispatch
first refuses a method received as the other kind, a request sent without an
id or a notification sent with one, by the mark `connection.go` puts in the
handler's context, which `IsNotification` exports for `ExtensionMux`; it then
decodes the params, absent ones as `{}` (`decodeParams`), and calls
`checkInbound`; `sendRequest` calls it on a decoded result. `extensions.go` calls it on a received `_` message, with its
params as a `*json.RawMessage` and the side's `inboundGate`, the side's `gate`
when the schema has `initialize`, before the message reaches
`HandleExtensionMethod`.

A connection may also hold a result check per method, `resultChecks`, a
`func(params, result any) error` that relates an answer to the request it
answers; only an option sets one, `WithElicitationCheck` for
`elicitation/create` (0040, item 6). `checkResult`, which the generated
dispatch calls with the request's params as well as the handler's result, runs
it after `Validate` and the gate, so a refused result is answered `-32603` as
one that fails them is; `sendRequestSent` and `sendRequestCommit` run it after
`checkInbound` on a decoded response, which the caller then gets as an error.
`connection.go` names no type of the protocol for it: `elicitation.go` holds
the check.

Gates are generated and passed in, never stored: `connection.go` holds no
record. `gateMessage` in `types_gen.go` lets `initialize` through, refuses
anything else before a record with `ErrNotInitialized`, then applies
`Negotiation.Allows`, the method gates, and the message's `gates`;
`gateResult` applies only `gates`, the method having been gated when the
request was. Each side's `gate` and `resultGate` load its record and call
them: every typed wrapper but `Initialize` calls `gate` before writing and
passes `resultGate` for the response; the dispatch passes `gate` to
`checkInbound` and `resultGate` to `checkResult`; and the `initialize`
paths check the answer against the record it is about to make.
`inboundError` answers `ErrNotInitialized` and a method gate's
`*CapabilityError` `-32601`, other refusals `-32602`. `Connection`,
`SendRequest[T]` and the outbound extension methods pass no gate.

The client records `initialize` on arrival and holds what comes before it
(0030-MADR-record-initialize-on-arrival.md). The generated `Initialize` stores
an `initializeAttempt` in `initializing` before it sends, and calls
`sendRequestCommit` with a commit and the attempt's `end`. `handleResponse`,
on the reader, runs the commit for a result before it hands the answer over:
`checkInbound`, hooks and gate included, the version check, and the record's
`Store`; then `settle`, which ends the attempt, for any answer. A caller that
gives up after the reader has claimed the answer waits for the commit
(`claimedAnswer`), so its return and the record agree. The client's dispatch
and `inboundGate` pass `heldGate`, its outbound methods `gate`: `heldGate`
calls `holdUntilInitialized`, which, while an attempt is in flight, makes a
message `gate` refuses only with `ErrNotInitialized` wait for the attempt's
end, or the connection's, and judges it again. The agent's side holds nothing.

`receive` reads one line at a time through a 128 KiB `bufio.Reader`
(`readBufferSize`), up to
`WithMaxMessageSize` (32 MiB by default, the TypeScript SDK's default too;
0052-MADR-agent-tool-call-snapshot-stream-and-message-size-default.md, D6),
and classifies it: an overlong
line is discarded and answered `-32600`; a line `json.Valid` refuses,
`-32700`; JSON that is not an object, `-32600`; an object without `method`
that has `result` or `error`, or whose `id` names a call still pending, is a
response, matched to its pending call and never answered (one with neither
`result` nor `error` is logged as a malformed response); anything else is a
request (an `id` member, `null` included) or a
notification, and one that is not a valid Request object is answered
`-32600`, with its id when valid and `null` otherwise; `params` of `null` are
read as absent. A malformed line is logged by its fault, size and id, never its
content.

Each request runs on its own goroutine, its receipt kept in `inflightReceipts`
while it runs and its cancel in `inflight` by id, each request removing only
its own entry. With `WithMaxConcurrentRequests(n)`, `receive` takes a slot of
`requestSlots`, a channel of capacity `n`, for each request, and answers one it
finds no slot for `-32603` without starting it; a slot is given back when the
handler returns, before its answer is written. Notifications run one at a time from a queue, each handler's
context marked with its sequence number and its connection (0049, R3). A held request keeps its slot, and a
held notification the loop, so the queue behind it fills, until the
`initialize` in flight ends. A response is returned after the
notifications received before it are handled, unless the request was sent
under the context of a notification of the same connection's whose handler is
still running: that wait stops before it. A request sent under another
connection's notification waits as any does. A message's params are left out when they encode as `null`,
refused when they encode as neither an object nor an array, and a request
whose context has ended is not written.

What a full queue does is the overflow policy
([0044-MADR-notification-queue-back-pressure.md](decisions/0044-MADR-notification-queue-back-pressure.md)).
`queueLimit` is `WithMaxQueuedNotifications`' `n`, lowered to
`maxQueuedNotificationsLimit`, `1 << 20`, in `buildConnection`, since the
channel is allocated whole (0049, R6). `queueNotification` admits each
notification by the count, not the channel's room: while
`lastEnqueuedNotificationSeq - completedNotificationSeq`, the notifications
received and not completed, this one included, is within `admitLimit`, `n + 1`,
or `2n + 1` under `OverflowBlock`, one for the handler that runs or is next to;
past it, the notification closes (`OverflowCloseConnection`) or is dropped
(`OverflowDropNewest`). The channel's capacity is `admitLimit`'s, so an admitted
send cannot fail; its `default` panics. The channel's room depended on whether
the loop had taken the notification next to run, so the same input was
refused or not by scheduling (0049, R11). A test holds the loop through
`withBeforeDequeue`, an unexported option `processNotifications` calls before
each receive. `OverflowBlock`, the default, and also what an undefined policy
becomes in `buildConnection`, works this way:

- Its channel holds `2n + 1`.
- Before a notification takes its sequence number, `waitForRoom` waits on
  `notifyCond` while more than `n` are received and not completed, as
  `lastEnqueuedNotificationSeq - completedNotificationSeq` counts them, so the
  pause is decided by what the notification loop has finished, not by the
  channel's length.
- `processNotifications` wakes it as each handler returns, and the
  connection's end wakes it through `wakeNotificationWaits`. Woken by the end,
  the reader shuts down as at a failed read.
- `peerWaits`, under `notifyMu`, counts the waits the notification loop has on
  the reader. `exchangePrepared`, which every request takes, counts one sent
  under the running notification's context (`inRunningNotification`), and
  `sendRequestCommit` counts `initialize` until `settled` runs. `beginPeerWait`
  wakes the reader as it counts one.
- While any is counted, the reader does not pause, and reads on until the
  count passes `2n + 1`, where it closes as `OverflowCloseConnection` does.
- A pause that lasts `pauseWarnAfter`, 5 s, is logged once at `Warn`.

The byte budget sits beside the count
([0045-MADR-notification-queue-byte-budget.md](decisions/0045-MADR-notification-queue-byte-budget.md)):

- **The counters.** `queuedBytes`, under `notifyMu`, counts the line lengths of
  the messages whose handlers have not returned: notifications queued or running,
  and requests running. `notifBytes` is the notifications' share. `byteLimit` is
  `WithMaxQueuedBytes`' budget, 64 MiB by default, raised to `maxMessageSize` in
  `buildConnection`.
- **A notification.** `queueNotification` adds its size to both counters as it
  queues it. `processNotifications` subtracts it beside `completedNotificationSeq`,
  so the bytes and the count release together.
  - `overByteBudget` is true while `notifBytes > 0` and the line would take
    `queuedBytes` past the budget, or past twice it for `OverflowBlock`'s
    read-on; twice a budget above `math.MaxInt64/2` is `math.MaxInt64` (0049,
    R5).
  - `waitForRoom` waits on it as on the count. Past the wait, it sends the
    notification to the same overflow path as the count past `admitLimit`.
- **A request.** `admitRequestBytes` adds its size after the concurrency limit's
  check, or refuses it at once.
  - `releaseRequestBytes` runs in the request's `release` callback, as its
    handler returns, and broadcasts, so a paused reader re-checks.
  - Requests' bytes count toward the total, but never trigger a notification's
    policy alone, since a request's handler may wait for a response only the
    reader delivers.

Middleware and the observer sit on this path
([0046-MADR-sending-and-receiving-middleware.md](decisions/0046-MADR-sending-and-receiving-middleware.md)),
in `middleware.go` and `observer.go`. Each chain is built once, in
`buildConnection`, by `chainMiddleware`, the first registered outermost. With
nothing registered, no path changes: the receiving handler is the one given, and
each sending path checks `c.sending` for `nil` and runs its old code.

- **Receiving.** The chain replaces the handler, so `handleInbound` calls it
  where it called the handler: inside the request's slot and byte count, or on
  the notification worker. The generated dispatch, with `checkInbound` and
  `checkResult`, is wrapped in `noteInitialize`, the chain's innermost step. A
  `nil` handler under a chain becomes `notFound`, which answers as
  `handleInbound`'s `nil` branch does. On the agent's side, whose constructor
  sets `guardInitialize` to initialize's method before `start`,
  `handleInbound` gives an `initialize` request an `initializeGuard` in its
  context. `noteInitialize` notes the dispatch's answer there, encoded, and a
  chain's result that encodes otherwise, or one given without the dispatch, is
  answered `-32603` (0049, R2). A received
  request's id rides beside its receipt, in `requestReceipt`, since a request's
  `messageMark` is a zero literal that costs no allocation.
- **Sending.**
  - `sendRequestSent`, `sendRequestCommit`, `SendRequestNoResult` and
    `SendNotification` run `startCall`, `exchange`'s checks and
    `prepareRequest`, or `prepareNotification`, then `runChain`, which carries
    an `outboundCall` in the context.
  - `sendInnermost` checks the call against D10's rules and returns
    `ErrSendingMiddleware` for a broken one. Otherwise it writes, or runs
    `exchangePrepared` and the barrier, and records on the call what it met.
  - After the chain, `decodeResult` decodes and checks what the chain returned.
    For `initialize`, `commitThroughChain` refuses a replaced result, runs
    `settled` when no answer was judged, and returns `committedResult` from the
    recorded answer.
  - The cancel sender writes through `notifyDirect`, outside the chain.
- **The observer.** `observe` returns at once when none is set, and otherwise
  copies the id and calls it. `answerObserved` queues the answer, and
  `answerLoop` writes it and then reports. The sites are the faults in `receive` and `receiveLine`, `$/cancel_request`
  received (`handleCancelRequest` returns the id it named) and sent
  (`sendCancelRequests`), the three refusals, `receiveResponse` for a response
  `handleResponse` did not hand over or one without an id, and the drop and
  the overflow close. None runs under a lock.

One writer goroutine, started by `start`, writes every message, in the order
`sendMessage` hands them over through an unbuffered channel; a sender returns
when its context ends, even while a write is blocked, and a write that has
finished is reported in preference to the context. Once the connection's
context has ended, `sendMessage` writes nothing and returns `endError`:
`ErrConnectionClosed` when this side closed it, through `Close` or an
overflow's close (`closeWith`), and otherwise `ErrPeerDisconnected` wrapping how
the reader ended. `Close` runs once: it marks the connection closed, ends its
context with `ErrConnectionClosed`, and closes the reader and the writer that
implement `io.Closer`. A `*RequestError` the connection makes for a local
failure keeps that failure as its cause, which `Unwrap` returns; one a peer
answered has none.

The reader writes nothing itself
([0049-MADR-remediate-the-2026-11-01-debugging-pass.md](decisions/0049-MADR-remediate-the-2026-11-01-debugging-pass.md),
R1). Its answers to faults and refusals go, through `answerObserved`, to
`answers`, under `answersMu`, and `answerLoop`, a goroutine `start` starts,
writes each in order through `sendMessage`, pops it, and reports it. So a
reader never waits on a peer that is waiting to write to it, as two peers that
refuse each other's requests would. The queue holds `maxPendingAnswers`, 1,024,
the one being written included; one more closes the connection with
`errUnreadAnswers`, which `EndedCleanly` reads as unclean. Each queued answer
counts in `inboundRequests`, so the end of input waits for it as for a request.
When the connection ends, `answerLoop` reports what is left unwritten and sets
`answersEnded`, after which the reader reports a fault itself. The `nil`
handler's answer is written on the request's goroutine, not the reader's, and
stays a direct write.

A request handler's context is a child of `handlersCtx`, itself a child of the
connection's context, so `Close` ends it. `Shutdown` ends `handlersCtx` alone,
with `ErrShutdown`, and the notification handlers' context too, while the
connection's own context, and so its writes, stays live. It first sets
`shuttingDown` under `mu`, where `receiveLine` registers each request's receipt
in `inflightReceipts`: a request received after it is refused there and
answered `-32603`. The cleanup that removes a receipt once its answer is
written calls `signalIdle`, which closes `idle` when none is left; `Shutdown`
waits for `idle`, the connection's end or its context, and closes through
`closeWith(ErrShutdown)`. It starts no goroutine and uses no wait group: a
`Wait` on `inboundRequests` would race its `Add`, which takes no lock
([0042-MADR-in-process-agent-runner.md](decisions/0042-MADR-in-process-agent-runner.md),
item 2).

At a clean end of input (`io.EOF`), `receive` drains before it shuts down: it
closes `inputDone`, so a request waiting in `waitForResponse` returns at once
unless its answer was read first, and `sendRequestSent` and
`SendRequestNoResult` refuse a new request without writing it; then it waits for
the requests already received, which `inboundRequests` counts until their
answers are written, at most `notificationQueueDrainTimeout` or until `Close`.
Only then does `shutdownReceive` end the connection's context, which cancels
the handlers still running. A read that fails otherwise shuts down at once
(0019-PLAN-issue-fixes.md, B23).

The first of `closeWith` and `shutdownReceive` records why the connection
ended, in `endErr`, before it ends the context; `Err` returns that record once
the context has ended, and a later end leaves it as it was. Every goroutine the
connection starts, its handlers' included, starts through the `Go` of its
`goroutines` wait group, and `Wait` waits for the context's end and then for that
group. The `context.AfterFunc` callbacks are not counted: one on a caller's
context can start after the count has reached zero
(0026-MADR-connection-end-cause-and-wait.md). `goIfLive` starts a goroutine
from one the group does not count, such as an agent's tool worker writing to
a `ToolCallStream`: `writeLoop`, counted from `start`, marks the end under
`liveMu` as its first deferred step, and `goIfLive` adds under the same lock
only while the end is unmarked, so it adds while `writeLoop` is still counted
(0052, D2; `TestWriteLoopEndsLiveFirst` pins the defer).

Checks that guard this:

- `TestGeneratedFilesUpToDate` in `cmd/generate` fails when the committed
  `*_gen.go` files differ from the generator's output, and
  `TestCheckAcceptsRepository` when that output does not type-check with the
  hand-written files. The tests of `internal/output` cover the check and the
  staged write.
- `TestProtocolTableAppliesToCommittedSchema` in `internal/model` fails when a
  rule of the protocol table no longer applies to the committed schema.
- `TestKeywordRegistryMatchesLoader` and `TestCommittedSchemaKeywordsRegistered`
  in `internal/model` fail when a keyword has no treatment.
  `fidelity_test.go` covers the types, decoding, and validation it describes.
- `raw_value_test.go` guards raw values: an absent or `null` optional one
  decodes to empty and is not sent, under both builds of `encoding/json`.
- `paths_test.go` covers the absolute-path rule: sending, receiving, a
  handler's result, the two hooks and their order, and `Roots`; the engine
  case `accept-absolute-paths` covers the generated checks.
- `connection_overflow_block_test.go` covers `OverflowBlock`, each test in a
  `synctest` bubble:
  - the pause at the queue's limit, and the default it is;
  - a response behind a paused queue, returned as with room for all;
  - a notification handler's own request, and the `initialize` hold, read past
    the limit;
  - the read-on limit's close;
  - `Close` and `Shutdown` ending a paused reader, one with a handler that
    ignores its context, which is why that test is not parallel;
  - an agent slowed at `SessionUpdate`, whose turn `session/cancel` still ends;
  - the `Warn` after 5 s.

  `connection_queue_bytes_test.go` covers the byte budget the same way. Its lines
  are sized exactly, so only the bytes decide:
  - the pause and the read-on limit;
  - the close and drop policies at the budget;
  - the raise to the message size, and a single line of that size;
  - a request refused past the budget;
  - the default;
  - a request's bytes never pausing the reader while its handler waits for the
    peer.

  `connection_overflow_policy_test.go` covers the close and drop policies, each
  named. `connection_overflow_boundary_test.go` covers the limit at its
  boundary, the loop held by `withBeforeDequeue` with the notification next to
  run not taken: each policy at the limit and one past it, and the
  `initialize` hold at and past `2n + 1` (0049, R11).
- `connection_middleware_test.go` covers the receiving chain:
  - its order, its construction, and a `nil` handler under it;
  - a short-circuit, raw params and the checked result;
  - the slot and bytes it holds, received ids, and the barrier.

  `connection_sending_middleware_test.go` covers the sending chain:
  - every sending path, `Initialize` included, its order and its results;
  - the cancel left out, and each rule of D10;
  - `initialize` refused before `next`, and its record;
  - the barrier, sent ids, and `Prompt`'s `sent`.

  `connection_observer_test.go` covers each kind at each of its sites, no lock
  held, the chains and the observer seeing each message once, and nothing
  copied without an observer.
- `connection_close_test.go` covers a send that returns on its context, `Close`,
  a send after either end, and the overflow close; `errors_test.go` the
  causes of local errors; `conn_aware_test.go` the hand-off before reading,
  on both sides; and `connection_cancel_test.go` the request limit.
- `cancel_test.go` covers prompt turns and permission requests on cancel
  and on `session/close`, cancels ordered across two prompts, and the bound
  on kept cancels,
  `jsonrpc_test.go` the answers to malformed input, the size limit and the
  reader's buffer,
  `negotiation_test.go` the record and the version, `initialize_test.go` the
  record on arrival, the hooks on the reader, and the hold, with the queue and
  the slots it keeps, and `gates_test.go`
  every method and value gate both ways, the undeclared elicitation mode,
  `gates_surface_test.go` the boolean set request, the advertised auth method,
  its refusal's text and an unknown entry's id, the undeclared prompt block and
  the unstable capabilities, `auth_method_ids_test.go` that
  `AuthenticateMethodIDs` is the gate's list,
  extension messages through the hooks and the gate, the hook's order, the
  raw paths, and `initialize`'s own check; `system_prompt_test.go` the client
  system prompt's four rules and its empty content, each both ways, the
  validation hook that accepts one, and `AllowsValue`; `default_on_null_test.go`
  each property marked `x-deserialize-default-on-null`; the engine cases
  `accept-prompt-cancellation`, `accept-permission-cancellation`,
  `accept-initialize-negotiation`, `accept-capability-gates`,
  `accept-gates-unreachable`, `accept-advertised-auth-ids`,
  `accept-capability-undeclared-variant`, `accept-capability-present`,
  `accept-capability-value`, `accept-capability-undeclared-value`,
  `accept-capability-only-variants`, `accept-non-empty-array`,
  `accept-default-on-null` and `accept-session-close-cancels`
  cover the generated code, and
  `accept-description-comment-markers` the generator's comments.
- `TestEngineCases` in `cmd/generate` runs the generator on each synthetic case
  in `testdata/engine/`: a case with `want.err` must be refused with those
  lines, one with `want.api` must give that exported API, and the deprecation
  notices of its `want.deprecated`, or none when it has none. A case runs with
  ACP's protocol table, or, with `protocol.json`, a copy of it whose named fields
  that file replaces, for a rule ACP's table does not hold. `TestEngineBehaviour`
  compiles each case's output with its `behaviour_test.go` and runs it.
  `internal/enginetest` reads the cases and lists an API and its notices.
- The conformance test at the root, `conformance_test.go` over
  `schema_gen_test.go`, builds instances of every definition from the schema
  files (`instances_test.go`) and requires each generated type to decode,
  validate, and send them back, to refuse what the schema refuses, and each
  method to reach its peer and bring back its result or error.
- `FuzzRoundTrip` and `FuzzCanonicalIDKey` at the root and `FuzzBuild` in
  `cmd/generate` run their seeds in every `go test`; `make fuzz` fuzzes them
  and `FuzzExportedName` for
  `FUZZTIME`. A crasher is kept under the package's `testdata/fuzz/` as a seed.
- `make mutation-engine` and `make mutation-generated` run
  `cmd/generate/internal/mutate`: one operator changed at a time, compiled
  through `go test -overlay`, reported and never gating. The engine run skips
  `TestGeneratedFilesUpToDate`. `make mutation-engine` passes `-dir .`, that
  skip as `-skip`, and the generator's `internal/load`, `internal/model`,
  `internal/emit` and `internal/output` files as `-files`;
  `make mutation-generated` passes `-dir ../..`, `-pkgs .` and the four
  generated files `types_gen.go`, `agent_gen.go`, `client_gen.go` and
  `helpers_gen.go` as `-files`. The tool, run in `cmd/generate` as
  `go run ./internal/mutate`, takes these flags. `-dir DIR` is the module whose
  tests run, `.` by default. `-files GLOBS` is the comma-separated globs
  of the files to mutate, by default every non-test `.go` file of `-pkgs`,
  relative to `-dir`. `-pkgs PATTERN` is the packages tested, `./...` by default.
  `-skip REGEXP` is what `go test -skip` takes, the tests not run against the
  mutants, none by default. `-only SITES` is comma-separated `file:line:col`
  sites as a report lists them, which run in place of a sample, every site by
  default. `-n COUNT` is how many mutants to run, sampled with the seed, and
  the default, `0`, runs every one. `-j COUNT` is how many mutants run at once,
  each through its own overlay, 1 by default. `-seed N` is the sample's seed, 1
  by default. `-timeout D` is `go test`'s timeout for each mutant, `3m` by
  default. `-o FILE` is where the JSON report is written, by default a new file
  in the temporary directory.
- `json_parity_test.go` compares encodings with the goldens in
  `testdata/json_golden/`. `json_v1_pin_test.go` pins HTML escaping and sorted map
  keys. `generated_output_test.go` covers the encoding rules above, and
  `union_wire_test.go` the union decoding rules.
- `deprecation_test.go` requires each deprecation notice in the root's
  hand-written files in the form staticcheck honours, a paragraph of its own
  starting "Deprecated: "; gocritic's `deprecatedComment` reports most other
  forms too, but not a notice in the middle of a line.
- `leak_test.go`'s `TestMain` fails the root package's run when the tests leave a
  goroutine leaked, by the standard `goroutineleak` profile, such as a
  connection's that no test closed.
- `connection_end_test.go` covers `Err` for each end and after a late `Close`,
  `Wait` with a reader `Close` cannot close and with a handler that ignores its
  context, and both on the side connections; its `TestGoStatementsCounted` fails
  on a `go` statement in the root package's non-test files, and its
  `TestGoIfLiveAfterEnd`, `TestWriteLoopEndsLiveFirst` and
  `TestGoIfLiveDuringEnd` cover `goIfLive`.
- `toolstream_test.go` covers `ToolCallStream`: a client's `ToolCallTimeline`
  rebuilding the stream's state, scripted and fuzzed; a command's output as its
  writer; coalescing under back-pressure; the interval and the idle sender,
  under `testing/synctest`; `Finish` after `session/cancel` and under a
  deadline; the owned fields; the bound; concurrent writers; the end of the
  connection; and the turn's streams written before the answer, per turn, with
  a `session/cancel` handled while they wait.
- The elicitation tests cover `elicitation.go`: `elicitation_fields_test.go` the
  field order against what `MarshalJSON` writes; `elicitation_schema_test.go`
  each defect `CheckSchema` reports and the `email` rule;
  `elicitation_check_test.go` the answers of `testdata/elicitation/check/`,
  decoded as the wire decodes them; `elicitation_wire_test.go` and
  `elicitation_option_test.go` a form over a pair, with and without
  `WithElicitationCheck`; and `elicitation_url_test.go` `ParseElicitationURL`.
  `TestRootDoesNotImportNet` fails when package `acp` reaches package `net`
  through any import.
- `make pre-add-check` runs `scripts/go-precheck.sh`: gofmt on the named `.go`
  files, then golangci-lint for the host and for `GOOS=windows`, vet, tests with
  `-race -shuffle=on`, `go mod tidy -diff`, and govulncheck, for both modules
  whole, whatever files are named. The tests run uncached: `cmd/generate`'s read
  the root's files, and `TestExamplePair` builds the examples in a subprocess,
  and go test's cache sees neither. Only when every named file is docs-safe, as
  `scripts/check_ci_filters.py --docs-safe` reads CI's list, does no Go check run
  ([0047-MADR-pre-add-check-full-coverage.md](decisions/0047-MADR-pre-add-check-full-coverage.md)).
  `make test` runs both modules uncached too. golangci-lint covers the generated files too,
  except for `goconst`, `gocognit` and `gocyclo`, which `.golangci.yml` excludes
  for `_gen.go` files with the reason. `make check-records` and `make markdownlint`
  check the docs, each reading what git tracks or would, not what `.gitignore`
  ignores, and `check-records` the links of `RELEASING.md`, `CHANGELOG.md`,
  `tools/README.md` and `AGENTS.md` too (0049-PLAN-tooling-fixes.md, phase 2), and `make disclosure-check` the tracked text for a real
  user-home path. GitHub Actions runs `.github/workflows/ci.yml`, which also runs
  the root tests with `GOEXPERIMENT=nojsonv2` on Linux, and both modules' tests
  with `-race` on the Linux and Windows jobs.
- CI ignores a change to the docs-safe paths alone: `docs/**`, `AGENTS.md`,
  `RELEASING.md`, `CHANGELOG.md`, `tools/README.md` and the agent-rule files
  under `.claude/`, `.codex/`, `.grok/`, `.kilo/` and `.opencode/`. Those paths, and the workflow
  itself, run `.github/workflows/docs.yml`, which runs the same three targets
  as CI's documentation step. A mixed change runs both; a `v*` tag and the
  schedule run CI. The root `README.md` is not docs-safe, since `docs_test.go`
  reads it. `scripts/check_ci_filters.py`, in `make check-tools`, reads both
  workflows with a YAML reader of its own, for the subset they use, and fails
  when their paths, gates, checkout pin or permissions disagree, or when CI
  ignores a Markdown file that Go code names
  (0037-MADR-align-docs-ci-and-disclosure-gates.md).
- `make api` and CI's "API compatibility" step run `scripts/check_api.py`:
  `apidiff`, pinned there, compares the working tree's root package,
  `agentproc`, `acptest` and `clienthost` with the newest `v1` tag's, a package missing from the tag
  against an empty one, taken with `git archive`, or with `BASE`. An incompatible
  change, such as a removed declaration or a method added to an interface,
  fails; the compatible ones are listed, unless `scripts/api_breaks.json`, the
  recorded break list, holds an entry for the base: then the gate passes only
  when the incompatible lines are exactly the entry's, and fails on one more or
  on one listed that does not occur; against any other base an entry does
  nothing ([0059-MADR-promote-stable-subagents-and-plan-operations.md](decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md), D11). `apidiff` exits 0 either way, so the
  script reads its report. It needs the tags, so CI's Linux job at the newest
  Go fetches every commit and tag. `unstable` and `remote` are reported
  packages: their incompatible changes are listed under a heading of their own
  and do not fail, and their compatible ones are counted with the rest
  (0039-PLAN-five-adopter-additions-on-schema-1-25-0.md, 2e).

The Makefile's other targets, each with what it runs and whether CI runs it:

- `make all` runs `make help`, which prints each target that has a `##`
  comment, with that text. CI runs neither.
- `make vet` runs `go vet ./...` in the root module and in `cmd/generate`.
  CI runs those two commands itself, in its "vet, gofmt, tidy, lint" step, on
  Linux but not at the floor Go, and not through `make`.
- `make lint` runs golangci-lint, at `GOLANGCI_LINT`, with `.golangci.yml`
  over both modules, for the host's `GOOS` and for `windows`, and stops with the
  install command when the binary is missing. CI runs it, on Linux but not at
  the floor Go, with `GOLANGCI_LINT` set to the golangci-lint v2.15.0 it
  installs.
- `make tidy` runs `go mod tidy` in both modules, which rewrites `go.mod` and
  `go.sum`. CI and `make pre-add-check` run `go mod tidy -diff`, which writes
  nothing, and not this.
- `make vuln` runs govulncheck over both modules, at the version pinned in
  `.github/workflows/ci.yml`, which it reads from there and refuses to run
  without. It runs govulncheck with `go run`, so it needs that version in the
  module cache or the network. CI runs govulncheck on Linux at that version
  itself, and not through `make`.
- `make bench` runs the root package's benchmarks six times, with allocations,
  and reports; it never gates, and CI does not run it.

The Makefile's variables, and who reads each:

- `GOLANGCI_LINT` is the golangci-lint binary. `make lint`,
  `scripts/go-precheck.sh`, which `make pre-add-check` runs, and
  `tools/platforms.py` read it, and each defaults to `golangci-lint` in
  `$(go env GOPATH)/bin`.
- `MUTANTS`, `SEED` and `JOBS` are read by the two mutation targets, which pass
  them to the tool as `-n`, `-seed` and `-j`: `MUTANTS` is how many mutants to
  sample, and empty, the default, runs every one; `SEED` is the sample's seed,
  1 by default; `JOBS` is how many run at once, 1 by default.
- `GIT_BASH` is read on Windows only. It is the bash that `make` uses as its
  shell, and its directory goes first on `PATH`; it defaults to
  `C:/PROGRA~1/Git/usr/bin/bash.exe`. Other hosts use `/bin/bash`.

The scripts' flags, which `make` and CI do not pass:

- `scripts/check_records.py` takes `--check`, which validates the numbered
  records, their names, structure and relative links; `--check-all`, which is
  `--check` plus the links of the unnumbered docs, and is what
  `make check-records` runs; and `--next`, which prints the next record number.
  With none of the three it prints its usage and exits 2.
- `scripts/check_ci_filters.py` and `scripts/check_disclosure.py` take
  `--root DIR`, the repository whose workflows, or whose tracked files, they
  read; each defaults to the repository that holds the script.
- `scripts/push_guard.py` takes `--guard FILE`, the global pre-push guard it
  runs, by default `github-disclosure.py` in the `.global-git-hooks` directory
  of the user's home; it exits 1 when that file is missing.

The schema stamp lives in `schema/version`, and `make version` copies it to
`version`, which `make release` compares with it. The Makefile reads it with
`$(file)`, which GNU make before 4.2 lacks, so the targets that read it take
`schema-version-set` as an order-only prerequisite, which stops them when the
stamp reads as empty (0049-PLAN-tooling-fixes.md, phase 4). The `go` line lives in `go.mod` and
`cmd/generate/go.mod`.

## The unstable boundary

[0039-MADR-five-adopter-additions-on-schema-1-25-0.md](decisions/0039-MADR-five-adopter-additions-on-schema-1-25-0.md),
item 1, keeps package `acp` on its `v1` promise while the unstable schema moves.

- **The merge and its provenance.** Without a manifest, `load.MergeStableAndUnstable`
  works in three ways:
  - it replaces a stable definition that a stable method reaches with its unstable version;
  - it adds a definition only the unstable schema has under its own name;
  - it copies an unstable-only method's subgraph under the `Unstable` prefix.

  `Provenance` names what came from the unstable schema: the definitions, the
  wires, each definition's origin, and, in `Changes`, the properties and union
  entries each replaced definition gains or changes. An entry is matched to
  the stable one by `UnionEntryKey`. The model's `Field.Unstable` and
  `Variant.Unstable` come from it.
- **The manifest.** `schema/unstable-v1.json` is the unstable-origin API `acp`
  exports, frozen once, from schema `1.25.0`, by
  `go run ./cmd/generate -write-unstable-manifest`. That command refuses an existing
  manifest, and refuses unless the manifest reproduces the merge. A pin move may narrow
  it, never widen it, through `go run ./cmd/generate -promote-stable`
  (`load.PromoteStable`; [0059-MADR-promote-stable-subagents-and-plan-operations.md](decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md), D2): a kept definition the stable schema
  now defines is dropped, so `acp` builds it from the stable schema exactly, and what of
  its frozen shape the stable one lacks goes with it, named on standard error; a changed
  property or frozen entry the stable schema now defines the same way is dropped; a kept
  definition only a dropped part reached, as `PlanFile` was, is dropped and named; a
  fragment nothing names is removed; an item the stable schema defines another way is
  refused. At `1.35.0` it promoted the subagent, session-message, state and plan
  definitions and removed the `SessionUpdate` change. The manifest holds:
  - the methods;
  - the name `acp` gives each kept definition;
  - for each replaced definition, the properties and the union order to apply;
  - the fragments, as a `$defs` under `schema.unstable.json`'s keys.

  When the manifest is present, `load.MergeManifest` builds `acp` from the stable files and the
  manifest alone. A union keeps the frozen entry order, then the entries the stable schema
  adds. A change whose property or entry the stable schema has since defined
  with another type or shape, annotations and defaults aside, is refused (G3). Each definition built from the manifest names it as its origin, so the
  root conformance tests read the frozen fragments, laid over
  `schema.json`'s (`instances_test.go`). `TestUnstableManifestComplete`
  requires the model and the manifest to name each other, and, while
  `schema/version` is the one the manifest was frozen from, the manifest to be
  what that schema's merge gives.
- **The deprecation source.** Every declaration built from the manifest carries the notice "Deprecated:
  this declaration comes from the unstable ACP schema; it stays under v1 for
  compatibility only (…)". That covers:
  - the types, inline types, constants and constructors;
  - the fields and variants the manifest adds to a stable type;
  - the frozen methods' interface methods, constants and outbound methods;
  - an interface every method of which is frozen.

  The mark is `model.Deprecation.Frozen`. It is applied after the schema's
  marks, which it never replaces.
- **Package `unstable`.** `load.NewUnstable` compares the live unstable files
  with the manifest. What they add goes to `unstable/unstable_gen.go`:
  - a new definition, under its schema key, with its constructors;
  - a new method's types and constant;
  - a new variant of a stable union, as its inline type and a
    `Decode<Union><Variant>` that decodes the `Unknown` `acp` keeps for it.

  A new field of a stable type is emitted nowhere. An enum's entry is matched by
  its `const`, so a reworded value is no new entry, and a value the live
  unstable schema adds to a stable enum, which package `unstable` cannot hold as
  a variant, is refused (G15). The package's model is
  `acp`'s with the additions, so a name that collides with `acp`'s is refused.
  Its file refers to `acp` through the root's import path, which `main.go` takes
  from the `go.mod` above `-out`, with `acp` when there is none. It uses `acp`'s
  exported API only:
  - a failed check is an `*acp.ValidationError` without the message only `acp` sets;
  - an `acp` value is checked with its `Validate`;
  - an `acp` variant is decoded with `json.Unmarshal`.

  `output.Check` type-checks the root, then `unstable` through an importer that serves the root
  just checked, and `unstable`'s hand-written files even when nothing renders into it.
  `output.Write` writes each package's directory, and removes a stale generated file a package
  directory holds: a `*_gen.go` or `*_gen_test.go` the run did not render whose first line is
  the generated header. The generator names each file it removes. A file with such a name and
  another first line is hand-written, and kept. At `1.25.0`, the pin the manifest was frozen
  from, `unstable/` held only `doc.go`. Since the pin moved to `1.31.0`
  ([0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md](decisions/0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md))
  it also holds `unstable_gen.go`, and at `1.35.0`
  ([0059-MADR-promote-stable-subagents-and-plan-operations.md](decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md)):
  - the method-name constants and types of `auth/status`, `auth/status_update`, `session/archive`,
    `session/unarchive`, `session/options`, `session/set_title` and `session/status`;
  - the definitions they reach, the session cursors and the prompt suggestions among them;
  - `promoted.go`, hand-written: `SessionReference` and `ToolCallContentSession`, which
    `acp` declares since `1.35.0`, as deprecated aliases, and `DecodeToolCallContentSession`.

  A value the live unstable schema adds to a stable open enumeration, such as
  `SessionConfigOptionCategory`'s `speed`, is skipped and named on standard error
  (`emit.SkipOpenEnumValues`, D10); one added to any other stable type is refused (G15).

  The proxy-chain methods are not among them. The file imports the root beside the standard
  library, so the emitter writes imports as goimports formats them: the standard library's, a
  blank line, then the others (`importDecl`, and `layout.genDecl` and `layout.spec` for the
  blank line and a named import's position).

## The agent process helper

`agentproc` (0027-MADR-agent-process-helper.md) wraps an `*exec.Cmd` the
caller configures, or, through `InProcess`, a serve function run in this
process (0042-MADR-in-process-agent-runner.md, item 1). `Process` holds either
behind the unexported `agent` interface of the five operations its steps and
its watcher use: `closeInput`, `terminate`, `kill`, `exited` and `reap`.
`childAgent` holds a child's `Cmd`, `sharedClose` input and tree, and
`inProcessAgent` a serve function's goroutine and pipe ends. `Command.Start` refuses a `Cmd` already started or whose
`Stdin` or `Stdout` is set, then gives the agent two `os.Pipe`s it owns: with
`StdoutPipe`, `Cmd.Wait` would close the connection's reader once the agent
exits, before its last output is read. A zero `WaitDelay` becomes half the
grace, so a `Stderr` writer that a process the agent started still holds
neither keeps `Wait` waiting nor makes `Close` escalate before the agent's exit
is seen.

The agent's tree is a `proctree.Tree` (see "The process tree" below), which
`clienthost` uses too (0041-MADR-close-the-gaps-the-consumers-wait-on.md,
question 1; 0064-MADR-export-the-process-tree-and-supervisor.md).
`agentproc/tree.go`'s `prepare` calls `proctree.Prepare` and then
`SetDeathSignal`, and gives the two refusals, `ErrPgidSet` and
`ErrSuspended`, `agentproc`'s own texts; `watchTree`, which `Start` calls once
the agent has started, is `proctree.Watch` with `WithBreakaway`, so the
agent's Windows job still allows breakaway
(0030-MADR-record-initialize-on-arrival.md, the Windows amendment).
`reportError` turns the tree's `Report` into the agent's error: the reap's,
or, when a process of the agent's survived SIGKILL and the reap went on off
the call, one worded as `os.ProcessState` words the agent's own status, which
is not an `*exec.ExitError`, or one saying the status is unknown. `agentproc`
builds `golang.org/x/sys` for Windows alone, its `windows` package;
`clienthost` builds its `unix` package too, on Unix, for the names of signals.

`run` starts the agent and waits for it on one goroutine, locked to its OS
thread until the agent has exited: Linux sends a `Pdeathsig` when the thread
that started the child ends, which may be long before the process does
(0029-MADR-unix-client-death-pdeathsig.md), and once the agent has exited the
signal has nothing left to act on, so the thread is not held for the reap.
Two goroutines tie the process to the connection. The watcher, which `run`
becomes once `Start` has connected, waits on the tree's `Exit`, marks the
agent exited under the lock, after which nothing is signalled, and then
`reap` ends what is left of the tree and reaps the agent through `End(0)`,
the group's SIGTERM, SIGCONT and SIGKILL before the reap; the watcher
records the result, closes `Done`, gives the connection up to the grace to read to the
end of the agent's output, and closes it. The monitor stops the agent when the
connection ends first. `Close` runs, once, its steps: close the agent's input,
which the connection shares through `sharedClose`, so the two closes never
collide; wait up to the grace; on Unix SIGTERM and the grace again; kill.
`Close` does not close the connection: the watcher does, once it has read to
the end of the agent's output or the grace from the exit has passed, so that
the agent's last output is not lost
([0041-MADR-close-the-gaps-the-consumers-wait-on.md](decisions/0041-MADR-close-the-gaps-the-consumers-wait-on.md),
item 1). `Kill` closes `hurry`, through `hurryUp`, and runs the same steps: a
closed `hurry` ends each wait at once, the watcher's included, and skips
SIGTERM, so a `Close` in progress kills too. `Wait` waits for both goroutines
and the connection, drains the taps, and returns `agentError`, the same error
on every call: the agent's error, `reap`'s for a child and `Serve`'s in
process, with `ErrTerminated` or `ErrKilled` joined before it by
the step that ended the agent, unless it wraps that sentinel already, as an
in-process `Serve` that returns its context's cause does; and the stderr tail
under `JoinStderrTail`. `agentError` reads only what was recorded under the
lock before the watcher closed `Done`, the step's sentinel and the agent's
wait, so it is final from then on. The watcher records,
under the same lock and before it ends the tree, whether the connection was
still open at the exit, which `ExitedFirst` reports once `Wait` has returned;
`WaitContext` is `Wait` bounded by a context, through one goroutine shared by
its calls, which `waitDone` starts (0041, items 6 and 7).

`Wait`'s wait on the connection has no bound, since `Connection.Wait` waits
for every handler, and a handler that ignores its context holds it.
`CloseContext` and `KillContext` bound it without changing `Wait`
(0042-MADR-in-process-agent-runner.md, the amendment of 2026-10-30, X1).
`CloseContext` registers `context.AfterFunc(ctx, hurryUp)` for Close's steps
alone, so a context that ends during them cuts them short as `Kill` does, and
one that ends after them changes nothing in the process; `KillContext` calls
`hurryUp` first. Each then waits, in `waitBounded`, on `waitDone`'s channel or
the context, `Wait`'s return winning when both are ready (`endedFirst`). At
the context's end it joins `context.Cause(ctx)`, `ErrHandlersRunning` when
`Wait` is between `connWaitBegan` and `connWaitEnded`, two `atomic.Bool`s set
once around its `conn.Wait`, and `agentError` under the lock. A context that
ends before that span, while the connection reads to the end of the agent's
output, or after it, while the taps drain, joins no sentinel: the grace bounds
each of those already.

The taps are in `tap.go` (0030-MADR-record-initialize-on-arrival.md, the
amendment for issue #10). `streams` hands the connection, for an output tap, a
`tapReader` over the output pipe, and for an input tap, a `tapWriter` over the
shared input, which offer each read's or write's bytes to the tap's queue, and
starts the tap's goroutine. That goroutine
writes the queue to the caller's writer, ignoring its error. A copy that would
take the queue past `tapQueueBytes`, 32 MiB, detaches the tap, so what it
received is a prefix, and counts what it does not receive. `Wait` runs
`drainTaps` once: it ends each tap's stream and waits, up to the grace from one
timer, for its queue to be written, then abandons a tap still writing. With no
tap set, the connection gets the pipe and the input themselves, and no
goroutine starts. `Command`'s and `InProcess`'s unexported `readHook`, which
only the package's tests set, runs before each read of the output tap's reader, to hold the
connection behind the agent. `LineTap` (`linetap.go`) is a tap writer that
calls a function with each line, a copy without its newline, and holds a line
not yet ended (0041, item 5), under a mutex that `Close`, from another
goroutine, takes too and that is never held while the function runs. The tap reader and writer take any
`io.ReadCloser` and `io.WriteCloser`, so an in-process agent's pipes have taps
too.

`InProcess` (`inprocess.go`) makes two `io.Pipe`s and `Serve`'s context, from
`context.Background()`, and runs `Serve` on a goroutine outside `goroutines`,
so that `Wait` never waits for an abandoned one; the watcher and the monitor
run as for a child. `inProcessAgent`'s `closeInput` closes the client's end of
the agent's input; `terminate` cancels the context with `ErrTerminated`; `kill`
cancels it with `ErrKilled`, closes the agent's two pipe ends, and starts the
abandonment's grace; `awaitEnd` records `Serve`'s error, or `ErrAbandoned`
once that grace passes after the kill, or at once when `Process.Abandon` has
closed `abandonNow`, the channel the `Process` and its `inProcessAgent` share,
unless `Serve` has already returned, which a second, non-blocking read of
`returned` settles, since a `select` picks among ready cases at random; before
the kill, `abandonNow` ends nothing. `Abandon` also runs `hurryUp`, so `Close`'s
steps wait no more, as under `Kill`; `hurryUp` never closes `abandonNow`, so
`Kill` keeps the abandonment's grace (0067-MADR-abandon-an-in-process-agent-on-demand.md).
`awaitEnd` then closes `ended`, the agent's exit. `reap` closes the agent's
output, so the client reads its end as at a child's exit, and its input, so
that a write of the client's fails rather than waits, ends `Serve`'s context
with `context.Canceled`, and returns the error `awaitEnd` recorded.

`stderr.go`'s `tailWriter`, which `Start` sets as `Cmd.Stderr` when
`Command.StderrTail` or `StderrTailLines` is set, keeps the end of the agent's
standard error under its two caps and forwards every byte to the caller's
writer; `Wait` joins a `StderrError` holding it under `JoinStderrTail` (0042,
item 3). `transcript.go`'s `Transcript` writes two `lineTap`s' frames, one
record a line, under a mutex (0042, item 4). `Close` sets `closed` under it, so
a record in progress finishes first and none is written after
(0049-PLAN-subpackage-fixes.md, phase 3).

Checks that guard it:

- `agentproc`'s tests run the test binary itself as the agent, in a mode an
  environment variable names (`child_test.go`): `TestStartRefuses`,
  `TestNoLostOutput`, `TestCloseLadder`, `TestStderrHeldByDescendant`,
  `TestCloseIdempotent`, `TestDefaultGrace`, `TestCallersCommandKept`,
  `TestDescendantsEnded`, `TestConnectionEndStopsAgent`, `TestKill`, `TestKillCutsCloseShort`,
  `TestKillAfterExit`, and the taps' `TestOutputTapVerbatim`, `TestInputTapSeesWrites`,
  `TestTapErrorIgnored`, `TestTapsUnset`, `TestBlockedTapDetached`, `TestDetachedTapIsPrefix`,
  `TestCloseReadsTheAgentsLastOutput` and `TestTapDrainBoundedByGrace`, `LineTap`'s `TestLineTapFrames`,
  `TestLineTapCopies`, `TestLineTapHoldsUnended`, `TestLineTapNilFn` and `TestLineTapAsOutputTap`, and
  `TestExitedFirst` and `TestProcessWaitContext`, `InProcess`'s thirteen in `inprocess_test.go`,
  `TestInProcessDetachedTapIsPrefix`, under 5 s, and `TestInProcessServeAgentStep2`, under `slack`. The tests that need an
  agent's exit, or a `Serve`'s return, seen within the first wait a grace bounds run under `exitGrace`, `slack` (3 s), and
  the five bounds that are not a grace are `burstWait` (35 s), `tapErrorWait` (39 s), `tappedFramesGrace` (28 s),
  `lastOutputGrace` (42 s) and `releasedWait` (35 s), as 0057-MADR-agentproc-test-graces-on-a-loaded-runner.md records;
  `TestBlockedTapDetached`, `TestDetachedTapIsPrefix`, `TestInProcessDetachedTapIsPrefix` and `TestTapDrainBoundedByGrace`,
  which read 24 to 56 MiB through the connection under `-race`, take `bulkLock` in turn, so that no two read their megabytes at
  once and each one's `readyWait` of 30 s waits for its own; `TestBlockedTapDetached` and `TestTapDrainBoundedByGrace` release it
  once their agent is ready, and the two 56 MiB tests hold it until their `Close` has returned, so that no other of the four reads
  beside `Close`'s first step, which reads the agent's last 8 MiB under a grace of 5 s (with the lock released at "ready", 4 of
  100 module rounds on the Linux host ended that step at 5 s with the agent's exit unseen), as the same record's amendments after
  the report on them and after the longer series on that step record; the rest keep `testGrace` (300 ms) or the grace their comment states, and `TestWaitErrorSaysTheCauseOnce`, which
  requires `Wait`'s error to say its cause once, among them, the stderr tail's seven in
  `stderr_test.go`, the transcript's four
  in `transcript_test.go`, `TestTranscriptCloseAfterAbandon` among them, and the bounded close's seven in `closecontext_test.go`:
  `TestCloseContextBoundsHandlers`, in process and for a child, `TestCloseContextJoinsTheAgentsError`,
  `TestCloseContextWaitsForHandlers`, `TestCloseContextHurriesTheSteps`, `TestCloseContextCause`,
  `TestCloseContextNotHandlers` and `TestCloseContextOneGoroutine`; on Unix `TestStartRefusesSharedGroup` and
  `TestEscapedDescendantDoesNotHoldWait`, `TestTapKeepsCloseEnding`, `TestKillClosesAtOnce` and `TestClientDeathEndsAgentAtInputEnd`; on Linux and FreeBSD
  `TestStartFromExitingLockedGoroutine`, `TestDefaultPdeathsig`, `TestCallersPdeathsigKept` and
  `TestClientDeathEndsAgent`; on Windows `TestClientDeathEndsTree`, `TestDescendantInJobDespiteSlowAttach`,
  `TestStartRefusesSuspended`, `TestCallersCreationFlagsKept` and `TestBreakawayLeavesJob`.
- Its `TestMain` runs the goroutine-leak guard after the tests, as the root's
  does.
- `TestReadmeAgentprocIsTheExample` at the root requires the README's example
  to be `ExampleCommand`'s body.
- `tools/platforms.py` lints and vets `agentproc`, `clienthost` and
  `internal/` for each platform their files are built for.

## The client hosts

`clienthost` (0041-MADR-close-the-gaps-the-consumers-wait-on.md, items 2 and
3) holds types a client embeds to serve methods the agent calls on it.
`Refusals` is `acp.ClientRefusals` one level deeper, so that a type of the
package embedded beside it wins: two methods of one name at one depth are not
promoted at all.

- `Terminals` (`terminals.go`) runs each `terminal/create`'s command, as its
  `Command` field builds it, `DirectCommand` when nil. That field is where a
  client applies its policy. Each command gets an `os.Pipe` for its standard
  output and error, and a process group or job through `proctree.Watch` with
  `WithBreakaway`, but no death signal: a `Pdeathsig` follows the starting
  thread, and a handler's thread is not kept. A terminal's waiter waits on the
  tree's `Exit`, marks the terminal ended under its lock, after which kill
  sends nothing, then, outside the lock, so that a kill is never held by it,
  ends what is left of the tree and reaps the command through `End(0)`, and
  waits up to a second for the rest of the output. Release kills, waits for
  the exit, and closes the pipe. `Close` releases every terminal.
- The output (`terminals.go`) is kept to the request's `outputByteLimit` and
  `MaxOutputBytes`, the smaller, cut from the front at a character boundary
  once it has grown 64 KiB past the limit, and read with a character the
  command has not finished held back while it runs.
- The exit status (`exit_unix.go`, `exit_other.go`) is a signal's name, such as
  `SIGKILL`, through `golang.org/x/sys/unix`, or the exit code: the
  command's `ProcessState` when the reap was on the call, and the tree's
  `Report.Status` when a process that survived SIGKILL put the reap off the
  call; with no status read then, the exit is unknown, neither code nor
  signal.
- `Files` (`files.go`) reads a file's lines by 1-based `line` and `limit`, each
  with its end, through a 64 KiB `bufio.Reader` that stops at the last line it
  returns, counting in `uint64`; with neither, it reads the whole file into a
  string grown to its size. It writes a file, creating it, and its directories
  under `MkdirAll`, opening it without truncating and truncating only once the
  handle is a regular file. It refuses a relative path, `line` 0 and a file
  that is not regular, by the handle it opened: `openFile` (`open_unix.go`)
  adds `O_NONBLOCK`, so a FIFO's open returns, and a write's to a FIFO with no
  reader fails `ENXIO`; `open_other.go` is `os.OpenFile`
  (0049-PLAN-subpackage-fixes.md, phase 2). It answers `NewResourceNotFound` for a read of a missing file
  and a write under a missing directory without `MkdirAll`. It applies no
  policy: a client's own `ReadTextFile` or `WriteTextFile` wins over it and
  calls it.

Its tests run the test binary as the terminal's command, in a mode an
environment variable names, under a goroutine-leak guard, and serve the
methods over `acptest.Connect` with `Terminals`, `Files` and `Refusals`
embedded together, as the package doc shows.

## The process tree

`proctree` ([0064-MADR-export-the-process-tree-and-supervisor.md](decisions/0064-MADR-export-the-process-tree-and-supervisor.md))
runs a process in a process group or job object of its own, so that ending
it ends what it started. `agentproc` and `clienthost` use it, and a host that
supervises tools of its own imports it; gobble-cli is the consumer it was
exported for. It is **beta**: its API may change in a minor release, with a
record that lists the change, and `scripts/check_api.py` reports it beside
`unstable` and `remote` without gating it. The package doc (`doc.go`)
describes its three layers:

- **The tree start.** `Prepare` readies a `Cmd` before it starts, with the
  options `WithSession` and `WithBreakaway` (`options.go`). On Unix
  (`tree_unix.go`) it sets `Setpgid`, or `Setsid` with `WithSession`, and
  refuses a non-zero `Pgid` with `ErrPgidSet`; `SetDeathSignal`, on Linux and
  FreeBSD, sets `Pdeathsig` to SIGKILL when the caller set none
  (`deathsig_pdeathsig.go`; `deathsig_none.go` elsewhere). On Windows
  (`tree_windows.go`) `Prepare` adds `CREATE_SUSPENDED`, refusing a command
  that has it already with `ErrSuspended`, and `Watch` puts the process in a
  job object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, and
  `JOB_OBJECT_LIMIT_BREAKAWAY_OK` with `WithBreakaway`, through
  `os.Process.WithHandle`, then resumes it, so nothing it starts precedes the
  assignment. `StartLocked` (`start_unix.go`) starts and watches a `Cmd` from
  a goroutine locked to its thread until the leader has exited, which a Linux
  `Pdeathsig` needs.
- **The tree and its ladder.** `Watch` returns the `Tree` of a started
  command; `Attach` is the tree of a process its caller reaps itself. `Exit`
  closes at the leader's exit, unreaped: on Linux `waitid` with `WNOWAIT`
  (`tree_linux.go`), on macOS a `kqueue` `NOTE_EXIT` (`tree_darwin.go`), on
  other Unix systems the reap itself (`tree_unix_other.go`). `End(grace)`
  ends the tree in one ladder: SIGTERM and SIGCONT to the group, the grace
  while live members remain, SIGKILL, a per-member fallback where the group
  cannot be signalled, and only then the reap. On Linux a process is live
  until every one of its threads has exited (its stat `Z` or `X` with
  `num_threads` 1 or less, from one read), and one whose stat cannot be read
  counts as live and is named in `ListErr`. On Windows the job is frozen, its
  members listed and a handle held on each, the job terminated, and `End`
  waits up to `WaitDelay` for every member before the reap. It returns a
  `Report` (`report.go`): the leader's
  `WaitStatus`, what was still there `WaitDelay` after the SIGKILL
  (`Survivors`), in which case the leader is reaped off the call once they
  are gone and `Reaped` closes then, and what could not be signalled. On a
  tree `Attach` made, `End` sends SIGTERM to the group once on Unix; on
  Windows it waits for the job's members and never reaps the leader. `EndGroup`
  (`group_unix.go`) runs the ladder on a group whose leader is not this
  process's child, while the caller's proof holds. `Release` frees what the
  tree holds, on Windows the job's handle. Elsewhere, `js`, `wasip1` and
  `plan9`, only the process is killed (`tree_none.go`).
- **The supervisor**, on Unix: a process of the host's own binary that ends a
  tool's tree for it. The host's `main` calls `IfAsked` first, which serves
  as the supervisor when the `Config`'s sentinel is set
  (`supervisor_unix.go`, `supervisor_linux.go`, which makes the supervisor a
  subreaper), and returns at once otherwise. The host builds its command with
  `SupervisorCommand`, starts it, calls `HostPipes.Started`, and reads its
  lines from `HostPipes.Lines` with a `LineReader` (`host_unix.go`,
  `protocol_unix.go`). The wire format is one line each, version
  `ProtocolVersion` 1: `ready`, then `started` or `failed`, any `warn`,
  `stuck`, and `exit` with the tool's raw wait status. At the tool's exit,
  SIGTERM, SIGINT, SIGHUP, the host's end of file on `HostPipes.HostEnd`, or a
  signal the runtime would dump on, the supervisor runs the ladder with the
  host's grace. `StartTime` reads the start time a `started` line carries
  (`starttime_*.go`).

The test seams are in `seams.go`: the ladder's timers come from the clock
`SetClock` sets, a `FakeClock` in tests, and `SetHook` records each step as an
`Event` whose `Op` is one of a fixed vocabulary.

Checks that guard it: one test per decided row of the record's state table,
listed in its PLAN, among them the ladder tests ported with the code
(`ladder_0087_*_test.go`, `job_0087_windows_test.go`), the Windows job's
(`job_windows_test.go`), the supervisor's (`supervisor_test.go`,
`supervisor_linux_test.go`, `supervisor_inproc_test.go`), the protocol's
(`protocol_test.go`) and `FuzzSupervisorProtocol`. Its `TestMain`
(`tree_test.go`) calls `IfAsked` first, as a host's `main` does, so that the
test binary, re-executed through `SupervisorCommand`, is the supervisor, and
runs the helper processes the tests start.

## The remote transport

`remote` (0043-MADR-remote-http-and-websocket-transport.md) implements the RFD
"Streamable HTTP & WebSocket Transport" at its revision of 2026-07-02, both
profiles on both sides. It is outside the compatibility promise:
`scripts/check_api.py` reports it beside `unstable` without gating it. It alone
imports `github.com/coder/websocket`.

**The seam.** Every remote message becomes one compact line, and every line
written becomes one message. So `acp`'s connections, `ServeAgent`, the taps and
`Transcript` run unchanged on either side. Two files hold it:

- `frame.go`:
  - `lineSplitter` cuts what is written into lines, joining a line split across
    writes, and refuses one over `MaxMessageSize`.
  - `toLine` makes a message one compact line. One that is not JSON has its CR
    and LF made spaces.
  - `lineQueue` holds received lines for a reader, up to `DialOptions.MaxBuffered`
    bytes before a push waits; a line longer than that is taken alone. Below the
    bound the WebSocket reader goes on reading, so the library answers pings
    (0049-PLAN-subpackage-fixes.md, phase 1).
- `route.go`'s `classify` reads a line's kind, its id key, its method, and its
  `params.sessionId` and `result.sessionId`.
  - The id key is the id's raw bytes, which an answer repeats exactly.
  - `sessionScopedMethods` lists the methods that need a session;
    `connectionScoped` gives a `$/` method to the connection.

**The client.** `Dial` returns a `Conn` over the unexported `transport` of its
profile:

- `ws.go`'s `wsClient`: a handshake through an HTTP/1.1-only copy of the
  caller's transport (`http1Only`), and one reader under the connection's
  context (`readLoop`), since a read whose context ends closes the socket.
  `readFrame` reads each message through `Reader` into at most
  `MaxMessageSize` bytes, the library's own limit disabled, and drains a
  longer one, which `readLoop` answers `-32600` through an `answerer`.
- `httpclient.go`'s `httpClient`:
  - `post` sends each line in order, waiting for its `202`, with
    `Acp-Session-Id` from `sessionOf`. A `404` with the header is retried once
    without it.
  - `initialize` reads the first answer from the POST's body.
  - `openStream` opens the connection's stream and each session's, and each
    stream's `readStream` feeds one `lineQueue`.
  - `Close` sends `DELETE`.
  - `sse.go`'s `sseReader` reads the events, within `MaxMessageSize`.

**The server.** `handler.go`'s `Handler` answers `503` once closed; answers
`403` a request whose `Host` `host.go`'s `hostAllowed` refuses, by
`AllowedHosts` or, without it on a listener `http.LocalAddrContextKey` shows is
loopback, any name but an IP literal, `localhost` and `.localhost`'s
(0049-PLAN-subpackage-fixes.md, phase 4); hands a GET with
`Upgrade: websocket` to `websocket.Accept`, which applies its own
origin rule; answers any method but GET, POST and DELETE `405`; and checks
those three with `originAllowed`, a copy of `websocket.Accept`'s rule, before
routing them by method. Each connection is a `serverConn`:

- `serve` runs on a goroutine outside `Handler.active`, as `InProcess` keeps
  its agent outside `Process`'s group, between two `io.Pipe`s.
- `end` closes `ending` and starts `ladder`, whatever the cause:
  1. close the input;
  2. cancel the context with the cause;
  3. close the pipes.

  Each step waits up to `Grace`, and a serve still running is then counted and
  left. `ended` closes when the ladder is done.
- `Close` ends every connection and waits for `active`.

Each profile drives a `serverConn`:

- `ws.go`'s `runWebSocket`:
  - `readWebSocket` pushes text frames into the input, and drops binary frames,
    logging the first. It marks each write to the input in `serverConn`'s
    `waiting` and `waited`. A frame `readFrame` finds over `MaxMessageSize` is
    answered `-32600` on the socket, under `Grace`, by `toClient`.
  - `pumpWebSocket` writes each output line as a text frame under `Grace`.
    `pump`, for both profiles, answers a line over `MaxMessageSize` `-32600`
    on the agent's input, by `toAgent`. An `answerer` writes on a goroutine of
    its own, one answer at a time, so neither the reader nor the pump waits on
    the side it answers (0049-PLAN-subpackage-fixes.md, phase 5).
  - `keepAlive` pings every `KeepAlive`. A failed ping ends the connection
    unless the reader waited on the agent meanwhile, when the library had no
    `Read` to take the pong in; the socket stays open after a failed ping.
- `httpserver.go`'s `httpConn`, one per Streamable HTTP connection, in
  `Handler.httpConns` once `initialize` has a result:
  - `servePost` applies the routing tree's statuses and `admit`'s session rule,
    which takes the session from the header or the params, as Rust's server
    does. It queues the line on `inbox`, up to the handler's `inboxLimit`
    (256), and answers `202`.
  - `feed` writes `inbox` into the input, so a POST's `202` is sent before the
    agent can answer it.
  - `serveInitialize` waits up to `initBound` (30 s) for the answer.
  - `route` reads the output, and `dispatch` holds each line for its stream.
    `routes`, `attaching`, `agentReqs` and `named` map ids and sessions to
    streams, and `session/new`, `session/fork`, `session/load` and
    `session/resume` answers go to the connection's stream.
  - Lines held past `MaxBuffered` end the connection with `ErrOverflow`.
  - `check`, on a ticker, ends a connection with no connection stream for
    `idleBound` (60 s), and closes a provisional session stream nothing has
    named within `Grace`.
  - `serveStream` attaches one receiver per stream (`409` for a second), clears
    the write deadline, and `stream` writes the held lines and a comment every
    `KeepAlive`.
  - `serveDelete` ends the connection with `ErrDeleted`.

Checks that guard it:

- `remote`'s 64 tests run on loopback through `httptest`. Each event a test
  requires is waited for under a named bound. Its fixed waits are deliberate:
  - a delay the fake server injects;
  - the second a client or an agent does not read, to apply back-pressure;
  - the 300 ms a stream must last under a 100 ms `WriteTimeout`;
  - a short window in which a test requires that something does not happen.

  The tests, by file:
  - `frame_test.go`'s three and `route_test.go`'s four;
  - `ws_test.go`'s seventeen, the three of back-pressure and
    `TestWebSocketOverlongFrameAnswered` among them, and
    `handler_test.go`'s eight, the Host rule's two among them;
  - `httpclient_test.go`'s sixteen, against `fakeserver_test.go`'s fake in the
    modes of the three official servers, and `TestHTTPClientCleanEndIsEOF`;
  - `httpserver_test.go`'s sixteen, `TestHTTPServerOverlongAnswer` among them,
    its round trip over HTTP/1.1, HTTP/2 over
    TLS and unencrypted HTTP/2.
- Its `TestMain` runs the goroutine-leak guard.
- `TestReadmeRemoteIsTheExample` at the root requires the README's example to
  be `ExampleNewHandler`'s body.
- `tools/interop.py` runs `example/remote` against the official TypeScript and
  Python SDKs.

## Verification tools

`tools/` (0031-MADR-verification-tools-in-repository.md) holds what a PLAN's
steps run beyond `make pre-add-check`, in Python and the standard library;
`tools/README.md` gives each tool's use. `scripts/` keeps what `make` and CI
call. `_common.py` gives every tool the repository's root from git, the test
hosts from `ACP_LINUX_HOST` and `ACP_WINDOWS_HOST`, the logs under
`.cache/tools/`, and the caches, Go's and the planted breaks' copies of the
tree, in the user's cache directory, outside the tree; the logs under
`.cache/`, which git ignores, `make markdownlint` and
`scripts/check_records.py` do not read.

- `gates.py` runs the gate set, one gate at a time, each exit status taken
  before its output is read; `floor.py` the tests at the `go` line;
  `platforms.py` the lint and vet per platform of `agentproc`, `clienthost` and
  `internal/`;
  `remote.py` the tests
  on a test host, the tree's (`tree`), one package's binary built here
  (`pkg`), or `go test` with its own arguments, `-race` among them (`test`),
  each in a fresh directory removed after and checked gone; and `leftovers.py`
  the Windows host's process list.
- `idscan.py` scans for identifiers with the push guard's deny list
  (`DISCLOSURE_DENY` or `~/.config/git/disclosure-deny`), and prints where a
  match is, never what it is; nothing in the tree names an identifier.
- `plants.py` runs planted breaks from a JSON list, each in its own copy.
- `release_body.py`, `publication.py`, `consumer.py` and `watch_ci.py` build a
  release's body from its report and check the release, its publication, a
  consumer at the floor, and a commit's CI run. `publication.py`'s CI checks
  list the CI workflow's runs alone: main's head's own, from any ref, the tag's
  included, or, when CI did not run for it, the nearest first-parent
  ancestor's that every later change leaves docs-safe, by
  `check_ci_filters.py --docs-safe` (0049-PLAN-tooling-fixes.md, phase 1).
  `consumer_probe.py` runs `consumer.py`'s program and test before the tag,
  in a module that requires the SDK through a `replace` onto the tree or a
  planted break's copy; it says nothing of the proxy
  (0054-PLAN-adopt-acp-schema-1-31-0-and-client-system-prompts.md, deviation
  7).
- `ci_jobs.py` reads CI's job history, the CI workflow's runs alone: every job's first attempt tallied, a
  failed job's step, seed and crash, and a variable's value in each step's
  environment, each log read by its job id, so from that job's own attempt.
- `interop.py` runs `example/remote` against the official TypeScript and
  Python SDKs, cloned at pinned revisions into the cache, over both profiles:
  eight pairs, each server and client in a process group of its own and the
  client under a 60 s bound. It runs copies of the Python clients with an
  absolute `cwd`, and `--tree` builds the example from a planted break's copy.
- `find.py` and `procs.py` search files and processes.
- `make check-tools` compiles every tool and script, runs `tools/test_tools.py`,
  the tools' offline parts, and `scripts/`' tests, and runs
  `scripts/check_ci_filters.py`, in CI's records step too; what needs a host or
  the network each step runs, and its record says.

## Tree

```text
README.md                 repository entry; links here
RELEASING.md              schema bump and release steps
CHANGELOG.md              the changelog: Unreleased and the newest tag; older releases are in docs/reports/
AGENTS.md                 agent instructions
Makefile                  all, version, release, clean, test, fmt, vet, lint, tidy, vuln, api, fuzz, bench, mutation, pre-add-check, push-guard, docs gates, check-tools, help
go.mod                    the SDK module
*.go                      package acp: hand-written and *_gen.go files
agentproc/                package agentproc: an agent as a child process or in this process, started and stopped
clienthost/               package clienthost: terminals and files a client serves for the agent
proctree/                 package proctree (beta): a process group or job, its ladder, and the Unix supervisor; for agentproc, clienthost and hosts
internal/tailbuf/         package tailbuf: a stream's end within a limit, cut at a character, for clienthost and ToolCallStream
unstable/                 package unstable: doc.go, and unstable_gen.go when the unstable schema adds API
remote/                   package remote: ACP over Streamable HTTP and WebSocket, client and server
acptest/                  package acptest: a connection pair, a frame recorder, records, goldens and their check, a replay agent, a scripted agent, a memory client
schema_gen_test.go        generated list of types, unions, and methods for tests
cmd/generate/             the generator, its own module
  internal/load/          schema loading
  internal/model/         the resolved schema and the protocol table
  internal/emit/          go/ast emission, rendered in memory
  internal/output/        type-check and staged write of the output
  internal/util/          naming helpers
  internal/enginetest/    engine case reader, API and notice listings, for tests
  internal/mutate/        the mutation tool
  testdata/engine/        synthetic engine cases, one txtar each
  testdata/fuzz/          FuzzBuild seeds kept from crashers
schema/                   schema files, the version stamp, and the unstable-v1.json manifest
version                   the schema stamp's copy, which make release compares with schema/version
example/                  agent, client, claude-code, gemini, remote programs
testdata/json_golden/     JSON goldens
testdata/fuzz/            FuzzRoundTrip seeds kept from crashers
testdata/compaction/      CompactionTimeline replay fixtures, one session/update a line
testdata/toolcalls/       ToolCallTimeline replay fixtures, one session/update a line
testdata/elicitation/     forms and answers for the elicitation checks
testdata/encodings.golden each schema instance's type and its encoding after a decode
scripts/go-precheck.sh    the pre-add gate
scripts/check_records.py  record numbering and link check
scripts/check_disclosure.py  real user-home paths in tracked text
scripts/check_ci_filters.py  CI's and Docs' paths, gates and pins agree
scripts/check_api.py      the API gate: apidiff against the newest v1 tag
scripts/api_breaks.json   the recorded breaks the API gate accepts, each against its base only
scripts/push_guard.py     the pre-push disclosure guard, run over the outgoing commits (make push-guard)
scripts/test_check_*.py   the scripts' tests, run by make check-tools
tools/                    the verification tools; tools/README.md
.github/workflows/ci.yml  CI
.github/workflows/docs.yml  the documentation gates, for docs-only changes
.markdownlint-cli2.jsonc  fleet Markdown style
.gitattributes            LF on every platform
opencode.json             opencode's config: its `instructions` key lists `.opencode/rules.md`
docs/
  README.md               ToC and the "I want to…" matrix
  architecture.md         this file
  decisions/              MADR/PLAN pairs
  reports/                numbered observations
  guides/                 unnumbered how-to documents (not created yet)
```

## What is not here

`docs/guides/` does not exist. The first guide creates it. The Go floor and
the schema pin live in the decision records indexed from `docs/README.md`.
