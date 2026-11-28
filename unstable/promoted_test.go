package unstable

import (
	"encoding/json"
	"errors"
	"testing"

	acp "github.com/maccavelli/acp-go-sdk2"
)

// TestPromotedNamesStillCompile requires the names this package held for
// what ACP schema 1.34.0 made stable to keep compiling as acp's types, and
// DecodeToolCallContentSession to decode as it did
// (docs/decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md,
// D9, row S22).
func TestPromotedNamesStillCompile(t *testing.T) {
	t.Parallel()
	// Values of the old names are acp's types.
	same := func(ref acp.SessionReference, content acp.ToolCallContentSession) bool {
		return ref.SessionId == content.SessionId
	}
	if !same(SessionReference{SessionId: "child"}, ToolCallContentSession{SessionId: "child", Type: "session"}) {
		t.Fatal("the aliases do not hold acp's fields")
	}
	got, err := DecodeToolCallContentSession(json.RawMessage(`{"type":"session","sessionId":"child","_meta":{"k":"v"}}`))
	if err != nil || got.SessionId != "child" || got.Type != "session" || got.Meta["k"] != "v" {
		t.Errorf("DecodeToolCallContentSession = %+v, %v", got, err)
	}
	for _, raw := range []string{`{"type":"terminal","terminalId":"t"}`, `{"type":"diff","sessionId":"child"}`, `{"type":"session"}`, `[]`} {
		if _, err := DecodeToolCallContentSession(json.RawMessage(raw)); err == nil {
			t.Errorf("DecodeToolCallContentSession(%s) = nil error", raw)
		}
	}
	// acp decodes the variant itself now.
	var c acp.ToolCallContent
	if err := json.Unmarshal([]byte(`{"type":"session","sessionId":"child"}`), &c); err != nil || c.Session == nil || c.Kind() != "session" {
		t.Errorf("acp.ToolCallContent: %+v, %v", c, err)
	}
}

// TestPromptSuggestionNeedsAPrompt requires the unstable schema's minItems 1
// on PromptSuggestion's prompt to be checked (0059-MADR, D4, row S12).
func TestPromptSuggestionNeedsAPrompt(t *testing.T) {
	t.Parallel()
	var ve *acp.ValidationError
	if err := (&PromptSuggestion{}).Validate(); !errors.As(err, &ve) || ve.Rule != acp.RuleMinItems {
		t.Errorf("an empty prompt: Validate = %v, want a RuleMinItems ValidationError", err)
	}
	ok := PromptSuggestion{Prompt: []acp.ContentBlock{acp.TextBlock("go on")}}
	if err := ok.Validate(); err != nil {
		t.Errorf("one block: Validate = %v", err)
	}
}
