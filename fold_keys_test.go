package acp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestFoldKeysMatchesEncodingJSON requires foldKeys to give each name the value
// encoding/json gives the struct field of that name, and to keep only the keys
// no name matches (0011-MADR-harden-code-generator-engine.md, "Found in step 8
// and decided"): keys in other cases, Unicode folds, escaped keys, and several
// matching keys in either order.
func TestFoldKeysMatchesEncodingJSON(t *testing.T) {
	t.Parallel()
	type fields struct {
		Kind json.RawMessage `json:"kind"`
		Id   json.RawMessage `json:"toolCallId"`
		S    json.RawMessage `json:"s"`
	}
	names := []string{"kind", "toolCallId", "s"}
	for _, in := range []string{
		`{}`,
		`{"kind":1,"toolCallId":2,"s":3}`,
		`{"KIND":1,"TOOLCALLID":2,"S":3}`,
		`{"kind":1,"KIND":2}`,
		`{"KIND":2,"kind":1}`,
		`{"Kind":1,"kInD":2,"kind":3}`,
		`{"kind":1,"kind":2}`,
		"{\"Kind\":1}",
		"{\"ſ\":1}",
		`{"Kind":1}`,
		`{"tool_call_id":1,"toolcallid":2}`,
		`{"other":1,"Other":2,"KIND":3}`,
		`{"kind":null,"Kind":1}`,
		`{"Kind":1,"kind":null}`,
	} {
		var want fields
		if err := json.Unmarshal([]byte(in), &want); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(in), &m); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		foldKeys([]byte(in), m, names...)
		for i, got := range []json.RawMessage{m["kind"], m["toolCallId"], m["s"]} {
			w := []json.RawMessage{want.Kind, want.Id, want.S}[i]
			if string(got) != string(w) {
				t.Errorf("%s: %s is %s, encoding/json gives %s", in, names[i], got, w)
			}
		}
		for k := range m {
			for _, n := range names {
				if k != n && strings.EqualFold(k, n) {
					t.Errorf("%s: key %q is kept beside %q", in, k, n)
				}
			}
		}
	}
}

// TestStateUpdateIdleFoldsKeys requires an idle state's keys read as
// encoding/json reads a field's name, under case folding: the case picked
// from the folded stopReason, Error read from ERROR under error, and Extra
// keeping an undeclared key as received and never a declared one
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D6, row S21).
func TestStateUpdateIdleFoldsKeys(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, in  string
		errorSet  bool
		wantExtra map[string]string
	}{
		{"error in other spellings", `{"State":"idle","STOPREASON":"error","ERROR":{"code":1,"message":"m"}}`, true, nil},
		{"unknown, kept as received", `{"state":"idle","StopReason":"_x","ERROR":1,"Detail":2}`, false, map[string]string{"ERROR": "1", "Detail": "2"}},
		{"named, folded", `{"state":"idle","STOPREASON":"end_turn","Detail":1}`, false, nil},
	} {
		var su StateUpdate
		if err := json.Unmarshal([]byte(tt.in), &su); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if su.Idle == nil {
			t.Fatalf("%s: not decoded as idle", tt.name)
		}
		if (su.Idle.Error != nil) != tt.errorSet {
			t.Errorf("%s: Error = %v, want set %v", tt.name, su.Idle.Error, tt.errorSet)
		}
		var got map[string]string
		if su.Idle.Extra != nil {
			got = map[string]string{}
			for k, v := range su.Idle.Extra {
				got[k] = string(v)
			}
		}
		if !reflect.DeepEqual(got, tt.wantExtra) {
			t.Errorf("%s: Extra = %v, want %v", tt.name, got, tt.wantExtra)
		}
	}
}
