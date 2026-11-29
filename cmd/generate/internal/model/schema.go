package model

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/load"
)

const (
	refPrefix        = "#/$defs/"
	schemaTypeObject = "object"
	schemaTypeString = "string"
	schemaTypeNull   = "null"
)

// expandAllOf merges JSON Schema allOf nodes into a shallow composite definition.
//
// ACP's schema frequently uses `allOf: [{"$ref": "#/$defs/Type"}]` so a property or union
// variant can attach local metadata (description/default/const constraints) while reusing
// a referenced shape.
//
// For codegen purposes we approximate allOf by merging object properties + required lists.
// We intentionally do not attempt to resolve semantic constraints beyond that.
func expandAllOf(schema *load.Schema, d *load.Definition) *load.Definition {
	if d == nil || len(d.AllOf) == 0 {
		return d
	}

	merged := *d
	// Avoid re-processing in recursive calls.
	merged.AllOf = nil
	merged.Properties = maps.Clone(d.Properties)
	merged.Required = slices.Clone(d.Required)
	reqSet := requiredSet(merged.Required)

	for _, part := range d.AllOf {
		if part == nil {
			continue
		}
		resolved := part
		if name, ok := strings.CutPrefix(part.Ref, refPrefix); ok && schema != nil {
			if def := schema.Defs[name]; def != nil {
				resolved = def
			}
		}
		resolved = expandAllOf(schema, resolved)

		copyMissingAllOfFields(&merged, resolved)

		if len(resolved.Properties) > 0 {
			if merged.Properties == nil {
				merged.Properties = make(map[string]*load.Definition)
			}
			for k, v := range resolved.Properties {
				if _, ok := merged.Properties[k]; !ok {
					merged.Properties[k] = v
				}
			}
		}
		for _, r := range resolved.Required {
			if !reqSet[r] {
				merged.Required = append(merged.Required, r)
				reqSet[r] = true
			}
		}
	}

	return &merged
}

func copyMissingAllOfFields(merged *load.Definition, resolved *load.Definition) {
	if merged.Type == nil && resolved.Type != nil {
		merged.Type = resolved.Type
	}
	if merged.Items == nil && resolved.Items != nil {
		merged.Items = resolved.Items
	}
	if merged.Ref == "" && resolved.Ref != "" {
		merged.Ref = resolved.Ref
	}
	if len(merged.Enum) == 0 && len(resolved.Enum) > 0 {
		merged.Enum = resolved.Enum
	}
	if len(merged.AnyOf) == 0 && len(resolved.AnyOf) > 0 {
		merged.AnyOf = resolved.AnyOf
	}
	if len(merged.OneOf) == 0 && len(resolved.OneOf) > 0 {
		merged.OneOf = resolved.OneOf
	}
}

// requiredSet returns the names in required as a set.
func requiredSet(required []string) map[string]bool {
	set := make(map[string]bool, len(required))
	for _, r := range required {
		set[r] = true
	}
	return set
}

// singleRefVariant returns the $ref when v is only an allOf wrapper around one $ref.
func singleRefVariant(v *load.Definition) string {
	if v.Type == nil &&
		len(v.Properties) == 0 &&
		len(v.Required) == 0 &&
		len(v.Enum) == 0 &&
		v.Items == nil &&
		len(v.AnyOf) == 0 &&
		len(v.OneOf) == 0 &&
		len(v.AllOf) == 1 &&
		v.AllOf[0] != nil &&
		v.AllOf[0].Ref != "" {
		return v.AllOf[0].Ref
	}
	return ""
}

// discriminatorKey returns the schema's discriminator property, or the first
// const property found on a variant, in sorted property order, and which of
// the two it is.
func discriminatorKey(schema *load.Schema, parent *load.Definition, variants []*load.Definition) (string, DiscSource) {
	if parent != nil && parent.Discriminator != nil && parent.Discriminator.PropertyName != "" {
		return parent.Discriminator.PropertyName, DiscDeclared
	}
	for _, v := range variants {
		if v == nil {
			continue
		}
		v = expandAllOf(schema, v)
		for _, k := range slices.Sorted(maps.Keys(v.Properties)) {
			if discConst(v.Properties[k]) != nil {
				return k, DiscDerived
			}
		}
	}
	return "", DiscNone
}

