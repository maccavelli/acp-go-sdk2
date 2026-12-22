package proctree

import (
	"io"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

// On darwin the kernel's start time of a process is the ladder's own,
// kern.proc.pid's P_starttime (0064-MADR-export-the-process-tree-and-supervisor.md,
// S18).
func init() {
	kernelStartTime = func(pid int) (uint64, error) {
		p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if err != nil {
			return 0, err
		}
		return kinfoMember(p).start, nil
	}
}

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
	// A leader already a zombie at the attach, with a survivor of SIGKILL that
	// sends the reap off the call: the zombie's P_xstat is the only source of
	// Report.Status (0087 R91; 0064-MADR L20).
	t.Run("zombie-survivor", func(t *testing.T) {
		c, r := fakeClock(t), record(t)
		drive(t, c, r, "wait")
		clear := withSurvivor(t)
		cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 3")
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
		clear()
		<-tr.Reaped()
		if len(rep.Survivors) == 0 {
			t.Fatalf("[L20] no survivor, so the reap was not off the call: %+v", rep)
		}
		if rep.Status == nil || !rep.Status.Exited || rep.Status.Code != 3 {
			t.Fatalf("[L20] Report.Status = %+v for a zombie met at the attach, with a survivor, want its exit status 3", rep.Status)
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
