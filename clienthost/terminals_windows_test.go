package clienthost

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	acp "github.com/maccavelli/acp-go-sdk2"
)

// breakawayMode is the child mode that starts a "write" child of its own
// with CREATE_BREAKAWAY_FROM_JOB, which a job without
// JOB_OBJECT_LIMIT_BREAKAWAY_OK refuses, and writes which it met. It runs
// from init, before TestMain, so main_test.go's modes are untouched.
const breakawayMode = "breakaway-probe"

func init() {
	if os.Getenv(childEnv) != breakawayMode {
		return
	}
	g := exec.Command(testBinary(), "-test.run=^$") //nolint:noctx // a probe run before any test, with no context to bind
	g.Env = append(os.Environ(), childEnv+"=write")
	g.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
	if err := g.Start(); err != nil {
		_, _ = os.Stdout.WriteString("breakaway refused: " + err.Error() + "\n")
		os.Exit(0)
	}
	_ = g.Wait()
	_, _ = os.Stdout.WriteString("breakaway allowed\n")
	os.Exit(0)
}

// TestTerminalBreakawayKept requires a terminal's job to allow breakaway, as
// it did before the tree moved onto Watch: a process the command starts with
// CREATE_BREAKAWAY_FROM_JOB starts (0064-MADR-export-the-process-tree-and-supervisor.md,
// L7).
func TestTerminalBreakawayKept(t *testing.T) {
	t.Parallel()
	terms := newTerminals(t)
	id := create(t, terms, breakawayMode, nil)
	waitExit(t, terms, id)
	resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: id})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Output, "breakaway allowed") {
		t.Fatalf("[L7] the terminal's job refused breakaway: %q", resp.Output)
	}
}
