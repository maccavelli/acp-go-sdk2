package acp

import (
	"encoding/json"
	"errors"
	"strconv"
	"testing"
)

// TestSystemPromptContentNonEmpty requires the one non-empty array of acp at
// schema 1.35.0, SystemPrompt.content, required and not nullable, to fail
// Validate when it is null, unset or empty, and a session/new that omits
// systemPrompt, or carries content, to pass
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D10, rows S29 and S30).
func TestSystemPromptContentNonEmpty(t *testing.T) {
	t.Parallel()
	minItems := func(err error) bool {
		var ve *ValidationError
		return errors.As(err, &ve) && ve.Rule == RuleMinItems && ve.Field == "content"
	}
	for _, tt := range []struct {
		name string
		v    SystemPrompt
	}{
		{"unset", SystemPrompt{Mode: SystemPromptModeAppend}},
		{"empty", SystemPrompt{Mode: SystemPromptModeAppend, Content: []ContentBlock{}}},
	} {
		if err := tt.v.Validate(); !minItems(err) {
			t.Errorf("%s: Validate = %v, want a RuleMinItems error on content", tt.name, err)
		}
	}
	var null SystemPrompt
	if err := json.Unmarshal([]byte(`{"mode":"append","content":null}`), &null); err != nil {
		t.Fatal(err)
	}
	if err := null.Validate(); !minItems(err) {
		t.Errorf("content null: Validate = %v, want a RuleMinItems error on content", err)
	}
	cwd := strconv.Quote(absPath("w"))
	for _, tt := range []struct{ name, in string }{
		{"systemPrompt omitted", `{"cwd":` + cwd + `,"mcpServers":[]}`},
		{"content set", `{"cwd":` + cwd + `,"mcpServers":[],"systemPrompt":{"mode":"append","content":[{"type":"text","text":"be brief"}]}}`},
	} {
		var req NewSessionRequest
		if err := json.Unmarshal([]byte(tt.in), &req); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if err := req.Validate(); err != nil {
			t.Errorf("%s: Validate = %v, want nil", tt.name, err)
		}
	}
}
