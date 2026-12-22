package agentproc

import (
	"syscall"
	"testing"

	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// hasGroups reports that the agent runs in a process group Close can signal.
const hasGroups = proctree.HasGroups

// hasTree reports that stopping the agent ends the processes it started.
const hasTree = proctree.HasTree

// reportError words an agent's status as os.ProcessState.String does: "exit
// status <n>", "signal: <name>", and " (core dumped)" after a signal that
// dumped core; an exit of status 0 is nil
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1b, L16). SIGQUIT,
// since js's syscall defines no SIGSEGV; the wanted text is built from
// Signal.String, whose names differ by GOOS.
func TestReportErrorText(t *testing.T) {
	quit := "signal: " + syscall.SIGQUIT.String()
	for _, c := range []struct {
		name   string
		status proctree.WaitStatus
		want   string
	}{
		{"exit 3", proctree.WaitStatus{Code: 3, Exited: true}, "exit status 3"},
		{"SIGQUIT", proctree.WaitStatus{Code: -1, Signal: syscall.SIGQUIT}, quit},
		{"SIGQUIT, core dumped", proctree.WaitStatus{Code: -1, Signal: syscall.SIGQUIT, CoreDumped: true}, quit + " (core dumped)"},
		{"exit 0", proctree.WaitStatus{Code: 0, Exited: true}, ""},
	} {
		s := c.status
		err := reportError(proctree.Report{Status: &s, Survivors: []int{1 << 30}})
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("[L16] reportError(%s) = %q, want %q", c.name, got, c.want)
		}
	}
}
