package proctree

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

// szomb is darwin's p_stat of a zombie (sys/proc.h SZOMB).
const szomb = 5

// watchExit returns once the leader has exited, leaving it unreaped: a
// kqueue NOTE_EXIT, whose NOTE_EXITSTATUS data is the leader's wait status
// (0087 R91). An attach that meets an exited child fails with ESRCH, which
// is its exit, read silently (0087 R66).
func watchExit(t *Tree) error {
	kq, err := unix.Kqueue()
	if err != nil {
		return err
	}
	defer unix.Close(kq) //nolint:errcheck // a kqueue only
	change := unix.Kevent_t{
		Ident:  uint64(t.pid), //nolint:gosec // G115: a pid is positive
		Filter: unix.EVFILT_PROC,
		Flags:  unix.EV_ADD | unix.EV_ONESHOT,
		Fflags: unix.NOTE_EXIT | unix.NOTE_EXITSTATUS,
	}
	events := make([]unix.Kevent_t, 1)
	for {
		n, err := unix.Kevent(kq, []unix.Kevent_t{change}, events, nil)
		var errno syscall.Errno
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case errors.As(err, &errno):
			return t.attachError(errno)
		case err != nil:
			return err
		case n == 1 && events[0].Flags&unix.EV_ERROR != 0:
			return t.attachError(syscall.Errno(events[0].Data)) //nolint:gosec // G115: an errno
		case n == 1:
			t.status = statusOfWait(syscall.WaitStatus(uint32(events[0].Data))) //nolint:gosec // G115: a wait status word
		}
		return nil
	}
}

// attachError is a failed NOTE_EXIT attach: nil for ESRCH, the child's exit
// before the attach (R66), whose wait status the kernel keeps in the zombie's
// p_xstat (R91).
func (t *Tree) attachError(errno syscall.Errno) error {
	if errno != unix.ESRCH {
		return errno
	}
	if p, err := unix.SysctlKinfoProc("kern.proc.pid", t.pid); err == nil && p.Proc.P_stat == szomb {
		t.status = statusOfWait(syscall.WaitStatus(uint32(p.Proc.P_xstat)))
	}
	return nil
}

// listGroup lists the live members of group pgid through kern.proc.pgrp,
// zombies dropped (0087 R67).
func listGroup(pgid int) ([]member, error) {
	ps, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pgid)
	if err != nil {
		return nil, err
	}
	var out []member
	for i := range ps {
		if ps[i].Proc.P_stat == szomb {
			continue
		}
		out = append(out, kinfoMember(&ps[i]))
	}
	return out, nil
}

func kinfoMember(p *unix.KinfoProc) member {
	st := p.Proc.P_starttime
	return member{
		pid:   int(p.Proc.P_pid),
		pgid:  int(p.Eproc.Pgid),
		uid:   p.Eproc.Pcred.P_ruid,
		start: uint64(st.Sec)*1_000_000 + uint64(st.Usec), //nolint:gosec // G115: a start time is positive
	}
}

// openPidfd is unsupported here: darwin has no pidfd, and its per-member
// signal re-reads the member instead (0087 R41).
func openPidfd(int) (int, error) { return -1, errors.ErrUnsupported }

// signalMember signals one member of this process's user by its pid, once
// its group and start time are re-read at once and still match (0087 R41;
// the window of two system calls is accepted).
func signalMember(m member, sig syscall.Signal, _ *Report) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", m.pid)
	emit(Event{Op: "recheck", Pid: m.pid})
	if err != nil || p.Proc.P_pid != int32(m.pid) || p.Proc.P_stat == szomb { //nolint:gosec // G115: a pid fits in int32
		return
	}
	if cur := kinfoMember(p); cur.pgid != m.pgid || cur.start != m.start {
		return
	}
	emit(Event{Op: "member", Pid: m.pid, Sig: sigName(sig)})
	_ = syscall.Kill(m.pid, sig) //nolint:errcheck // a member gone since is the goal
}
