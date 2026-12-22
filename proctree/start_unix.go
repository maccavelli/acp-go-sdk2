//go:build unix

package proctree

import (
	"os/exec"
	"runtime"
)

// StartLocked is the locked start, for a caller that starts a tree with no
// supervisor (0087 R71; 0064-MADR-export-the-process-tree-and-supervisor.md,
// U71b). It starts a goroutine of its own, which locks itself to its OS
// thread, calls Prepare and SetDeathSignal, starts cmd and Watches it, and
// hands the Tree back; StartLocked returns as soon as the start and the Watch
// are done, or have failed. Linux sends a Pdeathsig when the thread that
// started the child ends, so the owning goroutine keeps its thread until the
// leader has exited (Exit closed), and then unlocks it, with an "unlock" hook
// event, and ends; a Pdeathsig acts on the leader only, and once it has
// exited has nothing left to act on, so the caller never holds a lock and
// returns when End returns, even while a survivor of SIGKILL keeps the reap
// off the call (0087 R84). On a failed start the thread is unlocked, with the
// event, before StartLocked returns; a cmd already started is refused with
// exec's error (L13).
func StartLocked(cmd *exec.Cmd, opts ...Option) (*Tree, error) {
	type started struct {
		t   *Tree
		err error
	}
	res := make(chan started, 1)
	go func() {
		runtime.LockOSThread()
		t, err := prepareStartWatch(cmd, opts)
		if err != nil {
			runtime.UnlockOSThread()
			emit(Event{Op: "unlock", Pid: pidOf(cmd)}) // L13: unlocked before StartLocked returns
			res <- started{err: err}
			return
		}
		res <- started{t: t}
		<-t.Exit()
		runtime.UnlockOSThread()
		emit(Event{Op: "unlock", Pid: t.pid}) // U71b: at Exit, not at the reap
	}()
	r := <-res
	return r.t, r.err
}

// prepareStartWatch readies, starts and watches cmd, on the caller's thread.
func prepareStartWatch(cmd *exec.Cmd, opts []Option) (*Tree, error) {
	if err := Prepare(cmd, opts...); err != nil {
		return nil, err
	}
	SetDeathSignal(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return Watch(cmd, opts...)
}

// pidOf is cmd's process's ID, 0 when it has none.
func pidOf(cmd *exec.Cmd) int {
	if cmd.Process == nil {
		return 0
	}
	return cmd.Process.Pid
}
