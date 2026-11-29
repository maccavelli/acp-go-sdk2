package acp

import (
	"encoding/json"
	"testing"
)

// TestIdleStateErrorField requires the decoded error object in
// StateUpdateIdle.Error, and a typed send to write Error as set beside any
// stop reason, refusing nothing
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// rows S1' and S5').
func TestIdleStateErrorField(t *testing.T) {
	t.Parallel()
	var su StateUpdate
	if err := json.Unmarshal([]byte(specIdleError), &su); err != nil {
		t.Fatal(err)
	}
	if su.Idle == nil || su.Idle.Error == nil || su.Idle.Error.Code != -32000 || su.Idle.Error.Message != "Authentication required" {
		t.Fatalf("decoded %+v, want Idle.Error -32000 \"Authentication required\"", su.Idle)
	}
	if su.Idle.Extra != nil {
		t.Errorf("Extra = %v under stop reason error, want nil", su.Idle.Extra)
	}
	end := "end_turn"
	sent := NewStateUpdateIdle()
	sent.Idle.StopReason, sent.Idle.Error = &end, &Error{Code: -32000, Message: "m"}
	if err := sent.Validate(); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}
	out, err := json.Marshal(sent)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"state":"idle","stopReason":"end_turn","error":{"code":-32000,"message":"m"}}`; !sameJSON(t, out, []byte(want)) {
		t.Errorf("sent %s, want %s", out, want)
	}
}
