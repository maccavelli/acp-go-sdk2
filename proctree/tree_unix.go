//go:build unix

package proctree

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sync"
	"syscall"
	"time"
)

// HasGroups reports that the process runs in a process group that can be
// signalled.
const HasGroups = true

// HasTree reports that ending the process ends the processes it started.
const HasTree = true

// Prepare puts the process in a process group of its own, whose ID is its
// process ID, so that a signal to the group reaches the processes it starts
// (0027-MADR-agent-process-helper.md, P14). Setsid does as much, so Setpgid
// is set only when Setsid is not: after setsid a setpgid fails with EPERM.
// WithSession sets Setsid (0087 R6). Prepare keeps every other field the
// caller set, in the caller's own SysProcAttr, and refuses, with ErrPgidSet
// and the Cmd unchanged, a Cmd whose Pgid is set
// (0064-MADR-export-the-process-tree-and-supervisor.md, X3).
func Prepare(cmd *exec.Cmd, opts ...Option) error {
	s := apply(opts)
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	if cmd.SysProcAttr.Pgid != 0 {
		return ErrPgidSet
	}
	if s.session {
		cmd.SysProcAttr.Setsid = true
	}
	if !cmd.SysProcAttr.Setsid {
		cmd.SysProcAttr.Setpgid = true
	}
	return nil
}

// SetDeathSignal has the kernel end the process should this one die, where
// there is a Pdeathsig, unless the caller chose one
// (0029-MADR-unix-client-death-pdeathsig.md). Linux sends it when the thread
// that started the process ends, so the caller starts the process from a
// thread locked until the process has exited, as agentproc does.
func SetDeathSignal(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	defaultDeathSignal(cmd.SysProcAttr)
}

// Tree is a started process's process group, whose ID is its process ID.
type Tree struct {
	proc    *os.Process
	pid     int
	cmd     *exec.Cmd     // the command Watch was given; nil after Attach
	exit    chan struct{} // closed once the leader has exited, unreaped; nil after Attach
	reapedc chan struct{} // closed once the leader has been reaped; nil after Attach

	// mu orders every signal to the leader or its group before the reap, so
	// none follows it (0087 R39, R40), and none follows End's return (L14).
	mu     sync.Mutex
	reaped bool
	ended  bool
	// leaderReaped is set where the watcher reaps the leader itself, before
	// End (reapFirst, 0087 R38): Terminate and Kill send nothing from then on,
	// and the ladder, which does not read it, still signals the group
	// (0064-MADR-export-the-process-tree-and-supervisor.md, L21).
	leaderReaped bool

	// beforeReap, when set, runs before the leader's reap, on End's call or
	// off it: the supervisor's rounds over the children it adopted (0087 R63,
	// R85).
	beforeReap func()

	// Set by the watcher before exit is closed: a failed watch of the
	// leader's exit, read as its exit; the leader's status, where the watch
	// reads it; and, where the watcher reaps the leader itself (0087 R38),
	// that Wait's error.
	watchErr error
	status   *WaitStatus
	waited   bool
	waitErr  error

	endOnce sync.Once
	report  Report
}

// Watch is the tree of a command started after Prepare: its leader's exit is
// watched without reaping it (Linux waitid with WNOWAIT, darwin a kqueue
// NOTE_EXIT), so End can signal the group before the reap (0087 R40, R66).
// The caller reaps only through End. A command started without Prepare is
// no error, and is not protected: its leader leads no group, so the group
// signals reach the leader alone. Watch refuses a command not started. The
// options are the Windows job's; they change nothing here.
func Watch(cmd *exec.Cmd, _ ...Option) (*Tree, error) {
	if cmd == nil || cmd.Process == nil {
		return nil, errors.New("proctree: Watch: the command has not been started")
	}
	t := &Tree{proc: cmd.Process, pid: cmd.Process.Pid, cmd: cmd, exit: make(chan struct{}), reapedc: make(chan struct{})}
	go func() {
		t.watchErr = watchLeader(t)
		close(t.exit)
		emit(Event{Op: "exit", Pid: t.pid}) // once Exit is closed
	}()
	return t, nil
}

// watchLeader watches the leader's exit: watchExit, per system. A test
// replaces it before Watch (0064-MADR L21, L22).
var watchLeader = watchExit

// reapFirst is the whole watch on a Unix with no wait that leaves the leader
// unreaped in this package (0087 R38): it reaps the leader through Wait,
// takes the status from its ProcessState, and marks the leader reaped under
// the tree's lock, so that Terminate and Kill send nothing from then on. End's
// ladder, which does not read the mark, still signals the group (0064-MADR
// L21, X5).
func reapFirst(t *Tree) error {
	t.waitErr = t.cmd.Wait()
	t.waited = true
	if ps := t.cmd.ProcessState; ps != nil {
		t.status = statusOfState(ps)
	}
	t.mu.Lock()
	t.leaderReaped = true
	t.mu.Unlock()
	return nil
}

