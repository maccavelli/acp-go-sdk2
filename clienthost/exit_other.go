//go:build !unix

package clienthost

import (
	"os"

	acp "github.com/maccavelli/acp-go-sdk2"
	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// exitStatus is the command's exit code: there are no signals here, and a
// killed command on Windows exits with status 1, which its job's end gives.
func exitStatus(ps *os.ProcessState) acp.TerminalExitStatus {
	if ps == nil {
		return acp.TerminalExitStatus{}
	}
	return codeStatus(int64(ps.ExitCode()))
}

// waitStatus is exitStatus for the status a tree's report carries when the
// command's reap went on off the call
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1b): its exit code
// alone, since there are no signals here.
func waitStatus(ws proctree.WaitStatus) acp.TerminalExitStatus {
	return codeStatus(int64(ws.Code))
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
