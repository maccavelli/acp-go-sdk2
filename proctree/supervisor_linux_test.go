package proctree

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// linuxHelperEnv selects what the test binary does when a Linux test runs it
// as a helper, never in a supervisor: "pdeathsig" prints its own death
// signal; "orphan-pair" starts a "pair-a" in a session of its own, prints the
// pids it reports, and exits, orphaning it; "pair-a" starts a sleeping child,
// prints its own pid and the child's, and sleeps; "orphan-zmain" starts the
// zmain helper in a session of its own, sharing its stdout, and exits.
const linuxHelperEnv = "PROCTREE_LINUX_HELPER"

func init() {
	kernelStartTime = procStartTime
	if _, supervisor := os.LookupEnv(SupervisorTestConfig.Sentinel); supervisor {
		switch os.Getenv(seamEnv) {
		case "report-pdeathsig": // U71: the supervisor's own
			_, _ = fmt.Fprintf(os.Stderr, "pdeathsig %d\n", pdeathsig())
		case "sigchld-before-watch": // L30
			sigchldBeforeWatch()
		}
		return
	}
	switch os.Getenv(linuxHelperEnv) {
	case "pdeathsig":
		_, _ = fmt.Printf("%d\n", pdeathsig())
		os.Exit(0)
	case "orphan-pair":
		a := exec.Command(os.Args[0]) //nolint:noctx // G204: the test binary itself, which outlives this helper
		a.Env = append(os.Environ(), linuxHelperEnv+"=pair-a")
		a.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		out, err := a.StdoutPipe()
		if err != nil {
			os.Exit(2)
		}
		if err := a.Start(); err != nil {
			os.Exit(2)
		}
		line, err := bufio.NewReader(out).ReadString('\n')
		if err != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString(line)
		os.Exit(0)
	case "orphan-zmain": // L37: a zmain helper in a session of its own, left to the supervisor
		z := exec.Command(os.Args[0]) //nolint:noctx // G204: the test binary itself, which outlives this helper
		z.Env = zmainEnv()
		z.Stdout = os.Stdout
		z.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := z.Start(); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "pair-a":
		b := exec.Command("sleep", "300") //nolint:noctx // a child that outlives nothing it is not meant to
		if err := b.Start(); err != nil {
			os.Exit(2)
		}
		_, _ = fmt.Printf("%d %d\n", os.Getpid(), b.Process.Pid)
		time.Sleep(10 * time.Minute)
		os.Exit(0)
	}
}

// waitidPid is waitid on pid with options, retried on EINTR.
func waitidPid(pid, options int) error {
	var info unix.Siginfo
	for {
		if err := unix.Waitid(unix.P_PID, pid, &info, options, nil); !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

// sigchldBeforeWatch, a seam of the supervisor's own process, holds its run
// between the tool's start and its Watch until the tool is a zombie, sends
// SIGCHLD, waits until a SIGCHLD handled after that send has returned, and
// says on fd 2 which leader that handling gave the reaper of adopted children
// and whether the tool is still there for Watch (0064-MADR L30). The tool is
// found as the supervisor's only child, not from the recorded leader.
func sigchldBeforeWatch() {
	type call struct {
		seq    int64
		leader int
	}
	var seq atomic.Int64
	calls := make(chan call, 64)
	reap := reapAdopted
	reapAdopted = func(leader int) {
		n := seq.Add(1)
		reap(leader)
		select {
		case calls <- call{n, leader}:
		default:
		}
	}
	duringStart = func(*supervision) {
		kids := children(0)
		if len(kids) != 1 {
			_, _ = fmt.Fprintf(os.Stderr, "seam: children %v, want the tool alone\n", kids)
			return
		}
		tool := kids[0]
		if err := waitidPid(tool, unix.WEXITED|unix.WNOWAIT); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "seam: waiting for the tool %d: %v\n", tool, err)
			return
		}
		mark := seq.Load()
		_ = syscall.Kill(os.Getpid(), syscall.SIGCHLD)
		for c := range calls {
			if c.seq > mark {
				err := waitidPid(tool, unix.WEXITED|unix.WNOWAIT|unix.WNOHANG)
				_, _ = fmt.Fprintf(os.Stderr, "seam: sigchld leader %d tool %d waitable %t\n", c.leader, tool, err == nil)
				return
			}
		}
	}
}

