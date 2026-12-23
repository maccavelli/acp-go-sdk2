package proctree

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// kernel32's calls x/sys does not wrap, which only these tests make;
// IsProcessInJob is the package's own procIsProcessInJob.
var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetProcessHandleCount = kernel32.NewProc("GetProcessHandleCount")
	procPeekNamedPipe         = kernel32.NewProc("PeekNamedPipe")
)

// inJob reports whether process pid is in job.
func inJob(t *testing.T, pid int, job windows.Handle) bool {
	t.Helper()
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatalf("opening process %d: %v", pid, err)
	}
	defer windows.CloseHandle(h)
	var in int32
	if r, _, err := procIsProcessInJob.Call(uintptr(h), uintptr(job), uintptr(unsafe.Pointer(&in))); r == 0 {
		t.Fatalf("IsProcessInJob: %v", err)
	}
	return in != 0
}

// handleCount is this process's count of open handles.
func handleCount(t *testing.T) uint32 {
	t.Helper()
	var n uint32
	if r, _, err := procGetProcessHandleCount.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&n))); r == 0 {
		t.Fatalf("GetProcessHandleCount: %v", err)
	}
	return n
}

// limits are a job's limit flags.
func limits(t *testing.T, job windows.Handle) uint32 {
	t.Helper()
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
		t.Fatalf("QueryInformationJobObject: %v", err)
	}
	return info.BasicLimitInformation.LimitFlags
}

// startWatchedHelper starts the test binary as helper mode, prepared, and
// watches it with opts; the tree is ended and released when the test ends.
func startWatchedHelper(t *testing.T, mode string, opts ...Option) (*exec.Cmd, *Tree) {
	t.Helper()
	cmd, _ := startHelper(t, mode)
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	tr, err := Watch(cmd, opts...)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		tr.End(testGrace)
		tr.Release()
	})
	return cmd, tr
}

// The job allows no breakaway unless WithBreakaway is given, and ends its
// processes when its last handle closes either way (0064-MADR S2; 0087 R4,
// R5).
func TestJobNoBreakawayByDefault(t *testing.T) {
	_, tr := startWatchedHelper(t, "spin")
	f := limits(t, tr.job)
	if f&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK != 0 {
		t.Errorf("[S2] the job's limits %#x allow breakaway without WithBreakaway", f)
	}
	if f&windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE == 0 {
		t.Errorf("[S2,U4] the job's limits %#x do not kill on close", f)
	}
}

func TestJobBreakawayOption(t *testing.T) {
	_, tr := startWatchedHelper(t, "spin", WithBreakaway())
	f := limits(t, tr.job)
	if f&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK == 0 {
		t.Errorf("[S2] the job's limits %#x do not allow breakaway under WithBreakaway", f)
	}
	if f&windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE == 0 {
		t.Errorf("[S2,U4] the job's limits %#x do not kill on close", f)
	}
}

// A grandchild the leader starts at once is in the job however late the
// assignment, since Prepare starts the leader suspended and Watch resumes it
// only once it is in the job (0087 R5).
func TestJobHoldsEarlyGrandchild(t *testing.T) {
	AttachDelay.Store(int64(3 * time.Second))
	defer AttachDelay.Store(0)
	cmd, r := startHelper(t, "early")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	tr, err := Watch(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	defer tr.Release()
	defer tr.End(testGrace)
	gc := grandchildOf(t, bufio.NewReader(r))
	if !inJob(t, gc, tr.job) {
		t.Fatalf("[U5] the grandchild %d the leader started at once is outside the job assigned late", gc)
	}
}

// Terminate has no signal to send on Windows: it returns
// errors.ErrUnsupported and leaves the tree running (0064-MADR X2).
func TestTerminateUnsupportedOnWindows(t *testing.T) {
	cmd, tr := startWatchedHelper(t, "spin")
	if err := tr.Terminate(); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("[X2] Terminate = %v, want errors.ErrUnsupported", err)
	}
	if !running(cmd.Process.Pid) {
		t.Fatalf("[X2] the leader does not run after Terminate")
	}
}

