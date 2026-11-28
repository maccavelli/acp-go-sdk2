package load

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// Provenance records what a merge took from the unstable schema.
type Provenance struct {
	// UnstableDefs names the merged definitions that the stable schema does not have.
	UnstableDefs map[string]bool
	// UnstableWires names the wire methods of the unstable meta that the stable
	// meta has in none of its agent, client, or protocol methods.
	UnstableWires map[string]bool
	// Origins names, for each merged definition that is not the stable one as
	// it is, the file and key it was copied from: the unstable version of a
	// stable definition, a definition only the unstable schema has, or a copy
	// renamed with the Unstable prefix. A definition not listed is the stable
	// schema's, under its own name.
	Origins map[string]Origin
	// Changes names, for each stable definition the merge replaced with its
	// unstable version, what that version adds to it or changes in it. A
	// definition not listed was not replaced.
	Changes map[string]*Changes
}

// Changes is what the unstable version of a stable definition adds to it or
// changes in it: properties by key, in key order, and the entries of its
// anyOf, or its oneOf when it has no anyOf, by index in the unstable
// version's list. An entry is matched to the stable one it changes by
// UnionEntryKey. What the unstable version removes is not recorded.
type Changes struct {
	AddedProperties   []string
	ChangedProperties []string
	AddedEntries      []int
	ChangedEntries    []int
}

// Origin is the file and key of the definition a merged definition was
// copied from.
type Origin struct {
	File string
	Key  string
}

// The schema files an Origin names.
const (
	StableSchemaFile   = "schema.json"
	UnstableSchemaFile = "schema.unstable.json"
)

