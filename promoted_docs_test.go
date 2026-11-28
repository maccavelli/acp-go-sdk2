package acp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The declarations ACP schema 1.34.0 made stable, and the 16 its stable shape
// dropped (0059-MADR-promote-stable-subagents-and-plan-operations.md). These
// tests read the package's source, so they build on any tree.

// declDocs maps each top-level type and function of the package's non-test
// files to its doc comment, and each struct field, as "Type.Field", to its own.
func declDocs(t *testing.T) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					docs[d.Name.Name] = d.Doc.Text()
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok {
						continue
					}
					doc := ts.Doc
					if doc == nil {
						doc = d.Doc
					}
					docs[ts.Name.Name] = doc.Text()
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					for _, fld := range st.Fields.List {
						for _, n := range fld.Names {
							docs[ts.Name.Name+"."+n.Name] = fld.Doc.Text()
						}
					}
				}
			}
		}
	}
	return docs
}

// promotedNames are the declarations built from what the schema made stable:
// none carries the frozen notice or the schema's UNSTABLE text any more.
var promotedNames = []string{
	"SubagentUpdate", "SessionSubagentUpdate", "SubagentCapabilities", "SubagentSessionCapabilities", "SessionCancelCapabilities",
	"SessionMessage", "SessionUpdateSessionMessage", "SessionMessageChunk", "SessionUpdateSessionMessageChunk",
	"StateUpdate", "StateUpdateRunning", "StateUpdateIdle", "StateUpdateRequiresAction", "StateUpdateUnknown", "StateUpdateOther",
	"RunningStateUpdate", "RequiresActionStateUpdate", "UnknownStateUpdate", "ErrorStopReason",
	"IdleStateUpdate", "IdleStateUpdateEndTurn", "IdleStateUpdateMaxTokens", "IdleStateUpdateMaxTurnRequests",
	"IdleStateUpdateRefusal", "IdleStateUpdateCancelled", "IdleStateUpdateError", "IdleStateUpdateOther", "IdleStateUpdateNone",
	"PlanUpdate", "PlanRemoved", "PlanId", "PlanItems", "PlanMarkdown", "PlanUpdateContent", "PlanUpdateContentItems",
	"PlanUpdateContentMarkdown", "PlanCapabilities", "SessionPlanUpdate", "SessionUpdatePlanRemoved",
	"ToolCallContentSession", "SessionReference",
	"ClientCapabilities.Plan", "ClientCapabilities.Subagents", "ToolCallContent.Session",
	"SessionUpdate.PlanUpdate", "SessionUpdate.PlanRemoved", "SessionUpdate.SubagentUpdate", "SessionUpdate.SessionMessage",
	"SessionUpdate.SessionMessageChunk", "PlanUpdateContent.Items", "PlanUpdateContent.Markdown",
	"StateUpdate.Running", "StateUpdate.Idle", "StateUpdate.RequiresAction", "StateUpdate.Unknown", "StateUpdate.Other",
	"IdleStateUpdate.EndTurn", "IdleStateUpdate.MaxTokens", "IdleStateUpdate.MaxTurnRequests", "IdleStateUpdate.Refusal",
	"IdleStateUpdate.Cancelled", "IdleStateUpdate.Error", "IdleStateUpdate.Other", "IdleStateUpdate.None",
	"NewStateUpdateRunning", "NewStateUpdateIdle", "NewStateUpdateRequiresAction", "NewStateUpdateUnknown", "NewStateUpdateOther",
	"NewIdleStateUpdateEndTurn", "NewIdleStateUpdateMaxTokens", "NewIdleStateUpdateMaxTurnRequests", "NewIdleStateUpdateRefusal",
	"NewIdleStateUpdateCancelled", "NewIdleStateUpdateError", "NewIdleStateUpdateOther", "NewIdleStateUpdateNone",
	"NewPlanUpdateContentItems", "NewPlanUpdateContentMarkdown",
}

// removedNames are the 16 the stable schema dropped, which the owner's
// "Drop all 16; update magic-cli-remote (Recommended)" removes, and PlanFile,
// which only the dropped file plan reached (the record's fourth amendment, row
// S28); the gate's break list names them (scripts/api_breaks.json).
var removedNames = []string{
	"IdleStateUpdateCancelled.Usage", "IdleStateUpdateEndTurn.Usage", "IdleStateUpdateError.Usage", "IdleStateUpdateMaxTokens.Usage",
	"IdleStateUpdateMaxTurnRequests.Usage", "IdleStateUpdateNone.Usage", "IdleStateUpdateOther.Usage", "IdleStateUpdateRefusal.Usage",
	"StateUpdateIdle.Usage", "NewPlanUpdateContentFile", "PlanUpdateContent.File", "PlanUpdateContentFile", "PlanFile",
	"SessionMessageChunk.RecipientSessionId", "SessionMessageChunk.SenderSessionId",
	"SessionUpdateSessionMessageChunk.RecipientSessionId", "SessionUpdateSessionMessageChunk.SenderSessionId",
}

// TestPromotedCarryNoUnstableMarks requires every promoted declaration to
// exist with no deprecation notice and no UNSTABLE text (row S5).
func TestPromotedCarryNoUnstableMarks(t *testing.T) {
	t.Parallel()
	docs := declDocs(t)
	for _, name := range promotedNames {
		doc, ok := docs[name]
		switch {
		case !ok:
			t.Errorf("%s is not declared", name)
		case strings.Contains(doc, "Deprecated:"), strings.Contains(doc, "**UNSTABLE**"), strings.Contains(doc, "UNSTABLE"):
			t.Errorf("%s still carries an unstable mark:\n%s", name, doc)
		}
	}
}

// TestRemovedNamesAreGone requires each of the 17 names to be gone (rows S23 and S28).
func TestRemovedNamesAreGone(t *testing.T) {
	t.Parallel()
	docs := declDocs(t)
	if len(removedNames) != 17 {
		t.Fatalf("%d removed names, want 17", len(removedNames))
	}
	for _, name := range removedNames {
		if _, ok := docs[name]; ok {
			t.Errorf("%s is still declared", name)
		}
	}
	// The control: a name of each kind the parse must find.
	for _, name := range []string{"PlanUpdateContentMarkdown", "PlanMarkdown.Path", "NewPlanUpdateContentMarkdown"} {
		if _, ok := docs[name]; !ok {
			t.Fatalf("the control %s is not found; the parse is broken", name)
		}
	}
}
