package proctree

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"slices"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// kernel32's calls x/sys does not wrap, which only these tests make.
var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procIsProcessInJob        = kernel32.NewProc("IsProcessInJob")
	procGetProcessHandleCount = kernel32.NewProc("GetProcessHandleCount")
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

// An Attach tree's End terminates the job, and never waits or reaps; its
// Exit and Reaped are nil (0064-MADR S20).
func TestAttachEndTerminatesOnly(t *testing.T) {
	cmd, _ := startHelper(t, "spin")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	tr, err := Attach(cmd.Process)
	if err != nil {
		t.Fatalf("[S20] Attach: %v", err)
	}
	defer tr.Release()
	if tr.Exit() != nil || tr.Reaped() != nil {
		t.Errorf("[S20] an Attach tree's Exit and Reaped are %v and %v, want nil", tr.Exit(), tr.Reaped())
	}
	if rep := tr.End(testGrace); rep.Err != nil || rep.Status != nil || len(rep.Survivors) > 0 {
		t.Fatalf("[S20] Attach's End = %+v, want an empty report: it never waits or reaps", rep)
	}
	var ee *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("[S20] the caller's own reap after End = %v, want exit status 1 from the job's end", err)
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
