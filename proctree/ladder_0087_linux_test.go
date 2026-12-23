package proctree

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// On Linux a group signal refused with EPERM falls back to each member of
// this process's user, signalled through a pidfd after a re-read on the
// handle; the rest are named. A group signal that succeeds may skip another
// user's members, so the listing after the SIGKILL names them too (0087 R83).
// Each case is a subtest, so each restores the system calls it replaced.
func TestLinuxGroupSignalRefusedFallback_0087(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		rep, evs, leader := perMemberCase(t, true)
		checkPerMember(t, "R83", rep, evs, leader)
	})
	t.Run("partial_delivery", func(t *testing.T) {
		rep, evs, _ := perMemberCase(t, false)
		if len(rep.Unsignalled) != 1 || rep.Unsignalled[0] != otherUser {
			t.Fatalf("[R83] the other user's member left by the SIGKILL is not named: %+v, %v", rep, evs)
		}
	})
}

// zmainMode is helper0087's mode for zmain. It runs from this file's init,
// before the package's other helpers, while the main goroutine is on the
// main thread.
const zmainMode = "zmain"

func init() {
	if os.Getenv(helper0087) == zmainMode {
		zmain()
	}
}

// zmain is the helper whose main thread exits while another thread runs
// (0064-MADR L37): the main goroutine, locked to the main thread through
// init, ends that thread alone with exit(2), not exit_group(2). Before it
// does, a goroutine locked to a thread of its own waits until the process's
// stat reads Z with two threads or more, says "zmain <pid>" on stdout, which
// it holds like every thread of the process, and sleeps. SIGTERM is ignored.
// Its runtime keeps one P for the main thread it no longer has, so it asks
// for more.
func zmain() {
	runtime.LockOSThread()
	runtime.GOMAXPROCS(4)
	signal.Ignore(syscall.SIGTERM)
	go func() {
		runtime.LockOSThread()
		for i := 0; ; i++ {
			st, err := readStat(os.Getpid())
			if err == nil && st.state == 'Z' && st.threads >= 2 {
				_, _ = os.Stdout.WriteString("zmain " + strconv.Itoa(os.Getpid()) + "\n")
				break
			}
			if i == 30000 {
				_, _ = os.Stdout.WriteString("noz\n")
				os.Exit(5)
			}
			time.Sleep(time.Millisecond)
		}
		for {
			time.Sleep(time.Hour)
		}
	}()
	_, _, _ = unix.RawSyscall(unix.SYS_EXIT, 0, 0, 0) // exit(2): this thread alone; it does not return
}

// zmainEnv is the environment of a zmain helper: this process's, with the
// mode set and no other helper's mode.
func zmainEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, helper0087+"=") || strings.HasPrefix(kv, linuxHelperEnv+"=")
	})
	return append(env, helper0087+"="+zmainMode)
}

// readZmain reads the zmain helper's "zmain <pid>" line and checks, failing
// and never skipping, that its stat reads Z with two threads or more.
func readZmain(t *testing.T, br *bufio.Reader) int {
	t.Helper()
	line, err := br.ReadString('\n')
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "zmain ")
	pid, perr := strconv.Atoi(rest)
	if err != nil || !ok || perr != nil {
		t.Fatalf("[L37] the zmain helper said %q, %v", line, err)
	}
	t.Cleanup(func() {
		if st, err := readStat(pid); err == nil && !st.ended {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	st, err := readStat(pid)
	if err != nil || st.state != 'Z' || st.threads < 2 {
		t.Fatalf("[L37] the zmain helper's stat reads %c with %d threads (%v), not Z with 2 or more", st.state, st.threads, err)
	}
	return pid
}

// startZmain starts a tree whose leader, a shell, starts the zmain helper in
// its group and exits. It returns the tree once the helper's stat reads Z
// with two threads or more, with the helper's pid and the reading end of
// the pipe the helper holds, which reads end of file once the helper has
// ended.
func startZmain(t *testing.T) (*Tree, int, *os.File, *bufio.Reader) {
	t.Helper()
	rd, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rd.Close() })
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", `"$0" & exit 0`, os.Args[0])
	cmd.Env = zmainEnv()
	cmd.Stdout = w
	if err := Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Watch(cmd)
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(rd)
	pid := readZmain(t, br)
	if st, err := readStat(pid); err != nil || st.pgid != tr.pid {
		t.Fatalf("[L37] the zmain helper %d is in group %d (%v), not the tree's %d", pid, st.pgid, err, tr.pid)
	}
	return tr, pid, rd, br
}