// MergeStableAndUnstable combines stable and unstable schema inputs without mutating either.
//
// The stable method maps are kept, and the merged output adds:
//   - unstable-only methods, present only in the unstable meta;
//   - the request, response, and notification types of those methods, and the new or
//     changed definitions they reach, copied under an "Unstable" prefix;
//   - for each stable method type, and each definition it reaches, whose unstable version
//     differs from the stable one: the unstable version, under the stable name, replacing it;
//   - definitions those replacements reference that the stable schema lacks, unprefixed.
//
// The Provenance result names the definitions and wire methods that did not come from
// the stable inputs, and what each replacement adds to or changes in the stable
// definition it replaces.
func MergeStableAndUnstable(stableMeta *Meta, stableSchema *Schema, unstableMeta *Meta, unstableSchema *Schema) (*Meta, *Schema, *Provenance, error) {
	if stableMeta == nil {
		return nil, nil, nil, errors.New("stable meta is nil")
	}
	if stableSchema == nil {
		return nil, nil, nil, errors.New("stable schema is nil")
	}
	if unstableMeta == nil {
		return nil, nil, nil, errors.New("unstable meta is nil")
	}
	if unstableSchema == nil {
		return nil, nil, nil, errors.New("unstable schema is nil")
	}

	// Defensive: schema versions should match.
	if stableMeta.Version != 0 && unstableMeta.Version != 0 && stableMeta.Version != unstableMeta.Version {
		return nil, nil, nil, fmt.Errorf("stable meta version (%d) differs from unstable meta version (%d)", stableMeta.Version, unstableMeta.Version)
	}
	if err := refuseStableProxyMethods(stableMeta); err != nil {
		return nil, nil, nil, err
	}

	stableWires := map[string]struct{}{}
	addWireMethods(stableWires, stableMeta.AgentMethods)
	addWireMethods(stableWires, stableMeta.ClientMethods)
	addWireMethods(stableWires, stableMeta.ProtocolMethods)

	combinedMeta := &Meta{
		Version:         stableMeta.Version,
		AgentMethods:    cloneStringMap(stableMeta.AgentMethods),
		ClientMethods:   cloneStringMap(stableMeta.ClientMethods),
		ProtocolMethods: cloneStringMap(stableMeta.ProtocolMethods),
	}

	unstableOnlyWires := map[string]struct{}{}
	var err error
	combinedMeta.AgentMethods, err = mergeUnstableOnlyMethods(combinedMeta.AgentMethods, unstableMeta.AgentMethods, stableWires, unstableOnlyWires)
	if err != nil {
		return nil, nil, nil, err
	}
	combinedMeta.ClientMethods, err = mergeUnstableOnlyMethods(combinedMeta.ClientMethods, unstableMeta.ClientMethods, stableWires, unstableOnlyWires)
	if err != nil {
		return nil, nil, nil, err
	}
	combinedMeta.ProtocolMethods, err = mergeUnstableOnlyMethods(combinedMeta.ProtocolMethods, unstableMeta.ProtocolMethods, stableWires, unstableOnlyWires)
	if err != nil {
		return nil, nil, nil, err
	}

	dupSet, err := buildUnstableDuplicateSet(stableSchema, unstableSchema, unstableOnlyWires)
	if err != nil {
		return nil, nil, nil, err
	}

	dupMap := make(map[string]string, len(dupSet))
	for name := range dupSet {
		dupMap[name] = "Unstable" + name
	}

	combinedSchema := &Schema{Defs: make(map[string]*Definition, len(stableSchema.Defs)+len(dupSet))}
	maps.Copy(combinedSchema.Defs, stableSchema.Defs)

	promotedSharedDefs := promoteChangedSharedDefs(combinedSchema, stableSchema, unstableSchema, stableWires)
	ensureRefsAvailable(combinedSchema, unstableSchema, promotedSharedDefs)

	for oldName, newName := range dupMap {
		if _, exists := combinedSchema.Defs[newName]; exists {
			return nil, nil, nil, fmt.Errorf("cannot merge unstable schema: %q already exists in stable defs", newName)
		}
		unstableDef := unstableSchema.Defs[oldName]
		if unstableDef == nil {
			return nil, nil, nil, fmt.Errorf("cannot merge unstable schema: missing definition %q", oldName)
		}
		copyDef := deepCopyDefinition(unstableDef)
		rewriteDefinitionRefs(copyDef, dupMap)
		// Prevent unstable copies from being treated as stable RPC root types.
		if copyDef.XMethod != "" {
			if _, ok := stableWires[copyDef.XMethod]; ok {
				copyDef.XMethod = ""
				copyDef.XSide = ""
			}
		}
		combinedSchema.Defs[newName] = copyDef
	}

	prov := &Provenance{UnstableDefs: map[string]bool{}, UnstableWires: map[string]bool{}, Origins: map[string]Origin{}, Changes: map[string]*Changes{}}
	for name := range promotedSharedDefs {
		if sdef := stableSchema.Defs[name]; sdef != nil {
			prov.Changes[name] = changesOf(sdef, unstableSchema.Defs[name])
		}
	}
	copiedFrom := make(map[string]string, len(dupMap))
	for oldName, newName := range dupMap {
		copiedFrom[newName] = oldName
	}
	for name, def := range combinedSchema.Defs {
		if _, ok := stableSchema.Defs[name]; !ok {
			prov.UnstableDefs[name] = true
		}
		// A stable definition kept as it is is the same pointer; any other
		// was copied from the unstable schema.
		switch {
		case copiedFrom[name] != "":
			prov.Origins[name] = Origin{File: UnstableSchemaFile, Key: copiedFrom[name]}
		case def != stableSchema.Defs[name]:
			prov.Origins[name] = Origin{File: UnstableSchemaFile, Key: name}
		}
	}
	for wire := range unstableOnlyWires {
		prov.UnstableWires[wire] = true
	}
	return combinedMeta, combinedSchema, prov, nil
}

// refuseStableProxyMethods refuses a stable meta that lists proxy methods:
// the SDK dispatches only agent, client and protocol methods, and an unstable
// meta's proxy methods are merged into no side (Meta.ProxyMethods).
func refuseStableProxyMethods(stableMeta *Meta) error {
	if len(stableMeta.ProxyMethods) > 0 {
		return errors.New("proxy methods in the stable schema: the SDK dispatches only agent, client and protocol methods")
	}
	return nil
}

