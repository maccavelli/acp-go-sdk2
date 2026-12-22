//go:build unix

package proctree

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// testGrace is the grace these tests give End: the host's own bound, which
// this package does not export (0064-MADR X6).
const testGrace = 3 * time.Second

// helper0087 selects what the test binary does when it is run as one of
// these tests' helpers: "termline" prints "ready", and on SIGTERM prints
// "term" and exits 0; "orphan" starts a "grouptail" in a session of its own,
// prints its pid, and exits, so that the grouptail's group leader is not the
// test's child; "grouptail" ignores SIGTERM, prints "ready", and sleeps,
// holding its standard output.
const helper0087 = "PROCTREE_0087"

func init() {
	switch os.Getenv(helper0087) {
	case "termline":
		term := make(chan os.Signal, 1)
		signal.Notify(term, syscall.SIGTERM)
		_, _ = os.Stdout.WriteString("ready\n")
		select {
		case <-term:
			_, _ = os.Stdout.WriteString("term\n")
			os.Exit(0)
		case <-time.After(30 * time.Second):
			os.Exit(3)
		}
	case "orphan":
		tail := exec.Command(os.Args[0]) //nolint:noctx // G204: the test binary itself, which outlives this helper
		tail.Env = append(os.Environ(), helper0087+"=grouptail")
		tail.Stdout = os.Stdout
		tail.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := tail.Start(); err != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString(strconv.Itoa(tail.Process.Pid) + "\n")
		os.Exit(0)
	case "grouptail":
		signal.Ignore(syscall.SIGTERM)
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(10 * time.Minute)
		os.Exit(0)
	}
}

// recorder records every event a tree emits, in order.
type recorder struct {
	mu   sync.Mutex
	cond *sync.Cond
	evs  []Event
}

func record(t *testing.T) *recorder {
	t.Helper()
	r := &recorder{}
	r.cond = sync.NewCond(&r.mu)
	restore := SetHook(r.add)
	t.Cleanup(func() {
		restore()
		r.add(Event{Op: "test-end"})
	})
	return r
}

func (r *recorder) add(e Event) {
	r.mu.Lock()
	r.evs = append(r.evs, e)
	r.cond.Broadcast()
	r.mu.Unlock()
}

// waitFrom blocks until an event at index from or later is op, and returns
// its index; -1 when the test has ended first.
func (r *recorder) waitFrom(from int, ops ...string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := from; ; i++ {
		for i >= len(r.evs) {
			r.cond.Wait()
		}
		if r.evs[i].Op == "test-end" {
			return -1
		}
		if slices.Contains(ops, r.evs[i].Op) {
			return i
		}
	}
}

func (r *recorder) events() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.evs)
}

// index is the first event matching op and sig ("" for any), or -1.
func index(evs []Event, op, sig string) int {
	return slices.IndexFunc(evs, func(e Event) bool { return e.Op == op && (sig == "" || e.Sig == sig) })
}

func lastIndex(evs []Event, op, sig string) int {
	for i, e := range slices.Backward(evs) {
		if e.Op == op && (sig == "" || e.Sig == sig) {
			return i
		}
	}
	return -1
}

// fakeClock sets a fake clock for the test.
func fakeClock(t *testing.T) *FakeClock {
	t.Helper()
	c := &FakeClock{}
	t.Cleanup(SetClock(c))
	return c
}

// drive advances the clock past each grace a tree begins, and past each
// wait after a SIGKILL when ops names "wait" too, so that no row's plant can
// hold a test that is not its own on the clock.
func drive(t *testing.T, c *FakeClock, r *recorder, ops ...string) {
	t.Helper()
	ops = append(ops, "grace")
	go func() {
		for i := 0; ; i++ {
			if i = r.waitFrom(i, ops...); i < 0 {
				return
			}
			c.Advance(time.Hour)
		}
	}()
}

// of is the events of the tree whose leader is pid.
func of(evs []Event, pid int) []Event {
	return slices.DeleteFunc(slices.Clone(evs), func(e Event) bool { return e.Pid != pid })
}