// Release closes the job's handle once: 50 trees ended and released leave
// this process's handle count where it began, and Kill after Release returns
// nil and does nothing (0064-MADR X4).
func TestReleaseClosesJobOnce(t *testing.T) {
	tree := func() *Tree {
		// cmd.exe, with no pipes of the test's, so that a tree's own handles
		// are the only ones it could leave.
		cmd := exec.Command("cmd.exe", "/c", "exit 0") //nolint:noctx // a process that exits at once
		if err := Prepare(cmd); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		tr, err := Watch(cmd)
		if err != nil {
			t.Fatal(err)
		}
		<-tr.Exit() // its own exit 0, not the job's end
		if rep := tr.End(testGrace); rep.Err != nil {
			t.Fatalf("End: %v", rep.Err)
		}
		tr.Release()
		tr.Release()
		return tr
	}
	tree() // the first tree's one-off handles, such as kernel32's, are not counted
	before, jobs := handleCount(t), jobHandles.Load()
	var last *Tree
	for range 50 {
		last = tree()
	}
	// The job handles this package holds are counted exactly, with an
	// allowance of 0; the process's own handle count moves with the runtime's
	// threads, so it is only logged (0064-MADR L18).
	after := handleCount(t)
	t.Logf("50 released trees: the process's handles %d before, %d after (delta %d)", before, after, after-before)
	if left := jobHandles.Load() - jobs; left != 0 {
		t.Fatalf("[X4,L18] 50 released trees left %d job handles open: a job's handle is not closed", left)
	}
	if err := last.Kill(); err != nil {
		t.Fatalf("[X4] Kill after Release = %v, want nil", err)
	}
}

// Watch never opens the leader by its process ID: the wait handle is
// duplicated from the one os.Process holds (0064-MADR L6).
func TestWatchNeverOpensByPid(t *testing.T) {
	var mu sync.Mutex
	opened := 0
	old := openProcess
	openProcess = func(uint32, bool, uint32) (windows.Handle, error) {
		mu.Lock()
		defer mu.Unlock()
		opened++
		return 0, windows.ERROR_ACCESS_DENIED
	}
	t.Cleanup(func() { openProcess = old })
	cmd, _ := startHelper(t, "exit")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	tr, err := Watch(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("[L6] Watch with opening by pid refused: %v", err)
	}
	<-tr.Exit()
	tr.End(testGrace)
	tr.Release()
	mu.Lock()
	defer mu.Unlock()
	if opened != 0 {
		t.Fatalf("[L6] Watch opened a process by its ID %d times", opened)
	}
}

// A process Prepare readied that no Watch follows stays suspended: its main
// thread's suspend count is at least one (0064-MADR X3).
func TestPrepareWithoutWatchStaysSuspended(t *testing.T) {
	// A helper that sleeps, so that a process that ran still has its threads
	// to read.
	cmd, _ := startHelper(t, "spin")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snap)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err = windows.Thread32First(snap, &entry); err == nil; err = windows.Thread32Next(snap, &entry) {
		if entry.OwnerProcessID != uint32(cmd.Process.Pid) {
			continue
		}
		th, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		prev, err := windows.ResumeThread(th) // its previous suspend count
		_ = windows.CloseHandle(th)
		if err != nil {
			t.Fatal(err)
		}
		if prev < 1 {
			t.Fatalf("[X3] a process Prepare readied ran before any Watch: its thread's suspend count was %d", prev)
		}
		return
	}
	t.Fatalf("[X3] no thread of process %d found, so it ran and exited before any Watch: %v", cmd.Process.Pid, err)
}

