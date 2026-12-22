//go:build windows

package proctree

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// HasGroups reports that there is no process group to signal here: Windows
// does not implement sending an interrupt
// (0027-MADR-agent-process-helper.md, S3).
const HasGroups = false

// HasTree reports that ending the process ends the processes it started.
const HasTree = true

// Prepare starts the process suspended, so that it runs nothing until Watch
// or Attach has put it in its job, keeping the caller's other creation
// flags; it refuses, with ErrSuspended, a Cmd the caller would start
// suspended itself, since Watch and Attach resume it
// (0030-MADR-record-initialize-on-arrival.md, "Amendment 2026-10-21,
// Windows: a process the agent starts before its job assignment", J4 and
// question 12). It keeps every other field the caller set, in the caller's
// own SysProcAttr, and leaves the Cmd unchanged when it refuses
// (0064-MADR-export-the-process-tree-and-supervisor.md, X3). A process
// Prepare readied that no Watch or Attach follows stays suspended: its
// caller kills it. No option changes what Prepare sets here: WithSession is
// for Unix, and WithBreakaway is the job's.
func Prepare(cmd *exec.Cmd, _ ...Option) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_SUSPENDED != 0 {
		return ErrSuspended
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	return nil
}

// SetDeathSignal has nothing to set here: the job ends the process should
// this one die, since its last handle closes then.
func SetDeathSignal(*exec.Cmd) {}

// AttachDelay is how long Watch and Attach wait before they assign the
// process to its job, zero but in a test: a test makes the assignment late
// with it, as a slow caller would, which only the suspended start keeps from
// mattering (the amendment above, question 13).
var AttachDelay atomic.Int64

// openProcess is the only way this package could open a process by its ID,
// which a reused ID makes unsafe: Watch and Attach never call it, and use
// the handle os.Process.WithHandle gives (0064-MADR L6). A test replaces it
// with one that fails.
var openProcess = windows.OpenProcess

// terminateJob ends every process in a job; a test replaces it with one that
// leaves the leader running (0087 R92).
var terminateJob = windows.TerminateJobObject

// Tree is the job object the process and the processes it starts run in. The
// job ends its processes when its last handle closes, should this process
// die too (0087 R4).
type Tree struct {
	proc    *os.Process
	pid     int
	cmd     *exec.Cmd     // the command Watch was given; nil after Attach
	exit    chan struct{} // closed once the leader has exited, unreaped; nil after Attach
	reapedc chan struct{} // closed once the leader has been reaped; nil after Attach
	status  *WaitStatus   // the leader's exit code, set before exit is closed

	// mu orders Kill, End's terminate and Release, so that Release closes the
	// job's handle only after an End or Kill in flight has used it, and
	// nothing uses it after (0064-MADR X4, X4b).
	mu       sync.Mutex
	job      windows.Handle
	released bool

	endOnce sync.Once
	report  Report
}

// jobHandles counts the job handles this package holds open: raised when
// newJob creates a job, lowered when closeJob closes one. A test reads it, so
// that a leaked job handle is counted exactly, whatever handles the runtime
// opens of its own (0064-MADR L18).
var jobHandles atomic.Int64

// closeJob closes a job's handle, counted out of jobHandles.
func closeJob(job windows.Handle) error {
	jobHandles.Add(-1)
	return windows.CloseHandle(job)
}

// newJob creates a job object that ends its processes when its last handle
// closes (0087 R4), allowing breakaway only under WithBreakaway (R5,
// 0064-MADR S2).
func newJob(s settings) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("proctree: creating the process's job object: %w", err)
	}
	jobHandles.Add(1)
	limits := uint32(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
	if s.breakaway {
		limits |= windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	}
	// On the heap, and kept alive across the call: SetInformationJobObject
	// takes the structure's address as a uintptr.
	info := &windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: limits},
	}
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(info)), uint32(unsafe.Sizeof(*info))) //nolint:gosec // G103: the structure Windows reads, as x/sys lays it out.
	runtime.KeepAlive(info)
	if err != nil {
		return 0, errors.Join(fmt.Errorf("proctree: limiting the process's job object: %w", err), closeJob(job))
	}
	return job, nil
}

