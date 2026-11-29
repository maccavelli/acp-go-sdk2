package model

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Validation is what a type's Validate method checks: nil means the type has
// no Validate. Validate checks what the schema states and nothing else
// (0012-MADR-schema-fidelity-framework.md): a union has exactly one variant
// set, and the set one validates; a field meets its minLength and any bound
// outside its Go type's range; and every field whose type validates does.
type Validation struct {
	Checks []Check
	// Members are the struct's flattened members: exactly one must be set,
	// and the set one validates when its type does.
	Members []*Member
}

// CheckKind is what one Check verifies.
type CheckKind int

const (
	// CheckNested calls the field's own Validate.
	CheckNested CheckKind = iota + 1
	// CheckMinLength compares the field's length in characters with Bound.
	CheckMinLength
	// CheckMinimum requires the field to be at least Bound.
	CheckMinimum
	// CheckMaximum requires the field to be at most Bound.
	CheckMaximum
	// CheckAbsolutePath requires the field to be an absolute path, by the
	// rule the caller of validate passes (0015-MADR-validate-absolute-protocol-paths.md).
	CheckAbsolutePath
	// CheckClosedEnum requires the field, a closed enumeration's value, to
	// be one of the values its type lists, when the caller of validate asks
	// for it: on what is sent, and in Validate. A field that is not required
	// is checked only when set (0049-PLAN-surface-fixes.md, phase 3).
	CheckClosedEnum
	// CheckNonEmpty requires the field, an array a non-empty rule of the
	// protocol table names, to hold an item, on what is sent and on what is
	// received alike (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D6).
	CheckNonEmpty
)

// Check is one check of a Validate method, in field order.
type Check struct {
	Kind       CheckKind
	Field, Key string
	// Shape is how the field holds the checked value: RefNamed for a value,
	// RefPointer, RefSlice, or RefMap.
	Shape RefKind
	// Bound is the minLength, minimum, or maximum; Integer reports whether the
	// field is an integer, so the bound is written without a fraction, as
	// BoundText, the exact integer: Bound, a float64, rounds one of 2^53 or
	// more (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G4).
	Bound     float64
	Integer   bool
	BoundText string
	// InPatch is true for a nested check of a Patch field: Shape is that of
	// the patch's value, checked when the patch holds one.
	InPatch bool
	// NamedString is true for a CheckMinLength on a named type over string,
	// whose length is taken of its conversion to string.
	NamedString bool
	// Type is, for a CheckNested, the validated type the field holds, so a
	// type of package unstable checks one of acp's through its exported
	// Validate (0039-MADR-five-adopter-additions-on-schema-1-25-0.md,
	// question 9). For a CheckClosedEnum it is the enumeration.
	Type string
	// Required is true for a CheckClosedEnum of a required field, checked
	// even when it holds the zero value. Values names the enumeration's
	// constants, for package unstable, which cannot call acp's known.
	Required bool
	Values   []string
	// AllowNil is true for a CheckNonEmpty of an array the schema lets be
	// absent or null, an optional or a nullable one: nil passes, and only a
	// present empty array fails
	// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
	// D10).
	AllowNil bool
}

// goRange is the range of each sized Go number type.
var goRange = map[string][2]float64{
	goInt8: {math.MinInt8, math.MaxInt8}, goInt16: {math.MinInt16, math.MaxInt16},
	goInt32: {math.MinInt32, math.MaxInt32}, goInt64: {math.MinInt64, math.MaxInt64},
	goUint8: {0, math.MaxUint8}, goUint16: {0, math.MaxUint16}, goUint32: {0, math.MaxUint32}, goUint64: {0, math.MaxUint64},
}

// shape is one generated struct the validation pass visits.
type shape struct {
	name    string
	fields  []*Field
	rpc     bool
	set     func(*Validation)
	members []*Member
}