// An Attach tree's End terminates the job and waits on its members, the
// leader among them, and never reaps the leader: once End returns, a
// multithreaded grandchild's pipe is closed; Exit and Reaped are nil; the
// report has no error, status or survivor; and the caller's own reap reads
// the job's end, exit status 1 (0064-MADR L41, S20; it replaces S20's
// TestAttachEndTerminatesOnly here, whose checks it keeps).
func TestAttachEndWaitsForMembers(t *testing.T) {
	t.Cleanup(SetClock(&FakeClock{})) // never advanced: only the members' end returns End
	var mu sync.Mutex
	var reaps []int
	t.Cleanup(SetHook(func(e Event) {
		if e.Op == "reap" {
			mu.Lock()
			reaps = append(reaps, e.Pid)
			mu.Unlock()
		}
	}))
	cmd, tr, r, _, _, _ := startParent(t, "mtparent", true)
	if tr.Exit() != nil || tr.Reaped() != nil {
		t.Errorf("[S20] an Attach tree's Exit and Reaped are %v and %v, want nil", tr.Exit(), tr.Reaped())
	}
	rep := tr.End(testGrace)
	if !pipeBroken(r) {
		t.Fatalf("[L41] a member's pipe is open once an Attach tree's End returned: %+v", rep)
	}
	if rep.Err != nil || rep.Status != nil || len(rep.Survivors) > 0 {
		t.Fatalf("[L41,S20] Attach's End = %+v, want no error, status or survivor: it never reaps", rep)
	}
	mu.Lock()
	reaped := slices.Contains(reaps, cmd.Process.Pid)
	mu.Unlock()
	if reaped {
		t.Fatalf("[L41,S20] an Attach tree's End reaped its leader")
	}
	var ee *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("[S20] the caller's own reap after End = %v, want exit status 1 from the job's end", err)
	}
}

// After Release, End freezes, lists and terminates nothing: it waits on the
// leader alone, and returns once the leader has exited, not WaitDelay later,
// with no ListErr; a Watch tree's leader is reaped, an Attach tree's is not
// (0064-MADR L41, X4b). The SDK's hook has no freeze or list step, so the
// seam records those calls.
func TestEndAfterReleaseWaitsLeaderOnly(t *testing.T) {
	for _, attach := range []bool{false, true} {
		name := map[bool]string{false: "watch", true: "attach"}[attach]
		t.Run(name, func(t *testing.T) {
			t.Cleanup(SetClock(&FakeClock{})) // never advanced: End returns on the leader's exit or not at all
			var mu sync.Mutex
			var steps []string
			first := make(chan string, 1) // the first of freeze, list, terminate and End's return
			step := func(s string) {
				mu.Lock()
				steps = append(steps, s)
				mu.Unlock()
				if s != "reap" {
					select {
					case first <- s:
					default:
					}
				}
			}
			t.Cleanup(SetHook(func(e Event) {
				if e.Op == "job" || e.Op == "reap" {
					step(e.Op)
				}
			}))
			old := jobSys
			t.Cleanup(func() { jobSys = old })
			setLimits, query := jobSys.setLimits, jobSys.query
			jobSys.setLimits = func(job windows.Handle, info *windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION) error {
				step("freeze")
				return setLimits(job, info)
			}
			jobSys.query = func(job windows.Handle, info unsafe.Pointer, size uint32) error {
				step("list")
				return query(job, info, size)
			}
			cmd, _ := startHelper(t, "spin")
			if err := Prepare(cmd); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Stdout.(*os.File).Close()
			var tr *Tree
			var err error
			if attach {
				tr, err = Attach(cmd.Process)
			} else {
				tr, err = Watch(cmd)
			}
			if err != nil {
				t.Fatal(err)
			}
			tr.Release() // the job's last handle: its processes end
			ended := make(chan Report, 1)
			go func() {
				rep := tr.End(testGrace)
				step("returned")
				ended <- rep
			}()
			if s := <-first; s != "returned" {
				t.Fatalf("[L41] End after Release took the step %q first: want no freeze, list or terminate", s)
			}
			rep := <-ended
			if attach {
				_ = cmd.Wait() // the caller's reap; the job ended the process
			} else {
				<-tr.Reaped()
			}
			mu.Lock()
			got := slices.Clone(steps)
			mu.Unlock()
			if slices.Contains(got, "freeze") || slices.Contains(got, "list") || slices.Contains(got, "job") {
				t.Fatalf("[L41] End after Release took the steps %v: want none of freeze, list or terminate", got)
			}
			if rep.ListErr != nil || len(rep.Survivors) > 0 {
				t.Fatalf("[L41] End after Release = %+v, want no listing reported and no survivor", rep)
			}
			if reaped := slices.Contains(got, "reap"); reaped == attach {
				t.Fatalf("[L41] a %s tree's leader reaped %v after Release: %v", name, reaped, got)
			}
		})
	}
}

