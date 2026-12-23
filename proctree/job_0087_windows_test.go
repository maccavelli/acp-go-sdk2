package proctree

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// testGrace is the grace these tests give End, which Windows does not use
// (0087 R4).
const testGrace = 3 * time.Second

// jobHelper selects what the test binary does when it is run as one of the
// job tests' helpers: "parent" waits for a line on stdin, then starts a
// "grandchild" sharing its stdout and says "ready"; "holder" starts a
// "grandchild" as a tree of its own, in its own job, and says "ready";
// "early" starts a "grandchild" at once, before anything else; "grandchild"
// says "gc <pid>" and sleeps; "spin" sleeps; "exit" exits 0 at once. A
// grandchild holds the stdout pipe it inherited. L38's: "mtparent" is
// "parent" whose grandchild is an "mtgrandchild", which holds eight spinning
// threads before it says "gc <pid>"; "spawner" is "parent" that, on each
// later "spawn" line, starts one more grandchild and says "started <pid>", or
// "refused <errno>" when the start fails.
const jobHelper = "PROCTREE_0087_JOB"

// helperLife is how long a helper sleeps: past any test's timeout, so that
// only the job can end it before the test fails.
const helperLife = 10 * time.Minute

func init() {
	switch os.Getenv(jobHelper) {
	case "parent":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		gc := grandchild()
		if gc.Start() != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString("ready\n")
		_ = gc.Wait()
		os.Exit(0)
	case "holder":
		gc := grandchild()
		if Prepare(gc) != nil || gc.Start() != nil {
			os.Exit(2)
		}
		if _, err := Attach(gc.Process); err != nil {
			os.Exit(3)
		}
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(helperLife)
		os.Exit(0)
	case "early":
		gc := grandchild()
		if gc.Start() != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(helperLife)
		os.Exit(0)
	case "grandchild":
		_, _ = os.Stdout.WriteString("gc " + strconv.Itoa(os.Getpid()) + "\n")
		time.Sleep(helperLife)
		os.Exit(0)
	case "spin":
		time.Sleep(helperLife)
		os.Exit(0)
	case "exit":
		os.Exit(0)
	case "mtparent":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		gc := grandchild()
		gc.Env = append(os.Environ(), jobHelper+"=mtgrandchild")
		if gc.Start() != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString("ready\n")
		_ = gc.Wait()
		os.Exit(0)
	case "mtgrandchild":
		spinThreads(8)
		_, _ = os.Stdout.WriteString("gc " + strconv.Itoa(os.Getpid()) + "\n")
		time.Sleep(helperLife)
		os.Exit(0)
	case "spawner":
		spawner()
	}
}

// spinThreads starts n goroutines, each locked to a thread of its own and
// spinning, and returns once every one holds its thread.
func spinThreads(n int) {
	var locked sync.WaitGroup
	locked.Add(n)
	for range n {
		go func() {
			runtime.LockOSThread()
			locked.Done()
			for {
				runtime.Gosched()
			}
		}()
	}
	locked.Wait()
}

// spawner is the "spawner" helper.
func spawner() {
	in := bufio.NewReader(os.Stdin)
	_, _ = in.ReadString('\n')
	if grandchild().Start() != nil {
		os.Exit(2)
	}
	_, _ = os.Stdout.WriteString("ready\n")
	for {
		if _, err := in.ReadString('\n'); err != nil {
			time.Sleep(helperLife)
			os.Exit(0)
		}
		gc := grandchild()
		var errno windows.Errno
		switch err := gc.Start(); {
		case err == nil:
			_, _ = os.Stdout.WriteString("started " + strconv.Itoa(gc.Process.Pid) + "\n")
		case errors.As(err, &errno):
			_, _ = os.Stdout.WriteString("refused " + strconv.Itoa(int(errno)) + "\n")
		default:
			_, _ = os.Stdout.WriteString("refused " + err.Error() + "\n")
		}
	}
}

// grandchildOf reads the helper's lines until both its "ready" and its
// grandchild's "gc <pid>" have come, and returns the grandchild's pid.
func grandchildOf(t *testing.T, br *bufio.Reader) int {
	t.Helper()
	pid, ready := 0, false
	for pid == 0 || !ready {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("[R4] the helper's output ended: %q, %v", line, err)
		}
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "gc "); ok {
			pid, _ = strconv.Atoi(rest)
		}
		ready = ready || line == "ready\n"
	}
	return pid
}

// running reports whether pid is a running process.
func running(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code == 259 // STILL_ACTIVE
}

func grandchild() *exec.Cmd {
	gc := exec.Command(os.Args[0]) //nolint:noctx // G204: the test binary; it outlives any context, which is the point
	gc.Env = append(os.Environ(), jobHelper+"=grandchild")
	gc.Stdout = os.Stdout
	return gc
}

// startHelper makes the test binary's command as helper mode, with its
// stdout a pipe whose reading end the test keeps: it reads end of file once
// every process holding the writing end has ended.
func startHelper(t *testing.T, mode string) (*exec.Cmd, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	cmd := exec.Command(os.Args[0]) //nolint:noctx // G204: the test binary itself, stopped by the test
	cmd.Env = append(os.Environ(), jobHelper+"="+mode)
	cmd.Stdout = w
	// Not the package's directory: a helper that outlives a failed test must
	// not hold it open.
	cmd.Dir = os.TempDir()
	return cmd, r
}

