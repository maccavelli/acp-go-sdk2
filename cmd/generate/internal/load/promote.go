package load

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PromoteStable rewrites schemaDir's manifest for the stable schema beside it,
// once per pin move, and returns what it promoted and dropped, one line each
// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D2, as the
// owner's second answer to its Q2, "Drop all 16; update magic-cli-remote
// (Recommended)", amends it):
//   - a kept definition the stable schema now defines is dropped, so acp
//     builds it from the stable schema, exactly; what of its frozen shape the
//     stable one lacks, a property or a union entry, goes with it, and is named;
//   - a changed property or frozen entry the stable schema now defines the
//     same way, defaults included, is dropped, and a change left with neither
//     is removed;
//   - a kept definition that a dropped part reached, and that nothing left
//     reaches, the stable schema, a kept fragment or a change's fragment, is
//     dropped and named, as PlanFile was with the file plan entry (the
//     record's fourth amendment);
//   - a fragment no kept definition or change names is removed.
//
// It refuses a kept or changed item the stable schema defines another way,
// and leaves the methods, the version and the schema the manifest was frozen
// from as they are. Writing the result twice gives the same file.
func PromoteStable(schemaDir string) ([]string, error) {
	path := filepath.Join(schemaDir, ManifestFile)
	b, err := os.ReadFile(path) //nolint:gosec // schemaDir is the generator's explicit input.
	if err != nil {
		return nil, err
	}
	m, err := ParseManifest(b)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", ManifestFile, err)
	}
	stable, err := ReadSchema(schemaDir)
	if err != nil {
		return nil, err
	}
	done, err := promote(m, stable)
	if err != nil {
		return nil, fmt.Errorf("promote %s: %w", ManifestFile, err)
	}
	out, err := encodeManifest(m)
	if err != nil {
		return nil, err
	}
	if _, err := ParseManifest(out); err != nil {
		return nil, fmt.Errorf("the promoted manifest does not parse: %w", err)
	}
	if bytes.Equal(out, b) {
		return done, nil
	}
	return done, os.WriteFile(path, out, 0o644) //nolint:gosec // G306: a committed schema file, read by everyone.
}

// encodeManifest encodes m as WriteUnstableManifest does.
func encodeManifest(m *Manifest) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// promote applies PromoteStable's rules to m, in place.
func promote(m *Manifest, stable *Schema) ([]string, error) {
	var done []string
	orphans := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(m.Definitions)) {
		s := stable.Defs[name]
		if s == nil {
			continue
		}
		dropped, nodes, err := droppedParts(s, m.frozen.Defs[m.Definitions[name]])
		if err != nil {
			return nil, fmt.Errorf("definition %q: %w", name, err)
		}
		delete(m.Definitions, name)
		done = append(done, "promoted "+name)
		for _, part := range dropped {
			done = append(done, fmt.Sprintf("dropped %s %s: the stable schema lacks it", name, part))
		}
		for _, n := range nodes {
			maps.Copy(orphans, refsOf(n))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Changes)) {
		c, s, f := m.Changes[name], stable.Defs[name], m.frozen.Defs[name]
		if s == nil || f == nil {
			return nil, fmt.Errorf("change of %q: the stable schema or the fragment lacks it", name)
		}
		var props []string
		for _, p := range c.Properties {
			sp, fp := s.Properties[p], f.Properties[p]
			switch {
			case sp == nil:
				props = append(props, p)
			case !sameShape(sp, fp, true):
				return nil, fmt.Errorf("change of %q: property %q: the stable schema defines it another way", name, p)
			case sameShape(sp, fp, false):
				done = append(done, fmt.Sprintf("promoted %s.%s", name, p))
			default:
				// The same shape but for its default, which the frozen
				// property extends, as AgentCapabilities.mcpCapabilities'.
				props = append(props, p)
			}
		}
		var frozen []string
		for _, key := range c.FrozenEntries {
			fe, se := entryByKey(f, key), entryByKey(s, key)
			switch {
			case se == nil:
				frozen = append(frozen, key)
			case fe == nil || !sameShape(se, fe, true):
				return nil, fmt.Errorf("change of %q: entry %q: the stable schema defines it another way", name, key)
			default:
				done = append(done, fmt.Sprintf("promoted %s entry %s", name, key))
			}
		}
		c.Properties, c.FrozenEntries = props, frozen
		if len(frozen) == 0 {
			c.Entries = nil
		}
		if len(props) == 0 && len(frozen) == 0 {
			delete(m.Changes, name)
			done = append(done, "removed the change of "+name)
		}
	}
	done = append(done, dropOrphans(m, stable, orphans)...)
	used := map[string]bool{}
	for _, key := range m.Definitions {
		used[key] = true
	}
	for name := range m.Changes {
		used[name] = true
	}
	for _, key := range slices.Sorted(maps.Keys(m.Defs)) {
		if !used[key] {
			delete(m.Defs, key)
			delete(m.frozen.Defs, key)
		}
	}
	return done, nil
}