// discConst is the value a discriminator property fixes: its const, or the
// one value of a one-value enum, which a schema may write in place of a const
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G21, Q26 a). It is
// nil for a property that fixes none.
func discConst(pd *load.Definition) any {
	switch {
	case pd == nil:
		return nil
	case pd.Const != nil:
		return pd.Const
	case len(pd.Enum) == 1:
		return pd.Enum[0]
	}
	return nil
}

// isStringConstUnion reports whether def is a oneOf, or an anyOf, whose
// variants are all string consts: a closed enumeration. An anyOf of string
// consts alone admits nothing else either, so it is one too, not an open enum
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G22).
func isStringConstUnion(def *load.Definition) bool {
	members := constMembers(def)
	if len(members) == 0 {
		return false
	}
	for _, v := range members {
		if v == nil || v.Const == nil {
			return false
		}
		if _, ok := v.Const.(string); !ok {
			return false
		}
	}
	return true
}

// constMembers is the members of a string const union: its oneOf, or its
// anyOf when it has no oneOf.
func constMembers(def *load.Definition) []*load.Definition {
	if def == nil {
		return nil
	}
	if len(def.OneOf) > 0 {
		return def.OneOf
	}
	return def.AnyOf
}

// isOpenStringEnum reports whether def is an "open" string enum: an `anyOf`
// where every variant is a plain string schema (type: "string"), at least
// one variant has a string `const`, and at least one has none, which admits
// any other string; with consts alone it is closed (isStringConstUnion;
// 0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G22). Such schemas describe a string value with
// a recommended set of known values while still permitting arbitrary strings
// for extensibility (see e.g. SessionConfigOptionCategory).
//
// These are emitted as a Go string-derived type with named constants for each
// known value, rather than as a discriminated union wrapper.
func isOpenStringEnum(def *load.Definition) bool {
	if def == nil || len(def.AnyOf) == 0 {
		return false
	}
	sawConst, sawFree := false, false
	for _, v := range def.AnyOf {
		if v == nil {
			return false
		}
		// Each variant must be a plain string schema: type "string", no nested
		// structure (properties, items, refs, nested unions, allOf, etc.).
		if primaryType(v) != schemaTypeString {
			return false
		}
		if v.Ref != "" || len(v.Properties) > 0 || v.Items != nil ||
			len(v.AnyOf) > 0 || len(v.OneOf) > 0 || len(v.AllOf) > 0 ||
			len(v.Enum) > 0 {
			return false
		}
		if v.Const != nil {
			if _, ok := v.Const.(string); !ok {
				return false
			}
			sawConst = true
		} else {
			sawFree = true
		}
	}
	return sawConst && sawFree
}

// checkRefs fails on a $ref that is not local or names no definition, on an
// integer or number whose format has no Go type (keywords.go), on
// x-deserialize-skip-invalid-items on a node that is not an array, on
// x-deserialize-default-on-null on one that is neither an array nor an
// object, on a
// shape the model would type with loss (checkTypable), and on deprecated
// where no Go declaration is built (checkDeprecated).
func checkRefs(schema *load.Schema) error {
	for _, name := range slices.Sorted(maps.Keys(schema.Defs)) {
		if err := walkRefs(schema, name, schema.Defs[name]); err != nil {
			return err
		}
		if err := checkTypable(name, schema.Defs[name], placeDefinition); err != nil {
			return err
		}
		if err := checkDeprecated(name, schema.Defs[name], placeDefinition); err != nil {
			return err
		}
		if err := checkKeywords(name, schema.Defs[name], placeDefinition, false, false); err != nil {
			return err
		}
	}
	return nil
}

// jsonTypes are JSON Schema's type names.
var jsonTypes = []string{schemaTypeNull, schemaTypeBoolean, schemaTypeObject, schemaTypeArray, schemaTypeNumber, schemaTypeString, schemaTypeInteger}

