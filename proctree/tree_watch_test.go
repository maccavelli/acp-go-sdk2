//go:build unix

package proctree

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
)

// An Attach tree's End sends SIGTERM to the group once, and never waits or
// reaps; its Exit and Reaped are nil (0064-MADR S20).
func TestAttachEndTerminatesOnly(t *testing.T) {
	r := record(t)
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), helper0087+"=termline")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	rd := bufio.NewReader(out)
	if line, err := rd.ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the helper said %q, %v", line, err)
	}
	tr, err := Attach(cmd.Process)
	if err != nil {
		t.Fatalf("[S20] Attach: %v", err)
	}
	if tr.Exit() != nil || tr.Reaped() != nil {
		t.Errorf("[S20] an Attach tree's Exit and Reaped are %v and %v, want nil", tr.Exit(), tr.Reaped())
	}
	pid := cmd.Process.Pid
	go func() {
		tr.End(time.Hour)
		r.add(Event{Op: "returned", Pid: pid})
	}()
	// End's return, or the first step of a ladder it should not run.
	if i := r.waitFrom(0, "returned", "grace", "wait", "reap"); i < 0 || r.events()[i].Op != "returned" {
		t.Fatalf("[S20] Attach's End ran the ladder: %v", r.events())
	}
	evs := of(r.events(), pid)
	sent := slices.DeleteFunc(slices.Clone(evs), func(e Event) bool { return e.Op != "group" && e.Op != "leader" })
	if len(sent) != 1 || sent[0] != (Event{Op: "group", Pid: pid, Sig: "SIGTERM"}) {
		t.Fatalf("[S20] Attach's End sent %v, want SIGTERM to the group once", sent)
	}
	if line, err := rd.ReadString('\n'); err != nil || line != "term\n" {
		t.Fatalf("[S20] the helper said %q, %v after End, want its SIGTERM line", line, err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("[S20] the caller's own reap of an Attach tree: %v", err)
	}
}

// Watch of a command started without Prepare is no error: the tree is not
// protected, and End still reaps the leader (0064-MADR X3).
func TestWatchWithoutPrepare(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	tr, err := Watch(cmd)
	if err != nil {
		_ = cmd.Wait()
		t.Fatalf("[X3] Watch of a command started without Prepare: %v", err)
	}
	<-tr.Exit()
	rep := tr.End(testGrace)
	if rep.Err != nil || rep.Status == nil || !rep.Status.Exited || rep.Status.Code != 0 {
		t.Fatalf("[X3] End of an unprepared tree = %+v (status %+v), want the leader reaped with status 0", rep, rep.Status)
	}
}

// The wait after SIGKILL is WaitDelay, not the caller's grace (0064-MADR
// X6): the "grace" step's timer is the grace, the "wait" step's WaitDelay.
func TestWaitDelayIsPostKillBound(t *testing.T) {
	c := &durationClock{}
	t.Cleanup(SetClock(c))
	r := record(t)
	drive(t, &c.FakeClock, r, "wait")
	clear := withSurvivor(t)
	_, tr := startWatched(t, "sleep", "30")
	rep := tr.End(testGrace)
	clear()
	awaitReap(r, tr.pid)
	if !slices.Contains(rep.Survivors, survivor) {
		t.Fatalf("[X6] the survivor is not reported, so no wait after SIGKILL ran: %+v", rep)
	}
	if ds := c.durations(); len(ds) < 2 || ds[0] != testGrace || ds[1] != WaitDelay {
		t.Fatalf("[X6] the ladder's timers are %v, want the grace %v and then WaitDelay %v", ds, testGrace, WaitDelay)
	}
}

// The fake clock SetClock sets drives both the ladder's timers and a
// caller's own, made with NewTimer (0064-MADR X7).
func TestFakeClockDrivesLadderAndCallerTimers(t *testing.T) {
	c := fakeClock(t)
	tm := NewTimer(time.Hour)
	select {
	case <-tm.C():
		t.Fatal("[X7] a caller's timer fired before the clock moved")
	default:
	}
	c.Advance(time.Hour)
	select {
	case <-tm.C():
	default:
		t.Fatal("[X7] a caller's NewTimer did not fire when the fake clock passed it")
	}
	r := record(t)
	drive(t, c, r)
	_, tr := startWatched(t, "/bin/sh", "-c", leftMember)
	<-tr.Exit()
	tr.End(time.Hour) // an hour of the fake clock, which drive advances
	evs := of(r.events(), tr.pid)
	if g, k := index(evs, "grace", ""), index(evs, "group", "SIGKILL"); g < 0 || k < g {
		t.Fatalf("[X7] the ladder's grace did not run on the fake clock: %v", evs)
	}
}

// Reaped closes after the reap, which End makes, and not at the leader's
// exit (0064-MADR X8).
func TestReapedClosesAfterReap(t *testing.T) {
	r := record(t)
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-tr.Exit()
	select {
	case <-tr.Reaped():
		t.Fatal("[X8] Reaped closed at the leader's exit, before End reaped it")
	default:
	}
	go tr.End(testGrace)
	<-tr.Reaped()
	if index(of(r.events(), tr.pid), "reap", "") < 0 {
		t.Fatalf("[X8] Reaped closed with no reap: %v", r.events())
	}
}

// Reaped closes after an off-call reap too, once a survivor of SIGKILL is
// gone (0064-MADR X8, 0087 R84).
func TestReapedAfterOffCallReap(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	clear := withSurvivor(t)
	_, tr := startWatched(t, "sleep", "30")
	rep := tr.End(testGrace)
	if !slices.Contains(rep.Survivors, survivor) {
		t.Fatalf("[X8] no survivor, so no off-call reap: %+v", rep)
	}
	select {
	case <-tr.Reaped():
		t.Fatal("[X8] Reaped closed while a survivor kept the reap off the call")
	default:
	}
	clear()
	<-tr.Reaped() // a Reaped the off-call reap never closes fails at go test -timeout
}

// On Linux a member whose pidfd cannot be opened is named in NoHandle, and
// is not signalled by its pid (0064-MADR X9).
func TestPidfdRefusedNamedInReport(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the pidfd fallback is Linux's (0087 R83)")
	}
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	withSys(t, func(s *sysOps) {
		s.killGroup = func(int, syscall.Signal) error { return syscall.EPERM }
		s.pidfdOpen = func(int) (int, error) { return -1, syscall.EMFILE }
	})
	cmd, tr := startWatched(t, "sleep", "30")
	rep := tr.End(testGrace)
	leader := cmd.Process.Pid
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("killing the leader the fallback could not: %v", err)
	}
	<-tr.Reaped()
	if !slices.Contains(rep.NoHandle, leader) {
		t.Fatalf("[X9] the member with no pidfd is not named in NoHandle: %+v", rep)
	}
	if slices.ContainsFunc(r.events(), func(e Event) bool { return e.Op == "member" && e.Pid == leader }) {
		t.Fatalf("[X9] the member with no pidfd was signalled: %v", r.events())
	}
}