// pipeEnded reports, without waiting, whether the pipe reads end of file:
// one read of its non-blocking descriptor, which gives EAGAIN while a writer
// holds it. The helper writes nothing after its line, so the reader has
// nothing buffered.
func pipeEnded(rd *os.File, br *bufio.Reader) bool {
	if br.Buffered() > 0 {
		return false
	}
	rc, err := rd.SyscallConn()
	if err != nil {
		return false
	}
	var n int
	var rerr error
	buf := make([]byte, 1)
	if err := rc.Read(func(fd uintptr) bool {
		for {
			if n, rerr = syscall.Read(int(fd), buf); !errors.Is(rerr, syscall.EINTR) {
				return true // one try: EAGAIN is an answer, not a wait
			}
		}
	}); err != nil {
		return false
	}
	return n == 0 && rerr == nil
}

// A member whose main thread has exited while another thread holds the
// tree's pipe has not ended: the grace runs in full, the group gets SIGKILL,
// and once End returns the member has ended, its pipe at end of file
// (0064-MADR L37).
func TestLadderZombieLeaderWithThreadsIsLive_0087(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r) // the grace only: the wait after SIGKILL ends with the member
	tr, _, rd, br := startZmain(t)
	<-tr.Exit()
	tr.End(testGrace)
	evs := of(r.events(), tr.pid)
	order := []int{index(evs, "grace", ""), index(evs, "group", "SIGKILL"), index(evs, "reap", "")}
	if slices.Contains(order, -1) || !slices.IsSorted(order) {
		t.Fatalf("[L37] want the grace, SIGKILL, then the reap, for a member whose main thread exited: %v (%v)", evs, order)
	}
	if !pipeEnded(rd, br) {
		t.Fatalf("[L37] the member's pipe is open once End returned: %v", evs)
	}
}

// EndGroup sees the same member as live: SIGKILL is sent, and once EndGroup
// returns the member's pipe reads end of file (0064-MADR L37, U18).
func TestEndGroupZombieLeaderWithThreadsIsLive(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r) // the grace only
	tr, _, rd, br := startZmain(t)
	<-tr.Exit()
	rep := EndGroup(tr.pid, testGrace, func() error { return nil })
	evs := of(r.events(), tr.pid)
	if rep.Err != nil || index(evs, "group", "SIGKILL") < 0 {
		t.Fatalf("[L37] EndGroup on a member whose main thread exited sent no SIGKILL: %+v, %v", rep, evs)
	}
	if !pipeEnded(rd, br) {
		t.Fatalf("[L37] the member's pipe is open once EndGroup returned: %+v, %v", rep, evs)
	}
	tr.End(testGrace) // the leader, this process's child, reaped
}

// The per-member path signals a member whose main thread has exited while
// another thread runs: its re-check reads it as that process, not ended, and
// its signal ends it (0064-MADR L37; 0087 R83).
func TestPerMemberSignalsZombieLeaderWithThreads(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	withSys(t, func(s *sysOps) { s.killGroup = func(int, syscall.Signal) error { return syscall.EPERM } })
	tr, pid, _, br := startZmain(t)
	<-tr.Exit()
	tr.End(testGrace)
	evs := r.events()
	re := slices.IndexFunc(evs, func(e Event) bool { return e.Op == "recheck" && e.Pid == pid })
	sent := slices.IndexFunc(evs, func(e Event) bool { return e.Op == "member" && e.Pid == pid })
	if re < 0 || sent < re {
		t.Fatalf("[L37] the member whose main thread exited was not signalled after its re-check (re-check %d, signal %d): %v", re, sent, evs)
	}
	readAll(t, br)
	awaitReap(r, tr.pid) // a reap off the call reads the system calls the test replaced
}

// fakeFile is one file of a fake /proc: its contents, or the error its read
// gives.
type fakeFile struct {
	data string
	err  error
}

