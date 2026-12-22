//go:build unix

package clienthost

import (
	"os"
	"syscall"

	acp "github.com/maccavelli/acp-go-sdk2"
	"github.com/maccavelli/acp-go-sdk2/proctree"
	"golang.org/x/sys/unix"
)

// exitStatus is how the command ended: the signal that ended it, by its
// name, such as "SIGKILL", or else its exit code.
func exitStatus(ps *os.ProcessState) acp.TerminalExitStatus {
	if ps == nil {
		return acp.TerminalExitStatus{}
	}
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return signalStatus(ws.Signal())
	}
	return codeStatus(int64(ps.ExitCode()))
}

// waitStatus is exitStatus for the status a tree's report carries when the
// command's reap went on off the call
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1b).
func waitStatus(ws proctree.WaitStatus) acp.TerminalExitStatus {
	if !ws.Exited {
		return signalStatus(ws.Signal)
	}
	return codeStatus(int64(ws.Code))
}

// signalStatus names the signal that ended the command.
func signalStatus(sig syscall.Signal) acp.TerminalExitStatus {
	name := unix.SignalName(sig)
	if name == "" {
		name = sig.String()
	}
	return acp.TerminalExitStatus{Signal: &name}
}

// codeStatus is an exit code, when it is one a status can hold.
func codeStatus(code int64) acp.TerminalExitStatus {
	var s acp.TerminalExitStatus
	if code >= 0 && code <= int64(^uint32(0)) {
		c := uint32(code)
		s.ExitCode = &c
	}
	return s
}
