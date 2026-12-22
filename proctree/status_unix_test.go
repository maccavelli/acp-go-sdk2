//go:build unix

package proctree

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Report.Status carries the leader's status once it has exited, even when
// a survivor of SIGKILL keeps the reap off the call; while the leader still
// runs it is nil, never an invented 0 (0087 R91; 0064-MADR R91'). The status
// comes from the Linux waitid siginfo, darwin's NOTE_EXITSTATUS or the reap
// elsewhere, so the test runs on Linux and on macOS.
func TestSurvivorStatusReported(t *testing.T) {
	t.Run("exited", func(t *testing.T) {
		c, r := fakeClock(t), record(t)
		drive(t, c, r, "wait")
		clear := withSurvivor(t)
		_, tr := startWatched(t, "/bin/sh", "-c", "exit 3")
		<-tr.Exit()
		rep := tr.End(testGrace)
		clear()
		<-tr.Reaped()
		if !slices.Contains(rep.Survivors, survivor) {
			t.Fatalf("[R91'] no survivor, so the reap was not off the call: %+v", rep)
		}
		if rep.Status == nil || !rep.Status.Exited || rep.Status.Code != 3 {
			t.Fatalf("[R91'] Report.Status = %+v with a survivor, want the leader's exit status 3", rep.Status)
		}
	})
	t.Run("running", func(t *testing.T) {
		c, r := fakeClock(t), record(t)
		drive(t, c, r, "wait")
		// Signals reach nothing, so the leader outlives the ladder.
		withSys(t, func(s *sysOps) { s.killGroup = func(int, syscall.Signal) error { return nil } })
		cmd, tr := startWatched(t, "sleep", "30")
		rep := tr.End(testGrace)
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("killing the leader: %v", err)
		}
		<-tr.Reaped()
		if !slices.Contains(rep.Survivors, cmd.Process.Pid) {
			t.Fatalf("[R91'] the running leader is not a survivor: %+v", rep)
		}
		if rep.Status != nil {
			t.Fatalf("[R91'] Report.Status = %+v for a leader still running, want nil", *rep.Status)
		}
	})
}

// Terminate and Kill after End, the leader reaped, send nothing and return
// nil (0064-MADR L14).
func TestStopAfterReapReturnsNil(t *testing.T) {
	r := record(t)
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-tr.Exit()
	tr.End(testGrace)
	<-tr.Reaped()
	before := len(r.events())
	if err := tr.Terminate(); err != nil {
		t.Errorf("[L14] Terminate after the reap = %v, want nil", err)
	}
	if err := tr.Kill(); err != nil {
		t.Errorf("[L14] Kill after the reap = %v, want nil", err)
	}
	if after := r.events()[before:]; len(after) > 0 {
		t.Errorf("[L14] a stop after the reap sent %v", after)
	}
}

// On a Unix whose watcher reaps the leader first, Terminate and Kill send
// nothing once it has, and End's ladder still signals the group (0064-MADR
// L21, X5). reapFirst is installed through the watch seam before Watch, so no
// platform watcher runs beside it; the listing is unsupported, as there, and
// the recording system calls never signal.
func TestReapFirstStopsSignals(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	old := watchLeader
	watchLeader = reapFirst
	t.Cleanup(func() { watchLeader = old })
	withSys(t, func(s *sysOps) {
		s.killGroup = func(int, syscall.Signal) error { return nil }
		s.list = func(int) ([]member, error) { return nil, errors.ErrUnsupported }
	})
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-tr.Exit()
	before := len(r.events())
	if err := tr.Terminate(); err != nil {
		t.Errorf("[L21] Terminate after the watcher's reap = %v, want nil", err)
	}
	if err := tr.Kill(); err != nil {
		t.Errorf("[L21] Kill after the watcher's reap = %v, want nil", err)
	}
	// Only signal steps count: Watch emits its "exit" event once Exit is
	// closed, so it may land after the mark above.
	sent := slices.DeleteFunc(of(r.events()[before:], tr.pid), func(e Event) bool {
		return !slices.Contains([]string{"group", "leader", "member"}, e.Op)
	})
	if len(sent) > 0 {
		t.Fatalf("[L21] Terminate and Kill after the watcher's reap sent %v", sent)
	}
	tr.End(testGrace)
	evs := of(r.events()[before:], tr.pid)
	for _, sig := range []string{"SIGTERM", "SIGCONT", "SIGKILL"} {
		if index(evs, "group", sig) < 0 {
			t.Errorf("[L21] End's ladder sent no %s to the group after the watcher's reap: %v", sig, evs)
		}
	}
}

