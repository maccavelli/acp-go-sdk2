package unstable

import (
	"encoding/json"
	"fmt"

	acp "github.com/maccavelli/acp-go-sdk2"
)

// The names this package held for what ACP schema 1.34.0 made stable, kept so
// a program that used them still compiles. Package acp declares each now
// (docs/decisions/0059-MADR-promote-stable-subagents-and-plan-operations.md,
// D9).

// SessionReference is acp.SessionReference.
//
// Deprecated: the ACP schema made it stable; use acp.SessionReference.
type SessionReference = acp.SessionReference

// ToolCallContentSession is acp.ToolCallContentSession, the "session" variant
// of acp.ToolCallContent.
//
// Deprecated: the ACP schema made it stable; use acp.ToolCallContentSession,
// which acp.ToolCallContent's Session field holds.
type ToolCallContentSession = acp.ToolCallContentSession

// DecodeToolCallContentSession decodes raw, the JSON of a "session"
// tool-call content, into its type, as it did while acp kept that variant in
// ToolCallContent's Unknown.
//
// Deprecated: acp.ToolCallContent decodes the variant into its Session field;
// read that.
func DecodeToolCallContentSession(raw json.RawMessage) (ToolCallContentSession, error) {
	var v ToolCallContentSession
	var tag struct {
		Value string `json:"type"`
	}
	if err := json.Unmarshal(raw, &tag); err != nil {
		return v, fmt.Errorf("ToolCallContent variant Session: %w", err)
	}
	if tag.Value != "session" {
		return v, fmt.Errorf("ToolCallContent variant Session: type is %q, not \"session\"", tag.Value)
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("ToolCallContent variant Session: %w", err)
	}
	return v, nil
}