func addWireMethods(dst map[string]struct{}, methods map[string]string) {
	for _, wire := range methods {
		if wire == "" {
			continue
		}
		dst[wire] = struct{}{}
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	maps.Copy(out, in)
	return out
}

func mergeUnstableOnlyMethods(dst map[string]string, src map[string]string, stableWires map[string]struct{}, unstableOnlyWires map[string]struct{}) (map[string]string, error) {
	if len(src) == 0 {
		return dst, nil
	}
	if dst == nil {
		dst = make(map[string]string)
	}
	for key, wire := range src {
		if wire == "" {
			continue
		}
		if _, ok := stableWires[wire]; ok {
			// Stable already contains this wire method; don't change stable mapping.
			continue
		}
		if existing, ok := dst[key]; ok && existing != wire {
			return dst, fmt.Errorf("cannot merge unstable meta: method key %q maps to both %q and %q", key, existing, wire)
		}
		dst[key] = wire
		unstableOnlyWires[wire] = struct{}{}
	}
	return dst, nil
}

func buildUnstableDuplicateSet(stableSchema *Schema, unstableSchema *Schema, unstableOnlyWires map[string]struct{}) (map[string]struct{}, error) {
	if stableSchema == nil {
		return nil, errors.New("stable schema is nil")
	}
	if unstableSchema == nil {
		return nil, errors.New("unstable schema is nil")
	}

	// newOrChanged tracks types that are new in unstable, or differ from stable.
	newOrChanged := map[string]bool{}
	for name, udef := range unstableSchema.Defs {
		sdef := stableSchema.Defs[name]
		if sdef == nil || !reflect.DeepEqual(sdef, udef) {
			newOrChanged[name] = true
		}
	}

	roots := map[string]struct{}{}
	reachable := map[string]struct{}{}
	queue := []string{}

	// Seed with request/response/notification types for unstable-only methods.
	for name, def := range unstableSchema.Defs {
		if def == nil {
			continue
		}
		if def.XMethod == "" || def.XSide == "" {
			continue
		}
		if _, ok := unstableOnlyWires[def.XMethod]; !ok {
			continue
		}
		if !strings.HasSuffix(name, "Request") && !strings.HasSuffix(name, "Response") && !strings.HasSuffix(name, "Notification") {
			continue
		}
		if _, ok := roots[name]; ok {
			continue
		}
		roots[name] = struct{}{}
		reachable[name] = struct{}{}
		queue = append(queue, name)
	}

	// Traverse all reachable refs from unstable roots, including unchanged intermediaries.
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		def := unstableSchema.Defs[name]
		if def == nil {
			return nil, fmt.Errorf("unstable schema missing definition %q", name)
		}
		refs := collectDefinitionRefs(def)
		for refName := range refs {
			if _, ok := unstableSchema.Defs[refName]; !ok {
				continue
			}
			if _, ok := reachable[refName]; ok {
				continue
			}
			reachable[refName] = struct{}{}
			queue = append(queue, refName)
		}
	}

	dupSet := map[string]struct{}{}
	for name := range roots {
		dupSet[name] = struct{}{}
	}

	// Duplicate reachable defs that are new/changed.
	for name := range reachable {
		if newOrChanged[name] {
			dupSet[name] = struct{}{}
		}
	}

	// Fixpoint: if a reachable def references a duplicated def, duplicate that def too so
	// rewritten unstable refs remain within the unstable-prefixed subgraph.
	changed := true
	for changed {
		changed = false
		for name := range reachable {
			if _, ok := dupSet[name]; ok {
				continue
			}
			def := unstableSchema.Defs[name]
			if def == nil {
				return nil, fmt.Errorf("unstable schema missing definition %q", name)
			}
			refs := collectDefinitionRefs(def)
			for refName := range refs {
				if _, ok := dupSet[refName]; ok {
					dupSet[name] = struct{}{}
					changed = true
					break
				}
			}
		}
	}

	return dupSet, nil
}

func promoteChangedSharedDefs(combinedSchema *Schema, stableSchema *Schema, unstableSchema *Schema, stableWires map[string]struct{}) map[string]struct{} {
	promoted := map[string]struct{}{}
	queue := []string{}
	seen := map[string]struct{}{}

	for name, sdef := range stableSchema.Defs {
		if sdef == nil || sdef.XMethod == "" || sdef.XSide == "" {
			continue
		}
		if _, ok := stableWires[sdef.XMethod]; !ok {
			continue
		}
		if !strings.HasSuffix(name, "Request") && !strings.HasSuffix(name, "Response") && !strings.HasSuffix(name, "Notification") {
			continue
		}
		queue = append(queue, name)
		seen[name] = struct{}{}
	}

	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		udef := unstableSchema.Defs[name]
		if udef == nil {
			continue
		}
		sdef := stableSchema.Defs[name]
		if sdef == nil || !reflect.DeepEqual(sdef, udef) {
			combinedSchema.Defs[name] = deepCopyDefinition(udef)
			promoted[name] = struct{}{}
		}
		for refName := range collectDefinitionRefs(udef) {
			if _, ok := seen[refName]; ok {
				continue
			}
			if unstableSchema.Defs[refName] == nil {
				continue
			}
			seen[refName] = struct{}{}
			queue = append(queue, refName)
		}
	}

	return promoted
}

