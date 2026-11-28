package load

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// promoteStable is the stable schema of the -promote-stable fixture: A as
// the manifest froze it; B without its frozen property p; U without its
// frozen entry b; S with the changed y the same and z absent; T with the
// changed w the same; D absent.
const promoteStable = `{"$defs": {
  "A": {"type": "object", "properties": {"x": {"type": "string"}}},
  "B": {"type": "object", "properties": {"x": {"type": "string"}}},
  "U": {"oneOf": [{"type": "object", "properties": {"kind": {"type": "string", "const": "a"}}, "required": ["kind"]}],
        "discriminator": {"propertyName": "kind"}},
  "S": {"type": "object", "properties": {"x": {"type": "string"}, "y": {"type": "string"}}},
  "T": {"type": "object", "properties": {"w": {"type": "string"}}}
}}`

// promoteManifest keeps A, B, U, D, BFile and Shared, and changes S and T;
// U's frozen entry b alone reaches BFile, and D reaches Shared too.
const promoteManifest = `{
  "version": 1, "schema": "1.0.0", "methods": {},
  "definitions": {"A": "A", "B": "B", "U": "U", "D": "D", "BFile": "BFile", "Shared": "Shared"},
  "changes": {"S": {"properties": ["y", "z"]}, "T": {"properties": ["w"]}},
  "$defs": {
    "A": {"type": "object", "properties": {"x": {"type": "string", "description": "Reworded since."}}},
    "B": {"type": "object", "properties": {"x": {"type": "string"}, "p": {"type": "string"}}},
    "U": {"oneOf": [{"type": "object", "properties": {"kind": {"type": "string", "const": "a"}}, "required": ["kind"]},
                    {"type": "object", "properties": {"kind": {"type": "string", "const": "b"},
                     "file": {"$ref": "#/$defs/BFile"}, "shared": {"$ref": "#/$defs/Shared"}}, "required": ["kind"]}],
          "discriminator": {"propertyName": "kind"}},
    "D": {"type": "object", "properties": {"s": {"$ref": "#/$defs/Shared"}}},
    "BFile": {"type": "object", "properties": {"uri": {"type": "string"}}},
    "Shared": {"type": "object"},
    "S": {"type": "object", "properties": {"x": {"type": "string"}, "y": {"type": "string"}, "z": {"type": "string"}}},
    "T": {"type": "object", "properties": {"w": {"type": "string"}}}
  }
}`

func promoteDir(t *testing.T, stable, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{"schema.json": stable, ManifestFile: manifest} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestPromoteStable pins -promote-stable's rules
// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D2): a kept
// definition the stable schema defines the same way is dropped with its
// fragment (row S1); one whose stable shape lacks a property or an entry
// is promoted all the same, what the stable shape lacks dropped and named
// (S2', the owner's second answer to Q2); a changed property the stable schema
// defines the same way is dropped, and an emptied change removed; an
// unstable-only definition stays; and a second run changes nothing (S4).
func TestPromoteStable(t *testing.T) {
	t.Parallel()
	dir := promoteDir(t, promoteStable, promoteManifest)
	done, err := PromoteStable(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"dropped B property p: the stable schema lacks it", "promoted U",
		"dropped BFile: only a dropped part reached it"} {
		if !slices.Contains(done, line) {
			t.Errorf("the run's lines %q lack %q", done, line)
		}
	}
	if !slices.ContainsFunc(done, func(l string) bool { return strings.HasPrefix(l, "dropped U entry ") }) {
		t.Errorf("the run's lines %q name no dropped entry of U", done)
	}
	first, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(first)
	if err != nil {
		t.Fatal(err)
	}
	// BFile goes with U's entry b, which alone reached it; Shared stays, as D
	// reaches it (row S27 of the record's fourth amendment).
	if want := map[string]string{"D": "D", "Shared": "Shared"}; len(m.Definitions) != 2 || m.Definitions["D"] != "D" || m.Definitions["Shared"] != "Shared" {
		t.Errorf("definitions %v, want %v", m.Definitions, want)
	}
	for _, name := range []string{"B", "U"} {
		if c, ok := m.Changes[name]; ok {
			t.Errorf("change of %s %+v, want none: what the stable shape lacks is dropped", name, c)
		}
	}
	if c := m.Changes["S"]; c == nil || !slices.Equal(c.Properties, []string{"z"}) {
		t.Errorf("change of S %+v, want z alone", c)
	}
	if c, ok := m.Changes["T"]; ok {
		t.Errorf("change of T %+v, want it removed", c)
	}
	var defs []string
	for k := range m.Defs {
		defs = append(defs, k)
	}
	slices.Sort(defs)
	if want := []string{"D", "S", "Shared"}; !slices.Equal(defs, want) {
		t.Errorf("fragments %v, want %v", defs, want)
	}
	// The promoted manifest merges to the stable shapes exactly.
	stable, err := ReadSchema(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, merged, _, err := MergeManifest(&Meta{}, stable, m)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Defs["B"].Properties["p"] != nil || len(merged.Defs["U"].OneOf) != 1 {
		t.Errorf("merged B %v, U %d entries; want the stable shapes", merged.Defs["B"].Properties, len(merged.Defs["U"].OneOf))
	}
	if _, err := PromoteStable(dir); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("a second run changed the manifest:\n%s\n---\n%s", first, second)
	}
}

// TestPromoteStableRefuses requires -promote-stable to refuse a kept or
// changed item the stable schema defines another way, leaving the manifest as
// it was (row S3).
func TestPromoteStableRefuses(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, stable, manifest, want string }{
		{"a kept property retyped",
			`{"$defs": {"C": {"type": "object", "properties": {"x": {"type": "integer"}}}}}`,
			`{"version": 1, "schema": "", "methods": {}, "definitions": {"C": "C"}, "changes": {},
			  "$defs": {"C": {"type": "object", "properties": {"x": {"type": "string"}}}}}`,
			`definition "C": property "x": the stable schema defines it another way`},
		{"a changed property retyped",
			`{"$defs": {"S": {"type": "object", "properties": {"y": {"type": "integer"}}}}}`,
			`{"version": 1, "schema": "", "methods": {}, "definitions": {}, "changes": {"S": {"properties": ["y"]}},
			  "$defs": {"S": {"type": "object", "properties": {"y": {"type": "string"}}}}}`,
			`change of "S": property "y": the stable schema defines it another way`},
		{"a kept definition retyped",
			`{"$defs": {"C": {"type": "string"}}}`,
			`{"version": 1, "schema": "", "methods": {}, "definitions": {"C": "C"}, "changes": {},
			  "$defs": {"C": {"type": "object", "properties": {"x": {"type": "string"}}}}}`,
			`definition "C": the stable schema defines it another way`},
	} {
		dir := promoteDir(t, tt.stable, tt.manifest)
		_, err := PromoteStable(dir)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
		after, rerr := os.ReadFile(filepath.Join(dir, ManifestFile))
		if rerr != nil || string(after) != tt.manifest {
			t.Errorf("%s: the manifest changed on a refusal", tt.name)
		}
	}
}
