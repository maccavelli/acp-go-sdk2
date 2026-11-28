package main

import (
	"bytes"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/emit"
	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/model"
	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/output"
)

// repoRoot is the SDK module root, two directories above cmd/generate.
const repoRoot = "../.."

var generatedFiles = []string{
	"constants_gen.go",
	"types_gen.go",
	"agent_gen.go",
	"client_gen.go",
	"helpers_gen.go",
	"schema_gen_test.go",
}

// repositoryGenerated is what a run renders from the repository's schema/:
// the root package's generatedFiles, then package unstable's file, which
// exists since schema 1.31.0 added unstable API beyond the manifest
// (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D8).
func repositoryGenerated() []string {
	return append(slices.Clone(generatedFiles), "unstable/unstable_gen.go")
}

// TestGeneratedFilesUpToDate renders the bindings from schema/ in memory and
// requires the generated files, in order, to match the committed *_gen.go
// files byte for byte.
func TestGeneratedFilesUpToDate(t *testing.T) {
	files, _ := repositoryFiles(t)
	var names []string
	for _, f := range files {
		names = append(names, f.Path())
	}
	// At schema 1.25.0 the manifest held every unstable definition, so
	// package unstable had no generated file
	// (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, G9). Since
	// 1.31.0 it has one.
	if want := repositoryGenerated(); !slices.Equal(names, want) {
		t.Fatalf("run renders %v, want %v", names, want)
	}
	// A generated file that the run does not render, in the root or in
	// package unstable, is stale: run would remove it
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G10). It is one
	// whose first line is the generated header, as output.Write reads it
	// (G16).
	for _, d := range emit.Dirs {
		entries, err := os.ReadDir(filepath.Join(repoRoot, d))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			// The path as the rendered files name it, with a slash on
			// every platform, as output.staleFiles builds it: filepath.Join
			// would not find unstable\unstable_gen.go among them on Windows.
			path := emit.File{Dir: d, Name: e.Name()}.Path()
			if e.IsDir() || slices.Contains(names, path) || (!strings.HasSuffix(e.Name(), "_gen.go") && !strings.HasSuffix(e.Name(), "_gen_test.go")) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(repoRoot, path))
			if err != nil {
				t.Fatal(err)
			}
			if first, _, _ := strings.Cut(string(b), "\n"); strings.TrimSuffix(first, "\r") == "// "+emit.GeneratedHeader {
				t.Errorf("%s is a generated file run would remove", path)
			}
		}
	}
	for _, f := range files {
		want, err := os.ReadFile(filepath.Join(repoRoot, f.Path()))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(f.Src, want) {
			t.Errorf("%s is out of date with schema/; run make version (first difference at line %d)", f.Name, firstDiffLine(f.Src, want))
		}
	}
}

// firstDiffLine returns the 1-based line of the first byte where a and b differ.
func firstDiffLine(a, b []byte) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return bytes.Count(a[:i], []byte("\n")) + 1
}