// A SIGCHLD handled between the tool's start and its Watch, the tool already
// a zombie, never reaps the tool: its pid is recorded as soon as it has
// started and the reaper of adopted children leaves it out, so Watch finds it
// and the exit line carries its status (0087 R85; 0064-MADR L30).
func TestSupervisorSigchldBeforeWatch(t *testing.T) {
	s := superviseTool(t, supOpts{env: []string{seamEnv + "=sigchld-before-watch"}}, "/bin/sh", "-c", "exit 3")
	ls := s.rest(t)
	code := s.wait(t)
	log := s.logText()
	tool := 0
	if l, ok := lineOf(ls, "started"); ok {
		tool = l.Pid
	}
	want := fmt.Sprintf("seam: sigchld leader %d tool %d waitable true\n", tool, tool)
	seam := log
	if i := strings.Index(log, "seam: "); i >= 0 {
		seam = log[i:]
		if j := strings.IndexByte(seam, '\n'); j >= 0 {
			seam = seam[:j+1]
		}
	}
	e, exited := lineOf(ls, "exit")
	if seam != want || !slices.Equal(verbs(ls), []string{"ready", "started", "exit"}) || !exited || e.Status != 768 || code != 0 {
		t.Fatalf("[L30] lines %+v, exit %d, the seam's line %q; want %q (the reaper given the tool's pid, the tool still there for Watch), then exit 768 and 0",
			ls, code, seam, want)
	}
}

// With no leader recorded, the reaper of adopted children reaps nothing, so
// a zombie child, which may be the leader, stays for its Watch (0064-MADR
// L30).
func TestAdoptedReaperSkipsWithoutLeader(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 3")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	if err := waitidPid(pid, unix.WEXITED|unix.WNOWAIT); err != nil {
		t.Fatal(err)
	}
	reapZombieChildren(0)
	err := waitidPid(pid, unix.WEXITED|unix.WNOWAIT|unix.WNOHANG)
	_ = cmd.Wait()
	if err != nil {
		t.Fatalf("[L30] with no leader recorded the reaper of adopted children reaped the zombie child %d (waitid: %v)", pid, err)
	}
}

// pdeathsig is this process's death signal, 0 for none.
func pdeathsig() int {
	var sig int32
	if err := unix.Prctl(unix.PR_GET_PDEATHSIG, uintptr(unsafe.Pointer(&sig)), 0, 0, 0); err != nil {
		return -1
	}
	return int(sig)
}

// procStartTime is field 22 of /proc/<pid>/stat, read apart from the
// package's own parser (0064-MADR-export-the-process-tree-and-supervisor.md,
// S18).
func procStartTime(pid int) (uint64, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, err
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndex(s, ")")+1:]) // fields 3 on
	if len(f) < 20 {
		return 0, fmt.Errorf("/proc/%d/stat has %d fields after the command", pid, len(f))
	}
	return strconv.ParseUint(f[22-3], 10, 64)
}

// lockedOffMain runs f on a goroutine locked to a thread that is not the
// thread-group leader, with that thread's ID. When end is set the goroutine
// returns still locked, so the runtime ends its thread; otherwise it unlocks.
// A goroutine that lands on the leader keeps it until the test ends, so the
// next lands elsewhere.
func lockedOffMain(t *testing.T, end bool, f func(tid int)) {
	t.Helper()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	for {
		ran := make(chan bool, 1)
		go func() {
			runtime.LockOSThread()
			tid := unix.Gettid()
			if tid == os.Getpid() {
				ran <- false
				<-release
				runtime.UnlockOSThread()
				return
			}
			f(tid)
			ran <- true
			if !end {
				runtime.UnlockOSThread()
			}
		}()
		if <-ran {
			return
		}
	}
}

// The supervisor names its process through /proc/self/comm, which names the
// thread-group leader whatever thread writes it, here a second locked
// thread (0087 R61; 0064-MADR X15).
func TestSupervisorNamesLeaderThread(t *testing.T) {
	comm := "/proc/" + strconv.Itoa(os.Getpid()) + "/comm"
	old, err := os.ReadFile(comm)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.WriteFile("/proc/self/comm", []byte(strings.TrimSpace(string(old))), 0) })
	var werr error
	lockedOffMain(t, false, func(int) { werr = writeComm("proctree-x15") })
	if werr != nil {
		t.Fatal(werr)
	}
	if got, err := os.ReadFile(comm); err != nil || strings.TrimSpace(string(got)) != "proctree-x15" {
		t.Fatalf("[X15] the leader's comm after naming from a second thread is %q (%v), want %q", got, err, "proctree-x15")
	}
}

