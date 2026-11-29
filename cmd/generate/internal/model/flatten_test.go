package model

import (
	"strings"
	"testing"
)

// flatDefs is StateUpdate's idle variant over IdleStateUpdate at schema
// 1.35.0, cut down: union S's "idle" variant is an allOf of union B, keyed by
// k, whose members are a plain value, an allOf of E that adds err, a
// catch-all that keeps its keys, and a none. %A replaces member a's
// properties after its k, %N the none member's after its k, %E is E's
// definition, %X adds a member to B and %S a variant to S.
const flatDefs = `{
 "B":{"type":"object","properties":{"_meta":{"type":["object","null"]},"k":{"type":["string","null"]}},"anyOf":[
  {"type":"object","properties":{"k":{"const":"a","type":"string"}%A},"required":["k"]},
  {"type":"object","allOf":[{"$ref":"#/$defs/E"}],"properties":{"k":{"const":"e","type":"string"}},"required":["k"]},
  {"title":"other","type":"object","additionalProperties":true,"properties":{"k":{"type":"string"}},"required":["k"],
   "not":{"anyOf":[{"properties":{"k":{"const":"a","type":"string"}},"required":["k"],"type":"object"},
                   {"properties":{"k":{"const":"e","type":"string"}},"required":["k"],"type":"object"}]}},
  {"title":"none","type":"object","properties":{"k":{"type":"null"}%N}}%X]},
 "E":%E,
 "S":{"anyOf":[
  {"type":"object","allOf":[{"$ref":"#/$defs/B"}],"properties":{"s":{"const":"idle","type":"string"}},"required":["s"]},
  {"type":"object","properties":{"s":{"const":"run","type":"string"}},"required":["s"]}%S]}}`

// flatE is ErrorStopReason, whose error is lenient, as every gated property
// must be (row S32).
const flatE = `{"type":"object","properties":{"err":{"type":["string","null"],"x-deserialize-default-on-error":true}}}`

func flatFixture(a, e string) string { return flatFixtureX(a, e, "") }

// flatFixtureX adds x, a member of B, after the none member.
func flatFixtureX(a, e, x string) string { return flatFixtureAll(a, e, x, "", "") }

// flatFixtureAll fills every placeholder of flatDefs.
func flatFixtureAll(a, e, x, n, s string) string {
	return strings.NewReplacer("%A", a, "%E", e, "%X", x, "%N", n, "%S", s).Replace(flatDefs)
}

// TestVariantOverAUnionRefusesWhatItCannotHold requires a variant that is an
// allOf of a union with inline members to hold the members' own properties,
// at the pin's shape, and to be refused, naming what it cannot hold,
// otherwise (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D7 and D11, rows S7', S22 and S32 to S36).
func TestVariantOverAUnionRefusesWhatItCannotHold(t *testing.T) {
	t.Parallel()
	m, err := buildDefs(t, flatFixture("", flatE))
	if err != nil {
		t.Fatalf("the pin's shape: %v", err)
	}
	var idle *Variant
	for _, vi := range m.Type("S").Variants {
		if vi.DiscValue == "idle" {
			idle = vi
		}
	}
	if idle == nil || idle.Inline == nil {
		t.Fatal("S has no inline idle variant")
	}
	var keys []string
	for _, f := range idle.Inline.Fields {
		keys = append(keys, f.Key)
	}
	if got := strings.Join(keys, ","); got != "_meta,err,k,s" {
		t.Errorf("the idle variant's fields %s, want _meta,err,k,s", got)
	}
	if !idle.Inline.KeepExtra {
		t.Error("the idle variant keeps no Extra, want the catch-all's keys kept")
	}
	const lenient = `"x-deserialize-default-on-error":true`
	for _, tt := range []struct{ name, a, e, x, n, s, want string }{
		{"a key two members type differently", `,"err":{"type":"integer"}`, flatE, "", "", "", `two members of B declare "err" differently`},
		{"a member's differing _meta", `,"_meta":{"type":"object"}`, flatE, "", "", "", `declares "_meta", which B declares otherwise`},
		{"a member that is a union after its allOf", "",
			`{"type":"object","properties":{"t":{"type":"string"}},"required":["t"],"anyOf":[` +
				`{"type":"object","properties":{"t":{"const":"p","type":"string"},"p":{"type":"string",` + lenient + `}},"required":["t"]},` +
				`{"type":"object","properties":{"t":{"const":"q","type":"string"}},"required":["t"]}]}`,
			"", "", "", "is a union after its allOf is expanded"},
		{"an added key the variant declares", `,"s":{"type":"string"}`, flatE, "", "", "", `a member of B adds "s", which the variant declares`},
		{"an added key that is not lenient", "", `{"type":"object","properties":{"err":{"type":["string","null"]}}}`, "", "", "",
			`a member of B adds "err" without x-deserialize-default-on-error`},
		{"an added key that becomes Extra", `,"extra":{"type":["string","null"],` + lenient + `}`, flatE, "", "", "",
			`property "extra" becomes field Extra`},
		{"a catch-all over the union", "", flatE, "", "",
			`,{"title":"other","type":"object","additionalProperties":true,"allOf":[{"$ref":"#/$defs/B"}],"properties":{"s":{"type":"string"}},"required":["s"],` +
				`"not":{"anyOf":[{"properties":{"s":{"const":"idle","type":"string"}},"required":["s"],"type":"object"},` +
				`{"properties":{"s":{"const":"run","type":"string"}},"required":["s"],"type":"object"}]}}`,
			"keeps its own undeclared keys"},
		{"a member without a discriminator value", "", flatE, "", `,"z":{"type":["string","null"],` + lenient + `}`, "",
			`declares "z" and has no discriminator value`},
	} {
		_, err := buildDefs(t, flatFixtureAll(tt.a, tt.e, tt.x, tt.n, tt.s))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want one containing %q", tt.name, err, tt.want)
		}
	}
	// A union without a discriminator.
	_, err = buildDefs(t, `{"B":{"anyOf":[{"type":"object","properties":{"x":{"type":"string"}},"required":["x"]},`+
		`{"type":"object","properties":{"y":{"type":"string"}},"required":["y"]}]},`+
		`"S":{"anyOf":[{"type":"object","allOf":[{"$ref":"#/$defs/B"}],"properties":{"s":{"const":"idle","type":"string"}},"required":["s"]},`+
		`{"type":"object","properties":{"s":{"const":"run","type":"string"}},"required":["s"]}]}}`)
	if want := "a union without a discriminator"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("a union without a discriminator: err = %v, want one containing %q", err, want)
	}
	// A member that is not an object: B, the discriminated union, refuses it
	// before the idle variant meets it, which flattenVariant's own check
	// backs (it reads only a union with a discriminator).
	_, err = buildDefs(t, flatFixtureX("", flatE, `,{"title":"list","type":"array","items":{"type":"string"}}`))
	if want := `B variant 5: a variant of a union discriminated by "k" must be an object`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("a member that is not an object: err = %v, want one containing %q", err, want)
	}
}