// checkKeywords refuses the keywords the model would drop or loosen silently
// where they stand (0049-MADR-remediate-the-2026-11-01-debugging-pass.md,
// G5): not or unevaluatedProperties anywhere but a direct anyOf or oneOf
// member of a definition, whose catch-all alone reads them (buildUnion
// refuses them on any other variant); const or enum on a property of type
// object; a bound under items or additionalProperties, at any depth, where
// Validate checks none; a keyword beside $ref but description, title and
// deprecated; a definition that is only a $ref; and a type name JSON Schema
// does not have. inCollection is true under items or additionalProperties;
// field is true on a property of a node the model builds a struct from (see
// buildsStruct), whose field Validate checks.
func checkKeywords(path string, d *load.Definition, place placement, inCollection, field bool) error {
	if d == nil {
		return nil
	}
	if (d.Not != nil || d.UnevaluatedProperties != nil) && place != placeVariant {
		return fmt.Errorf("%s: not or unevaluatedProperties here constrains nothing the generated code checks; "+
			"only a union's catch-all variant reads them", path)
	}
	if place == placeProperty && primaryType(d) == schemaTypeObject && (d.Const != nil || len(d.Enum) > 0) {
		return fmt.Errorf("%s: const or enum on an object property is not checked", path)
	}
	if inCollection && (d.Minimum != nil || d.Maximum != nil || d.MinLength != nil) {
		return fmt.Errorf("%s: minimum, maximum or minLength on an array's items or a map's values is not checked", path)
	}
	if inCollection && d.MinItems != nil {
		return fmt.Errorf("%s: minItems on an array's items or a map's values is not checked", path)
	}
	// Validate checks minItems on a property's field alone
	// (0059-MADR-promote-stable-subagents-and-plan-operations.md, row S31): a
	// property of a definition, of an inline variant, or of an inline object
	// property, each of which becomes a struct whose fields Validate checks
	// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
	// D2). Anywhere else, under not or unevaluatedProperties included,
	// nothing checks it.
	if d.MinItems != nil && !field {
		return fmt.Errorf("%s: minItems is checked on a property only, not here", path)
	}
	// Nothing generated checks a condition: if and then are read so a schema
	// that holds them parses, and refused on any definition the model builds
	// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D4).
	if d.If != nil || d.Then != nil {
		return fmt.Errorf("%s: if or then is not checked by the generated code", path)
	}
	if d.Ref != "" {
		if place == placeDefinition {
			return fmt.Errorf("%s: a definition that is only a $ref has no Go type of its own", path)
		}
		if extra := refSiblings(d); len(extra) > 0 {
			return fmt.Errorf("%s: %s beside $ref is not read; wrap the $ref in an allOf of one to qualify it", path, strings.Join(extra, ", "))
		}
	}
	names := []any{d.Type}
	if list, ok := d.Type.([]any); ok {
		names = list
	}
	for _, n := range names {
		if s, ok := n.(string); n != nil && (!ok || !slices.Contains(jsonTypes, s)) {
			return fmt.Errorf("%s: type %v is not a JSON Schema type", path, schemaValue(n))
		}
	}
	isUnion := len(d.AnyOf) > 0 || len(d.OneOf) > 0
	for _, c := range subschemas(path, d) {
		in := inCollection || c.keyword == kwItems || c.keyword == kwAdditional
		isField := c.keyword == kwProperties && buildsStruct(d, place)
		if err := checkKeywords(c.path, c.def, childPlace(place, c.keyword, isUnion), in, isField); err != nil {
			return err
		}
	}
	return nil
}

// buildsStruct reports whether the model builds a struct from d at place, as
// checkTypable types it: a definition, a direct anyOf or oneOf member of a
// definition, or a property of type object.
func buildsStruct(d *load.Definition, place placement) bool {
	return place == placeDefinition || place == placeVariant || (place == placeProperty && primaryType(d) == schemaTypeObject)
}