// changesOf compares the unstable version u of the stable definition s.
func changesOf(s, u *Definition) *Changes {
	c := &Changes{}
	for _, key := range slices.Sorted(maps.Keys(u.Properties)) {
		sp, ok := s.Properties[key]
		switch {
		case !ok:
			c.AddedProperties = append(c.AddedProperties, key)
		case !reflect.DeepEqual(sp, u.Properties[key]):
			c.ChangedProperties = append(c.ChangedProperties, key)
		}
	}
	stableList, unstableList := s.OneOf, u.OneOf
	if len(u.AnyOf) > 0 {
		stableList, unstableList = s.AnyOf, u.AnyOf
	}
	disc := ""
	if u.Discriminator != nil {
		disc = u.Discriminator.PropertyName
	}
	for i, e := range unstableList {
		if slices.ContainsFunc(stableList, func(se *Definition) bool { return reflect.DeepEqual(se, e) }) {
			continue
		}
		key := UnionEntryKey(e, disc)
		if key != "" && slices.ContainsFunc(stableList, func(se *Definition) bool { return UnionEntryKey(se, disc) == key }) {
			c.ChangedEntries = append(c.ChangedEntries, i)
		} else {
			c.AddedEntries = append(c.AddedEntries, i)
		}
	}
	return c
}

// UnionEntryKey names what a union entry stands for, so that a changed entry
// is matched to the stable one it changes: the value of the union's declared
// discriminator disc, or without one its const-valued properties, as a
// discriminated variant's tag; else its title, else its reference, else the
// references its allOf composes, else its own const. It is "" for an entry
// with none of them.
func UnionEntryKey(e *Definition, disc string) string {
	if e == nil {
		return ""
	}
	if p := e.Properties[disc]; disc != "" && p != nil && p.Const != nil {
		return fmt.Sprintf("const %s=%v", disc, p.Const)
	}
	var consts []string
	for _, key := range slices.Sorted(maps.Keys(e.Properties)) {
		if p := e.Properties[key]; p != nil && p.Const != nil {
			consts = append(consts, fmt.Sprintf("%s=%v", key, p.Const))
		}
	}
	switch {
	case len(consts) > 0:
		return "const " + strings.Join(consts, ",")
	case e.Title != "":
		return "title " + e.Title
	case e.Ref != "":
		return "ref " + e.Ref
	}
	var refs []string
	for _, a := range e.AllOf {
		if a != nil && a.Ref != "" {
			refs = append(refs, a.Ref)
		}
	}
	if len(refs) > 0 {
		return "allOf " + strings.Join(refs, ",")
	}
	// An enum's entry is its constant, so a value's reworded description is
	// the same entry; checked last, so no other entry's key changes
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G15).
	if e.Const != nil {
		if b, err := json.Marshal(e.Const); err == nil {
			return "value " + string(b)
		}
	}
	return ""
}

// sameShape reports whether a and b are the same schema but for their
// annotations, description, title and x-docs-ignore, and, with defaults, but
// for their defaults too, at every depth. A reworded description is not a new
// entry (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G15); and a
// manifest's change of a stable property may extend its default, as the
// committed one extends AgentCapabilities.mcpCapabilities' by the unstable
// acp, while a change of its type is refused (G3, as amended by
// 0049-PLAN-generator-fixes.md's phase 2, deviation 2).
func sameShape(a, b *Definition, defaults bool) bool {
	return reflect.DeepEqual(withoutAnnotations(deepCopyDefinition(a), defaults), withoutAnnotations(deepCopyDefinition(b), defaults))
}

// withoutAnnotations clears d's annotations at every depth, in place, and its
// defaults with defaults, and returns d.
func withoutAnnotations(d *Definition, defaults bool) *Definition {
	if d == nil {
		return nil
	}
	d.Description, d.Title, d.DocsIgnore = "", "", false
	if defaults {
		d.Default = nil
	}
	for _, p := range d.Properties {
		withoutAnnotations(p, defaults)
	}
	for _, list := range [][]*Definition{d.AnyOf, d.OneOf, d.AllOf} {
		for _, e := range list {
			withoutAnnotations(e, defaults)
		}
	}
	for _, c := range []*Definition{d.Items, d.AdditionalProperties, d.Not, d.UnevaluatedProperties, d.If, d.Then} {
		withoutAnnotations(c, defaults)
	}
	return d
}

