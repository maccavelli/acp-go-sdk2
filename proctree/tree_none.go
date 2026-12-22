//go:build !unix && !windows

package proctree

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

// HasGroups reports that there is no process group here.
const HasGroups = false

// HasTree reports that there is no tree of processes to end here.
const HasTree = false

// Prepare has no group to set up here, whatever the options.
func Prepare(*exec.Cmd, ...Option) error { return nil }

// SetDeathSignal has nothing to set here: there is no Pdeathsig.
func SetDeathSignal(*exec.Cmd) {}

// Tree is the process alone: there is no group or job here.
type Tree struct {
	proc    *os.Process
	cmd     *exec.Cmd     // nil after Attach
	exit    chan struct{} // closed once the watcher's Wait has returned; nil after Attach
	reapedc chan struct{} // closed with exit: the watcher's Wait is the reap; nil after Attach

	// Set by the watcher before exit is closed.
	waitErr error
	status  *WaitStatus

	endOnce sync.Once
	report  Report
}

// Watch is the tree of a started command: the process alone, reaped by a
// goroutine's Wait, which is its exit here. It refuses a command not
// started.
func Watch(cmd *exec.Cmd, _ ...Option) (*Tree, error) {
	if cmd == nil || cmd.Process == nil {
		return nil, errors.New("proctree: Watch: the command has not been started")
	}
	t := &Tree{proc: cmd.Process, cmd: cmd, exit: make(chan struct{}), reapedc: make(chan struct{})}
	go func() {
		t.waitErr = cmd.Wait()
		if ps := cmd.ProcessState; ps != nil {
			t.status = &WaitStatus{Code: ps.ExitCode(), Exited: ps.Exited()}
		}
		close(t.exit)
		emit(Event{Op: "exit", Pid: t.proc.Pid})
		emit(Event{Op: "reap", Pid: t.proc.Pid})
		close(t.reapedc)
	}()
	return t, nil
}

// Attach is the tree of a started process, the process alone, whose caller
// reaps it. It refuses a nil process.
func Attach(p *os.Process, _ ...Option) (*Tree, error) {
	if p == nil {
		return nil, errors.New("proctree: Attach: no process")
	}
	return &Tree{proc: p}, nil
}

// Exit is closed once the process has exited; nil for a tree Attach made.
func (t *Tree) Exit() <-chan struct{} { return t.exit }

// Reaped is closed once the process has been reaped; nil for a tree Attach
// made.
func (t *Tree) Reaped() <-chan struct{} { return t.reapedc }

// Terminate has no signal to send here, so a caller goes on to Kill.
func (*Tree) Terminate() error { return errors.ErrUnsupported }

// Kill kills the process alone.
func (t *Tree) Kill() error {
	if err := t.proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

// End kills the process if it has not exited, and returns its Wait's error
// and status; on a tree Attach made it kills the process and waits for
// nothing.
func (t *Tree) End(time.Duration) Report {
	t.endOnce.Do(func() {
		if t.cmd == nil {
			_ = t.Kill() //nolint:errcheck // a process already gone is the goal
			return
		}
		select {
		case <-t.exit:
		default:
			_ = t.Kill() //nolint:errcheck // as above
			<-t.exit
		}
		t.report = Report{Err: t.waitErr, Status: t.status}
	})
	return t.report
}

// Release has nothing to free here.
func (*Tree) Release() {}
