package acp

import (
	"encoding/json"
	"testing"
)

// idleRoundTrip decodes in as a T and encodes it again, failing t on an error.
func idleRoundTrip[T any](t *testing.T, in string) string {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(in), &v); err != nil {
		t.Fatalf("decode %s: %v", in, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode %s: %v", in, err)
	}
	return string(out)
}

// specIdleError is the example of docs/protocol/v1/subagents.mdx at schema
// 1.35.0: a failure that ends a child's foreground work.
const specIdleError = `{"state":"idle","stopReason":"error","error":{"code":-32000,"message":"Authentication required"}}`

// TestIdleStateKeepsTheErrorObject requires the error object the
// specification puts on an idle state to survive a decode and an encode, as
// a StateUpdate and inside a subagent_update, and an absent, null or
// malformed one to be no error object
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// rows S1', S4', S6').
func TestIdleStateKeepsTheErrorObject(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, in, want string }{
		{"the specification's example", specIdleError, specIdleError},
		{"error absent", `{"state":"idle","stopReason":"error"}`, `{"state":"idle","stopReason":"error"}`},
		{"error null", `{"state":"idle","stopReason":"error","error":null}`, `{"state":"idle","stopReason":"error"}`},
		{"error not an object", `{"state":"idle","stopReason":"error","error":"x"}`, `{"state":"idle","stopReason":"error"}`},
	} {
		if got := idleRoundTrip[StateUpdate](t, tt.in); !sameJSON(t, []byte(got), []byte(tt.want)) {
			t.Errorf("%s: StateUpdate %s encodes as %s, want %s", tt.name, tt.in, got, tt.want)
		}
	}
	update := `{"sessionUpdate":"subagent_update","sessionId":"child","state":` + specIdleError + `}`
	if got := idleRoundTrip[SessionUpdate](t, update); !sameJSON(t, []byte(got), []byte(update)) {
		t.Errorf("subagent_update %s encodes as %s", update, got)
	}
}

// TestIdleStateKeepsAnUnknownStopReasonsPayload requires an idle state to
// decode as IdleStateUpdate does: under a stop reason no member names, the
// empty string included, its undeclared keys, an error object among them,
// are kept and sent back; under a named one, or with the stop reason absent
// or null, they are dropped
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D5, rows S2', S3', S18 to S20).
func TestIdleStateKeepsAnUnknownStopReasonsPayload(t *testing.T) {
	t.Parallel()
	const extra = `,"error":{"code":1,"message":"m"},"detail":"kept?"`
	for _, tt := range []struct{ name, in, want string }{
		{"unknown", `{"state":"idle","stopReason":"_x"` + extra + `}`, `{"state":"idle","stopReason":"_x"` + extra + `}`},
		{"empty", `{"state":"idle","stopReason":""` + extra + `}`, `{"state":"idle","stopReason":""` + extra + `}`},
		{"named", `{"state":"idle","stopReason":"end_turn"` + extra + `}`, `{"state":"idle","stopReason":"end_turn"}`},
		{"absent", `{"state":"idle"` + extra + `}`, `{"state":"idle"}`},
		{"null", `{"state":"idle","stopReason":null` + extra + `}`, `{"state":"idle"}`},
	} {
		if got := idleRoundTrip[StateUpdate](t, tt.in); !sameJSON(t, []byte(got), []byte(tt.want)) {
			t.Errorf("%s: StateUpdate %s encodes as %s, want %s", tt.name, tt.in, got, tt.want)
		}
	}
}

// TestIdleStateNonStringStopReason requires an idle state whose stopReason is
// not a string to decode as v1.37.0 decodes it, with no error: no stop reason,
// no error object and no kept keys
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D9, row S24).
func TestIdleStateNonStringStopReason(t *testing.T) {
	t.Parallel()
	in := `{"state":"idle","stopReason":5,"error":{"code":1,"message":"m"},"detail":"x"}`
	if got := idleRoundTrip[StateUpdate](t, in); !sameJSON(t, []byte(got), []byte(`{"state":"idle"}`)) {
		t.Errorf("StateUpdate %s encodes as %s, want {\"state\":\"idle\"}", in, got)
	}
}