// buildValidations decides which types have Validate and what each checks:
// every union and RPC object, every struct with a bound or minLength check,
// and, to a fixed point, every struct with a field whose type validates. It
// refuses a constraint on a named primitive type and a validated type held in
// a shape Validate does not descend into.
func (m *Model) buildValidations() error {
	m.validates = map[string]bool{}
	structs, err := m.validationShapes()
	if err != nil {
		return err
	}
	own, err := m.ownChecks(structs)
	if err != nil {
		return err
	}
	if err := m.spreadValidates(structs); err != nil {
		return err
	}
	for _, t := range m.Types {
		for _, vi := range t.Variants {
			vi.Validates = !vi.Skip && m.validates[vi.TypeName]
			// A named slice or map variant has no Validate of its own; the
			// union's checks its items when their type validates, and a
			// deeper shape holding a validated type is refused, as a field's
			// is (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G19).
			items, _, deep := collectionItems(vi)
			if deep && m.holdsValidated(*vi.Inline.Type.Elem) {
				return fmt.Errorf("%s variant %s: %s holds a validated type in a shape Validate does not descend into", t.Name, vi.FieldName, vi.Inline.Type)
			}
			vi.ItemsValidate = items != "" && m.validates[items]
		}
	}
	for _, s := range structs {
		if !m.validates[s.name] {
			continue
		}
		v := &Validation{Members: s.members}
		for _, mb := range s.members {
			mb.Validates = m.validates[mb.Type]
		}
		for _, f := range s.fields {
			for _, c := range own[s.name] {
				if c.Key == f.Key {
					v.Checks = append(v.Checks, c)
				}
			}
			if sh, ok, err := m.nested(s.name, f); err != nil {
				return err
			} else if ok {
				v.Checks = append(v.Checks, Check{Kind: CheckNested, Field: f.Name, Key: f.Key, Shape: sh, InPatch: f.Type.Kind == RefPatch,
					Type: nestedType(f.Type)})
			}
		}
		s.set(v)
	}
	return nil
}

// validationShapes marks every union as validating and lists the generated
// structs: object types, nested structs, and inline variant structs. A named
// primitive type with a bound its Go type does not enforce is refused.
func (m *Model) validationShapes() ([]shape, error) {
	var structs []shape
	for _, t := range m.Types {
		switch {
		case t.Kind == KindUnion:
			m.validates[t.Name] = true
			t.Validation = &Validation{}
		case t.Kind == KindPrimitive && (t.def.Minimum != nil || t.def.Maximum != nil || t.def.MinLength != nil):
			if own, err := m.bounds(t.Name, "", t.def.Minimum, t.def.Maximum, t.def.MinLength, *t.Underlying); err != nil || len(own) > 0 {
				return nil, fmt.Errorf("%s: a bound on a named primitive type is not checked", t.Name)
			}
		case t.Kind == KindObject || t.Kind == KindEmptyObject:
			structs = append(structs, shape{t.Name, t.Fields, isRPCTypeName(t.Name), func(v *Validation) { t.Validation = v }, t.Members})
		}
		for _, ns := range t.NestedStructs {
			structs = append(structs, shape{ns.Name, ns.Fields, false, func(v *Validation) { ns.Validation = v }, nil})
		}
		for _, vi := range t.Variants {
			if in := vi.Inline; in != nil && in.Kind == InlineStruct {
				structs = append(structs, shape{vi.TypeName, in.Fields, false, func(v *Validation) { in.Validation = v }, in.Members})
			}
		}
	}
	// A struct with flattened members validates: exactly one must be set.
	for _, s := range structs {
		if len(s.members) > 0 {
			m.validates[s.name] = true
		}
	}
	return structs, nil
}

// ownChecks returns each struct's bound and minLength checks, and marks a
// struct that has one, or is an RPC object, as validating.
func (m *Model) ownChecks(structs []shape) (map[string][]Check, error) {
	own := map[string][]Check{}
	for _, s := range structs {
		for _, f := range s.fields {
			c, err := m.bounds(s.name, f.Key, f.Facts.Minimum, f.Facts.Maximum, f.Facts.MinLength, f.Type)
			if err != nil {
				return nil, err
			}
			if m.absProps[f.prop] {
				// A patch's value is checked when it holds one
				// (0059-PLAN-promote-stable-subagents-and-plan-operations.md, deviation 1).
				typ, inPatch := f.Type, false
				if typ.Kind == RefPatch && typ.Elem != nil {
					typ, inPatch = *typ.Elem, true
				}
				shape, ok := pathFieldShape(typ)
				if !ok {
					return nil, fmt.Errorf("%s: %s: an absolute path must be a string, a pointer to one, or a slice of them, not %s", s.name, f.Key, f.Type)
				}
				c = append(c, Check{Kind: CheckAbsolutePath, Key: f.Key, Shape: shape, InPatch: inPatch})
			}
			owner, ruled := m.nonEmptyProps[f.prop]
			if ruled && f.Type.Kind != RefSlice {
				return nil, fmt.Errorf("%s: a non-empty rule needs an array property, not %s", owner, f.Type)
			}
			// minItems 1 is the same check as a non-empty rule; no other
			// bound is checked, so it is refused
			// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D4).
			if n := f.Facts.MinItems; n != nil {
				switch {
				case f.Type.Kind != RefSlice:
					return nil, fmt.Errorf("%s.%s: minItems on %s, not an array", s.name, f.Key, f.Type)
				case *n != 1:
					return nil, fmt.Errorf("%s.%s: minItems %d is not checked; only 1, a non-empty array, is", s.name, f.Key, *n)
				}
			}
			if ruled || f.Facts.MinItems != nil {
				c = append(c, Check{Kind: CheckNonEmpty, Key: f.Key, Shape: RefSlice, AllowNil: !f.Required || includesNull(f.prop)})
			}
			closed, err := m.closedEnumCheck(s.name, f)
			if err != nil {
				return nil, err
			}
			c = append(c, closed...)
			for i := range c {
				c[i].Field = f.Name
			}
			own[s.name] = append(own[s.name], c...)
		}
		if s.rpc || len(own[s.name]) > 0 {
			m.validates[s.name] = true
		}
	}
	return own, nil
}