// Attach is the tree of a process started after Prepare, whose leader the
// caller reaps itself: its End sends SIGTERM to the group once, and never
// waits or reaps; its Exit and Reaped are nil (0064-MADR S20). Attach
// refuses a nil process.
func Attach(p *os.Process, _ ...Option) (*Tree, error) {
	if p == nil {
		return nil, errors.New("proctree: Attach: no process")
	}
	return &Tree{proc: p, pid: p.Pid}, nil
}

// Exit is closed once the leader has exited, before it is reaped; nil for a
// tree Attach made.
func (t *Tree) Exit() <-chan struct{} { return t.exit }

// Reaped is closed once the leader has been reaped, on End's call or off it
// (0064-MADR X8); nil for a tree Attach made.
func (t *Tree) Reaped() <-chan struct{} { return t.reapedc }

// Terminate sends SIGTERM to the group, falling back to each member this
// process may signal when the group signal is refused (0087 R41, R83). Once
// End has returned or the leader has been reaped, on End's call, off it, or
// by the watcher where it reaps first, it sends nothing and returns nil.
func (t *Tree) Terminate() error { return t.signal(syscall.SIGTERM, nil) }

// Kill sends SIGKILL to the group, as Terminate sends SIGTERM, and to the
// leader itself too, so that the leader ends even where the group cannot be
// signalled. Once End has returned or the leader has been reaped it sends
// nothing and returns nil.
func (t *Tree) Kill() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended || t.reaped { // L14, R39: Kill too sends nothing then
		return nil
	}
	if t.leaderReaped { // L21: the watcher reaped the leader itself
		return nil
	}
	gerr := t.signalLocked(syscall.SIGKILL, nil)
	emit(Event{Op: "leader", Pid: t.pid, Sig: "SIGKILL"})
	if err := t.proc.Signal(syscall.SIGKILL); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.Join(gerr, err)
	}
	return gerr
}

// Release frees what the tree holds. A process group holds nothing.
func (*Tree) Release() {}

// End ends the tree, whichever way its leader went, with one ladder (0087
// R7): SIGTERM, then SIGCONT, to the group (R62); a wait, up to grace on the
// clock SetClock sets, while the leader or a member that has not ended
// remains (R67; 0064-MADR L37: a process has ended once every thread has
// exited), a group it cannot list, or a member it cannot read, counting as
// live (R82; L39); SIGKILL to the group; then the reap, after the last group
// signal (R40). What is still
// there WaitDelay after the SIGKILL is named in Survivors and the leader is
// reaped off the call (R84). Report.Status is the leader's status whenever it
// has exited (R91). A second End returns the first's report and signals
// nothing (R39). On a tree Attach made, End sends SIGTERM to the group once.
func (t *Tree) End(grace time.Duration) Report {
	t.endOnce.Do(func() {
		if t.cmd == nil { // S20: an Attach tree's End terminates only
			_ = t.signal(syscall.SIGTERM, nil) //nolint:errcheck // a group already gone is the goal
		} else {
			t.report = t.ladder(grace)
		}
		t.mu.Lock()
		t.ended = true
		t.mu.Unlock()
	})
	return t.report
}

func (t *Tree) ladder(grace time.Duration) Report {
	var r Report
	pg := t.pid
	_ = t.signal(syscall.SIGTERM, &r) //nolint:errcheck // the ladder goes on whatever a step returns
	_ = t.signal(syscall.SIGCONT, &r) //nolint:errcheck // as above
	if !waitEmpty(pg, grace, "grace", &r, false, t.exited) {
		_ = t.signal(syscall.SIGKILL, &r) //nolint:errcheck // as above
		if !waitEmpty(pg, WaitDelay, "wait", &r, true, t.exited) {
			r.Survivors = t.survivors(pg)
			r.Status = t.exitStatus()            // R91: known though the reap goes on off the call
			if t.exited() && t.watchErr != nil { // L22: read once Exit is closed, which its write precedes
				r.Err = fmt.Errorf("proctree: watching pid %d: %w", t.pid, t.watchErr)
			}
			go t.reapWhenGone(pg)
			return r
		}
	}
	r.Err = t.reap()
	r.Status = t.exitStatus()
	if r.Status == nil && t.cmd.ProcessState != nil {
		r.Status = statusOfState(t.cmd.ProcessState)
	}
	close(t.reapedc)
	return r
}

// exited reports whether the leader has exited.
func (t *Tree) exited() bool {
	select {
	case <-t.exit:
		return true
	default:
		return false
	}
}

