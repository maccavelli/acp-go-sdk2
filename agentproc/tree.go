package agentproc

import (
	"errors"
	"os/exec"
	"strconv"
	"time"

	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// prepare readies the agent's Cmd for its process group or job, which
// proctree holds, shared with clienthost
// (0041-MADR-close-the-gaps-the-consumers-wait-on.md, question 1), and gives
// the agent its death signal, where there is one
// (0029-MADR-unix-client-death-pdeathsig.md). Its refusals name the agent's
// Command.
func prepare(cmd *exec.Cmd) error {
	switch err := proctree.Prepare(cmd); {
	case errors.Is(err, proctree.ErrPgidSet):
		return errors.New("agentproc: Command.Cmd.SysProcAttr.Pgid is set; the agent needs a process group of its own")
	case errors.Is(err, proctree.ErrSuspended):
		return errors.New("agentproc: Command.Cmd.SysProcAttr.CreationFlags has CREATE_SUSPENDED; Start starts the agent suspended itself")
	case err != nil:
		return err
	}
	proctree.SetDeathSignal(cmd)
	return nil
}

// procTree is what a child agent uses of its *proctree.Tree, so that a test
// can stand in a tree of its own
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1b, the owner's
// ruling D-A).
type procTree interface {
	Exit() <-chan struct{}
	Reaped() <-chan struct{}
	Terminate() error
	Kill() error
	End(grace time.Duration) proctree.Report
	Release()
}

// watchTree is proctree.Watch with WithBreakaway, which keeps the agent's
// job allowing breakaway (0030-MADR-record-initialize-on-arrival.md, the
// amendment of 2026-10-21, W3 and W4), and which Start calls once the agent
// has started; a test replaces it, with one that fails, so that Start's
// abandonment runs (0049-PLAN-tooling-fixes.md, phase 5, F-C), or with a
// tree of its own (0064-MADR X1b).
var watchTree = func(cmd *exec.Cmd) (procTree, error) {
	t, err := proctree.Watch(cmd, proctree.WithBreakaway())
	if err != nil {
		return nil, err
	}
	return t, nil
}

// reportError is the agent's error from its tree's report: the reap's error,
// or, when the reap went on off the call because a process of the agent's
// survived SIGKILL, an error made from the agent's own status, worded as
// os.ProcessState words it, which is not an *exec.ExitError
// (0064-MADR X1b); nil for an exit of status 0.
func reportError(r proctree.Report) error {
	if r.Err != nil || r.Status == nil {
		return r.Err
	}
	switch s := *r.Status; {
	case !s.Exited:
		return &statusError{text: "signal: " + s.Signal.String()}
	case s.Code != 0:
		return &statusError{text: "exit status " + strconv.Itoa(s.Code)}
	}
	return nil
}

// statusError is an agent's status, when its reap went on off the call.
type statusError struct{ text string }

func (e *statusError) Error() string { return e.text }
