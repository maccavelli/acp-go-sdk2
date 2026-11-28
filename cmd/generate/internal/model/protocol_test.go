package model

import (
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/load"
)

// protocolDefs is a schema every rule of testProtocol applies to.
const protocolDefs = `{
	"SessionId":{"type":"string"},
	"PromptRequest":{"type":"object","x-side":"agent","x-method":"s/prompt","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}},
	"StopReason":{"type":"string","enum":["end_turn","cancelled"]},
	"PromptResponse":{"type":"object","x-side":"agent","x-method":"s/prompt","required":["stopReason"],
		"properties":{"stopReason":{"$ref":"#/$defs/StopReason"}}},
	"CancelNotification":{"type":"object","x-side":"agent","x-method":"s/cancel","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}},
	"CloseSessionRequest":{"type":"object","x-side":"agent","x-method":"s/close","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}},
	"CloseSessionResponse":{"type":"object","x-side":"agent","x-method":"s/close"},
	"LoadSessionRequest":{"type":"object","x-side":"agent","x-method":"s/load"},
	"LoadSessionResponse":{"type":"object","x-side":"agent","x-method":"s/load"},
	"SessionNotification":{"type":"object","x-side":"client","x-method":"s/update"},
	"Version":{"type":"integer","format":"uint16"},
	"ClientCaps":{"type":"object","properties":{"fs":{"type":"boolean"}}},
	"InitRequest":{"type":"object","x-side":"agent","x-method":"s/init","required":["protocolVersion"],
		"properties":{"protocolVersion":{"allOf":[{"$ref":"#/$defs/Version"}]},"clientCapabilities":{"$ref":"#/$defs/ClientCaps"}}},
	"InitResponse":{"type":"object","x-side":"agent","x-method":"s/init","required":["protocolVersion"],
		"properties":{"protocolVersion":{"allOf":[{"$ref":"#/$defs/Version"}]},"agentCapabilities":{"$ref":"#/$defs/AgentCapabilities"}}},
	"AskRequest":{"type":"object","x-side":"client","x-method":"s/ask","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}},
	"AskResponse":{"type":"object","x-side":"client","x-method":"s/ask","required":["verdict"],
		"properties":{"verdict":{"$ref":"#/$defs/Verdict"}}},
	"Verdict":{"oneOf":[{"type":"object","required":["verdict"],"properties":{"verdict":{"const":"withdrawn","type":"string"}}},
		{"type":"object","required":["verdict","choice"],"properties":{"verdict":{"const":"chosen","type":"string"},"choice":{"type":"string"}}}],
		"discriminator":{"propertyName":"verdict"}},
	"AgentCapabilities":{"type":"object","properties":{"loadSession":{"type":"boolean"},"session":{"allOf":[{"$ref":"#/$defs/SessionCaps"}]}}},
	"ListCaps":{"type":"object"},
	"SessionCaps":{"type":"object","properties":{"list":{"anyOf":[{"$ref":"#/$defs/ListCaps"},{"type":"null"}]},"plain":{"type":"object"}}},
	"Block":{"oneOf":[{"type":"object","required":["type","text"],"properties":{"type":{"const":"text","type":"string"},"text":{"type":"string"}}}]},
	"Update":{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}}`

func protocolMeta() *load.Meta {
	return &load.Meta{
		AgentMethods:  map[string]string{"prompt": "s/prompt", "cancel": "s/cancel", "load": "s/load", "init": "s/init", "close": "s/close"},
		ClientMethods: map[string]string{"update": "s/update", "ask": "s/ask"},
	}
}

// testProtocol is a table with one rule of each kind, for protocolDefs.
func testProtocol() *Protocol {
	return &Protocol{
		Interfaces: []Interface{{Binding: BindAgentOptional, Name: "Loader", Var: "loader", Doc: []string{"Loader loads."}}},
		Methods: []MethodRule{
			{Side: "agent", Wire: "s/load", Binding: BindAgentOptional, Capability: "loadSession"},
			{Side: "agent", Wire: "s/prompt", PromptTurn: true, SessionKey: "sessionId", StopKey: "stopReason", StopCancelled: "cancelled"},
			{Side: "agent", Wire: "s/cancel", CancelsPromptTurn: true, SessionKey: "sessionId", Capability: "session.list"},
			{Side: "client", Wire: "s/update", GoName: "SessionUpdate"},
			{Side: "client", Wire: "s/ask", CancelledByPromptCancel: true, SessionKey: "sessionId", CancelledKey: "verdict", CancelledVariant: "withdrawn"},
			{Side: "agent", Wire: "s/init", Initializes: true, VersionKey: "protocolVersion", RequestCapabilities: "clientCapabilities",
				ResponseCapabilities: "agentCapabilities"},
			{Side: "agent", Wire: "s/close", ClosesSession: true, SessionKey: "sessionId"},
		},
		HandWrittenHelpers: []string{"Block"},
	}
}