// exitStatus is the leader's status, as its watcher read it, once it has
// exited; nil while it runs (0087 R91).
func (t *Tree) exitStatus() *WaitStatus {
	if !t.exited() || t.status == nil {
		return nil
	}
	s := *t.status
	return &s
}

// survivors are the leader, if it has not exited, and the live members of
// this process's user, after SIGKILL and WaitDelay.
func (t *Tree) survivors(pg int) []int {
	var out []int
	if !t.exited() {
		out = append(out, pg)
	}
	for _, p := range survivorsOf(pg) {
		out = addPid(out, p)
	}
	return out
}

// reapWhenGone reaps the leader off the call once it has exited and no live
// member of this process's user is listed (0087 R84); a member that could
// not be read, of no known user, does not hold it (0064-MADR L39).
func (t *Tree) reapWhenGone(pg int) {
	<-t.exit
	for poll := time.Millisecond; ; poll = min(2*poll, 100*time.Millisecond) {
		ms, err := sys.list(pg)
		if err != nil || !slices.ContainsFunc(ms, ownReadable) {
			break
		}
		time.Sleep(poll)
	}
	_ = t.reap()     //nolint:errcheck // the call has returned; its report named the survivors
	close(t.reapedc) // X8: Reaped closes after the off-call reap too
}

// reap marks the leader reaped, under the lock every signal takes, then
// waits for it (0087 R39, R40).
func (t *Tree) reap() error {
	<-t.exit
	if t.beforeReap != nil {
		t.beforeReap()
	}
	t.mu.Lock()
	t.reaped = true
	emit(Event{Op: "reap", Pid: t.pid})
	t.mu.Unlock()
	err := t.waitErr
	if !t.waited {
		err = t.cmd.Wait()
	}
	if t.watchErr != nil {
		err = errors.Join(fmt.Errorf("proctree: watching pid %d: %w", t.pid, t.watchErr), err)
	}
	return err
}

// signal signals the group, under the lock the reap takes, never after the
// reap or End's return.
func (t *Tree) signal(sig syscall.Signal, r *Report) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.reaped || t.ended { // R39, L14: never after the reap, nor after End
		return nil
	}
	if t.leaderReaped && r == nil { // L21: Terminate, not the ladder, after the watcher's own reap
		return nil
	}
	return t.signalLocked(sig, r)
}

// signalLocked signals the group; the caller holds mu. A group with no
// process gets the leader's own signal, through its process. A group signal
// refused with EPERM falls back to each member this process may signal
// (0087 R41, R83); r, when given, names the rest.
func (t *Tree) signalLocked(sig syscall.Signal, r *Report) error {
	name := sigName(sig)
	emit(Event{Op: "group", Pid: t.pid, Sig: name})
	err := sys.killGroup(t.pid, sig)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.EPERM):
		return perMember(t.pid, sig, r, nil)
	}
	emit(Event{Op: "leader", Pid: t.pid, Sig: name})
	if lerr := t.proc.Signal(sig); lerr != nil && !errors.Is(lerr, os.ErrProcessDone) {
		return errors.Join(err, lerr)
	}
	return nil
}

// waitEmpty waits up to d, on the clock set, until the leader is gone and
// the group's listing shows no live member (0087 R67): of any user during
// the grace; of this process's user after the SIGKILL (R84), where the live
// members of another user are named (R83). A listing that fails counts as
// live in the grace (R82). It looks once more when d has passed, so a group
// that emptied by then is not signalled again. It reports whether the group
// emptied.
func waitEmpty(pg int, d time.Duration, op string, r *Report, afterKill bool, leaderGone func() bool) bool {
	empty := func() bool {
		if !leaderGone() {
			return false
		}
		if afterKill {
			return emptyAfterKill(pg, r)
		}
		return emptyInGrace(pg, r)
	}
	if empty() {
		return true
	}
	timer := NewTimer(d)
	defer timer.Stop()
	emit(Event{Op: op, Pid: pg})
	for poll := time.Millisecond; ; poll = min(2*poll, 50*time.Millisecond) {
		wait := time.NewTimer(poll)
		select {
		case <-timer.C():
			wait.Stop()
			return empty()
		case <-wait.C:
		}
		if empty() {
			return true
		}
	}
}

// emptyInGrace reports whether the group lists no live member of any user
// (0087 R67). A listing that fails is live (R82), and so is a member that
// could not be read, whose error goes in ListErr (0064-MADR L39).
func emptyInGrace(pg int, r *Report) bool {
	ms, err := sys.list(pg)
	if err != nil {
		listErr(r, err)
		return false // R82: an unlistable group is live
	}
	for _, m := range ms {
		if m.err != nil {
			listErr(r, m.err) // L39
		}
	}
	return len(ms) == 0 // R67
}