// refSiblings names the keywords d has beside its $ref, but the annotations
// description, title and deprecated.
func refSiblings(d *load.Definition) []string {
	var out []string
	for _, k := range []struct {
		name string
		set  bool
	}{
		{"type", d.Type != nil}, {kwProperties, d.Properties != nil}, {"required", d.Required != nil}, {"enum", d.Enum != nil},
		{kwItems, d.Items != nil}, {kwAnyOf, d.AnyOf != nil}, {kwOneOf, d.OneOf != nil}, {kwAllOf, d.AllOf != nil},
		{"x-docs-ignore", d.DocsIgnore}, {"const", d.Const != nil}, {"x-side", d.XSide != ""}, {"x-method", d.XMethod != ""},
		{"default", d.Default != nil}, {"discriminator", d.Discriminator != nil}, {"format", d.Format != ""},
		{"minimum", d.Minimum != nil}, {"maximum", d.Maximum != nil}, {"minLength", d.MinLength != nil},
		{"minItems", d.MinItems != nil}, {"if", d.If != nil}, {"then", d.Then != nil},
		{kwAdditional, d.AdditionalProperties != nil}, {kwNot, d.Not != nil}, {kwUnevaluated, d.UnevaluatedProperties != nil},
		{"x-deserialize-default-on-error", d.XDeserializeDefaultOnError}, {"x-deserialize-skip-invalid-items", d.XDeserializeSkipInvalidItems},
		{"x-deserialize-default-on-null", d.XDeserializeDefaultOnNull},
	} {
		if k.set {
			out = append(out, k.name)
		}
	}
	return out
}

// placement is where a schema node sits, for checkTypable.
type placement int

const (
	// placeDefinition is a definition of $defs.
	placeDefinition placement = iota
	// placeProperty is a property of an object definition, which becomes a
	// nested struct when it is an inline object.
	placeProperty
	// placeVariant is a direct anyOf or oneOf member of a definition, which
	// becomes an inline variant.
	placeVariant
	// placeOther is any other node.
	placeOther
)

// checkTypable fails on the shapes the model would type with loss, which
// 0011-MADR-harden-code-generator-engine.md (phase 6 amendment) refuses: an
// allOf of more than one schema, an allOf on a definition, and an inline
// object with properties anywhere but a definition, a property of an object
// definition, or a direct anyOf or oneOf member of a definition. The
// subschemas of not and unevaluatedProperties are not typed and not checked.
func checkTypable(path string, d *load.Definition, place placement) error {
	if d == nil {
		return nil
	}
	if place == placeDefinition && len(d.AllOf) > 0 {
		return fmt.Errorf("%s: allOf on a definition is not supported", path)
	}
	if n := len(slices.DeleteFunc(slices.Clone(d.AllOf), func(e *load.Definition) bool { return e == nil })); n > 1 {
		return fmt.Errorf("%s: allOf of %d schemas has no Go type; only an allOf of one schema is supported", path, n)
	}
	if err := checkGoType(path, d, place); err != nil {
		return err
	}
	if d.Ref == "" && len(d.Properties) > 0 {
		typed := place == placeDefinition || place == placeVariant || (place == placeProperty && primaryType(d) == schemaTypeObject)
		if !typed {
			return fmt.Errorf("%s: an inline object with properties here has no Go type; declare it in $defs and refer to it", path)
		}
	}
	// not and unevaluatedProperties constrain a value and are never typed, so
	// they are not walked.
	isUnion := len(d.AnyOf) > 0 || len(d.OneOf) > 0
	for _, c := range subschemas(path, d) {
		if c.keyword == kwNot || c.keyword == kwUnevaluated {
			continue
		}
		if err := checkTypable(c.path, c.def, childPlace(place, c.keyword, isUnion)); err != nil {
			return err
		}
	}
	return nil
}

// childPlace is where a subschema held by keyword sits, under a node at place
// that is a union or not.
func childPlace(place placement, keyword string, isUnion bool) placement {
	switch {
	case keyword == kwProperties && place == placeDefinition && !isUnion:
		return placeProperty
	case (keyword == kwAnyOf || keyword == kwOneOf) && place == placeDefinition:
		return placeVariant
	}
	return placeOther
}