// withSys replaces the system calls for the test.
func withSys(t *testing.T, change func(*sysOps)) {
	t.Helper()
	old := sys
	change(&sys)
	t.Cleanup(func() { sys = old })
}

// startWatched starts name as a tree and watches it.
func startWatched(t *testing.T, name string, args ...string) (*exec.Cmd, *Tree) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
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
	return cmd, tr
}

// startTermLine starts the "termline" helper as a tree and returns it once
// it has said "ready", with the reader of its output.
func startTermLine(t *testing.T) (*Tree, *bufio.Reader) {
	t.Helper()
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
	tr, err := Watch(cmd)
	if err != nil {
		t.Fatal(err)
	}
	rd := bufio.NewReader(out)
	if line, err := rd.ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the helper said %q, %v", line, err)
	}
	return tr, rd
}

// TERM-ignoring member left by a leader that exits at once: the shape of a
// command that ends leaving a member behind.
const leftMember = `trap '' TERM; sleep 30 & exit 0`

// Every group signal precedes the reap, the SIGKILL included, when the
// leader exits leaving a member that ignores SIGTERM (0087 R40).
func TestGroupSignalsBeforeReap_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	_, tr := startWatched(t, "/bin/sh", "-c", leftMember)
	<-tr.Exit()
	tr.End(testGrace)
	evs := of(r.events(), tr.pid)
	reap := index(evs, "reap", "")
	if reap < 0 {
		t.Fatalf("[R40] no reap: %v", evs)
	}
	if k := index(evs, "group", "SIGKILL"); k < 0 || k > reap {
		t.Fatalf("[R40] the group's SIGKILL is not before the reap (%d, reap %d): %v", k, reap, evs)
	}
	if last := lastIndex(evs, "group", ""); last > reap {
		t.Fatalf("[R40] a group signal follows the reap: %v", evs)
	}
}

// A stopped member is continued after SIGTERM, so its handler runs before
// any SIGKILL (0087 R62).
func TestLadderContinuesStoppedMember_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	tr, out := startTermLine(t)
	if err := syscall.Kill(tr.pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	ended := make(chan Report, 1)
	go func() { ended <- tr.End(testGrace) }()
	line, err := out.ReadString('\n')
	r.add(Event{Op: "line", Pid: tr.pid, Sig: strings.TrimSpace(line)})
	c.Advance(time.Hour) // only after the line, so the test's own clock cannot pre-empt it
	<-ended
	evs := of(r.events(), tr.pid)
	if err != nil || line != "term\n" {
		t.Fatalf("[R62] the stopped member's SIGTERM handler wrote %q, %v: %v", line, err, evs)
	}
	if k := index(evs, "group", "SIGKILL"); k >= 0 && k < index(evs, "line", "") {
		t.Fatalf("[R62] SIGKILL before the member's line: %v", evs)
	}
}

// A group left with only its zombie leader is empty: no grace, no SIGKILL
// (0087 R67).
func TestLadderSeesZombieOnlyGroupAsEmpty_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-tr.Exit()
	tr.End(testGrace)
	evs := of(r.events(), tr.pid)
	if index(evs, "grace", "") >= 0 || index(evs, "group", "SIGKILL") >= 0 {
		t.Fatalf("[R67] a zombie-only group was waited on or killed: %v", evs)
	}
}

// A group that cannot be listed is live: the whole grace, then SIGKILL,
// then the reap, and the failure is reported (0087 R82).
func TestLadderUnlistableGroupFailsSafe_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	withSys(t, func(s *sysOps) { s.list = func(int) ([]member, error) { return nil, syscall.EACCES } })
	// The leader has exited, so only the listing can say the group is empty.
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-tr.Exit()
	rep := tr.End(testGrace)
	evs := of(r.events(), tr.pid)
	order := []int{index(evs, "group", "SIGTERM"), index(evs, "group", "SIGCONT"), index(evs, "grace", ""), index(evs, "group", "SIGKILL"), index(evs, "reap", "")}
	if slices.Contains(order, -1) || !slices.IsSorted(order) {
		t.Fatalf("[R82,R40] want SIGTERM, SIGCONT, the grace, SIGKILL, the reap: %v (%v)", evs, order)
	}
	if rep.ListErr == nil || !strings.Contains(rep.String(), "could not be listed") {
		t.Fatalf("[R82] the failed listing is not reported: %+v", rep)
	}
}