// The subreaper never reaps the leader early: its reaping of adopted
// children is by pid, never wait4(-1), so the leader's reap comes after the
// group's last signal and finds the leader there to reap (0087 R63;
// 0064-MADR U63).
func TestSubreaperNeverReapsLeaderEarly(t *testing.T) {
	s := superviseTool(t, supOpts{grace: 300 * time.Millisecond}, "/bin/sh", "-c", leftMember)
	ls := s.rest(t)
	s.wait(t)
	if len(ls) != 3 {
		t.Fatalf("[U63] the supervisor wrote %+v, want ready, started and exit, no warning of a reap that found nothing", ls)
	}
	tool := ls[1].Pid
	evs := of(hookEvents(s.logText()), tool)
	kill, reap := index(evs, "group", "SIGKILL"), index(evs, "reap", "")
	if !slices.Equal(verbs(ls), []string{"ready", "started", "exit"}) || DecodeExit(ls[2].Status) != (WaitStatus{Exited: true}) ||
		kill < 0 || reap < kill {
		t.Fatalf("[U63] lines %+v, events %v; want the leader's exit 0, reaped after the group's SIGKILL", ls, evs)
	}
}

// StartLocked's tool carries Pdeathsig SIGKILL (0087 R71; 0064-MADR U71).
func TestStartLockedSetsPdeathsig(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), linuxHelperEnv+"=pdeathsig")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := StartLocked(cmd)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	tr.End(testGrace)
	if err != nil || strings.TrimSpace(line) != strconv.Itoa(int(syscall.SIGKILL)) {
		t.Fatalf("[U71] the tool's death signal is %q (%v), want SIGKILL, %d", line, err, syscall.SIGKILL)
	}
}

// The thread that called StartLocked may end: the start was made on a
// thread StartLocked's own goroutine holds, so the tool's Pdeathsig is not
// sent, and the tool lives on to End's SIGTERM (0087 R71; 0064-MADR U71).
func TestStartLockedSurvivesThreadExit(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sleep", "30")
	var tr *Tree
	var serr error
	var caller int
	lockedOffMain(t, true, func(tid int) {
		caller = tid
		tr, serr = StartLocked(cmd)
	})
	if serr != nil {
		t.Fatal(serr)
	}
	task := fmt.Sprintf("/proc/self/task/%d", caller)
	for {
		if _, err := os.Stat(task); errors.Is(err, fs.ErrNotExist) {
			break // the caller's thread has ended, and its Pdeathsig, were it the tool's, been sent
		}
		time.Sleep(10 * time.Millisecond)
	}
	rep := tr.End(testGrace)
	if rep.Status == nil || rep.Status.Signal != syscall.SIGTERM {
		t.Fatalf("[U71] after its caller's thread ended the tool ended with %+v, want End's SIGTERM: its death signal followed the caller's thread", rep.Status)
	}
}

// Neither the supervisor nor its tool carries a Pdeathsig: the supervisor's
// end is the host's end of file (0087 R71; 0064-MADR U71).
func TestSupervisorHasNoPdeathsig(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s := superviseTool(t, supOpts{env: []string{seamEnv + "=report-pdeathsig", linuxHelperEnv + "=pdeathsig"}}, exe)
	if a := s.cmd.SysProcAttr; a == nil || a.Pdeathsig != 0 {
		t.Fatalf("[U71] SupervisorCommand's SysProcAttr %+v sets a Pdeathsig", a)
	}
	s.rest(t)
	s.wait(t)
	tool := strings.TrimSpace(s.toolOutput(t))
	log := s.logText()
	if tool != "0" || !strings.Contains(log, "pdeathsig 0\n") {
		t.Fatalf("[U71] the tool's death signal %q, the supervisor's log %q; want 0 for both", tool, log)
	}
}