func ensureRefsAvailable(combinedSchema *Schema, unstableSchema *Schema, roots map[string]struct{}) {
	if len(roots) == 0 {
		return
	}
	queue := make([]string, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	for name := range roots {
		queue = append(queue, name)
		seen[name] = struct{}{}
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		def := combinedSchema.Defs[name]
		if def == nil {
			def = unstableSchema.Defs[name]
		}
		if def == nil {
			continue
		}
		refs := collectDefinitionRefs(def)
		for refName := range refs {
			if _, ok := combinedSchema.Defs[refName]; !ok {
				if uref := unstableSchema.Defs[refName]; uref != nil {
					combinedSchema.Defs[refName] = deepCopyDefinition(uref)
				}
			}
			if _, ok := seen[refName]; !ok {
				seen[refName] = struct{}{}
				queue = append(queue, refName)
			}
		}
	}
}

func collectDefinitionRefs(root *Definition) map[string]struct{} {
	refs := map[string]struct{}{}
	visitDefinition(root, func(d *Definition) {
		if d == nil {
			return
		}
		if after, ok := strings.CutPrefix(d.Ref, "#/$defs/"); ok {
			name := after
			if name != "" {
				refs[name] = struct{}{}
			}
		}
	})
	return refs
}

func rewriteDefinitionRefs(root *Definition, dupMap map[string]string) {
	visitDefinition(root, func(d *Definition) {
		if d == nil {
			return
		}
		if !strings.HasPrefix(d.Ref, "#/$defs/") {
			return
		}
		name := strings.TrimPrefix(d.Ref, "#/$defs/")
		if name == "" {
			return
		}
		if newName, ok := dupMap[name]; ok {
			d.Ref = "#/$defs/" + newName
		}
	})
}

func visitDefinition(root *Definition, fn func(*Definition)) {
	seen := map[*Definition]struct{}{}
	var walk func(*Definition)
	walk = func(d *Definition) {
		if d == nil {
			return
		}
		if _, ok := seen[d]; ok {
			return
		}
		seen[d] = struct{}{}
		fn(d)
		if d.Items != nil {
			walk(d.Items)
		}
		walk(d.AdditionalProperties)
		walk(d.Not)
		walk(d.UnevaluatedProperties)
		for _, v := range d.Properties {
			walk(v)
		}
		for _, v := range d.AnyOf {
			walk(v)
		}
		for _, v := range d.OneOf {
			walk(v)
		}
		for _, v := range d.AllOf {
			walk(v)
		}
	}
	walk(root)
}

func deepCopyDefinition(d *Definition) *Definition {
	if d == nil {
		return nil
	}
	copyDef := *d

	copyDef.boolSchema = clonePtr(d.boolSchema)
	if d.Discriminator != nil {
		copyDef.Discriminator = &Discriminator{PropertyName: d.Discriminator.PropertyName}
	}
	if d.Required != nil {
		copyDef.Required = append([]string(nil), d.Required...)
	}
	if d.Enum != nil {
		copyDef.Enum = append([]any(nil), d.Enum...)
	}
	if d.Properties != nil {
		copyDef.Properties = make(map[string]*Definition, len(d.Properties))
		for k, v := range d.Properties {
			copyDef.Properties[k] = deepCopyDefinition(v)
		}
	}
	copyDef.Items = deepCopyDefinition(d.Items)
	copyDef.AdditionalProperties = deepCopyDefinition(d.AdditionalProperties)
	copyDef.Not = deepCopyDefinition(d.Not)
	copyDef.UnevaluatedProperties = deepCopyDefinition(d.UnevaluatedProperties)
	copyDef.Minimum = clonePtr(d.Minimum)
	copyDef.Maximum = clonePtr(d.Maximum)
	copyDef.MinLength = clonePtr(d.MinLength)
	copyDef.MinItems = clonePtr(d.MinItems)
	copyDef.If = deepCopyDefinition(d.If)
	copyDef.Then = deepCopyDefinition(d.Then)
	if d.AnyOf != nil {
		copyDef.AnyOf = make([]*Definition, len(d.AnyOf))
		for i, v := range d.AnyOf {
			copyDef.AnyOf[i] = deepCopyDefinition(v)
		}
	}
	if d.OneOf != nil {
		copyDef.OneOf = make([]*Definition, len(d.OneOf))
		for i, v := range d.OneOf {
			copyDef.OneOf[i] = deepCopyDefinition(v)
		}
	}
	if d.AllOf != nil {
		copyDef.AllOf = make([]*Definition, len(d.AllOf))
		for i, v := range d.AllOf {
			copyDef.AllOf[i] = deepCopyDefinition(v)
		}
	}

	return &copyDef
}

// clonePtr returns a pointer to a copy of *p, or nil.
func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