// methodByWire returns the method of side, "agent" or "client", with the wire
// name, or nil. A wire on both sides, as mcp/message is, is found on the one
// asked for (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G36).
func methodByWire(m *Model, side, wire string) *Method {
	for _, mi := range slices.Concat(m.AgentMethods, m.ClientMethods) {
		if mi.Side == side && mi.Wire == wire {
			return mi
		}
	}
	return nil
}

// checkTestRoles requires testProtocol's initialize and answer-on-cancel
// rules to have resolved their fields.
func checkTestRoles(t *testing.T, m *Model, cancel *Method) {
	t.Helper()
	if init := methodByWire(m, "agent", "s/init"); m.Initialize != init || !init.Initializes || init.ReqVersionField != "ProtocolVersion" ||
		init.RespVersionField != "ProtocolVersion" || init.ReqCapsField != "ClientCapabilities" || init.RespCapsField != "AgentCapabilities" {
		t.Errorf("s/init: %+v; Model.Initialize %v", init, m.Initialize)
	}
	if ask := methodByWire(m, "client", "s/ask"); !ask.CancelledByPromptCancel || ask.SessionField != "SessionId" ||
		ask.CancelledField != "Verdict" || ask.CancelledHelper != "NewVerdictWithdrawn" || !cancel.CancelsPending {
		t.Errorf("s/ask: %+v; s/cancel CancelsPending %v", ask, cancel.CancelsPending)
	}
}

func interfaceNames(m *Model) []string {
	var out []string
	for _, in := range m.Interfaces {
		out = append(out, in.Name)
	}
	return out
}

// TestProtocolTableApplies requires each kind of rule to change the model,
// and a nil table to change nothing.
func TestProtocolTableApplies(t *testing.T) {
	t.Parallel()
	m, err := Build(Input{Meta: protocolMeta(), Schema: schemaOf(t, protocolDefs), Protocol: testProtocol()})
	if err != nil {
		t.Fatal(err)
	}
	loader, prompt, cancel, update := methodByWire(m, "agent", "s/load"), methodByWire(m, "agent", "s/prompt"), methodByWire(m, "agent", "s/cancel"), methodByWire(m, "client", "s/update")
	if loader.Binding != BindAgentOptional || loader.Capability != "loadSession" {
		t.Errorf("s/load: binding %v capability %q", loader.Binding, loader.Capability)
	}
	if !prompt.PromptTurn || prompt.SessionField != "SessionId" || prompt.Canceller != cancel {
		t.Errorf("s/prompt: PromptTurn %v SessionField %q Canceller %v", prompt.PromptTurn, prompt.SessionField, prompt.Canceller)
	}
	if prompt.StopField != "StopReason" || prompt.StopConst != "StopReasonCancelled" {
		t.Errorf("s/prompt: StopField %q StopConst %q", prompt.StopField, prompt.StopConst)
	}
	checkTestRoles(t, m, cancel)
	if !cancel.CancelsPromptTurn || cancel.SessionField != "SessionId" || cancel.Capability != "session.list" {
		t.Errorf("s/cancel: CancelsPromptTurn %v SessionField %q capability %q", cancel.CancelsPromptTurn, cancel.SessionField, cancel.Capability)
	}
	if update.GoName != "SessionUpdate" {
		t.Errorf("s/update: GoName %q", update.GoName)
	}
	if cl := methodByWire(m, "agent", "s/close"); !cl.ClosesSession || cl.SessionField != "SessionId" || !cl.CancelsPending {
		t.Errorf("s/close: ClosesSession %v SessionField %q CancelsPending %v", cl.ClosesSession, cl.SessionField, cl.CancelsPending)
	}
	if got := interfaceNames(m); !slices.Equal(got, []string{"Agent", "Loader", "AgentExperimental", "Client", "ClientExperimental"}) {
		t.Errorf("interfaces %v", got)
	}
	if in := m.Interfaces[1]; in.Var != "loader" || !slices.Equal(in.Doc, []string{"Loader loads."}) {
		t.Errorf("interface Loader: %+v", in)
	}
	if h := m.Type("Block").Helpers; len(h) != 0 {
		t.Errorf("Block has %d generated helpers", len(h))
	}

	plain, err := Build(Input{Meta: protocolMeta(), Schema: schemaOf(t, protocolDefs)})
	if err != nil {
		t.Fatal(err)
	}
	if b := methodByWire(plain, "agent", "s/load").Binding; b != BindAgent {
		t.Errorf("without a table, s/load binds %v", b)
	}
	if g := methodByWire(plain, "client", "s/update").GoName; g != "Session" {
		t.Errorf("without a table, s/update is %q", g)
	}
	if plain.Initialize != nil || methodByWire(plain, "agent", "s/init").Initializes ||
		methodByWire(plain, "client", "s/ask").CancelledByPromptCancel || methodByWire(plain, "agent", "s/cancel").CancelsPending {
		t.Errorf("without a table, a role applies: %+v %+v", plain.Initialize, methodByWire(plain, "client", "s/ask"))
	}
	if cl := methodByWire(plain, "agent", "s/close"); cl.ClosesSession || cl.CancelsPending || cl.SessionField != "" {
		t.Errorf("without a table, s/close closes its session: %+v", cl)
	}
	if p := methodByWire(plain, "agent", "s/prompt"); p.PromptTurn || p.Canceller != nil || p.SessionField != "" {
		t.Errorf("without a table, s/prompt is a prompt turn: %+v", p)
	}
	if got := interfaceNames(plain); !slices.Equal(got, []string{"Agent", "AgentExperimental", "Client", "ClientExperimental"}) {
		t.Errorf("without a table, interfaces %v", got)
	}
	if len(plain.Type("Block").Helpers) != 1 {
		t.Error("without a table, Block lost its helper")
	}
}