// When a survivor sends the reap off the call, a failed watch of the leader
// is in Report.Err, worded as the reap words it (0064-MADR L22).
func TestWatchErrorReportedOffCall(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	clear := withSurvivor(t)
	watchErr := errors.New("the test's watch fails")
	old := watchLeader
	watchLeader = func(*Tree) error { return watchErr }
	t.Cleanup(func() { watchLeader = old })
	cmd, tr := startWatched(t, "sleep", "30")
	<-tr.Exit() // the failed watch is read as the leader's exit
	rep := tr.End(testGrace)
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("killing the leader: %v", err)
	}
	clear()
	<-tr.Reaped()
	if !slices.Contains(rep.Survivors, survivor) {
		t.Fatalf("[L22] no survivor, so the reap was not off the call: %+v", rep)
	}
	if !errors.Is(rep.Err, watchErr) || !strings.Contains(rep.Err.Error(), "watching pid") {
		t.Fatalf("[L22] Report.Err = %v off the call after a failed watch, want the watch's error, worded as the reap words it", rep.Err)
	}
}

// vocabulary is the hook's Event.Op list, part of the package's contract
// (0064-MADR S19); "unlock" is StartLocked's, from the record's third phase.
var vocabulary = []string{"group", "leader", "recheck", "member", "grace", "wait", "exit", "reap", "job", "unlock"}

// Every op the ladder, its per-member fallback and EndGroup emit is in the
// vocabulary, and the ladder's recheck is among them (0064-MADR S19).
func TestHookOpVocabulary(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	refuse := false
	clear := withSurvivor(t)
	withSys(t, func(s *sysOps) {
		killGroup := s.killGroup
		s.killGroup = func(pg int, sig syscall.Signal) error {
			if refuse {
				return syscall.EPERM
			}
			return killGroup(pg, sig)
		}
	})
	// A ladder with a survivor: group, grace, wait, exit and reap.
	_, tr := startWatched(t, "sleep", "30")
	tr.End(testGrace)
	clear()
	<-tr.Reaped()
	// The per-member fallback: recheck and member.
	refuse = true
	cmd, fb := startWatched(t, "sleep", "30")
	_ = fb.Terminate()
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("killing the fallback's leader: %v", err)
	}
	fb.End(testGrace)
	refuse = false
	// Kill's signal to the leader itself: leader.
	_, gone := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-gone.Exit()
	_ = gone.Kill()
	gone.End(testGrace)
	// EndGroup: recheck before each signal.
	_ = EndGroup(1<<30, testGrace, func() error { return nil })
	// StartLocked's goroutine: unlock, once the leader has exited.
	lt, err := StartLocked(exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 0"))
	if err != nil {
		t.Fatal(err)
	}
	<-lt.Exit()
	lt.End(testGrace)
	r.waitFrom(0, "unlock")
	seen := map[string]bool{}
	for _, e := range r.events() {
		if e.Op == "test-end" {
			continue
		}
		seen[e.Op] = true
		if !slices.Contains(vocabulary, e.Op) {
			t.Errorf("[S19] the op %q is not in the hook's vocabulary %v", e.Op, vocabulary)
		}
	}
	for _, op := range []string{"group", "leader", "recheck", "member", "grace", "wait", "exit", "reap", "unlock"} {
		if !seen[op] {
			t.Errorf("[S19] the test saw no %q event, so it proves nothing of it: %v", op, r.events())
		}
	}
}