// assign puts p in a new job through the handle os.Process.WithHandle gives,
// which meets no reused process ID, and then resumes it, which Prepare
// started suspended, so that a process it starts is in the job however late
// the assignment (0087 R5). With wait it also duplicates that handle with
// SYNCHRONIZE, for the wait on the leader (0064-MADR L6).
func assign(p *os.Process, s settings, wait bool) (job, wh windows.Handle, err error) {
	job, err = newJob(s)
	if err != nil {
		return 0, 0, err
	}
	if d := AttachDelay.Load(); d > 0 {
		time.Sleep(time.Duration(d))
	}
	var aerr error
	if err := p.WithHandle(func(h uintptr) {
		ph := windows.Handle(h)
		if aerr = windows.AssignProcessToJobObject(job, ph); aerr != nil || !wait {
			return
		}
		cur := windows.CurrentProcess()
		aerr = windows.DuplicateHandle(cur, ph, cur, &wh, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, 0)
	}); err != nil {
		aerr = err
	}
	if aerr != nil {
		return 0, 0, errors.Join(fmt.Errorf("proctree: assigning the process to its job object: %w", aerr), closeJob(job))
	}
	if err := resume(uint32(p.Pid)); err != nil { //nolint:gosec // G115: a Windows process ID is a DWORD.
		errs := []error{fmt.Errorf("proctree: resuming the process: %w", err), closeJob(job)}
		if wh != 0 {
			errs = append(errs, windows.CloseHandle(wh))
		}
		return 0, 0, errors.Join(errs...)
	}
	return job, wh, nil
}

// resume resumes the threads of process pid, the one thread of a process
// created suspended: os/exec closes the handle of its main thread, so they
// are found by a thread snapshot and opened by their IDs (J5).
func resume(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("listing its threads: %w", err)
	}
	defer windows.CloseHandle(snap) //nolint:errcheck // a snapshot handle: nothing to report.
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	resumed := 0
	for err = windows.Thread32First(snap, &entry); err == nil; err = windows.Thread32Next(snap, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		th, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return fmt.Errorf("opening thread %d: %w", entry.ThreadID, err)
		}
		_, rerr := windows.ResumeThread(th)
		cerr := windows.CloseHandle(th)
		if rerr != nil {
			return fmt.Errorf("resuming thread %d: %w", entry.ThreadID, rerr)
		}
		if cerr != nil {
			return fmt.Errorf("closing thread %d: %w", entry.ThreadID, cerr)
		}
		resumed++
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return fmt.Errorf("listing its threads: %w", err)
	}
	if resumed == 0 {
		return errors.New("no thread of it to resume")
	}
	return nil
}

// Watch is the tree of a command started after Prepare: a job as assign
// makes it, and a wait on the leader's handle, duplicated from the one
// os.Process holds and never opened by its process ID (0064-MADR L6), that
// does not reap it, so End reaps after the job is terminated. A command
// started without Prepare is no error, and is not protected: a process it
// starts before the assignment is outside the job. Watch refuses a command
// not started.
func Watch(cmd *exec.Cmd, opts ...Option) (*Tree, error) {
	if cmd == nil || cmd.Process == nil {
		return nil, errors.New("proctree: Watch: the command has not been started")
	}
	t := &Tree{proc: cmd.Process, pid: cmd.Process.Pid, cmd: cmd, exit: make(chan struct{}), reapedc: make(chan struct{})}
	job, wh, err := assign(cmd.Process, apply(opts), true)
	if err != nil {
		return nil, err
	}
	t.job = job
	go func() {
		if ev, err := windows.WaitForSingleObject(wh, windows.INFINITE); err == nil && ev == windows.WAIT_OBJECT_0 {
			var code uint32
			if windows.GetExitCodeProcess(wh, &code) == nil {
				t.status = &WaitStatus{Code: int(code), Exited: true}
			}
		}
		_ = windows.CloseHandle(wh) //nolint:errcheck // a wait handle only
		close(t.exit)
		emit(Event{Op: "exit", Pid: t.pid}) // once Exit is closed
	}()
	return t, nil
}