// survivor is a fake member of this process's user that survives SIGKILL,
// in the fake process table of the survivor tests: no such pid exists.
const survivor = 1 << 30

// withSurvivor adds the survivor to every listing until the returned
// function clears it.
func withSurvivor(t *testing.T) (clear func()) {
	t.Helper()
	var mu sync.Mutex
	stuck := true
	listed := sys.list
	withSys(t, func(s *sysOps) {
		s.list = func(pg int) ([]member, error) {
			ms, err := listed(pg)
			mu.Lock()
			defer mu.Unlock()
			if stuck {
				ms = append(ms, member{pid: survivor, pgid: pg, uid: uint32(os.Getuid())})
			}
			return ms, err
		}
	})
	return func() {
		mu.Lock()
		stuck = false
		mu.Unlock()
	}
}

// awaitReap waits until the tree whose leader is pid has been reaped, by
// its "reap" event.
func awaitReap(r *recorder, pid int) {
	for i := 0; ; i++ {
		if i = r.waitFrom(i, "reap"); i < 0 || r.events()[i].Pid == pid {
			return
		}
	}
}

// A process that survives SIGKILL is reported, and the reap goes on off
// the call (0087 R84).
func TestSurvivorOfSIGKILLReported_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	clear := withSurvivor(t)
	_, tr := startWatched(t, "sleep", "30")
	rep := tr.End(testGrace)
	evs := of(r.events(), tr.pid)
	if !slices.Contains(rep.Survivors, survivor) || !strings.Contains(rep.String(), "did not exit after SIGKILL") {
		t.Fatalf("[R84] the survivor is not reported: %+v", rep)
	}
	if index(evs, "reap", "") >= 0 {
		t.Fatalf("[R84] reaped on the call while a process survived: %v", evs)
	}
	clear()
	awaitReap(r, tr.pid) // the reap follows, off the call
}

// otherUser is a fake member of another user, in the fake process table of
// the per-member tests.
const otherUser = 1<<30 + 1

// perMemberCase runs the ladder on a tree whose leader, sleep, is this
// process's user's, with a member of another user added to the listing;
// refuse makes every group signal fail with EPERM, as a group holding a
// member of another user does on macOS, or one holding no member this
// process may signal on Linux (0087 R41, R83).
func perMemberCase(t *testing.T, refuse bool) (rep Report, evs []Event, leader int) {
	t.Helper()
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	listed := sys.list
	withSys(t, func(s *sysOps) {
		s.list = func(pg int) ([]member, error) {
			ms, err := listed(pg)
			return append(ms, member{pid: otherUser, pgid: pg, uid: uint32(os.Getuid()) + 1}), err
		}
		if refuse {
			s.killGroup = func(int, syscall.Signal) error { return syscall.EPERM }
		}
	})
	cmd, tr := startWatched(t, "sleep", "30")
	rep = tr.End(testGrace)
	return rep, r.events(), cmd.Process.Pid
}

// checkPerMember checks what perMemberCase recorded: the leader re-read
// before its own signal, the other user's member never signalled and
// named.
func checkPerMember(t *testing.T, row string, rep Report, evs []Event, leader int) {
	t.Helper()
	sent := slices.IndexFunc(evs, func(e Event) bool { return e.Op == "member" && e.Pid == leader })
	re := slices.IndexFunc(evs, func(e Event) bool { return e.Op == "recheck" && e.Pid == leader })
	if sent < 0 || re < 0 || re > sent {
		t.Fatalf("[%s] the member was not re-read before its signal (re-read %d, signal %d): %v", row, re, sent, evs)
	}
	if slices.ContainsFunc(evs, func(e Event) bool { return (e.Op == "member" || e.Op == "recheck") && e.Pid == otherUser }) {
		t.Fatalf("[%s] the other user's member was signalled: %v", row, evs)
	}
	if !slices.Equal(rep.Unsignalled, []int{otherUser}) {
		t.Fatalf("[%s] the other user's member is not named: %+v", row, rep)
	}
}

