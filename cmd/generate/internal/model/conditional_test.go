package model

import (
	"maps"
	"slices"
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
		// A property under a catch-all's not is not a field: nothing checks
		// it (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md, row S12).
		{"a property under not", `{"T":{"type":"object","properties":{"k":{"type":"string"}},"required":["k"],"anyOf":[` +
			`{"type":"object","properties":{"k":{"const":"a","type":"string"}},"required":["k"]},` +
			`{"title":"other","type":"object","properties":{"k":{"type":"string"}},"required":["k"],"additionalProperties":true,` +
			`"not":{"anyOf":[{"properties":{"k":{"const":"a","type":"string"},"p":{"type":"array"%s}},"required":["k"]}]}}]}}`},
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

// TestMinItemsOnEveryCheckedProperty requires minItems 1 on a property of any
// node the model builds a struct from, an inline variant, a nested inline
// object, or a union definition, to build and to be checked as a non-empty
// array on the struct that holds the field
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md, D2,
// row S11).
func TestMinItemsOnEveryCheckedProperty(t *testing.T) {
	t.Parallel()
	const arr = `{"type":"array","items":{"type":"string"},"minItems":1}`
	for _, tt := range []struct {
		name, defs string
		want       []string
	}{
		{"an inline variant's property", `{"T":{"type":"object","properties":{"k":{"type":"string"}},"required":["k"],"anyOf":[` +
			`{"type":"object","properties":{"k":{"const":"a","type":"string"},"p":` + arr + `},"required":["k"]},` +
			`{"type":"object","properties":{"k":{"const":"b","type":"string"}},"required":["k"]}]}}`, []string{"TA.p"}},
		{"a nested inline object's property", `{"T":{"type":"object","properties":{"o":{"type":"object","properties":{"p":` + arr + `}}}}}`,
			[]string{"TO.p"}},
		{"a union's own property, inline variants", `{"T":{"type":"object","properties":{"k":{"type":"string"},"p":` + arr + `},"required":["k"],"anyOf":[` +
			`{"type":"object","properties":{"k":{"const":"a","type":"string"}},"required":["k"]},` +
			`{"type":"object","properties":{"k":{"const":"b","type":"string"}},"required":["k"]}]}}`, []string{"TA.p", "TB.p"}},
		{"a union's own property, referenced members", `{"A":{"type":"object","properties":{"a":{"type":"string"}}},"B":{"type":"object","properties":{"b":{"type":"string"}}},` +
			`"T":{"type":"object","properties":{"p":` + arr + `},"anyOf":[{"$ref":"#/$defs/A"},{"$ref":"#/$defs/B"}]}}`, []string{"T.p"}},
	} {
		m, err := buildDefs(t, tt.defs)
		if err != nil {
			t.Errorf("%s: err = %v, want nil", tt.name, err)
			continue
		}
		var got []string
		add := func(v *Validation, owner string) {
			if v == nil {
				return
			}
			for _, c := range v.Checks {
				if c.Kind == CheckNonEmpty {
					got = append(got, owner+"."+c.Key)
				}
			}
		}
		typ := m.Type("T")
		add(typ.Validation, typ.Name)
		for _, ns := range typ.NestedStructs {
			add(ns.Validation, ns.Name)
		}
		for _, vi := range typ.Variants {
			if vi.Inline != nil {
				add(vi.Inline.Validation, vi.TypeName)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: non-empty checks %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestNonEmptyAllowsNil requires a non-empty check to pass a nil array where
// the schema lets the array be absent or null, and to fail it only where the
// array is required and not nullable
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D10, rows S25 to S29).
func TestNonEmptyAllowsNil(t *testing.T) {
	t.Parallel()
	m, err := buildDefs(t, `{"T":{"type":"object","required":["p","r"],"properties":{
		"p":{"type":"array","items":{"type":"string"},"minItems":1},
		"q":{"type":["array","null"],"items":{"type":"string"},"minItems":1},
		"r":{"type":["array","null"],"items":{"type":"string"},"minItems":1},
		"s":{"type":"array","items":{"type":"string"},"minItems":1}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range m.Type("T").Validation.Checks {
		if c.Kind == CheckNonEmpty {
			got[c.Key] = c.AllowNil
		}
	}
	want := map[string]bool{"p": false, "q": true, "r": true, "s": true}
	if !maps.Equal(got, want) {
		t.Errorf("AllowNil by key %v, want %v", got, want)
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