// withProc makes procs the /proc the test reads, through the seam; a file a
// pid does not have reads ENOENT.
func withProc(t *testing.T, procs map[int]map[string]fakeFile) {
	t.Helper()
	old := procFS
	procFS.names = func() ([]string, error) {
		names := []string{"self", "sys"} // not processes: skipped
		for pid := range procs {
			names = append(names, strconv.Itoa(pid))
		}
		return names, nil
	}
	read := func(pid int, file string) ([]byte, error) {
		path := fmt.Sprintf("/proc/%d/%s", pid, file)
		f, ok := procs[pid][file]
		switch {
		case !ok:
			return nil, &fs.PathError{Op: "open", Path: path, Err: syscall.ENOENT}
		case f.err != nil:
			return nil, &fs.PathError{Op: "read", Path: path, Err: f.err}
		}
		return []byte(f.data), nil
	}
	procFS.stat = func(pid int) ([]byte, error) { return read(pid, "stat") }
	procFS.status = func(pid int) ([]byte, error) { return read(pid, "status") }
	t.Cleanup(func() { procFS = old })
}

// statLine is a /proc/<pid>/stat line: command comm, state, group pgid,
// num_threads threads (field 20).
func statLine(pid int, comm, state string, pgid int, threads string) string {
	return fmt.Sprintf("%d (%s) %s 1 %d %d 0 -1 4194560 100 0 0 0 1 1 0 0 20 0 %s 0 12345 1000000 100 18446744073709551615\n",
		pid, comm, state, pgid, pgid, threads)
}

// statusFile is a /proc/<pid>/status file of user 1000, its Threads: line
// threads; noUID leaves its Uid: line out.
func statusFile(threads string, noUID bool) string {
	s := "Name:\tfx\nUmask:\t0022\nState:\tS (sleeping)\n"
	if !noUID {
		s += "Uid:\t1000\t1000\t1000\t1000\n"
	}
	return s + "Threads:\t" + threads + "\n"
}

const (
	fakePid   = 1 << 30 // no such pid: the fake /proc's
	fakeGroup = 4242
)

// endedRuleCases are TestProcessEndedRule's cases, and the seed corpus of
// FuzzReadStat: each a fake /proc entry of fakePid, and what the listing of
// fakeGroup gives for it.
var endedRuleCases = []struct {
	name, row    string
	stat, status fakeFile
	live, hasErr bool
}{
	{"Z_2_threads", "L37", fakeFile{data: statLine(fakePid, "fx", "Z", fakeGroup, "2")}, fakeFile{data: statusFile("2", false)}, true, false},
	{"Z_1_thread", "L37", fakeFile{data: statLine(fakePid, "fx", "Z", fakeGroup, "1")}, fakeFile{data: statusFile("1", false)}, false, false},
	{"X_1_thread", "L37", fakeFile{data: statLine(fakePid, "fx", "X", fakeGroup, "1")}, fakeFile{data: statusFile("1", false)}, false, false},
	{"S_1_thread", "L37", fakeFile{data: statLine(fakePid, "fx", "S", fakeGroup, "1")}, fakeFile{data: statusFile("1", false)}, true, false},
	{"Z_0_threads", "L37", fakeFile{data: statLine(fakePid, "fx", "Z", fakeGroup, "0")}, fakeFile{data: statusFile("0", false)}, false, false},
	{"X_0_threads", "L37", fakeFile{data: statLine(fakePid, "fx", "X", fakeGroup, "0")}, fakeFile{data: statusFile("0", false)}, false, false},
	{"command_with_paren_and_spaces", "L37", fakeFile{data: statLine(fakePid, "a) b (c", "S", fakeGroup, "1")}, fakeFile{data: statusFile("1", false)}, true, false},
	{"status_threads_disagree_ended", "L37", fakeFile{data: statLine(fakePid, "fx", "Z", fakeGroup, "1")}, fakeFile{data: statusFile("3", false)}, false, false},
	{"status_threads_disagree_live", "L37", fakeFile{data: statLine(fakePid, "fx", "Z", fakeGroup, "3")}, fakeFile{data: statusFile("1", false)}, true, false},
	{"stat_EACCES", "L39", fakeFile{err: syscall.EACCES}, fakeFile{data: statusFile("1", false)}, true, true},
	{"field_20_not_a_number", "L39", fakeFile{data: statLine(fakePid, "fx", "S", fakeGroup, "x")}, fakeFile{data: statusFile("1", false)}, true, true},
	{"too_few_fields", "L39", fakeFile{data: fmt.Sprintf("%d (fx) S 1 %d %d\n", fakePid, fakeGroup, fakeGroup)}, fakeFile{data: statusFile("1", false)}, true, true},
	{"stat_ENOENT", "L39", fakeFile{err: syscall.ENOENT}, fakeFile{err: syscall.ENOENT}, false, false},
	{"stat_ESRCH", "L39", fakeFile{err: syscall.ESRCH}, fakeFile{err: syscall.ESRCH}, false, false},
	{"status_no_Uid", "L39", fakeFile{data: statLine(fakePid, "fx", "S", fakeGroup, "1")}, fakeFile{data: statusFile("1", true)}, true, true},
}