// fakeJob is a job of fake members for End, through jobSys: each pid's
// handle is the pid itself, signalled once the test releases it.
type fakeJob struct {
	mu       sync.Mutex
	cond     *sync.Cond
	pids     []int
	openErr  map[int]error // what OpenProcess gives for a pid, if it fails
	inJobErr map[int]error // what IsProcessInJob gives for a pid, if it fails
	released map[windows.Handle]bool
	opened   []int
	waited   []windows.Handle // the handles of every wait that returned
	freeze   error
	list     error
}

// withFakeJob makes End's system calls, the terminate's included, a fake
// job of pids; they are restored when the test ends.
func withFakeJob(t *testing.T, pids ...int) *fakeJob {
	t.Helper()
	f := &fakeJob{pids: pids, openErr: map[int]error{}, inJobErr: map[int]error{}, released: map[windows.Handle]bool{}}
	f.cond = sync.NewCond(&f.mu)
	old, oldTerminate := jobSys, terminateJob
	terminateJob = func(windows.Handle, uint32) error { return nil }
	jobSys = jobCalls{
		setLimits: func(windows.Handle, *windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION) error { return f.freeze },
		query:     f.query,
		open: func(pid int) (windows.Handle, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if err := f.openErr[pid]; err != nil {
				return 0, err
			}
			f.opened = append(f.opened, pid)
			return windows.Handle(pid), nil
		},
		inJob: func(h, _ windows.Handle) (bool, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if err := f.inJobErr[int(h)]; err != nil {
				return false, err
			}
			return true, nil
		},
		wait: func(hs []windows.Handle) {
			f.mu.Lock()
			defer f.mu.Unlock()
			for slices.ContainsFunc(hs, func(h windows.Handle) bool { return !f.released[h] }) {
				f.cond.Wait()
			}
			f.waited = append(f.waited, hs...)
		},
		signalled: func(h windows.Handle) bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.released[h]
		},
		closeHandle: func(windows.Handle) {},
	}
	t.Cleanup(func() { jobSys, terminateJob = old, oldTerminate })
	return f
}

// query answers JobObjectBasicProcessIdList into the buffer it is given,
// with ERROR_MORE_DATA when the pids do not all fit.
func (f *fakeJob) query(_ windows.Handle, info unsafe.Pointer, size uint32) error {
	if f.list != nil {
		return f.list
	}
	const word = unsafe.Sizeof(uintptr(0))
	buf := unsafe.Slice((*uintptr)(info), uintptr(size)/word)
	head := 8 / word
	n := min(len(buf)-int(head), len(f.pids))
	counts := (*[2]uint32)(info)
	counts[0], counts[1] = uint32(len(f.pids)), uint32(n)
	for i := range n {
		buf[head+uintptr(i)] = uintptr(f.pids[i])
	}
	if n < len(f.pids) {
		return windows.ERROR_MORE_DATA
	}
	return nil
}

func (f *fakeJob) release(pids ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range pids {
		f.released[windows.Handle(p)] = true
	}
	f.cond.Broadcast()
}

func (f *fakeJob) record() (opened []int, waited []windows.Handle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.opened), slices.Clone(f.waited)
}