// emptyAfterKill reports whether the group lists no live member of this
// process's user (0087 R84), naming the members of another user a group
// signal may have skipped (R83). A listing that fails leaves the leader's
// exit to decide (R82). A member that could not be read, of no known user,
// is live (0064-MADR L39).
func emptyAfterKill(pg int, r *Report) bool {
	ms, err := sys.list(pg)
	if err != nil {
		listErr(r, err)
		return true
	}
	empty := true
	for _, m := range ms {
		switch {
		case m.err != nil: // L39
			listErr(r, m.err)
			empty = false
		case sys.own(m.uid):
			empty = false
		default:
			r.Unsignalled = addPid(r.Unsignalled, m.pid) // R83: left by the SIGKILL
		}
	}
	return empty
}

// listErr keeps the first reason the group, or a member of it, could not be
// listed (0087 R82; 0064-MADR L39).
func listErr(r *Report, err error) {
	if r.ListErr == nil {
		r.ListErr = err
	}
}

// ownReadable reports whether m was read and is of this process's user.
func ownReadable(m member) bool { return m.err == nil && sys.own(m.uid) }

// survivorsOf are the live members of this process's user in group pg. A
// member that could not be read is named by the report's ListErr instead
// (0064-MADR L39).
func survivorsOf(pg int) []int {
	var out []int
	ms, _ := sys.list(pg) //nolint:errcheck // a failed listing names no member; the report has its error
	for _, m := range ms {
		if ownReadable(m) {
			out = addPid(out, m.pid)
		}
	}
	return out
}

// perMember lists the group, the processes that have ended dropped; none
// left is success (0087 R67; 0064-MADR L37). Each member of this process's
// user is checked again at once and signalled only while it is still that
// process; the others are named (R41, R83). A member that could not be read
// is never signalled by its pid; the report's ListErr names it (L39). With
// proof, as EndGroup gives, proof must hold before each member's signal, or
// nothing more is sent.
func perMember(pg int, sig syscall.Signal, r *Report, proof func() error) error {
	if r == nil {
		r = &Report{}
	}
	ms, err := sys.list(pg)
	if err != nil {
		listErr(r, err)
		return nil
	}
	for _, m := range ms {
		if m.err != nil { // L39
			listErr(r, m.err)
			continue
		}
		if !sys.own(m.uid) {
			r.Unsignalled = addPid(r.Unsignalled, m.pid) // R41: not this process's to signal
			continue
		}
		if err := prove(pg, proof); err != nil {
			return err
		}
		signalMember(m, sig, r)
	}
	return nil
}

// member is a live process of a group: its pid, its group, its real user
// and its start time, in the kernel's own units. err, when set, is why the
// process could not be read: it counts as live, and its group and user are
// unknown (0064-MADR L39).
type member struct {
	pid, pgid int
	uid       uint32
	start     uint64
	err       error
}

// sysOps are the calls the ladder makes on the system, a seam this
// package's tests replace.
type sysOps struct {
	killGroup func(pgid int, sig syscall.Signal) error
	list      func(pgid int) ([]member, error) // live members, the ended dropped (L37)
	own       func(uid uint32) bool
	pidfdOpen func(pid int) (int, error) // Linux; unsupported elsewhere (0064-MADR X9)
}

var sys = sysOps{
	killGroup: func(pgid int, sig syscall.Signal) error { return syscall.Kill(-pgid, sig) },
	list:      listGroup,
	own:       func(uid uint32) bool { return int(uid) == os.Getuid() || int(uid) == os.Geteuid() },
	pidfdOpen: openPidfd,
}

func addPid(ps []int, p int) []int {
	if slices.Contains(ps, p) {
		return ps
	}
	return append(ps, p)
}

func sigName(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGCONT:
		return "SIGCONT"
	case syscall.SIGKILL:
		return "SIGKILL"
	}
	return sig.String()
}

// statusOfWait is a wait(2) status as a WaitStatus; nil for a stop.
func statusOfWait(ws syscall.WaitStatus) *WaitStatus {
	switch {
	case ws.Exited():
		return &WaitStatus{Code: ws.ExitStatus(), Exited: true}
	case ws.Signaled():
		return &WaitStatus{Code: -1, Signal: ws.Signal(), CoreDumped: ws.CoreDump()}
	}
	return nil
}

// statusOfState is a reaped process's status as a WaitStatus.
func statusOfState(ps *os.ProcessState) *WaitStatus {
	ws, ok := ps.Sys().(syscall.WaitStatus)
	if !ok {
		return nil
	}
	return statusOfWait(ws)
}