// A process has ended when every one of its threads has exited: Z or X with
// num_threads 1 or less, both from one read of its stat, whatever its status
// says (0064-MADR L37). A stat or status that cannot be read for a reason
// other than the process's end lists it as live, with the error naming it
// (L39).
func TestProcessEndedRule(t *testing.T) {
	for _, tc := range endedRuleCases {
		t.Run(tc.name, func(t *testing.T) {
			withProc(t, map[int]map[string]fakeFile{fakePid: {"stat": tc.stat, "status": tc.status}})
			ms, err := listGroup(fakeGroup)
			if err != nil {
				t.Fatalf("[%s] the listing failed: %v", tc.row, err)
			}
			i := slices.IndexFunc(ms, func(m member) bool { return m.pid == fakePid })
			if live := i >= 0; live != tc.live {
				t.Fatalf("[%s] listed %v, want %v: %+v", tc.row, live, tc.live, ms)
			}
			if i < 0 {
				return
			}
			m := ms[i]
			if hasErr := m.err != nil; hasErr != tc.hasErr {
				t.Fatalf("[%s] the member's error %v, want one %v", tc.row, m.err, tc.hasErr)
			}
			if m.err != nil && !strings.Contains(m.err.Error(), strconv.Itoa(fakePid)) {
				t.Fatalf("[%s] the member's error does not name its pid: %v", tc.row, m.err)
			}
			if m.err == nil && (m.uid != 1000 || m.pgid != fakeGroup) {
				t.Fatalf("[%s] the member read %+v, want user 1000 in group %d", tc.row, m, fakeGroup)
			}
		})
	}
}

// parseStat never panics; what it parses keeps its pid, and has ended only
// in a Z or X state with num_threads 1 or less (0064-MADR L37). The rule's
// cases are pinned by TestProcessEndedRule, whose stat lines are the seeds.
func FuzzReadStat(f *testing.F) {
	for _, tc := range endedRuleCases {
		f.Add([]byte(tc.stat.data))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		st, err := parseStat(fakePid, b)
		if err != nil {
			return
		}
		if st.pid != fakePid {
			t.Fatalf("[L37] parsed pid %d, want %d", st.pid, fakePid)
		}
		if st.ended && ((st.state != 'Z' && st.state != 'X') || st.threads > 1) {
			t.Fatalf("[L37] state %c with %d threads read as ended", st.state, st.threads)
		}
	})
}

// A member whose stat cannot be read (EACCES, as hidepid=1 gives for another
// user's process) is live: the whole grace, SIGKILL, the wait, then the
// reap; ListErr names it, and it is never signalled by its pid (0064-MADR
// L39).
func TestLadderUnreadableMemberFailsSafe(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	withProc(t, map[int]map[string]fakeFile{fakePid: {"stat": {err: syscall.EACCES}}})
	// The leader has exited, so only the listing can say the group is empty.
	_, tr := startWatched(t, "/bin/sh", "-c", "exit 0")
	<-tr.Exit()
	rep := tr.End(testGrace)
	awaitReap(r, tr.pid) // the reap may go on off the call
	evs := of(r.events(), tr.pid)
	order := []int{index(evs, "group", "SIGTERM"), index(evs, "group", "SIGCONT"), index(evs, "grace", ""),
		index(evs, "group", "SIGKILL"), index(evs, "wait", ""), index(evs, "reap", "")}
	if slices.Contains(order, -1) || !slices.IsSorted(order) {
		t.Fatalf("[L39] want SIGTERM, SIGCONT, the grace, SIGKILL, the wait, the reap: %v (%v)", evs, order)
	}
	if rep.ListErr == nil || !strings.Contains(rep.ListErr.Error(), strconv.Itoa(fakePid)) {
		t.Fatalf("[L39] ListErr does not name the unreadable member: %+v", rep)
	}
	if slices.ContainsFunc(r.events(), func(e Event) bool { return e.Pid == fakePid }) {
		t.Fatalf("[L39] the unreadable member was signalled by its pid: %v", r.events())
	}
}