// TestProtocolTableSkipsAbsentSubjects requires the full table to build a
// schema that carries none of its subjects, applying nothing.
func TestProtocolTableSkipsAbsentSubjects(t *testing.T) {
	t.Parallel()
	m, err := Build(Input{Meta: &load.Meta{}, Protocol: &ACP, Schema: schemaOf(t, `{
		"U":{"oneOf":[{"type":"object","required":["type"],"properties":{"type":{"const":"a","type":"string"}}}]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if got := interfaceNames(m); !slices.Equal(got, []string{"Agent", "AgentExperimental", "Client", "ClientExperimental"}) {
		t.Errorf("interfaces %v", got)
	}
	if len(m.Type("U").Helpers) != 1 {
		t.Error("U lost its helper")
	}
}

func TestProtocolTableRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		table  func(p *Protocol)
		defs   func(s string) string
		meta   func(m *load.Meta)
		wanted []string
	}{
		{name: "two rules for one method", table: func(p *Protocol) { p.Methods = append(p.Methods, MethodRule{Side: "client", Wire: "s/update"}) },
			wanted: []string{`client method "s/update"`, "two rules"}},
		{name: "unknown side", table: func(p *Protocol) { p.Methods[3].Side = "protocol" },
			wanted: []string{`protocol method "s/update"`, `side must be "agent" or "client"`}},
		{name: "binding no interface declares", table: func(p *Protocol) { p.Interfaces = nil },
			wanted: []string{`agent method "s/load"`, "no interface of the table has its binding"}},
		// The dispatch declares the variable beside its own locals
		// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G26).
		{name: "interface variable not an identifier", table: func(p *Protocol) { p.Interfaces[0].Var = "1x" },
			wanted: []string{"interface Loader", `variable name "1x" is not a Go identifier the dispatch can declare`}},
		{name: "interface variable a dispatch local", table: func(p *Protocol) { p.Interfaces[0].Var = "ctx" },
			wanted: []string{"interface Loader", `variable name "ctx"`}},
		{name: "interface variable blank", table: func(p *Protocol) { p.Interfaces[0].Var = "_" },
			wanted: []string{"interface Loader", `variable name "_"`}},
		{name: "interface of a required binding", table: func(p *Protocol) { p.Interfaces[0].Binding = BindAgent },
			wanted: []string{"interface Loader", "binding must be optional"}},
		{name: "binding of the other side", table: func(p *Protocol) { p.Methods[3].Binding = BindAgentOptional },
			wanted: []string{`client method "s/update"`, "binds to an agent interface"}},
		{name: "prompt turn on the client side", table: func(p *Protocol) { p.Methods[3].PromptTurn, p.Methods[3].SessionKey = true, "sessionId" },
			wanted: []string{`client method "s/update"`, "only agent methods"}},
		{name: "prompt turn without a session key", table: func(p *Protocol) { p.Methods[1].SessionKey = "" },
			wanted: []string{`agent method "s/prompt"`, "needs a session key"}},
		{name: "session key on a plain rule", table: func(p *Protocol) { p.Methods[3].SessionKey = "sessionId" },
			wanted: []string{`client method "s/update"`, "session key without a prompt-turn role"}},
		{name: "unexported Go name", table: func(p *Protocol) { p.Methods[3].GoName = "update" },
			wanted: []string{`client method "s/update"`, `"update" is not an exported Go identifier`}},
		{name: "prompt turn on a notification", table: func(p *Protocol) {
			p.Methods[2].PromptTurn, p.Methods[2].CancelsPromptTurn, p.Methods[2].StopKey, p.Methods[2].StopCancelled = true, false, "stopReason", "cancelled"
		},
			wanted: []string{`agent method "s/cancel"`, "a prompt turn must be a request with a result"}},
		{name: "prompt turn without a result", defs: func(s string) string {
			return strings.Replace(s, `"PromptResponse":{"type":"object"`, `"PromptResponse":{"type":"null"`, 1)
		}, wanted: []string{`agent method "s/prompt"`, "a prompt turn must be a request with a result"}},
		{name: "cancel on a request", table: func(p *Protocol) { p.Methods[0].CancelsPromptTurn, p.Methods[0].SessionKey = true, "sessionId" },
			wanted: []string{`agent method "s/load"`, "a prompt-turn cancel must be a notification"}},
		{name: "session key not required", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/prompt","required":["sessionId"],`, `"x-method":"s/prompt",`, 1)
		}, wanted: []string{`agent method "s/prompt"`, `"sessionId" is not a required property of PromptRequest`}},
		{name: "session key not a string", defs: func(s string) string {
			return strings.Replace(s, `"SessionId":{"type":"string"}`, `"SessionId":{"type":"integer"}`, 1)
		}, wanted: []string{`agent method "s/cancel"`, `"sessionId" of CancelNotification is not a string`}},
		{name: "capability through a non-object", table: func(p *Protocol) { p.Methods[0].Capability = "loadSession.x" },
			wanted: []string{`capability "loadSession.x"`, `bool has no property "x"`}},
		{name: "session key an inline array", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/prompt","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}`, `"x-method":"s/prompt","required":["sessionId"],
		"properties":{"sessionId":{"type":"array","items":{"type":"string"}}}`, 1)
		}, wanted: []string{`agent method "s/prompt"`, `"sessionId" of PromptRequest is not a string`}},
		{name: "session key an inline integer", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/prompt","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}`, `"x-method":"s/prompt","required":["sessionId"],
		"properties":{"sessionId":{"type":"integer"}}`, 1)
		}, wanted: []string{`agent method "s/prompt"`, `"sessionId" of PromptRequest is not a string`}},
		{name: "prompt turn without its cancel", meta: func(m *load.Meta) { delete(m.AgentMethods, "cancel") },
			defs: func(s string) string {
				// A definition linked to a method no meta file lists is refused
				// first (0019-PLAN-generator-hardening.md, G18).
				return strings.Replace(s, `"CancelNotification":{"type":"object","x-side":"agent","x-method":"s/cancel",`,
					`"CancelNotification":{"type":"object",`, 1)
			},
			wanted: []string{`agent method "s/prompt"`, "needs one prompt-turn cancel on its side, found 0"}},
		{name: "two cancels", table: func(p *Protocol) {
			p.Methods = append(p.Methods, MethodRule{Side: "agent", Wire: "s/stop", CancelsPromptTurn: true, SessionKey: "sessionId"})
		}, defs: func(s string) string {
			return strings.Replace(s, `"Update":`, `"StopNotification":{"type":"object","x-side":"agent","x-method":"s/stop","required":["sessionId"],
				"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}},"Update":`, 1)
		}, meta: func(m *load.Meta) { m.AgentMethods["stop"] = "s/stop" },
			wanted: []string{`agent method "s/prompt"`, "needs one prompt-turn cancel on its side, found 2"}},
		{name: "cancel with another session type", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/cancel","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}`, `"x-method":"s/cancel","required":["sessionId"],
		"properties":{"sessionId":{"type":"string"}}`, 1)
		}, wanted: []string{`agent method "s/prompt"`, "its cancel s/cancel keys the session by SessionId string, not SessionId SessionId"}},
		{name: "capability that does not resolve", table: func(p *Protocol) { p.Methods[2].Capability = "session.missing" },
			wanted: []string{`agent method "s/cancel"`, `capability "session.missing"`, `SessionCaps has no property "missing"`}},
		{name: "hand-written helpers on a non-union", table: func(p *Protocol) { p.HandWrittenHelpers = []string{"Update"} },
			wanted: []string{"hand-written helpers for Update", "not a union"}},
		{name: "interface without a variable name", table: func(p *Protocol) { p.Interfaces[0].Var = "" },
			wanted: []string{"interface Loader", "it needs a variable name"}},
		{name: "two interfaces of one binding", table: func(p *Protocol) {
			p.Interfaces = append(p.Interfaces, Interface{Binding: BindAgentOptional, Name: "Loader2", Var: "loader2"})
		}, wanted: []string{"interface Loader2", "another interface has its binding"}},
		{name: "unexported interface name", table: func(p *Protocol) { p.Interfaces[0].Name = "loader" },
			wanted: []string{"interface loader", `"loader" is not an exported Go identifier`}},
		{name: "session close on the client side", table: func(p *Protocol) { p.Methods[3].ClosesSession, p.Methods[3].SessionKey = true, "sessionId" },
			wanted: []string{`client method "s/update"`, "only an agent method closes a session"}},
		{name: "session close and its cancel at once", table: func(p *Protocol) { p.Methods[2].ClosesSession = true },
			wanted: []string{`agent method "s/cancel"`, "a session close cannot be a prompt turn or its cancel"}},
		{name: "session close without a session key", table: func(p *Protocol) { p.Methods[6].SessionKey = "" },
			wanted: []string{`agent method "s/close"`, "a prompt-turn role needs a session key"}},
		{name: "session close on a notification", table: func(p *Protocol) {
			p.Methods[2].CancelsPromptTurn, p.Methods[2].ClosesSession = false, true
			p.Methods[1] = MethodRule{Side: "agent", Wire: "s/prompt"}
		}, wanted: []string{`agent method "s/cancel"`, "a session close must be a request"}},
		{name: "session close without a cancel", table: func(p *Protocol) {
			p.Methods[1] = MethodRule{Side: "agent", Wire: "s/prompt"}
			p.Methods[2] = MethodRule{Side: "agent", Wire: "s/cancel"}
		}, wanted: []string{`agent method "s/close"`, "a session close needs one prompt-turn cancel on its side, found 0"}},
		{name: "session close with another session type", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/close","required":["sessionId"],
		"properties":{"sessionId":{"allOf":[{"$ref":"#/$defs/SessionId"}]}}`, `"x-method":"s/close","required":["sessionId"],
		"properties":{"sessionId":{"type":"string"}}`, 1)
		}, wanted: []string{`agent method "s/close"`, "its cancel s/cancel keys the session by SessionId SessionId, not SessionId string"}},
		{name: "prompt turn and its cancel at once", table: func(p *Protocol) { p.Methods[1].CancelsPromptTurn = true },
			wanted: []string{`agent method "s/prompt"`, "it cannot be both a prompt turn and its cancel"}},
		{name: "capabilities of another type in initialize", table: func(p *Protocol) { p.Methods[3].Capability = "fs" },
			wanted: []string{`client method "s/update"`, `capability "fs": InitRequest.ClientCapabilities is ClientCaps, not ClientCapabilities`}},
		{name: "capability neither a boolean nor optional", table: func(p *Protocol) { p.Methods[2].Capability = "session.plain" },
			wanted: []string{`agent method "s/cancel"`, `capability "session.plain" is neither a boolean nor optional`}},
		{name: "capability with an empty segment", table: func(p *Protocol) { p.Methods[0].Capability = "session..list" },
			wanted: []string{`agent method "s/load"`, `capability "session..list" has an empty segment`}},
		{name: "prompt turn without a stop key", table: func(p *Protocol) { p.Methods[1].StopKey = "" },
			wanted: []string{`agent method "s/prompt"`, "a prompt turn needs its stop key and cancelled value"}},
		{name: "prompt turn without a cancelled value", table: func(p *Protocol) { p.Methods[1].StopCancelled = "" },
			wanted: []string{`agent method "s/prompt"`, "a prompt turn needs its stop key and cancelled value"}},
		{name: "stop key on a plain rule", table: func(p *Protocol) { p.Methods[3].StopKey = "stopReason" },
			wanted: []string{`client method "s/update"`, "a stop key without a prompt turn"}},
		{name: "stop key not required", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/prompt","required":["stopReason"],`, `"x-method":"s/prompt",`, 1)
		}, wanted: []string{`agent method "s/prompt"`, `"stopReason" is not a required property of PromptResponse naming a string enum`}},
		{name: "stop key not a string enum", defs: func(s string) string {
			return strings.Replace(s, `"StopReason":{"type":"string","enum":["end_turn","cancelled"]}`, `"StopReason":{"type":"string"}`, 1)
		}, wanted: []string{`agent method "s/prompt"`, `"stopReason" of PromptResponse is not a string enum`}},
		{name: "answered on a cancel on the agent side", table: func(p *Protocol) {
			p.Methods[0].CancelledByPromptCancel, p.Methods[0].SessionKey, p.Methods[0].CancelledKey, p.Methods[0].CancelledVariant = true, "sessionId", "v", "w"
		}, wanted: []string{`agent method "s/load"`, "only client methods are answered on a prompt-turn cancel"}},
		{name: "answered on a cancel without its variant", table: func(p *Protocol) { p.Methods[4].CancelledVariant = "" },
			wanted: []string{`client method "s/ask"`, "needs its result key and variant"}},
		{name: "answered on a cancel without a session key", table: func(p *Protocol) { p.Methods[4].SessionKey = "" },
			wanted: []string{`client method "s/ask"`, "a prompt-turn role needs a session key"}},
		{name: "cancelled key on a plain rule", table: func(p *Protocol) { p.Methods[3].CancelledKey = "verdict" },
			wanted: []string{`client method "s/update"`, "a cancelled key without a request answered on a prompt-turn cancel"}},
		{name: "answered on a cancel, a notification", table: func(p *Protocol) {
			p.Methods[3].CancelledByPromptCancel, p.Methods[3].SessionKey, p.Methods[3].CancelledKey, p.Methods[3].CancelledVariant = true, "sessionId", "v", "w"
		}, wanted: []string{`client method "s/update"`, "must be a request with a result"}},
		{name: "answered on a cancel with no cancel", table: func(p *Protocol) {
			p.Methods[1] = MethodRule{Side: "agent", Wire: "s/prompt"}
			p.Methods[2] = MethodRule{Side: "agent", Wire: "s/cancel"}
			p.Methods[6] = MethodRule{Side: "agent", Wire: "s/close"}
		}, wanted: []string{`client method "s/ask"`, "the agent side has no prompt-turn cancel"}},
		{name: "answered on a cancel, key not a union", table: func(p *Protocol) { p.Methods[4].CancelledKey = "sessionId" },
			wanted: []string{`client method "s/ask"`, `"sessionId" is not a required property of AskResponse naming a union`}},
		{name: "answered on a cancel, no such variant", table: func(p *Protocol) { p.Methods[4].CancelledVariant = "gone" },
			wanted: []string{`client method "s/ask"`, `Verdict has no constructor for a variant "gone"`}},
		{name: "answered on a cancel, a variant with parameters", table: func(p *Protocol) { p.Methods[4].CancelledVariant = "chosen" },
			wanted: []string{`client method "s/ask"`, "Verdict's constructor NewVerdictChosen takes parameters"}},
		{name: "two initialize rules", table: func(p *Protocol) {
			p.Methods[0].Initializes, p.Methods[0].VersionKey, p.Methods[0].RequestCapabilities, p.Methods[0].ResponseCapabilities = true, "v", "c", "a"
		}, wanted: []string{"2 initialize rules; a protocol has one"}},
		{name: "initialize without its keys", table: func(p *Protocol) { p.Methods[5].ResponseCapabilities = "" },
			wanted: []string{`agent method "s/init"`, "needs its version key and both capabilities keys"}},
		{name: "version key on a plain rule", table: func(p *Protocol) { p.Methods[3].VersionKey = "v" },
			wanted: []string{`client method "s/update"`, "a version or capabilities key without an initialize rule"}},
		{name: "initialize on the client side", table: func(p *Protocol) {
			p.Methods[3].Initializes, p.Methods[3].VersionKey, p.Methods[3].RequestCapabilities, p.Methods[3].ResponseCapabilities = true, "v", "c", "a"
		}, wanted: []string{`client method "s/update"`, "only an agent method initializes the connection"}},
		{name: "initialize without a result", defs: func(s string) string {
			return strings.Replace(s, `"InitResponse":{"type":"object"`, `"InitResponse":{"type":"null"`, 1)
		}, wanted: []string{`agent method "s/init"`, "an initialize method must be a request with a result"}},
		{name: "version not an integer", defs: func(s string) string {
			return strings.Replace(s, `"Version":{"type":"integer","format":"uint16"}`, `"Version":{"type":"string"}`, 1)
		}, wanted: []string{`agent method "s/init"`, `"protocolVersion" is not a required integer property of InitRequest`}},
		{name: "version not required", defs: func(s string) string {
			return strings.Replace(s, `"x-method":"s/init","required":["protocolVersion"],
		"properties":{"protocolVersion":{"allOf":[{"$ref":"#/$defs/Version"}]},"agentCapabilities"`, `"x-method":"s/init",
		"properties":{"protocolVersion":{"allOf":[{"$ref":"#/$defs/Version"}]},"agentCapabilities"`, 1)
		}, wanted: []string{`agent method "s/init"`, `"protocolVersion" is not a required integer property of InitResponse`}},
		{name: "capabilities not an object", table: func(p *Protocol) { p.Methods[5].RequestCapabilities = "protocolVersion" },
			wanted: []string{`agent method "s/init"`, `"protocolVersion" is not an object property of InitRequest`}},
		{name: "stop enum without the cancelled value", table: func(p *Protocol) { p.Methods[1].StopCancelled = "halted" },
			wanted: []string{`agent method "s/prompt"`, `"stopReason" of PromptResponse has no value "halted"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p, defs, meta := testProtocol(), protocolDefs, protocolMeta()
			if tt.table != nil {
				tt.table(p)
			}
			if tt.defs != nil {
				defs = tt.defs(defs)
				if defs == protocolDefs {
					t.Fatal("the defs edit did not apply")
				}
			}
			if tt.meta != nil {
				tt.meta(meta)
			}
			_, err := Build(Input{Meta: meta, Schema: schemaOf(t, defs), Protocol: p})
			if err == nil {
				t.Fatal("Build accepted the table")
			}
			for _, w := range append([]string{"protocol table: "}, tt.wanted...) {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

// capabilityDoc returns the doc comment of the capability a path names,
// from the side's capabilities type.
func capabilityDoc(t *testing.T, m *Model, side, path string) string {
	t.Helper()
	ty := m.Type(map[string]string{"agent": "AgentCapabilities", "client": "ClientCapabilities"}[side])
	segs := strings.Split(path, ".")
	for i, seg := range segs {
		var f *Field
		for _, c := range ty.Fields {
			if c.Key == seg {
				f = c
			}
		}
		if f == nil {
			t.Fatalf("%s: no %q in %s", path, seg, ty.Name)
		}
		if i == len(segs)-1 {
			return strings.Join(f.Doc, " ")
		}
		r := f.Type
		for r.Kind == RefPointer {
			r = *r.Elem
		}
		ty = m.Type(r.Name)
	}
	return ""
}

// checkCommittedRoles requires an ACP rule's role to have resolved its fields
// on the committed schema.
func checkCommittedRoles(t *testing.T, m *Model, r *MethodRule, mi *Method) {
	t.Helper()
	if r.Initializes && (m.Initialize != mi || mi.ReqVersionField != "ProtocolVersion" || mi.RespVersionField != "ProtocolVersion" ||
		mi.ReqCapsField != "ClientCapabilities" || mi.RespCapsField != "AgentCapabilities") {
		t.Errorf("%s: %+v, want the version and capabilities fields", r.Wire, mi)
	}
	if r.CancelledByPromptCancel && (mi.CancelledField != "Outcome" || mi.CancelledHelper != "NewRequestPermissionOutcomeCancelled") {
		t.Errorf("%s: CancelledField %q CancelledHelper %q", r.Wire, mi.CancelledField, mi.CancelledHelper)
	}
	if (r.CancelsPromptTurn || r.ClosesSession) && !mi.CancelsPending {
		t.Errorf("%s: CancelsPending false, want the client's pending requests answered", r.Wire)
	}
	if mi.ClosesSession != r.ClosesSession || (r.ClosesSession && mi.SessionField != "SessionId") {
		t.Errorf("%s: ClosesSession %v SessionField %q", r.Wire, mi.ClosesSession, mi.SessionField)
	}
	if r.PromptTurn && (mi.StopField != "StopReason" || mi.StopConst != "StopReasonCancelled") {
		t.Errorf("%s: StopField %q StopConst %q, want StopReason and StopReasonCancelled", r.Wire, mi.StopField, mi.StopConst)
	}
}

// TestProtocolTableAppliesToCommittedSchema requires every rule of ACP to
// apply to the schema in the repository.
func TestProtocolTableAppliesToCommittedSchema(t *testing.T) {
	t.Parallel()
	m := committedModel(t)
	gates := 0
	for _, r := range ACP.Methods {
		mi := methodByWire(m, r.Side, r.Wire)
		if mi == nil || mi.Side != r.Side {
			t.Errorf("%s method %q: not in the committed meta files", r.Side, r.Wire)
			continue
		}
		if r.Binding != BindUnknown && mi.Binding != r.Binding {
			t.Errorf("%s: binding %v, want %v", r.Wire, mi.Binding, r.Binding)
		}
		if r.GoName != "" && mi.GoName != r.GoName {
			t.Errorf("%s: GoName %q, want %q", r.Wire, mi.GoName, r.GoName)
		}
		if mi.PromptTurn != r.PromptTurn || mi.CancelsPromptTurn != r.CancelsPromptTurn {
			t.Errorf("%s: PromptTurn %v CancelsPromptTurn %v", r.Wire, mi.PromptTurn, mi.CancelsPromptTurn)
		}
		checkCommittedRoles(t, m, &r, mi)
		if r.Capability != "" {
			gates++
			doc := capabilityDoc(t, m, r.Side, r.Capability)
			// Doc comments render the schema's backticks as single quotes.
			named := "'" + r.Wire + "'"
			switch {
			case strings.HasPrefix(r.Wire, "terminal/"):
				named = "'terminal/*'"
			case strings.HasPrefix(r.Wire, "providers/"):
				named = "provider configuration methods"
			case strings.HasPrefix(r.Wire, "nes/"):
				named = "NES methods"
			case r.Wire == "logout":
				named = "the logout method"
			case r.Wire == "elicitation/complete":
				named = "URL-based elicitation"
			}
			if !strings.Contains(doc, named) {
				t.Errorf("%s: capability %s does not name %s: %q", r.Wire, r.Capability, named, doc)
			}
		}
	}
	// Phase 4 of 0049-PLAN-surface-fixes.md adds the 13 unstable methods.
	if gates != 28 {
		t.Errorf("%d capability gates, want 28", gates)
	}
	prompt := methodByWire(m, "agent", "session/prompt")
	if prompt.SessionField != "SessionId" || prompt.Canceller == nil || prompt.Canceller.Wire != "session/cancel" {
		t.Errorf("session/prompt: SessionField %q Canceller %+v", prompt.SessionField, prompt.Canceller)
	}
	if got := interfaceNames(m); !slices.Equal(got, []string{"Agent", "AgentLoader", "AgentExperimental", "Client", "ClientExperimental"}) {
		t.Errorf("interfaces %v", got)
	}
	for _, name := range ACP.HandWrittenHelpers {
		ty := m.Type(name)
		if ty == nil || ty.Kind != KindUnion || len(ty.Helpers) != 0 {
			t.Errorf("hand-written helpers for %s: %+v", name, ty)
		}
	}
	// Every absolute-path rule applies, and the 20 properties are checked in
	// 24 fields: Diff's path also in ToolCallContentDiff, the inline variant
	// built from it (0015-PLAN-validate-absolute-protocol-paths.md, step 4),
	// and SubagentUpdate's cwd and additionalDirectories and PlanMarkdown's
	// path also in their inline variants, SessionSubagentUpdate and
	// PlanUpdateContentMarkdown (0059-MADR-promote-stable-subagents-and-plan-operations.md, D5).
	if len(m.AbsolutePaths) != len(ACP.AbsolutePaths) || len(ACP.AbsolutePaths) != 20 {
		t.Errorf("%d absolute-path rules apply of %d, want 20", len(m.AbsolutePaths), len(ACP.AbsolutePaths))
	}
	checks := absolutePathChecks(m)
	n := 0
	for _, c := range checks {
		n += len(c)
	}
	if n != 24 || len(checks["ToolCallContentDiff"]) != 1 {
		t.Errorf("%d absolute-path checks, want 24 with ToolCallContentDiff's: %v", n, checks)
	}
	checkCommittedGates(t, m)
	checkCommittedPatchFields(t, m)
	checkCommittedNullRetained(t, m)
	checkCommittedWording(t, m)
	checkCommittedKeyLessFallbacks(t, m)
	checkCommittedEmptyClears(t, m)
	checkCommittedClosedEnums(t, m)
	checkCommittedKeyOrders(t, m)
	checkCommittedDocNotes(t, m)
	checkCommittedAnsweredCancelled(t, m)
}

// TestMethodByWireSide requires the table test's lookup to find a wire on the
// side asked for: mcp/message is on both sides of the committed schemas, and
// the agent's came first whatever the rule's side
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G36).
func TestMethodByWireSide(t *testing.T) {
	t.Parallel()
	m := committedModel(t)
	for _, side := range []string{"agent", "client"} {
		if mi := methodByWire(m, side, "mcp/message"); mi == nil || mi.Side != side {
			t.Errorf("methodByWire(%s, mcp/message) = %+v, want the %s's", side, mi, side)
		}
	}
	if mi := methodByWire(m, "client", "session/prompt"); mi != nil {
		t.Errorf("methodByWire(client, session/prompt) = %+v, want nil: it is the agent's", mi)
	}
}

// TestNonEmptyArraysRules requires a non-empty rule to give its property's
// field a CheckNonEmpty in its type's Validate, required or optional, a rule
// whose definition or property the schema lacks to apply nothing, and the
// table's checks and Build's to refuse a rule they cannot use
// (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D6).
func TestNonEmptyArraysRules(t *testing.T) {
	t.Parallel()
	defs := strings.Replace(protocolDefs, `"Update":`, clearedDefs+`"Update":`, 1)
	const src = "Replace the items collection."
	build := func(rules ...PatchRule) (*Model, error) {
		p := testProtocol()
		p.NonEmptyArrays = rules
		return Build(Input{Meta: protocolMeta(), Schema: schemaOf(t, defs), Protocol: p})
	}
	m, err := build(PatchRule{"Cleared", "items", src}, PatchRule{"Cleared", "need", src}, PatchRule{"Cleared", "nope", src},
		PatchRule{"Nope", "items", src})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	if v := m.Type("Cleared").Validation; v != nil {
		for _, c := range v.Checks {
			if c.Kind == CheckNonEmpty {
				keys = append(keys, c.Key)
			}
		}
	}
	if !slices.Equal(keys, []string{"items", "need"}) {
		t.Errorf("non-empty checks on %v, want items and need", keys)
	}
	for _, tt := range []struct {
		name string
		rule PatchRule
		want string
	}{
		{"not an array", PatchRule{"Cleared", "text", src}, "Cleared.text: a non-empty rule needs an array property, not string"},
		{"not stated", PatchRule{"Cleared", "other", src}, `Cleared.other: its description does not state "Replace the items collection."`},
		{"no source", PatchRule{"Cleared", "items", ""}, "non-empty rule \"Cleared\".\"items\": it needs a definition, a property, and a source"},
	} {
		if _, err := build(tt.rule); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Build = %v, want an error containing %q", tt.name, err, tt.want)
		}
	}
	if _, err := build(PatchRule{"Cleared", "items", src}, PatchRule{"Cleared", "items", src}); err == nil ||
		!strings.Contains(err.Error(), "non-empty rule Cleared.items: two rules") {
		t.Errorf("two rules: Build = %v", err)
	}
}