// A stop terminates the job, which ends a grandchild the leader started
// after it joined: the grandchild's held pipe reads end of file (0087 R4).
func TestJobEndsGrandchild_0087(t *testing.T) {
	cmd, r := startHelper(t, "parent")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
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
	if _, err := io.WriteString(in, "go\n"); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(r)
	if gc := grandchildOf(t, br); !running(gc) {
		t.Fatalf("[R4] the grandchild %d is not running before the stop", gc)
	}
	tr.End(testGrace)
	if _, err := io.Copy(io.Discard, br); err != nil {
		t.Fatalf("[R4] reading to end of file: %v", err)
	}
}

// This process's death closes its job handle, and the kill-on-close job
// ends the tree: a helper holding a job is killed hard, and its grandchild's
// held pipe reads end of file (0087 R4).
func TestJobDiesWithGobble_0087(t *testing.T) {
	cmd, r := startHelper(t, "holder")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	br := bufio.NewReader(r)
	if gc := grandchildOf(t, br); !running(gc) {
		t.Fatalf("[R4] the grandchild %d is not running before the helper's death", gc)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if _, err := io.Copy(io.Discard, br); err != nil {
		t.Fatalf("[R4] reading to end of file: %v", err)
	}
}

// pipeBroken reports, without waiting, whether every writer of the pipe has
// closed it: PeekNamedPipe fails with ERROR_BROKEN_PIPE. The test has read
// what the helpers wrote.
func pipeBroken(r *os.File) bool {
	var avail uint32
	ok, _, err := procPeekNamedPipe.Call(r.Fd(), 0, 0, 0, uintptr(unsafe.Pointer(&avail)), 0)
	return ok == 0 && errors.Is(err, windows.ERROR_BROKEN_PIPE)
}

// startParent starts the helper mode, a parent, prepared, as a tree (Watch,
// or Attach when attach is set), has it start its grandchild once the tree
// holds it, and returns the command, the tree, the pipe's reading end, its
// reader, the helper's stdin and the grandchild's pid. The tree is released
// when the test ends.
func startParent(t *testing.T, mode string, attach bool) (*exec.Cmd, *Tree, *os.File, *bufio.Reader, io.Writer, int) {
	t.Helper()
	cmd, r := startHelper(t, mode)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Stdout.(*os.File).Close()
	var tr *Tree
	if attach {
		tr, err = Attach(cmd.Process)
	} else {
		tr, err = Watch(cmd)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	t.Cleanup(tr.Release)
	if _, err := io.WriteString(in, "go\n"); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(r)
	gc := grandchildOf(t, br)
	if !running(gc) {
		t.Fatalf("the grandchild %d is not running", gc)
	}
	return cmd, tr, r, br, in, gc
}

// End waits for every member of the job, not for the job's counters: once
// End returns, a multithreaded grandchild holding a pipe has closed it, with
// no wait (0064-MADR L38; run with -count=50).
func TestJobEndWaitsForMembers_0087(t *testing.T) {
	t.Cleanup(SetClock(&FakeClock{})) // never advanced: only the members' end returns End
	_, tr, r, _, _, _ := startParent(t, "mtparent", false)
	tr.End(testGrace)
	if !pipeBroken(r) {
		t.Fatal("[L38] a member's pipe is open once End returned")
	}
}

// The job is frozen before its snapshot: a start in it between the snapshot
// and the terminate fails with ERROR_NOT_ENOUGH_QUOTA, and the snapshot is
// the whole job (0064-MADR L38).
func TestJobFreezeRefusesLateChild(t *testing.T) {
	cmd, tr, _, br, in, gc := startParent(t, "spawner", false)
	var said string
	var snapped []int
	old := jobSys
	jobSys.snapped = func(held []int) {
		snapped = held
		if _, err := io.WriteString(in, "spawn\n"); err != nil {
			said = err.Error()
			return
		}
		for !strings.HasPrefix(said, "started") && !strings.HasPrefix(said, "refused") {
			line, err := br.ReadString('\n')
			if err != nil {
				said = err.Error()
				return
			}
			said = strings.TrimSpace(line)
		}
	}
	t.Cleanup(func() { jobSys = old })
	tr.End(testGrace)
	if want := "refused " + strconv.Itoa(int(windows.ERROR_NOT_ENOUGH_QUOTA)); said != want {
		t.Fatalf("[L38] a start after the snapshot said %q, want %q", said, want)
	}
	slices.Sort(snapped)
	want := []int{cmd.Process.Pid, gc}
	slices.Sort(want)
	if !slices.Equal(snapped, want) {
		t.Fatalf("[L38] the snapshot holds %v, want the whole job %v", snapped, want)
	}
}

// A member still running WaitDelay after the terminate is named in
// Survivors, and End returns then; the wait goes on off the call
// (0064-MADR L38, R92'). The test ends the job and waits for the off-call
// reap before it restores the terminate it replaced.
func TestWindowsMemberSurvivorNamed(t *testing.T) {
	c := &FakeClock{}
	t.Cleanup(SetClock(c))
	old := terminateJob
	terminateJob = func(windows.Handle, uint32) error { return nil } // the members outlive the job's end
	t.Cleanup(func() { terminateJob = old })
	_, tr, _, _, _, gc := startParent(t, "parent", false)
	ended := make(chan Report, 1)
	go func() { ended <- tr.End(testGrace) }()
	c.WaitTimers(1) // an unbounded wait makes no timer, and fails at go test -timeout
	select {
	case rep := <-ended:
		t.Fatalf("[L38] End returned before WaitDelay with a member running: %+v", rep)
	default:
	}
	c.Advance(WaitDelay)
	rep := <-ended
	tr.Release()  // the job's last handle: kill-on-close ends the survivors
	<-tr.Reaped() // the off-call wait and reap, before the terminate is restored
	if !slices.Contains(rep.Survivors, gc) {
		t.Fatalf("[L38] the member %d still running is not named: %+v", gc, rep)
	}
}
