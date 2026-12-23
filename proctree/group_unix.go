//go:build unix

package proctree

import (
	"errors"
	"fmt"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// ErrProofFailed is wrapped in EndGroup's Report.Err, with proof's error,
// when proof failed before a signal and nothing more was sent.
var ErrProofFailed = errors.New("proctree: the group's proof failed")

// EndGroup runs the ladder on process group pgid, whose leader is not this
// process's child, for a host that must end a group it no longer holds a
// Tree for (0087 R18, "Prove, then ladder"; 0064-MADR U18). proof is the
// caller's check that the group is still the one it means; EndGroup calls it
// at once before every signal it sends, SIGTERM, SIGCONT, SIGKILL and each
// per-member fallback signal (0087 R41, R83), with a "recheck" event each
// time. While proof returns nil the ladder runs as Watch's does: SIGTERM then
// SIGCONT to the group, a wait up to grace on the clock SetClock sets while
// the group lists a member that has not ended, every thread exited (R67;
// 0064-MADR L37; an unlistable group, or an unreadable member, counts as
// live and goes in Report.ListErr, R82, L39), SIGKILL, then a wait up to
// WaitDelay for the listing to show none, the rest named in Survivors (R84).
// When proof returns an error nothing more is sent, and Report.Err wraps
// ErrProofFailed with it.
// EndGroup never waits on or reaps a process. It refuses, sending nothing and
// calling no proof, a pgid of 1 or less, which a group signal would carry far
// beyond one group, a nil proof, and this process's own group, or any group
// when its own cannot be read (0064-MADR-export-the-process-tree-and-supervisor.md,
// L23).
func EndGroup(pgid int, grace time.Duration, proof func() error) Report {
	switch {
	case pgid <= 1:
		return Report{Err: fmt.Errorf("proctree: EndGroup: process group %d refused: a signal to it reaches beyond one group", pgid)}
	case proof == nil:
		return Report{Err: errors.New("proctree: EndGroup: no proof")}
	}
	if own, err := unix.Getpgid(0); err != nil || own == pgid { // L23: never this process's own group
		return Report{Err: errors.Join(fmt.Errorf("proctree: EndGroup: process group %d refused: it is this process's own, or this process's cannot be read", pgid), err)}
	}
	var r Report
	gone := func() bool { return true } // no leader of this process's to wait for
	if r.Err = groupSignal(pgid, syscall.SIGTERM, &r, proof); r.Err != nil {
		return r
	}
	if r.Err = groupSignal(pgid, syscall.SIGCONT, &r, proof); r.Err != nil {
		return r
	}
	if waitEmpty(pgid, grace, "grace", &r, false, gone) {
		return r
	}
	if r.Err = groupSignal(pgid, syscall.SIGKILL, &r, proof); r.Err != nil {
		return r
	}
	if !waitEmpty(pgid, WaitDelay, "wait", &r, true, gone) {
		r.Survivors = survivorsOf(pgid)
	}
	return r
}

// groupSignal sends sig to group pgid once proof holds; a group gone is not
// an error, and a group signal refused with EPERM falls back to each member,
// proof holding before each.
func groupSignal(pgid int, sig syscall.Signal, r *Report, proof func() error) error {
	if err := prove(pgid, proof); err != nil {
		return err
	}
	emit(Event{Op: "group", Pid: pgid, Sig: sigName(sig)})
	err := sys.killGroup(pgid, sig)
	switch {
	case err == nil, errors.Is(err, syscall.ESRCH):
		return nil
	case errors.Is(err, syscall.EPERM):
		return perMember(pgid, sig, r, proof)
	}
	return err
}

// prove calls proof, when there is one, with a "recheck" event, and wraps
// its failure in ErrProofFailed.
func prove(pg int, proof func() error) error {
	if proof == nil {
		return nil
	}
	emit(Event{Op: "recheck", Pid: pg})
	if err := proof(); err != nil {
		return fmt.Errorf("%w: %w", ErrProofFailed, err)
	}
	return nil
}