// checkDeprecated refuses deprecated on a node no Go declaration is built
// from: anything but a definition, a property of an object definition, or a
// direct anyOf or oneOf member of a definition, as checkTypable places them.
// Unlike checkTypable, it walks not and unevaluatedProperties too
// (0024-PLAN-api-gate-and-deprecation.md).
func checkDeprecated(path string, d *load.Definition, place placement) error {
	if d == nil {
		return nil
	}
	if d.Deprecated && place == placeOther {
		return fmt.Errorf("%s: deprecated here marks no Go declaration; only a definition, a property of an object definition, "+
			"or a direct anyOf or oneOf member of a definition can be deprecated", path)
	}
	isUnion := len(d.AnyOf) > 0 || len(d.OneOf) > 0
	for _, c := range subschemas(path, d) {
		if err := checkDeprecated(c.path, c.def, childPlace(place, c.keyword, isUnion)); err != nil {
			return err
		}
	}
	return nil
}

// checkGoType refuses the shapes no Go type holds as the schema states them
// (0019-PLAN-generator-hardening.md): an enum with a value that is not a
// string, which would become a string type that refuses the value (G4); a
// type list with two types other than null, of which the model would keep
// one (G5); and a named array definition, which would be raw JSON (G7).
func checkGoType(path string, d *load.Definition, place placement) error {
	for _, v := range d.Enum {
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%s: enum value %s is not a string; only a string enum has a Go type", path, schemaValue(v))
		}
	}
	if list, ok := d.Type.([]any); ok {
		var types []string
		for _, e := range list {
			if s, ok := e.(string); ok && s != schemaTypeNull && !slices.Contains(types, s) {
				types = append(types, s)
			}
		}
		if len(types) > 1 {
			return fmt.Errorf("%s: type list of %s has no Go type; only one type, or one type and null, has one", path, strings.Join(types, " and "))
		}
	}
	if place == placeDefinition && primaryType(d) == schemaTypeArray {
		return fmt.Errorf("%s: a named array definition has no Go type; declare the array where it is used", path)
	}
	return nil
}

// schemaValue renders a scalar JSON value of the schema, a string, number,
// boolean or null, as it is written there.
func schemaValue(v any) string {
	switch v := v.(type) {
	case nil:
		return schemaTypeNull
	case string:
		return strconv.Quote(v)
	}
	return fmt.Sprint(v)
}

func walkRefs(schema *load.Schema, path string, d *load.Definition) error {
	if d == nil {
		return nil
	}
	if d.Ref != "" {
		target, ok := strings.CutPrefix(d.Ref, refPrefix)
		if !ok {
			return fmt.Errorf("%s: $ref %q is not a reference into $defs", path, d.Ref)
		}
		if schema.Defs[target] == nil {
			return fmt.Errorf("%s: $ref %q names no definition", path, d.Ref)
		}
	}
	if typ := primaryType(d); (typ == schemaTypeInteger || typ == schemaTypeNumber) && numericFormat(typ, d.Format) == "" {
		return fmt.Errorf("%s: format %q on %s has no Go type", path, d.Format, typ)
	}
	if typ := primaryType(d); d.XDeserializeSkipInvalidItems && typ != schemaTypeArray {
		return fmt.Errorf("%s: x-deserialize-skip-invalid-items on %s, not an array", path, typ)
	}
	// null has an empty value to decode as only for an array or an object
	// (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D2).
	if typ := primaryType(d); d.XDeserializeDefaultOnNull && typ != schemaTypeArray && typ != schemaTypeObject {
		return fmt.Errorf("%s: x-deserialize-default-on-null on %s, not an array or an object", path, typ)
	}
	// skipInvalid drops a null item, so items that admit null are refused
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G14).
	if d.XDeserializeSkipInvalidItems && admitsNull(schema, d.Items, map[string]bool{}) {
		return fmt.Errorf("%s: x-deserialize-skip-invalid-items on items that admit null, which it would drop", path)
	}
	for _, c := range subschemas(path, d) {
		if c.keyword == kwProperties {
			if err := twoNonNullMembers(c.path, c.def); err != nil {
				return err
			}
		}
		if err := walkRefs(schema, c.path, c.def); err != nil {
			return err
		}
	}
	return nil
}