// droppedParts compares the frozen version f of a kept definition with s, the
// stable schema's, and names what of f s lacks, a property or a union entry,
// which the promotion drops; it refuses when s defines one of f's properties
// or entries, or anything else, another way.
func droppedParts(s, f *Definition) ([]string, []*Definition, error) {
	if f == nil {
		return nil, nil, errors.New("the manifest holds no fragment for it")
	}
	rest := func(d *Definition) *Definition {
		c := deepCopyDefinition(d)
		c.Properties, c.AnyOf, c.OneOf, c.Discriminator = nil, nil, nil, nil
		return c
	}
	if !sameShape(rest(s), rest(f), true) {
		return nil, nil, errors.New("the stable schema defines it another way")
	}
	var dropped []string
	var nodes []*Definition
	for _, p := range slices.Sorted(maps.Keys(f.Properties)) {
		switch sp := s.Properties[p]; {
		case sp == nil:
			dropped = append(dropped, "property "+p)
			nodes = append(nodes, f.Properties[p])
		case !sameShape(sp, f.Properties[p], true):
			return nil, nil, fmt.Errorf("property %q: the stable schema defines it another way", p)
		}
	}
	disc := ""
	if f.Discriminator != nil {
		disc = f.Discriminator.PropertyName
	}
	list, stableList := f.OneOf, s.OneOf
	if len(f.AnyOf) > 0 {
		list, stableList = f.AnyOf, s.AnyOf
	}
	for i, e := range list {
		if slices.ContainsFunc(stableList, func(se *Definition) bool { return sameShape(se, e, true) }) {
			continue
		}
		switch key := UnionEntryKey(e, disc); {
		case key == "":
			dropped = append(dropped, fmt.Sprintf("union entry %d", i))
			nodes = append(nodes, e)
		case entryByKey(s, key) != nil:
			return nil, nil, fmt.Errorf("entry %q: the stable schema defines it another way", key)
		default:
			dropped = append(dropped, "entry "+key)
			nodes = append(nodes, e)
		}
	}
	return dropped, nodes, nil
}

// dropOrphans drops each kept definition of m named in candidates, the
// definitions a dropped part referred to, that nothing left refers to: no
// stable definition, kept fragment or change's fragment. A definition it drops
// makes the ones it referred to candidates in turn. It returns a line for each.
func dropOrphans(m *Manifest, stable *Schema, candidates map[string]bool) []string {
	var done []string
	for {
		reached := map[string]bool{}
		for _, d := range stable.Defs {
			maps.Copy(reached, refsOf(d))
		}
		for _, key := range m.Definitions {
			maps.Copy(reached, refsOf(m.frozen.Defs[key]))
		}
		for name := range m.Changes {
			maps.Copy(reached, refsOf(m.frozen.Defs[name]))
		}
		var gone []string
		for _, name := range slices.Sorted(maps.Keys(candidates)) {
			if key, ok := m.Definitions[name]; ok && key == name && !reached[name] {
				gone = append(gone, name)
			}
		}
		if len(gone) == 0 {
			return done
		}
		for _, name := range gone {
			maps.Copy(candidates, refsOf(m.frozen.Defs[name]))
			delete(m.Definitions, name)
			done = append(done, fmt.Sprintf("dropped %s: only a dropped part reached it", name))
		}
	}
}

// refsOf names the definitions d refers to, at any depth.
func refsOf(d *Definition) map[string]bool {
	out := map[string]bool{}
	visitDefinition(d, func(n *Definition) {
		if n != nil {
			if name, ok := strings.CutPrefix(n.Ref, "#/$defs/"); ok && name != "" {
				out[name] = true
			}
		}
	})
	return out
}

// entryByKey returns the union entry of d whose UnionEntryKey is key, or nil.
func entryByKey(d *Definition, key string) *Definition {
	disc := ""
	if d.Discriminator != nil {
		disc = d.Discriminator.PropertyName
	}
	list := d.OneOf
	if len(d.AnyOf) > 0 {
		list = d.AnyOf
	}
	for _, e := range list {
		if UnionEntryKey(e, disc) == key {
			return e
		}
	}
	return nil
}
