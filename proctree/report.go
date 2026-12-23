package proctree

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
)

// Report is what End did, and what it could not do, as a value its caller
// reads.
//
// Err is the leader's wait error when End reaped it. When the reap goes on
// off the call (0087 R84, R92) it is nil, unless the watch of the leader's
// exit failed: then, on Unix, it is that failure, worded as the reap words
// it, "proctree: watching pid <n>: …"
// (0064-MADR-export-the-process-tree-and-supervisor.md, L22). Status is the leader's wait status once it
// has exited by the time End returns, whether or not the reap went off the
// call, and nil while it still runs: never an invented 0 (0087 R91).
// Unsignalled are the members of another user a group signal could not reach
// (0087 R41, R83). NoHandle are the members of this process's user that the
// Linux fallback could not signal, since no pidfd could be opened for them;
// none is signalled by its process ID (0064-MADR X9); on Windows, the
// members of the job End could not open, access denied, so it neither
// waited on them nor ended them by their IDs (L40). ListErr is why the group
// could not be listed (0087 R82), or a member of it read (L39), or on
// Windows why the job could not be frozen or listed, or a member of it
// opened or checked (L40); the ladder then fails safe. Survivors are the
// processes still there WaitDelay after SIGKILL, or on Windows after the job
// was terminated (0087 R84, R92; L38).
type Report struct {
	Err         error
	Status      *WaitStatus
	Unsignalled []int
	NoHandle    []int
	ListErr     error
	Survivors   []int
}

// String is the report's text for a log line, "" when there is nothing to
// say.
func (r Report) String() string {
	var parts []string
	if len(r.Survivors) > 0 {
		parts = append(parts, "the command's processes "+pids(r.Survivors)+" did not exit after SIGKILL")
	}
	if len(r.Unsignalled) > 0 {
		parts = append(parts, "processes "+pids(r.Unsignalled)+" of another user were not signalled")
	}
	if len(r.NoHandle) > 0 {
		parts = append(parts, "processes "+pids(r.NoHandle)+" were not signalled: no pidfd could be opened")
	}
	if r.ListErr != nil {
		parts = append(parts, fmt.Sprintf("the command's process group could not be listed: %v", r.ListErr))
	}
	return strings.Join(parts, "; ")
}

func pids(ps []int) string {
	s := make([]string, len(ps))
	for i, p := range ps {
		s[i] = strconv.Itoa(p)
	}
	return strings.Join(s, ", ")
}

// WaitStatus is how a process ended. Exited reports an exit of its own, with
// Code its exit status; otherwise a signal ended it, Signal names it,
// CoreDumped reports a core, and Code is -1, as os.ProcessState.ExitCode
// gives. On Windows only Code and Exited are set.
type WaitStatus struct {
	Code       int
	Signal     syscall.Signal
	Exited     bool
	CoreDumped bool
}