// twoNonNullMembers refuses a property whose own anyOf, or oneOf when it has
// no anyOf, has exactly two members, neither of type null: optionalTypeRef
// would type the field from one of them alone, and refuse the other's values
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G17).
func twoNonNullMembers(path string, d *load.Definition) error {
	if d == nil {
		return nil
	}
	kw, list := kwAnyOf, d.AnyOf
	if len(list) == 0 {
		kw, list = kwOneOf, d.OneOf
	}
	if len(list) != 2 {
		return nil
	}
	for _, e := range list {
		if e == nil {
			return nil
		}
		if t, ok := e.Type.(string); ok && t == schemaTypeNull {
			return nil
		}
	}
	return fmt.Errorf("%s: %s of two non-null members, which one field cannot hold", path, kw)
}

// The keywords that hold subschemas, as subschemas names them.
const (
	kwItems       = "items"
	kwAdditional  = "additionalProperties"
	kwNot         = "not"
	kwUnevaluated = "unevaluatedProperties"
	kwProperties  = "properties"
	kwAnyOf       = "anyOf"
	kwOneOf       = "oneOf"
	kwAllOf       = "allOf"
)

// admitsNull reports whether d admits null: a type of null, or a type array
// that holds it, a member of its anyOf or oneOf that admits it, or a
// reference to a definition that admits it. seen holds the definitions
// already followed, so a cycle ends.
func admitsNull(schema *load.Schema, d *load.Definition, seen map[string]bool) bool {
	if d == nil {
		return false
	}
	if t, ok := d.Type.(string); (ok && t == schemaTypeNull) || includesNull(d) {
		return true
	}
	if slices.ContainsFunc(slices.Concat(d.AnyOf, d.OneOf), func(e *load.Definition) bool { return admitsNull(schema, e, seen) }) {
		return true
	}
	if name, ok := strings.CutPrefix(d.Ref, refPrefix); ok && !seen[name] {
		seen[name] = true
		return admitsNull(schema, schema.Defs[name], seen)
	}
	// An allOf admits what each member admits; an enum admits null when it
	// holds it; a schema that says nothing of the value admits any, null
	// included, unless it is the boolean schema false. A const of null
	// decodes as no const, so it is the last case, alone
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G37).
	if len(d.AllOf) > 0 {
		return !slices.ContainsFunc(d.AllOf, func(e *load.Definition) bool { return !admitsNull(schema, e, seen) })
	}
	if slices.Contains(d.Enum, nil) {
		return true
	}
	if v, ok := d.BoolSchema(); ok {
		return v
	}
	return d.Type == nil && d.Ref == "" && d.Const == nil && d.Enum == nil && d.AnyOf == nil && d.OneOf == nil && d.AllOf == nil
}

// subschemas returns the subschemas of d with their paths and the keyword that
// holds each: items, additionalProperties, not, unevaluatedProperties, the
// properties in name order, then the members of anyOf, oneOf, and allOf.
func subschemas(path string, d *load.Definition) []schemaNode {
	out := []schemaNode{
		{path + "." + kwItems, d.Items, kwItems},
		{path + "." + kwAdditional, d.AdditionalProperties, kwAdditional},
		{path + "." + kwNot, d.Not, kwNot},
		{path + "." + kwUnevaluated, d.UnevaluatedProperties, kwUnevaluated},
	}
	for _, k := range slices.Sorted(maps.Keys(d.Properties)) {
		out = append(out, schemaNode{path + "." + kwProperties + "." + k, d.Properties[k], kwProperties})
	}
	for _, kw := range []struct {
		name string
		list []*load.Definition
	}{{kwAnyOf, d.AnyOf}, {kwOneOf, d.OneOf}, {kwAllOf, d.AllOf}} {
		for i, v := range kw.list {
			out = append(out, schemaNode{fmt.Sprintf("%s.%s[%d]", path, kw.name, i), v, kw.name})
		}
	}
	return out
}

// schemaNode is a definition, its path from the top of the schema, and the
// keyword of its parent that holds it.
type schemaNode struct {
	path    string
	def     *load.Definition
	keyword string
}