// The subreaper reaps an adopted child that exits while the tree runs, by
// pid on SIGCHLD; at the end it kills and reaps every adopted child, in rounds
// until none but the leader is left, so a grandchild orphaned by the first
// round dies in the next (0087 R85; 0064-MADR U85).
func TestSubreaperReapsAdoptedDuringTree(t *testing.T) {
	t.Run("during", func(t *testing.T) {
		s := superviseTool(t, supOpts{}, "/bin/sh", "-c", `(sleep 0.2 & echo $!); read x`)
		s.expect(t, "U85", "ready")
		tool := s.expect(t, "U85", "started").Pid
		line, err := s.toolReader().ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		adopted, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			t.Fatal(err)
		}
		stat := "/proc/" + strconv.Itoa(adopted) + "/stat"
		for deadline := time.Now().Add(readBound); ; time.Sleep(10 * time.Millisecond) {
			b, err := os.ReadFile(stat)
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("[U85] the adopted child %d is still there (%q) %v after its exit while the tree runs: no reap on SIGCHLD",
					adopted, b, readBound)
			}
		}
		if st, err := readStat(tool); err != nil || st.ended {
			t.Fatalf("[U85] the tool %d is no longer running (%v): the reap was not while the tree ran", tool, err)
		}
		_ = s.toolIn.Close()
		s.rest(t)
		s.wait(t)
	})
	t.Run("end", func(t *testing.T) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		s := superviseTool(t, supOpts{env: []string{linuxHelperEnv + "=orphan-pair"}}, "/bin/sh", "-c", `"$0"; read x`, exe)
		s.expect(t, "U85", "ready")
		s.expect(t, "U85", "started")
		line, err := s.toolReader().ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		var a, b int
		if _, err := fmt.Sscan(line, &a, &b); err != nil {
			t.Fatalf("the helper said %q: %v", line, err)
		}
		t.Cleanup(func() {
			_ = syscall.Kill(a, syscall.SIGKILL)
			_ = syscall.Kill(b, syscall.SIGKILL)
		})
		_ = s.toolIn.Close()
		s.rest(t)
		s.wait(t)
		for _, p := range []int{a, b} {
			if err := syscall.Kill(p, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("[U85] the adopted process %d (of %d, %d) outlived the supervisor's end (%v): want every round run", p, a, b, err)
			}
		}
	})
	// An adopted child whose main thread has exited while another thread runs
	// has not ended: the reap on SIGCHLD leaves it, still there and waitable,
	// while the tree runs; at the end it is killed and reaped by pid, and the
	// pipe it held reads end of file (0064-MADR L37, U85).
	t.Run("zmain_adopted", func(t *testing.T) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		// The orphan helper leaves a zmain helper to the supervisor; once the
		// test has its line, an adopted sleep exits while the tree runs, so the
		// supervisor reaps on SIGCHLD with the zmain helper among its children.
		s := superviseTool(t, supOpts{env: []string{linuxHelperEnv + "=orphan-zmain"}}, "/bin/sh", "-c",
			`"$0"; read y; (sleep 0.2 & echo $!); read x`, exe)
		s.expect(t, "L37", "ready")
		s.expect(t, "L37", "started")
		zm := readZmain(t, s.toolReader())
		if _, err := s.toolIn.WriteString("go\n"); err != nil {
			t.Fatal(err)
		}
		line, err := s.toolReader().ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		adopted, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			t.Fatalf("the tool said %q: %v", line, err)
		}
		// Not fatal: the zmain helper's own checks below still run, so a listing
		// that drops every Z child fails both rows.
		stat := "/proc/" + strconv.Itoa(adopted) + "/stat"
		for deadline := time.Now().Add(readBound); ; time.Sleep(10 * time.Millisecond) {
			if _, err := os.ReadFile(stat); errors.Is(err, fs.ErrNotExist) {
				break
			}
			if time.Now().After(deadline) {
				t.Errorf("[U85] the adopted sleep %d is still there %v after its exit: no reap on SIGCHLD", adopted, readBound)
				break
			}
		}
		if st, err := readStat(zm); err != nil || st.state != 'Z' || st.threads < 2 {
			t.Fatalf("[L37] the adopted zmain helper %d reads %c with %d threads (%v) after the reap on SIGCHLD: want it there, Z with 2 or more",
				zm, st.state, st.threads, err)
		}
		_ = s.toolIn.Close()
		s.rest(t)
		s.wait(t)
		if !pipeEnded(s.toolOut, s.toolReader()) {
			t.Fatalf("[L37] the adopted zmain helper %d still holds the tool's output once the supervisor has exited: it was never killed", zm)
		}
		if err := syscall.Kill(zm, 0); !errors.Is(err, syscall.ESRCH) {
			t.Fatalf("[L37] the adopted zmain helper %d outlived the supervisor's end (%v)", zm, err)
		}
	})
}