// A stop after the run's end signals nothing (0087 R39).
func TestStopAfterEndIsNoop_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	tr.End(testGrace)
	_ = tr.Terminate()
	_ = tr.Kill()
	tr.End(testGrace)
	evs := of(r.events(), tr.pid)
	reap := index(evs, "reap", "")
	if reap < 0 {
		t.Fatalf("[R39] no reap: %v", evs)
	}
	for _, e := range evs[reap:] {
		if e.Op == "group" || e.Op == "leader" || e.Op == "member" {
			t.Fatalf("[R39] a signal after the reap: %v", evs)
		}
	}
}

// No signal follows the reap, under stops racing the leader's exit
// (0087 R39; run with -race -count=50).
func TestSignalNeverAfterReap_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	stop := make(chan struct{})
	racing := make(chan struct{})
	go func() {
		defer close(racing)
		for {
			select {
			case <-stop:
				return
			default:
				_ = tr.Terminate()
			}
		}
	}()
	tr.End(testGrace)
	for range 100 {
		_ = tr.Terminate() // after the reap, as the racing goroutine's last calls are
	}
	close(stop)
	<-racing
	evs := of(r.events(), tr.pid)
	reap := index(evs, "reap", "")
	if reap < 0 {
		t.Fatalf("[R39] no reap: %v", evs)
	}
	for _, e := range evs[reap:] {
		if e.Op == "group" || e.Op == "leader" {
			t.Fatalf("[R39] a signal after the reap: %v", evs[reap:])
		}
	}
}

// durationClock is a FakeClock that records the duration of each timer
// made on it.
type durationClock struct {
	FakeClock
	mu sync.Mutex
	ds []time.Duration
}

func (c *durationClock) NewTimer(d time.Duration) Timer {
	c.mu.Lock()
	c.ds = append(c.ds, d)
	c.mu.Unlock()
	return c.FakeClock.NewTimer(d)
}

func (c *durationClock) durations() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.ds)
}

// The grace between SIGTERM and SIGKILL is the caller's: End(250 ms)
// against a member that ignores SIGTERM sends no SIGKILL before 250 ms on the
// clock, and one after (0087 R54; 0064-MADR S3).
func TestLadderGraceIsCallerProvided_0087(t *testing.T) {
	const grace = 250 * time.Millisecond
	c := &durationClock{}
	t.Cleanup(SetClock(c))
	r := record(t)
	_, tr := startWatched(t, "/bin/sh", "-c", leftMember)
	<-tr.Exit()
	ended := make(chan Report, 1)
	go func() { ended <- tr.End(grace) }()
	if i := r.waitFrom(0, "grace"); i < 0 {
		t.Fatal("[R54] the test ended before the grace began")
	}
	if ds := c.durations(); len(ds) == 0 || ds[0] != grace {
		t.Fatalf("[R54] the grace's timer is %v, want the caller's %v", ds, grace)
	}
	c.Advance(grace - time.Millisecond)
	c.WaitTimers(1) // the grace's timer is still pending: no SIGKILL yet
	if k := index(of(r.events(), tr.pid), "group", "SIGKILL"); k >= 0 {
		t.Fatalf("[R54] SIGKILL before the caller's grace: %v", r.events())
	}
	c.Advance(time.Millisecond)
	rep := <-ended
	if k := index(of(r.events(), tr.pid), "group", "SIGKILL"); k < 0 {
		t.Fatalf("[R54] no SIGKILL once the caller's grace had passed: %+v, %v", rep, r.events())
	}
}

// readAll reads r to its end, which comes once every holder of its writing
// end has ended.
func readAll(t *testing.T, r io.Reader) {
	t.Helper()
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatalf("reading to end of file: %v", err)
	}
}
