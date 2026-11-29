package model

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/load"
)

// fieldExtra is the Go field that keeps a struct's undeclared keys.
const fieldExtra = "Extra"

// hasInlineMember reports whether def is a union with a member that is
// neither a $ref nor an allOf of one $ref.
func hasInlineMember(def *load.Definition) bool {
	if def == nil {
		return false
	}
	list := def.AnyOf
	if len(list) == 0 {
		list = def.OneOf
	}
	for _, v := range list {
		if v != nil && v.Ref == "" && singleRefVariant(v) == "" {
			return true
		}
	}
	return false
}

// flattenReferencedUnions gives each inline variant that is an allOf of one
// $ref to a union with an inline member the properties the union's members
// add, which the variant's struct would otherwise drop
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D1, D5 to D7). Each added field is optional and decoded only under the
// discriminator values of the members that declare it; when the union's
// catch-all keeps its keys, the variant keeps its undeclared keys under a
// value no member names. It refuses what the variant cannot hold: a
// discriminator-less union, a member that is a union or not an object after
// its allOf is expanded, a member's property the definition declares with
// another schema, a property two members declare with different schemas, a
// property of a member without a discriminator value, and an added property
// the variant already declares.
func (m *Model) flattenReferencedUnions() error {
	for _, t := range m.Types {
		for _, vi := range t.Variants {
			in := vi.Inline
			if in == nil || in.base == "" {
				continue
			}
			if err := m.flattenVariant(vi, m.Type(in.base)); err != nil {
				return fmt.Errorf("%s variant %s: %w", t.Name, vi.TypeName, err)
			}
		}
	}
	return nil
}

func (m *Model) flattenVariant(vi *Variant, bt *Type) error {
	in := vi.Inline
	if bt == nil || bt.Kind != KindUnion || bt.DiscKey == "" {
		return fmt.Errorf("an allOf of %s, a union without a discriminator, whose members it cannot hold", in.base)
	}
	// A catch-all keeps its own undeclared keys, which the union's catch-all
	// would keep under a rule of its own (D11).
	if in.KeepExtra {
		return fmt.Errorf("an allOf of %s keeps its own undeclared keys as its union's catch-all, beside those of %s's catch-all", in.base, in.base)
	}
	disc := bt.DiscKey
	added, values, err := m.memberProperties(bt, in.base)
	if err != nil {
		return err
	}
	if len(added) == 0 && !keepsExtra(bt) {
		return nil
	}
	fields, err := plainFields(vi.TypeName, added, nil)
	if err != nil {
		return err
	}
	declared := map[string]*load.Definition{}
	for _, f := range in.Fields {
		declared[f.Key] = f.prop
		if added[f.Key] != nil {
			return fmt.Errorf("a member of %s adds %q, which the variant declares", in.base, f.Key)
		}
	}
	maps.Copy(declared, added)
	if err := checkFields(vi.TypeName, declared); err != nil {
		return err
	}
	// The variant decodes every field before it reads the discriminator, so a
	// gated field must read a malformed value as absent (D11).
	for _, f := range fields {
		if !f.Facts.DefaultOnError {
			return fmt.Errorf("a member of %s adds %q without x-deserialize-default-on-error, which the variant decodes before it reads %s", in.base, f.Key, disc)
		}
	}
	flat := &Flat{Disc: disc, Base: in.base}
	for _, f := range fields {
		vals := slices.Compact(slices.Sorted(slices.Values(values[f.Key])))
		flat.Gates = append(flat.Gates, &Gate{Field: f.Name, Values: vals})
		quoted := make([]string, len(vals))
		for i, v := range vals {
			quoted[i] = strconv.Quote(v)
		}
		if len(f.Doc) > 0 {
			f.Doc = append(f.Doc, "")
		}
		f.Doc = append(f.Doc, fmt.Sprintf("UnmarshalJSON sets it only when %s is %s, as %s decodes it;", disc, strings.Join(quoted, " or "), in.base),
			"MarshalJSON writes it as set.")
	}
	for i, v := range bt.Variants {
		if v.DiscValue != "" && i != bt.CatchAll {
			flat.Named = append(flat.Named, v.DiscValue)
		}
	}
	slices.Sort(flat.Named)
	if keepsExtra(bt) {
		for _, f := range slices.Concat(in.Fields, fields) {
			if f.Name == fieldExtra {
				return fmt.Errorf("property %q becomes field Extra, which the catch-all of %s needs", f.Key, in.base)
			}
		}
		in.KeepExtra = true
	}
	in.Fields = append(in.Fields, fields...)
	slices.SortFunc(in.Fields, func(a, b *Field) int { return cmp.Compare(a.Key, b.Key) })
	in.Flat = flat
	return nil
}

// memberProperties returns the properties the members of bt add to what bt
// declares, outside its discriminator, and the discriminator values of the
// members that declare each; base names bt in errors.
func (m *Model) memberProperties(bt *Type, base string) (map[string]*load.Definition, map[string][]string, error) {
	disc, own := bt.DiscKey, bt.def.Properties
	added := map[string]*load.Definition{}
	values := map[string][]string{}
	for i, e := range bt.unionList() {
		x := e
		if x != nil && x.Ref != "" {
			x = m.schema.Defs[x.Ref[len(refPrefix):]]
		}
		x = expandAllOf(m.schema, x)
		if x == nil || len(x.AnyOf) > 0 || len(x.OneOf) > 0 {
			return nil, nil, fmt.Errorf("member %d of %s is a union after its allOf is expanded", i, base)
		}
		if primaryType(x) != schemaTypeObject {
			return nil, nil, fmt.Errorf("member %d of %s is not an object", i, base)
		}
		value := ""
		if dp := x.Properties[disc]; dp != nil {
			if s, ok := dp.Const.(string); ok {
				value = s
			}
		}
		for _, key := range slices.Sorted(maps.Keys(x.Properties)) {
			p := x.Properties[key]
			switch {
			case key == disc:
				continue
			case own[key] != nil:
				if !reflect.DeepEqual(p, own[key]) {
					return nil, nil, fmt.Errorf("member %d of %s declares %q, which %s declares otherwise", i, base, key, base)
				}
				continue
			case added[key] != nil && !reflect.DeepEqual(p, added[key]):
				return nil, nil, fmt.Errorf("two members of %s declare %q differently", base, key)
			case value == "":
				return nil, nil, fmt.Errorf("member %d of %s declares %q and has no discriminator value", i, base, key)
			}
			added[key] = p
			values[key] = append(values[key], value)
		}
	}
	return added, values, nil
}

// keepsExtra reports whether the union t has a catch-all that keeps its
// undeclared keys.
func keepsExtra(t *Type) bool {
	return t.CatchAll >= 0 && t.CatchAll < len(t.Variants) && t.Variants[t.CatchAll].Inline != nil && t.Variants[t.CatchAll].Inline.KeepExtra
}