// fakeTree is a Watch tree of the fake job whose leader, its first member,
// has exited; its command was never started, so its reap returns an error
// at once. It is never released: its job handle is not a real one.
func fakeTree(leader int) *Tree {
	exit := make(chan struct{})
	close(exit)
	return &Tree{job: windows.Handle(1), pid: leader, cmd: &exec.Cmd{}, exit: exit, reapedc: make(chan struct{})}
}

// members are the pids from..to.
func members(from, to int) []int {
	var ps []int
	for p := from; p <= to; p++ {
		ps = append(ps, p)
	}
	return ps
}

// endAsync runs End in a goroutine; the channel gives its report.
func endAsync(tr *Tree) <-chan Report {
	done := make(chan Report, 1)
	go func() { done <- tr.End(testGrace) }()
	return done
}

// End waits on every member, in batches of 64 handles: with 70 members it
// returns only once the 70th has ended, and names it alone when it is held
// past WaitDelay (0064-MADR L38).
func TestJobEndWaitsBeyond64(t *testing.T) {
	const leader, last = 101, 170
	t.Run("returns_after_the_70th", func(t *testing.T) {
		t.Cleanup(SetClock(&FakeClock{})) // never advanced
		f := withFakeJob(t, members(leader, last)...)
		f.release(members(leader, last-1)...)
		tr := fakeTree(leader)
		done := endAsync(tr)
		f.release(last)
		rep := <-done
		opened, waited := f.record()
		if len(opened) != last-leader+1 {
			t.Fatalf("[L38,L40] %d of the job's %d members were listed", len(opened), last-leader+1)
		}
		if !slices.Contains(waited, windows.Handle(last)) || len(rep.Survivors) != 0 {
			t.Fatalf("[L38] End returned without waiting on the 70th member (waited %v): %+v", waited, rep)
		}
	})
	t.Run("held_past_WaitDelay", func(t *testing.T) {
		c := &FakeClock{}
		t.Cleanup(SetClock(c))
		f := withFakeJob(t, members(leader, last)...)
		f.release(members(leader, last-1)...)
		tr := fakeTree(leader)
		done := endAsync(tr)
		c.WaitTimers(1)
		c.Advance(WaitDelay)
		rep := <-done
		f.release(last)
		<-tr.Reaped() // the off-call wait, before the seam is restored
		if opened, _ := f.record(); len(opened) != last-leader+1 {
			t.Fatalf("[L38,L40] %d of the job's %d members were listed", len(opened), last-leader+1)
		}
		if !slices.Equal(rep.Survivors, []int{last}) {
			t.Fatalf("[L38] want the 70th member alone named, held past WaitDelay: %+v", rep)
		}
	})
}

// A pid list that does not fit is queried again in a buffer grown to the
// count reported, so every member is listed and waited on (0064-MADR L40).
func TestJobPidListGrows(t *testing.T) {
	const leader, last = 101, 170
	t.Cleanup(SetClock(&FakeClock{})) // never advanced
	f := withFakeJob(t, members(leader, last)...)
	f.release(members(leader, last)...)
	rep := fakeTree(leader).End(testGrace)
	opened, waited := f.record()
	for _, p := range members(leader, last) {
		if !slices.Contains(opened, p) {
			t.Fatalf("[L40] member %d was not listed (%d listed): %+v", p, len(opened), rep)
		}
		if !slices.Contains(waited, windows.Handle(p)) { // the wait on each is L38's
			t.Fatalf("[L40,L38] member %d was listed and not waited on: %+v", p, rep)
		}
	}
}

