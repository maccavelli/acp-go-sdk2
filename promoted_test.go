package acp

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// The subagent and plan-operation API ACP schema 1.34.0 made stable
// (0059-MADR-promote-stable-subagents-and-plan-operations.md).

// TestPromotedAbsolutePaths requires SubagentUpdate's cwd and each of its
// additionalDirectories, and PlanMarkdown's path, to be absolute (row S9).
func TestPromotedAbsolutePaths(t *testing.T) {
	t.Parallel()
	abs, rel := testAbsPath("child"), "child"
	refused := func(name string, err error) {
		t.Helper()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Rule != RuleAbsolutePath {
			t.Errorf("%s: Validate = %v, want a RuleAbsolutePath ValidationError", name, err)
		}
	}
	accepted := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: Validate = %v, want nil", name, err)
		}
	}
	refused("relative cwd", (&SubagentUpdate{SessionId: "c", Cwd: PatchValue(rel)}).Validate())
	refused("a relative root", (&SubagentUpdate{SessionId: "c", AdditionalDirectories: PatchValue([]string{abs, rel})}).Validate())
	refused("a relative plan path", (&PlanMarkdown{PlanId: "p", Content: "c", Path: &rel}).Validate())
	accepted("absolute cwd and roots", (&SubagentUpdate{SessionId: "c", Cwd: PatchValue(abs), AdditionalDirectories: PatchValue([]string{abs})}).Validate())
	accepted("cleared cwd", (&SubagentUpdate{SessionId: "c", Cwd: PatchNull[string]()}).Validate())
	accepted("an absolute plan path", (&PlanMarkdown{PlanId: "p", Content: "c", Path: &abs}).Validate())
	refused("relative cwd sent as an update", UpdateSubagentWith(rel).Validate())
}

// UpdateSubagentWith is UpdateSubagent with cwd set, for the variant's own Validate.
func UpdateSubagentWith(cwd string) *SessionUpdate {
	u := UpdateSubagent("c")
	u.SubagentUpdate.Cwd = PatchValue(cwd)
	return &u
}

// TestPromotedPatchFields requires the four new patch properties to keep
// omission, null and a value apart, both ways; cwd and additionalDirectories,
// which the schema does not let default on error, to refuse a malformed value,
// and the message ids, which it does, to read one as absent (rows S10 and
// deviation 1 of 0059-PLAN-promote-stable-subagents-and-plan-operations.md).
func TestPromotedPatchFields(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, raw string
		state     func(any) string
	}{
		{"cwd", `"/a"`, func(v any) string { return patchStateOf(v.(*SubagentUpdate).Cwd) }},
		{"additionalDirectories", `["/a"]`, func(v any) string { return patchStateOf(v.(*SubagentUpdate).AdditionalDirectories) }},
		{"senderMessageId", `"m0"`, func(v any) string { return patchStateOf(v.(*SessionMessage).SenderMessageId) }},
		{"recipientMessageId", `"m1"`, func(v any) string { return patchStateOf(v.(*SessionMessage).RecipientMessageId) }},
	}
	for _, c := range cases {
		head, fresh := `{"sessionId":"c"`, func() any { return &SubagentUpdate{} }
		if strings.HasSuffix(c.name, "MessageId") {
			head, fresh = `{"messageId":"m"`, func() any { return &SessionMessage{} }
		}
		for want, body := range map[string]string{"absent": head + `}`, "null": head + `,"` + c.name + `":null}`, "value": head + `,"` + c.name + `":` + c.raw + `}`} {
			v := fresh()
			if err := json.Unmarshal([]byte(body), v); err != nil {
				t.Errorf("%s %s: %v", c.name, want, err)
				continue
			}
			if got := c.state(v); got != want {
				t.Errorf("%s: %s decodes as %s", c.name, body, got)
			}
			out, err := json.Marshal(v)
			var got, sent map[string]any
			if err == nil {
				err = errors.Join(json.Unmarshal(out, &got), json.Unmarshal([]byte(body), &sent))
			}
			if err != nil || !reflect.DeepEqual(got, sent) {
				t.Errorf("%s: %s re-encodes as %s, %v", c.name, body, out, err)
			}
		}
	}
	for _, body := range []string{`{"sessionId":"c","cwd":5}`, `{"sessionId":"c","additionalDirectories":"x"}`} {
		if err := json.Unmarshal([]byte(body), &SubagentUpdate{}); err == nil {
			t.Errorf("%s decodes; the schema gives it no default on error", body)
		}
	}
	var m SessionMessage
	if err := json.Unmarshal([]byte(`{"messageId":"m","senderMessageId":5}`), &m); err != nil || !m.SenderMessageId.IsZero() {
		t.Errorf("a malformed senderMessageId: %v, %+v; want it read as absent", err, m.SenderMessageId)
	}
}

// patchStateOf names p's state.
func patchStateOf[T any](p Patch[T]) string {
	switch {
	case p.IsZero():
		return "absent"
	case p.IsNull():
		return "null"
	}
	return "value"
}

// TestBooleanSetterRefusesAString pins what schema 1.35.0's not on the
// value_id variant states and this SDK already did: a boolean setter with a
// string payload fails to decode, and a value with no type is value_id (row S11).
func TestBooleanSetterRefusesAString(t *testing.T) {
	t.Parallel()
	var r SetSessionConfigOptionRequest
	if err := json.Unmarshal([]byte(`{"sessionId":"s","configId":"c","type":"boolean","value":"true"}`), &r); err == nil {
		t.Errorf("a boolean setter with a string payload decodes as %+v", r)
	}
	r = SetSessionConfigOptionRequest{}
	if err := json.Unmarshal([]byte(`{"sessionId":"s","configId":"c","value":"v"}`), &r); err != nil || r.Kind() != "value_id" {
		t.Errorf("a value with no type: %v, kind %q", err, r.Kind())
	}
}