// A refused subreaper or name is one warn line, and the run goes on; a
// failed marking ends the supervisor before ready (0087 R90; 0064-MADR U90).
func TestSupervisorSetupRefused(t *testing.T) {
	for _, c := range []struct{ seam, warn string }{
		{"refuse-subreaper", "subreaper"},
		{"refuse-name", "process name"},
	} {
		t.Run(c.seam, func(t *testing.T) {
			s := superviseTool(t, supOpts{env: []string{seamEnv + "=" + c.seam}}, "/bin/sh", "-c", "exit 0")
			ls := s.rest(t)
			code := s.wait(t)
			w, warned := lineOf(ls, "warn")
			if !slices.Equal(verbs(ls), []string{"ready", "warn", "started", "exit"}) || !warned || !strings.Contains(w.Text, c.warn) ||
				code != 0 {
				t.Fatalf("[U90] with %s the supervisor wrote %+v and exited %d; want a warn naming the %s, then the run", c.seam, ls, code, c.warn)
			}
		})
	}
	t.Run("refuse-mark", func(t *testing.T) {
		s := superviseTool(t, supOpts{env: []string{seamEnv + "=refuse-mark"}}, "/bin/sh", "-c", "exit 0")
		ls := s.rest(t)
		code := s.wait(t)
		if log := s.logText(); len(ls) > 0 || code != 2 || !strings.Contains(log, "marking") {
			t.Fatalf("[U90] with the marking refused the supervisor wrote %+v, exited %d, logged %q; want no line, exit 2 and the error",
				ls, code, log)
		}
	})
}

// StartLocked returns once the tool has started and is watched, before it
// exits; its goroutine releases its thread at Exit, not before; End returns
// WaitDelay after the SIGKILL with a survivor named, and the reap goes on off
// the call after the unlock; the tool's Pdeathsig is SIGKILL (0087 R71, R84;
// 0064-MADR U71b).
func TestStartLockedCallerReturnsBeforeReap(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	clear := withSurvivor(t)
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "read x")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := StartLocked(cmd)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-tr.Exit():
		t.Fatal("[U71b] the leader exited before its input closed")
	default:
	}
	if i := index(r.events(), "unlock", ""); i >= 0 {
		t.Fatalf("[U71b] StartLocked's goroutine released its thread before the leader exited: %v", r.events())
	}
	if a := cmd.SysProcAttr; a == nil || a.Pdeathsig != syscall.SIGKILL {
		t.Fatalf("[U71b] the tool's SysProcAttr %+v carries no Pdeathsig SIGKILL", a)
	}
	_ = in.Close()
	<-tr.Exit()
	rep := tr.End(testGrace)
	if !slices.Contains(rep.Survivors, survivor) {
		t.Fatalf("[U71b] End returned %+v, want the survivor named", rep)
	}
	r.waitFrom(0, "unlock")
	clear()
	<-tr.Reaped()
	evs := of(r.events(), tr.pid)
	unlock, reap := index(evs, "unlock", ""), index(evs, "reap", "")
	if unlock < 0 || reap < unlock {
		t.Fatalf("[U71b] events %v; want unlock before the off-call reap", evs)
	}
}

// StartLocked of a command already started returns exec's error and no
// tree, its goroutine's thread unlocked (0064-MADR L13).
func TestStartLockedRefusesStarted(t *testing.T) {
	r := record(t)
	cmd := exec.CommandContext(t.Context(), "sleep", "30")
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	tr, err := StartLocked(cmd)
	if err == nil || tr != nil {
		t.Fatalf("[L13] StartLocked of a started command = %v, %v; want exec's error and no tree", tr, err)
	}
	evs := of(r.events(), cmd.Process.Pid)
	if index(evs, "unlock", "") < 0 {
		t.Fatalf("[L13] after a refused start no unlock event: %v", r.events())
	}
}