// waitDelayed advances c past End's timer once End has made it, and returns
// End's report, failing unless End returned only when the timer fired: an
// End that returns before WaitDelay stops its timer, which then never fires.
func waitDelayed(t *testing.T, c *FakeClock, done <-chan Report, why string) Report {
	t.Helper()
	var tm *fakeTimer
	for tm == nil {
		c.mu.Lock()
		if len(c.timers) > 0 {
			tm = c.timers[0]
		}
		c.mu.Unlock()
		if tm != nil {
			break
		}
		select {
		case rep := <-done:
			t.Fatalf("[L40] End returned before WaitDelay after %s: %+v", why, rep)
		default:
			time.Sleep(time.Millisecond)
		}
	}
	c.Advance(WaitDelay)
	rep := <-done
	c.mu.Lock()
	fired := tm.fired
	c.mu.Unlock()
	if !fired {
		t.Fatalf("[L40] End returned before WaitDelay after %s, its timer stopped unfired: %+v", why, rep)
	}
	return rep
}

// A freeze or a listing that fails is reported in ListErr, the job is still
// terminated, and End waits the whole WaitDelay before it returns, though
// every handle it holds is signalled (0064-MADR L40).
func TestJobEnumerationFailsSafe(t *testing.T) {
	const leader = 101
	for _, step := range []string{"freezing", "listing"} {
		t.Run(step, func(t *testing.T) {
			c := &FakeClock{}
			t.Cleanup(SetClock(c))
			var mu sync.Mutex
			terminated := false
			t.Cleanup(SetHook(func(e Event) {
				if e.Op == "job" && e.Pid == leader {
					mu.Lock()
					terminated = true
					mu.Unlock()
				}
			}))
			f := withFakeJob(t, members(leader, leader+2)...)
			if step == "freezing" {
				f.freeze = windows.ERROR_ACCESS_DENIED
			} else {
				f.list = windows.ERROR_ACCESS_DENIED
			}
			f.release(members(leader, leader+2)...)
			rep := waitDelayed(t, c, endAsync(fakeTree(leader)), "a failed "+step)
			if rep.ListErr == nil || !strings.Contains(rep.ListErr.Error(), step) {
				t.Fatalf("[L40] the failed %s is not in ListErr: %+v", step, rep)
			}
			mu.Lock()
			defer mu.Unlock()
			if !terminated {
				t.Fatalf("[L40] the job was not terminated after a failed %s", step)
			}
		})
	}
}

// A member whose opening is denied is named in NoHandle and never waited on;
// the others are waited on. One that has exited since the listing (no such
// process) is dropped, not named. One whose opening fails otherwise, or
// whose membership check fails, is named in ListErr, and End then waits the
// whole WaitDelay (0064-MADR L40).
func TestJobMemberNoHandleNamed(t *testing.T) {
	const leader, other, last = 101, 102, 103
	t.Run("denied", func(t *testing.T) {
		t.Cleanup(SetClock(&FakeClock{})) // never advanced
		f := withFakeJob(t, leader, other, last)
		f.openErr[other] = windows.ERROR_ACCESS_DENIED
		f.release(leader, other, last)
		rep := fakeTree(leader).End(testGrace)
		if !slices.Equal(rep.NoHandle, []int{other}) || rep.ListErr != nil {
			t.Fatalf("[L40] the member whose opening was denied is not named alone in NoHandle: %+v", rep)
		}
		_, waited := f.record()
		if slices.Contains(waited, windows.Handle(other)) {
			t.Fatalf("[L40] the member whose opening was denied was waited on: %v", waited)
		}
		if !slices.Contains(waited, windows.Handle(last)) { // the wait on each is L38's
			t.Fatalf("[L40,L38] the members waited on are %v", waited)
		}
	})
	t.Run("exited", func(t *testing.T) {
		t.Cleanup(SetClock(&FakeClock{})) // never advanced
		f := withFakeJob(t, leader, other, last)
		f.openErr[other] = windows.ERROR_INVALID_PARAMETER
		f.release(leader, other, last)
		rep := fakeTree(leader).End(testGrace)
		if len(rep.NoHandle) > 0 || rep.ListErr != nil || len(rep.Survivors) > 0 {
			t.Fatalf("[L40] a member that exited before its opening was reported: %+v", rep)
		}
	})
	for _, c := range []struct {
		name string
		set  func(*fakeJob)
	}{
		{"open_fails", func(f *fakeJob) { f.openErr[other] = windows.ERROR_NOT_ENOUGH_MEMORY }},
		{"membership_check_fails", func(f *fakeJob) { f.inJobErr[other] = windows.ERROR_INVALID_HANDLE }},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock := &FakeClock{}
			t.Cleanup(SetClock(clock))
			f := withFakeJob(t, leader, other, last)
			c.set(f)
			f.release(leader, other, last)
			rep := waitDelayed(t, clock, endAsync(fakeTree(leader)), c.name)
			if rep.ListErr == nil || !strings.Contains(rep.ListErr.Error(), strconv.Itoa(other)) || len(rep.NoHandle) > 0 {
				t.Fatalf("[L40] the member %d is not named in ListErr alone: %+v", other, rep)
			}
		})
	}
}