// writeSchema writes a schema directory with an empty meta and defs as the
// definitions, and returns its path.
func writeSchema(t *testing.T, defs string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"version":1,"agentMethods":{},"clientMethods":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "schema.json"), []byte(`{"$defs":`+defs+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestRunRefusesBeforeWriting runs the generator on the hostile schemas of
// 0011-PLAN-resolved-schema-model.md, G12. Each must fail with an error that
// names the problem, and leave the output directory as it was.
func TestRunRefusesBeforeWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, defs string
		want       []string
	}{
		{"enum constants collide", `{"Kind":{"type":"string","enum":["a-b","a_b"]}}`, []string{"Kind", "KindAB"}},
		{"struct fields collide", `{"F":{"type":"object","properties":{"foo_bar":{"type":"string"},"fooBar":{"type":"string"}}}}`,
			[]string{"F:", "FooBar"}},
		{"dangling reference", `{"R":{"type":"object","properties":{"m":{"$ref":"#/$defs/Missing"}},"required":["m"]}}`,
			[]string{"R.properties.m", "Missing"}},
		{"field name is not an identifier", `{"Thing":{"type":"object","properties":{"2fa":{"type":"string"}},"required":["2fa"]}}`,
			[]string{"Thing", "2fa"}},
		{"two constructor parameters with one name", `{"Union":{"oneOf":[
			{"type":"object","properties":{"kind":{"const":"x","type":"string"},"type":{"type":"string"},"typeValue":{"type":"string"}},"required":["kind","type","typeValue"]},
			{"type":"object","properties":{"kind":{"const":"y","type":"string"}},"required":["kind"]}]}}`, []string{"Union", "typeValue"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out := t.TempDir()
			sentinel := filepath.Join(out, "keep.txt")
			if err := os.WriteFile(sentinel, []byte("sentinel\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			err := run([]string{"-schema", writeSchema(t, tt.defs), "-out", out})
			if err == nil {
				t.Fatal("run accepted the schema")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
			entries, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if len(names) != 1 || names[0] != "keep.txt" {
				t.Errorf("output directory holds %v, want only keep.txt", names)
			}
			if b, err := os.ReadFile(sentinel); err != nil || string(b) != "sentinel\n" {
				t.Errorf("sentinel changed: %q, %v", b, err)
			}
		})
	}
}

// handWritten declares the names of the hand-written package that the files
// generated for a schema without methods refer to.
const handWritten = `package acp

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
)

type RequestError struct{}

func NewMethodNotFound(string) *RequestError { return nil }

type Connection struct{}

type ConnectionOption func()

type gateFunc func(method string, params any) error

type MethodHandler func(ctx context.Context, method string, params json.RawMessage) (any, *RequestError)

func NewConnection(MethodHandler, io.Writer, io.Reader, ...ConnectionOption) *Connection { return nil }

func buildConnection(MethodHandler, io.Writer, io.Reader, ...ConnectionOption) *Connection { return nil }

func (*Connection) start() {}

func (*Connection) DroppedNotifications() uint64 { return 0 }

func (*Connection) Done() <-chan struct{} { return nil }

func (*Connection) Close() error { return nil }

func (*Connection) Err() error { return nil }

func (*Connection) Wait() error { return nil }

type AgentConnAware interface{ SetAgentConnection(*AgentSideConnection) }

type ClientConnAware interface{ SetClientConnection(*ClientSideConnection) }

func (*Connection) SetLogger(*slog.Logger) {}

func (a *AgentSideConnection) handleWithExtensions(ctx context.Context, method string, params json.RawMessage) (any, *RequestError) {
	return a.handle(ctx, method, params)
}

func (c *ClientSideConnection) handleWithExtensions(ctx context.Context, method string, params json.RawMessage) (any, *RequestError) {
	return c.handle(ctx, method, params)
}

type ValidationRule string

const (
	RuleAbsolutePath  ValidationRule = "absolutePath"
	RuleMinLength     ValidationRule = "minLength"
	RuleMinimum       ValidationRule = "minimum"
	RuleMaximum       ValidationRule = "maximum"
	RuleOneVariant    ValidationRule = "oneVariant"
	RuleOneMember     ValidationRule = "oneMember"
	RuleExcludedValue ValidationRule = "excludedValue"
	RuleEnum          ValidationRule = "enum"
	RuleMinItems      ValidationRule = "minItems"
)

type validation struct {
	abs    func(string) bool
	closed bool
}

type ValidationError struct {
	Type, Field string
	Value       any
	Rule        ValidationRule
	msg         string
}

func (e *ValidationError) Error() string { return e.msg }
`

// recasedUnion is the oneOf that panicked before the model named variants once.
const recasedUnion = `{"U":{"oneOf":[
	{"type":"object","properties":{"type":{"const":"x","type":"string"},"n":{"type":"string"}},"required":["type","n"]},
	{"type":"object","properties":{"type":{"const":"y","type":"string"}},"required":["type"]}]}}`

// TestRunGeneratesRecasedUnion runs the generator on recasedUnion, into a
// directory holding the hand-written names, and type-checks what it writes.
func TestRunGeneratesRecasedUnion(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "hand_written.go"), []byte(handWritten), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"-schema", writeSchema(t, recasedUnion), "-out", out})
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range generatedFiles {
		f, err := parser.ParseFile(fset, filepath.Join(out, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	stub, err := parser.ParseFile(fset, "hand_written.go", handWritten, 0)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("acp", fset, append(files, stub), nil)
	if err != nil {
		t.Fatalf("generated code does not type-check: %v", err)
	}
	for _, name := range []string{"U", "UX", "UY", "NewUX", "NewUY"} {
		if pkg.Scope().Lookup(name) == nil {
			t.Errorf("generated package has no %s", name)
		}
	}
}

// TestRunRefusesOutputThatDoesNotTypeCheck runs the generator on recasedUnion
// into a directory without the hand-written package. The output does not
// type-check, so nothing may be written.
func TestRunRefusesOutputThatDoesNotTypeCheck(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "keep.txt"), []byte("sentinel\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"-schema", writeSchema(t, recasedUnion), "-out", out})
	if err == nil || !strings.Contains(err.Error(), "undefined: Connection") {
		t.Fatalf("run error = %v, want one naming undefined: Connection", err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "keep.txt" {
		t.Errorf("output directory holds %v, want only keep.txt", entries)
	}
}

// TestRunRefusesMissingOutputDirectory requires a missing -out to be refused
// with an error that says so, and not created
// (0019-PLAN-generator-hardening.md, G16).
func TestRunRefusesMissingOutputDirectory(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "missing")
	err := run([]string{"-schema", writeSchema(t, recasedUnion), "-out", out})
	if err == nil || !strings.Contains(err.Error(), "missing: does not exist") {
		t.Fatalf("run error = %v, want one saying the output directory does not exist", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("output directory: Stat = %v, want it not to exist", err)
	}
}

// TestCheckAcceptsRepository renders the committed schema, package unstable's
// files included, and checks them with the repository's hand-written
// packages, as run does before writing.
func TestCheckAcceptsRepository(t *testing.T) {
	t.Parallel()
	files, root := repositoryFiles(t)
	if err := output.Check(repoRoot, root, files); err != nil {
		t.Fatal(err)
	}
}

// repositoryFiles renders the committed schema as run does, package
// unstable's files after the root's, and returns them with the root's import
// path.
func repositoryFiles(t *testing.T) ([]emit.File, string) {
	t.Helper()
	dir := filepath.Join(repoRoot, "schema")
	meta, schema, prov, err := loadSchema(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Build(model.Input{Meta: meta, Schema: schema, Provenance: prov, Protocol: &model.ACP})
	if err != nil {
		t.Fatal(err)
	}
	files, err := emit.Render(m)
	if err != nil {
		t.Fatal(err)
	}
	root, err := rootImportPath(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	unstable, _, err := renderUnstable(dir, root, meta, schema, prov, &model.ACP)
	if err != nil {
		t.Fatal(err)
	}
	return append(files, unstable...), root
}

// TestUnstableSkipsAtThePin pins the values of stable open enums that the
// committed live unstable schema adds and the generator skips, by the owner's
// answer "Skip it": exactly SessionConfigOptionCategory's "speed", so a new
// skip is seen and recorded
// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D10, row S15).
func TestUnstableSkipsAtThePin(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot, "schema")
	meta, schema, prov, err := loadSchema(dir)
	if err != nil {
		t.Fatal(err)
	}
	root, err := rootImportPath(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, skipped, err := renderUnstable(dir, root, meta, schema, prov, &model.ACP)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`SessionConfigOptionCategory: value "speed" skipped (an open enum's unstable value; 0059-MADR Q3)`}
	if !slices.Equal(skipped, want) {
		t.Errorf("skipped %q, want %q", skipped, want)
	}
}

// TestRootImportPath requires the root's import path to be the module path of
// the go.mod that holds the output directory, joined with the directory
// relative to it, and the package name, acp, with no go.mod
// (0039-PLAN-five-adopter-additions-on-schema-1-25-0.md, 2f).
func TestRootImportPath(t *testing.T) {
	t.Parallel()
	mod := t.TempDir()
	if err := os.WriteFile(filepath.Join(mod, "go.mod"), []byte("// A module.\nmodule \"example.invalid/m\" // the path\n\ngo 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(mod, "a", "b")
	if err := os.MkdirAll(nested, 0o750); err != nil {
		t.Fatal(err)
	}
	if got, err := rootImportPath(repoRoot); err != nil || got != "github.com/maccavelli/acp-go-sdk2" {
		t.Errorf("the repository: %q, %v", got, err)
	}
	for _, tt := range []struct{ dir, want string }{{mod, "example.invalid/m"}, {nested, "example.invalid/m/a/b"}} {
		if got, err := rootImportPath(tt.dir); err != nil || got != tt.want {
			t.Errorf("%s: %q, %v; want %q", tt.dir, got, err, tt.want)
		}
	}
	// The engine cases' output directories rely on this too: no go.mod above
	// a temporary directory.
	if got, err := rootImportPath(t.TempDir()); err != nil || got != "acp" {
		t.Errorf("no go.mod: %q, %v; want acp", got, err)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "go.mod"), []byte("go 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := rootImportPath(broken); err == nil || !strings.Contains(err.Error(), "no module line") {
		t.Errorf("a go.mod with no module line: %v", err)
	}
}

// TestFindRepoRoot finds the SDK root from this package's directory. From a
// directory with no schema above it, run without flags fails and names it.
// t.Chdir keeps it from running in parallel.
func TestFindRepoRoot(t *testing.T) {
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if root != want {
		t.Errorf("findRepoRoot = %s, want %s", root, want)
	}
	t.Chdir(t.TempDir())
	if err := run(nil); err == nil || !strings.Contains(err.Error(), "could not locate repository root") {
		t.Errorf("run without flags = %v, want could not locate repository root", err)
	}
}

// TestRunRefusesUnknownFlag and TestFindRepoRootWithoutWorkingDirectory run
// two error sites no test ran (0019-PLAN-generator-hardening.md, G19).
func TestRunRefusesUnknownFlag(t *testing.T) {
	t.Parallel()
	if err := run([]string{"-nope"}); err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -nope") {
		t.Errorf("run -nope = %v, want the flag refused", err)
	}
}

// A working directory the system cannot return is reported: Getwd fails so
// rarely (macOS still resolves a removed directory) that a function stands in
// for it.
func TestFindRepoRootWithoutWorkingDirectory(t *testing.T) {
	t.Parallel()
	errNoDir := errors.New("no working directory")
	root, err := findRepoRootFrom(func() (string, error) { return "", errNoDir })
	if !errors.Is(err, errNoDir) {
		t.Errorf("findRepoRootFrom = %q, %v, want the working directory's error", root, err)
	}
}

// TestRunRefusesArguments requires a positional argument to be refused, naming
// it, before anything is read or written: ignored, it sent the run to the
// default output directory (0049-MADR-remediate-the-2026-11-01-debugging-pass.md,
// G11).
func TestRunRefusesArguments(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"stray"}, {"-out", "x", "stray"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), `unexpected argument "stray"; use -schema and -out`) {
			t.Errorf("run(%q) = %v, want the argument refused", args, err)
		}
	}
}

// TestRunHelp requires -h to succeed: flag prints the usage, and the command
// exits 0 (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G33).
func TestRunHelp(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"-h", "-help", "--help"} {
		if err := run([]string{h}); err != nil {
			t.Errorf("run(%s) = %v, want nil", h, err)
		}
	}
}
