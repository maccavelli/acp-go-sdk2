package proctree

import (
	"io"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

// A group signal refused with EPERM on macOS falls back to each member of
// this process's user, re-read before its signal; the rest are named (0087
// R41).
func TestEPERMPerMemberFallback_0087(t *testing.T) {
	rep, evs, leader := perMemberCase(t, true)
	checkPerMember(t, "R41", rep, evs, leader)
}

// A NOTE_EXIT attach on a child already a zombie reads as its exit, with no
// error and no warning, and the group signals still precede the reap; a live
// child reports its exit when it exits (0087 R66).
func TestNoteExitAttach_0087(t *testing.T) {
	t.Run("zombie", func(t *testing.T) {
		c, r := fakeClock(t), record(t)
		drive(t, c, r)
		cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 0")
		if err := Prepare(cmd); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for zombie := false; !zombie; {
			p, err := unix.SysctlKinfoProc("kern.proc.pid", cmd.Process.Pid)
			if err != nil {
				t.Fatal(err)
			}
			zombie = p.Proc.P_stat == szomb
		}
		tr, err := Watch(cmd)
		if err != nil {
			t.Fatal(err)
		}
		<-tr.Exit()
		rep := tr.End(testGrace)
		evs := of(r.events(), tr.pid)
		if rep.Err != nil || rep.String() != "" {
			t.Fatalf("[R66] the zombie's attach was a failure: %+v", rep)
		}
		if index(r.events(), "warn", "") >= 0 { // a warning carries no pid
			t.Fatalf("[R66] a warning for the zombie's attach: %v", evs)
		}
		if g, reap := index(evs, "group", "SIGTERM"), index(evs, "reap", ""); g < 0 || reap < 0 || g > reap {
			t.Fatalf("[R66,R40] the group's signals are not before the reap: %v", evs)
		}
	})
	t.Run("live", func(t *testing.T) {
		cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "read x")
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
		tr, err := Watch(cmd)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-tr.Exit():
			t.Fatal("[R66] a live child reported exited")
		default:
		}
		_, _ = io.WriteString(in, "x\n")
		<-tr.Exit()
		if rep := tr.End(testGrace); rep.Err != nil {
			t.Fatalf("[R66] a live child's exit: %+v", rep)
		}
	})
}