// End's wait for the leader after the job is terminated is bounded by
// WaitDelay: a leader still running then is named in Survivors, End returns,
// and the reap goes on off the call, Reaped closing once the leader exits
// (0087 R92; 0064-MADR R92').
func TestWindowsEndBoundedAfterTerminate(t *testing.T) {
	c := &FakeClock{}
	t.Cleanup(SetClock(c))
	old := terminateJob
	terminateJob = func(windows.Handle, uint32) error { return nil } // the leader outlives the job's end
	t.Cleanup(func() { terminateJob = old })
	cmd, _ := startHelper(t, "spin")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	tr, err := Watch(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Release()
	ended := make(chan Report, 1)
	go func() { ended <- tr.End(testGrace) }()
	c.WaitTimers(1) // an unbounded wait makes no timer, and fails at go test -timeout
	c.Advance(WaitDelay)
	rep := <-ended
	if !slices.Equal(rep.Survivors, []int{cmd.Process.Pid}) || rep.Status != nil {
		t.Fatalf("[R92'] End with the leader still running = %+v, want it named in Survivors and no status", rep)
	}
	select {
	case <-tr.Reaped():
		t.Fatal("[R92'] Reaped closed while the leader still ran")
	default:
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-tr.Reaped()
}

// Release concurrent with an End in flight waits for it under the tree's
// lock; the leader is reaped either way (0064-MADR X4b; run with -race).
func TestReleaseConcurrentWithEnd(t *testing.T) {
	for range 5 {
		cmd, _ := startHelper(t, "spin")
		if err := Prepare(cmd); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		_ = cmd.Stdout.(*os.File).Close()
		tr, err := Watch(cmd)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		begin := make(chan struct{})
		wg.Go(func() { <-begin; tr.End(testGrace) })
		wg.Go(func() { <-begin; tr.Release() })
		close(begin)
		wg.Wait()
		<-tr.Reaped()
		if cmd.ProcessState == nil {
			t.Fatalf("[X4b] the leader was not reaped with Release beside End")
		}
	}
}

// End after Release terminates nothing, and still waits for and reaps the
// leader, which the closed job ended (0064-MADR X4b).
func TestEndAfterReleaseReaps(t *testing.T) {
	var mu sync.Mutex
	var jobs []int
	t.Cleanup(SetHook(func(e Event) {
		if e.Op == "job" {
			mu.Lock()
			jobs = append(jobs, e.Pid)
			mu.Unlock()
		}
	}))
	cmd, _ := startHelper(t, "spin")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	tr, err := Watch(cmd)
	if err != nil {
		t.Fatal(err)
	}
	tr.Release()
	rep := tr.End(testGrace)
	select {
	case <-tr.Reaped():
	default:
		t.Fatalf("[X4b] End after Release returned without the reap: %+v", rep)
	}
	if cmd.ProcessState == nil || rep.Status == nil {
		t.Fatalf("[X4b] End after Release = %+v, want the leader reaped with its status", rep)
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(jobs, cmd.Process.Pid) {
		t.Fatalf("[X4b] End after Release terminated the closed job")
	}
}