// Attach is the tree of a process started after Prepare, whose caller waits
// for it: a job as assign makes it. Its End terminates the job and never
// waits or reaps; its Exit and Reaped are nil (0064-MADR S20). Attach
// refuses a nil process.
func Attach(p *os.Process, opts ...Option) (*Tree, error) {
	if p == nil {
		return nil, errors.New("proctree: Attach: no process")
	}
	job, _, err := assign(p, apply(opts), false)
	if err != nil {
		return nil, err
	}
	return &Tree{proc: p, pid: p.Pid, job: job}, nil
}

// Exit is closed once the leader has exited, before it is reaped; nil for a
// tree Attach made.
func (t *Tree) Exit() <-chan struct{} { return t.exit }

// Reaped is closed once the leader has been reaped, on End's call or off it
// (0064-MADR X8); nil for a tree Attach made.
func (t *Tree) Reaped() <-chan struct{} { return t.reapedc }

// Terminate has no signal to send here, so a caller goes on to Kill
// (0064-MADR X2).
func (*Tree) Terminate() error { return errors.ErrUnsupported }

// Kill ends the job, the process and every process in it, with exit status
// 1, as Process.Kill reports on Windows (P6); Process.Kill is the fallback.
// After Release it does nothing.
func (t *Tree) Kill() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return nil
	}
	if err := terminateJob(t.job, 1); err != nil {
		if kerr := t.proc.Kill(); kerr != nil && !errors.Is(kerr, os.ErrProcessDone) {
			return errors.Join(err, kerr)
		}
	}
	return nil
}

// End terminates the job, which ends what the leader left running too, and
// then waits for the leader and reaps it (0087 R4: the job is Windows's
// ladder, with no grace). The wait is bounded by WaitDelay on the clock
// SetClock sets: a leader still running then is named in Survivors, End
// returns, and the wait and the reap go on off the call, Reaped closing once
// they are done (0087 R92). Report.Status is the leader's exit code whenever
// it has exited (R91). After Release, End terminates nothing, and still waits
// for and reaps the leader. A second End returns the first's report. On a
// tree Attach made, End terminates the job and waits for nothing.
func (t *Tree) End(time.Duration) Report {
	t.endOnce.Do(func() {
		t.mu.Lock()
		if !t.released {
			emit(Event{Op: "job", Pid: t.pid})
			if err := terminateJob(t.job, 1); err != nil { // R4: the job's processes, not the leader alone
				_ = t.proc.Kill() //nolint:errcheck // the fallback; a process already gone is the goal
			}
		}
		t.mu.Unlock()
		if t.cmd == nil { // S20: an Attach tree's End terminates only
			return
		}
		timer := NewTimer(WaitDelay)
		defer timer.Stop()
		select {
		case <-t.exit:
		case <-timer.C():
			t.report.Survivors = []int{t.pid} // R92: the leader outlived the job's end
			go t.reapWhenGone()
			return
		}
		t.report.Err = t.reap()
		t.report.Status = t.exitStatus()
		close(t.reapedc)
	})
	return t.report
}

// reapWhenGone reaps the leader off the call once it has exited (0087 R92).
func (t *Tree) reapWhenGone() {
	<-t.exit
	_ = t.reap()     //nolint:errcheck // the call has returned; its report named the survivor
	close(t.reapedc) // X8: Reaped closes after the off-call reap too
}

// reap waits for the leader, which has exited.
func (t *Tree) reap() error {
	emit(Event{Op: "reap", Pid: t.pid})
	return t.cmd.Wait()
}

// exitStatus is the leader's exit code once it has exited; nil while it
// runs (0087 R91).
func (t *Tree) exitStatus() *WaitStatus {
	select {
	case <-t.exit:
	default:
		return nil
	}
	if t.status != nil {
		s := *t.status
		return &s
	}
	if ps := t.cmd.ProcessState; ps != nil {
		return &WaitStatus{Code: ps.ExitCode(), Exited: true}
	}
	return nil
}

// Release closes the job's handle, once, under the tree's lock, so that it
// waits for an End or a Kill in flight. After it Terminate, Kill and a second
// Release do nothing, and a later End terminates nothing but still waits for
// and reaps the leader (0064-MADR X4, X4b). With the handle closed the job,
// which kills on close, ends what is left in it.
func (t *Tree) Release() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return
	}
	t.released = true
	_ = closeJob(t.job) //nolint:errcheck // nothing is left to do with it
}
