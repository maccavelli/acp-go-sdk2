package model

import (
	"strings"
	"testing"
)

// The keywords and shapes schema 1.35.0 brings
// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D4).

// TestMinItemsOneIsNonEmpty requires minItems 1 on an array property to be
// checked as a non-empty array, as a non-empty rule of the protocol table is
// (row S12), and any other bound, or minItems where no array is, refused.
func TestMinItemsOneIsNonEmpty(t *testing.T) {
	t.Parallel()
	m, err := buildDefs(t, `{"T":{"type":"object","required":["p"],"properties":{
		"p":{"type":"array","items":{"type":"string"},"minItems":1},
		"q":{"type":["array","null"],"items":{"type":"string"},"minItems":1}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	if v := m.Type("T").Validation; v != nil {
		for _, c := range v.Checks {
			if c.Kind == CheckNonEmpty {
				got[c.Key] = true
			}
		}
	}
	if !got["p"] || !got["q"] {
		t.Errorf("non-empty checks %v, want p and q", got)
	}
	for _, tt := range []struct{ name, defs, want string }{
		{"minItems 2", `{"T":{"type":"object","properties":{"p":{"type":"array","items":{"type":"string"},"minItems":2}}}}`, "minItems 2"},
		{"minItems on a string", `{"T":{"type":"object","properties":{"p":{"type":"string","minItems":1}}}}`, "minItems"},
		{"minItems under items", `{"T":{"type":"object","properties":{"p":{"type":"array","items":{"type":"array","items":{"type":"string"},"minItems":1}}}}}`, "minItems"},
	} {
		if _, err := buildDefs(t, tt.defs); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want one naming %q", tt.name, err, tt.want)
		}
	}
}

// TestMinItemsOnlyOnAProperty requires minItems on a definition or on a
// union variant to be refused: only a property's field is checked (row S31).
func TestMinItemsOnlyOnAProperty(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, defs string }{
		{"a definition", `{"T":{"type":"object","properties":{"a":{"type":"string"}}%s}}`},
		{"a variant", `{"T":{"oneOf":[{"title":"list","type":"array","items":{"type":"string"}%s},{"title":"one","type":"string"}]}}`},
	} {
		// The control: without minItems the shape builds.
		if _, err := buildDefs(t, strings.Replace(tt.defs, "%s", "", 1)); err != nil {
			t.Fatalf("%s without minItems: %v", tt.name, err)
		}
		if _, err := buildDefs(t, strings.Replace(tt.defs, "%s", `,"minItems":1`, 1)); err == nil || !strings.Contains(err.Error(), "minItems") {
			t.Errorf("%s: err = %v, want minItems refused", tt.name, err)
		}
	}
}

// TestIfThenRefusedWhereBuilt requires if and then on a definition the model
// builds to be refused: nothing generated would check the condition
// (row S13).
func TestIfThenRefusedWhereBuilt(t *testing.T) {
	t.Parallel()
	_, err := buildDefs(t, `{"T":{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"}},
		"if":{"properties":{"a":{"type":"string"}},"required":["a"]},"then":{"required":["b"]}}}`)
	if err == nil || !strings.Contains(err.Error(), "T: if or then") {
		t.Errorf("err = %v, want T's if or then refused", err)
	}
}

// siblingNotDefs is SetSessionConfigOptionRequest's shape at 1.35.0: the
// key-less value_id variant excludes the boolean variant's discriminator
// value with not.
const siblingNotDefs = `{"T":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"],"anyOf":[
	{"type":"object","properties":{"type":{"type":"string","const":"boolean"},"value":{"type":"boolean"}},"required":["type","value"]},
	{"title":"value_id","type":"object","properties":{"value":{"type":"string"}},"required":["value"],
	 "not":%s}]}}`

// TestNotNegatingASiblingDiscriminator requires a not on a variant that is not
// the catch-all to be accepted when it excludes exactly another variant's
// discriminator value, which the decoder routes to that variant already, and
// refused otherwise, as before (row S14).
func TestNotNegatingASiblingDiscriminator(t *testing.T) {
	t.Parallel()
	if _, err := buildDefs(t, strings.Replace(siblingNotDefs, "%s", `{"properties":{"type":{"const":"boolean"}},"required":["type"]}`, 1)); err != nil {
		t.Errorf("the sibling's discriminator negated: %v", err)
	}
	for _, not := range []string{
		`{"properties":{"type":{"const":"other"}},"required":["type"]}`,
		`{"properties":{"value":{"const":"x"}},"required":["value"]}`,
		`{"properties":{"type":{"const":"boolean"}}}`,
		`{"required":["type"]}`,
	} {
		_, err := buildDefs(t, strings.Replace(siblingNotDefs, "%s", not, 1))
		if err == nil || !strings.Contains(err.Error(), "not or unevaluatedProperties on a variant that is not the union's catch-all") {
			t.Errorf("not %s: err = %v, want the refusal", not, err)
		}
	}
}