// isClosedEnum reports whether the named type is a closed enumeration: a
// string type whose values the schema lists in full, an enum or a oneOf of
// consts, not an open enum that admits other strings.
func (m *Model) isClosedEnum(name string) bool {
	t := m.Type(name)
	return t != nil && (t.Kind == KindEnum || t.Kind == KindStringConstUnion)
}

// closedEnumCheck returns the membership check of field f when it holds a
// closed enumeration by value, by pointer, or in a slice, and marks f Closed.
// One held in a patch or a map is refused, as no check reaches it
// (0049-PLAN-surface-fixes.md, phase 3).
func (m *Model) closedEnumCheck(owner string, f *Field) ([]Check, error) {
	r := f.Type
	sh := RefNamed
	switch r.Kind {
	case RefPointer, RefSlice:
		sh, r = r.Kind, *r.Elem
	case RefPatch, RefMap:
		if r.Elem != nil && r.Elem.Kind == RefNamed && m.isClosedEnum(r.Elem.Name) {
			return nil, fmt.Errorf("%s.%s: a closed enumeration in %s is not checked", owner, f.Key, f.Type)
		}
		return nil, nil
	}
	if r.Kind != RefNamed || !m.isClosedEnum(r.Name) {
		return nil, nil
	}
	var values []string
	for _, v := range m.Type(r.Name).Enum {
		values = append(values, v.Const)
	}
	f.Closed, f.ClosedValues = true, values
	return []Check{{Kind: CheckClosedEnum, Key: f.Key, Shape: sh, Type: r.Name, Required: f.Required, Values: values}}, nil
}

// spreadValidates marks, until nothing changes, every struct with a field
// whose type validates.
func (m *Model) spreadValidates(structs []shape) error {
	for changed := true; changed; {
		changed = false
		for _, s := range structs {
			if m.validates[s.name] {
				continue
			}
			for _, f := range s.fields {
				_, ok, err := m.nested(s.name, f)
				if err != nil {
					return err
				}
				if ok {
					m.validates[s.name], changed = true, true
					break
				}
			}
		}
	}
	return nil
}

// nested reports whether field f holds a type that validates, and in which
// shape. A validated type deeper than one pointer, slice, or map is refused.
// A Patch is looked through: the shape is that of its value.
func (m *Model) nested(owner string, f *Field) (RefKind, bool, error) {
	r := f.Type
	if r.Kind == RefPatch {
		r = *r.Elem
	}
	if r.Kind == RefNamed {
		return RefNamed, m.validates[r.Name], nil
	}
	if r.Elem == nil {
		return 0, false, nil
	}
	if r.Elem.Kind == RefNamed {
		return r.Kind, m.validates[r.Elem.Name], nil
	}
	if m.holdsValidated(*r.Elem) {
		return 0, false, fmt.Errorf("%s.%s: %s holds a validated type in a shape Validate does not descend into", owner, f.Key, r)
	}
	return 0, false, nil
}

// nestedType is the named type r holds, as nested resolves it: r itself, or
// its element, looking through a Patch.
func nestedType(r TypeRef) string {
	if r.Kind == RefPatch {
		r = *r.Elem
	}
	if r.Kind != RefNamed && r.Elem != nil {
		r = *r.Elem
	}
	return r.Name
}

// holdsValidated reports whether r holds, at any depth, a type that validates.
func (m *Model) holdsValidated(r TypeRef) bool {
	if r.Kind == RefNamed {
		return m.validates[r.Name]
	}
	return r.Elem != nil && m.holdsValidated(*r.Elem)
}

// bounds returns the checks a property's minimum, maximum, and minLength need:
// none for a bound its Go type already enforces. A bound on a type it cannot
// apply to is refused. An integer type's bound is computed exactly, from the
// schema's text, not through a float64, which rounds one of 2^53 or more
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G4, as amended by
// 0049-PLAN-generator-fixes.md's phase 4, deviation 1).
func (m *Model) bounds(owner, key string, minimum, maximum *json.Number, minLength *int, r TypeRef) ([]Check, error) {
	sh := RefNamed
	if r.Kind == RefPointer {
		sh, r = RefPointer, *r.Elem
	}
	where := owner
	if key != "" {
		where += "." + key
	}
	base := r.Name
	if t := m.Type(base); t != nil && t.Underlying != nil {
		base = t.Underlying.Name
	}
	var out []Check
	if minLength != nil {
		if r.Kind != RefNamed || base != schemaTypeString {
			return nil, fmt.Errorf("%s: minLength on %s, not a string", where, r)
		}
		out = append(out, Check{Kind: CheckMinLength, Key: key, Shape: sh, Bound: float64(*minLength), Integer: true,
			BoundText: strconv.Itoa(*minLength), NamedString: r.Name != base})
	}
	if minimum == nil && maximum == nil {
		return out, nil
	}
	lo, hi, integer := exactRange(base)
	if r.Kind != RefNamed || (!integer && base != goFloat32 && base != goFloat64) {
		return nil, fmt.Errorf("%s: minimum or maximum on %s, not a number", where, r)
	}
	if !integer {
		for _, b := range []struct {
			kind CheckKind
			n    *json.Number
		}{{CheckMinimum, minimum}, {CheckMaximum, maximum}} {
			if b.n == nil {
				continue
			}
			f, err := b.n.Float64()
			if err != nil {
				return nil, fmt.Errorf("%s: bound %s: %w", where, *b.n, err)
			}
			out = append(out, Check{Kind: b.kind, Key: key, Shape: sh, Bound: f})
		}
		return out, nil
	}
	// An integer bound rounds inward, so a fractional one admits exactly the
	// integers it allows; one the Go type cannot reach would leave no value,
	// and the type checker would refuse the generated comparison
	// (0019-PLAN-generator-hardening.md, G12 and G21).
	if minimum != nil {
		v, ok := new(big.Rat).SetString(string(*minimum))
		if !ok {
			return nil, fmt.Errorf("%s: minimum %s is not a number", where, *minimum)
		}
		c := ceilRat(v)
		if c.Cmp(hi) > 0 {
			return nil, fmt.Errorf("%s: minimum %s is out of range for %s", where, *minimum, base)
		}
		if c.Cmp(lo) > 0 {
			out = append(out, integerCheck(CheckMinimum, key, sh, c))
		}
	}
	if maximum != nil {
		v, ok := new(big.Rat).SetString(string(*maximum))
		if !ok {
			return nil, fmt.Errorf("%s: maximum %s is not a number", where, *maximum)
		}
		f := floorRat(v)
		if f.Cmp(lo) < 0 {
			return nil, fmt.Errorf("%s: maximum %s is out of range for %s", where, *maximum, base)
		}
		if f.Cmp(hi) < 0 {
			out = append(out, integerCheck(CheckMaximum, key, sh, f))
		}
	}
	return out, nil
}

// integerCheck is a check of an integer bound n, exact in BoundText.
func integerCheck(kind CheckKind, key string, sh RefKind, n *big.Int) Check {
	f, _ := new(big.Float).SetInt(n).Float64()
	return Check{Kind: kind, Key: key, Shape: sh, Bound: f, Integer: true, BoundText: n.String()}
}

// floorRat is the greatest integer at most v; ceilRat the least at least v.
func floorRat(v *big.Rat) *big.Int {
	// Div rounds toward negative infinity for a positive divisor, and a
	// Rat's denominator is always positive.
	return new(big.Int).Div(v.Num(), v.Denom())
}

func ceilRat(v *big.Rat) *big.Int {
	return new(big.Int).Neg(floorRat(new(big.Rat).Neg(v)))
}

// exactRange is the range of the sized Go integer type name, exactly, and
// whether name is one.
func exactRange(name string) (lo, hi *big.Int, ok bool) {
	bits := map[string]uint{goInt8: 8, goInt16: 16, goInt32: 32, goInt64: 64, goUint8: 8, goUint16: 16, goUint32: 32, goUint64: 64}
	n, ok := bits[name]
	if !ok {
		return nil, nil, false
	}
	one := big.NewInt(1)
	if strings.HasPrefix(name, "uint") {
		return new(big.Int), new(big.Int).Sub(new(big.Int).Lsh(one, n), one), true
	}
	limit := new(big.Int).Lsh(one, n-1)
	return new(big.Int).Neg(limit), new(big.Int).Sub(limit, one), true
}

// pathFieldShape is how a field holds an absolute path: a string, a pointer
// to one, or a slice of them.
func pathFieldShape(r TypeRef) (RefKind, bool) {
	switch {
	case r.Kind == RefNamed && r.Name == schemaTypeString:
		return RefNamed, true
	case (r.Kind == RefPointer || r.Kind == RefSlice) && r.Elem != nil && r.Elem.Kind == RefNamed && r.Elem.Name == schemaTypeString:
		return r.Kind, true
	}
	return 0, false
}
