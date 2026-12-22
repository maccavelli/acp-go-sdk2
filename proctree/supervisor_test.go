//go:build unix

package proctree

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// SupervisorTestConfig is the tests' Config, which TestMain passes to IfAsked
// as a host's main does (0064-MADR-export-the-process-tree-and-supervisor.md,
// S4, S5).
var SupervisorTestConfig = Config{Sentinel: "PROCTREE_TEST_SUPERVISOR", LeadingFlag: "--grace-ms", Name: "proctree-sup",
	BuildID: func() string { return testBuildID }}

// testBuildID is the tests' host build id.
const testBuildID = "proctree-test-build-1"

// seamEnv selects a test seam of the supervisor's run, set in the
// supervisor's own process, this test binary re-executed.
const seamEnv = "PROCTREE_SUPERVISOR_SEAM"

// afterHook is TestMain's mark of a supervisor's run (S4).
const afterHook = "PROCTREE_AFTER_HOOK=1"

// readBound bounds a read whose end of file is already due (0064-MADR L19,
// L26).
const readBound = 5 * time.Second

func init() {
	switch os.Getenv(seamEnv) {
	case "starttime-fails": // L11
		startTimeOf = func(int) (uint64, error) { return 0, errors.New("the test's StartTime fails") }
	case "hold-start": // X13: the start waits for an end
		beforeStart = func(s *supervision) { <-s.endc }
	case "end-during-start": // X13: an end latched between the tool's start and its Watch
		duringStart = func(s *supervision) {
			_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
			<-s.endc
		}
	case "report-fds": // X14: the descriptors before and after the marking, on fd 2
		mark := markAll
		markAll = func() error {
			before := openFds()
			err := mark()
			after := openFds()
			var notMarked []int
			for _, fd := range after {
				if flags, ferr := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); fd >= 3 && ferr == nil && flags&unix.FD_CLOEXEC == 0 {
					notMarked = append(notMarked, fd)
				}
			}
			_, _ = fmt.Fprintf(os.Stderr, "fds before %v after %v unmarked %v\n", before, after, notMarked)
			return err
		}
	case "refuse-mark": // U90
		markAll = func() error { return errors.New("the test refuses the marking") }
	case "refuse-subreaper": // U90
		subreaper = func() error { return errors.New("the test refuses the subreaper") }
	case "refuse-name": // U90
		nameSelf = func(string) error { return errors.New("the test refuses the name") }
	case "survivor": // X11: a process of the test's, outside the tool's group, listed in it while it lives
		survivorSeam()
	case "log-timers": // U54: each timer the ladder makes, on fd 2
		SetClock(timerLog{})
	}
}

// survivorEnv names the pid the "survivor" seam lists in the tool's group.
const survivorEnv = "PROCTREE_SURVIVOR_PID"

// survivorSeam lists the process survivorEnv names as a member of the tool's
// group, of this process's user, while it lives; once it is gone the seam
// says so on fd 2, once, so the test sees that the supervisor outlived it
// (0064-MADR X11).
func survivorSeam() {
	pid, err := strconv.Atoi(os.Getenv(survivorEnv))
	if err != nil {
		panic(err)
	}
	var once sync.Once
	listed := sys.list
	sys.list = func(pg int) ([]member, error) {
		ms, err := listed(pg)
		if syscall.Kill(pid, 0) == nil {
			return append(ms, member{pid: pid, pgid: pg, uid: uint32(os.Getuid())}), err
		}
		once.Do(func() { _, _ = fmt.Fprintf(os.Stderr, "seam: survivor %d gone\n", pid) })
		return ms, err
	}
}

// timerLog is the real clock, which writes each timer's duration on fd 2
// before it makes it (0064-MADR U54).
type timerLog struct{}

func (timerLog) NewTimer(d time.Duration) Timer {
	_, _ = fmt.Fprintf(os.Stderr, "timer %v\n", d)
	return realClock{}.NewTimer(d)
}

// openFds are this process's open descriptors below 256.
func openFds() []int {
	var out []int
	for fd := range 256 {
		if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err == nil {
			out = append(out, fd)
		}
	}
	return out
}

// supervised is a supervisor this test binary runs, re-executed through
// SupervisorCommand, and the test's ends of its tool's standard streams.
type supervised struct {
	cmd     *exec.Cmd
	pipes   *HostPipes
	toolIn  *os.File // the write end of the tool's standard input
	toolOut *os.File // the read end of the tool's standard output
	toolErr *os.File // the read end of the tool's standard error
	toolRd  *bufio.Reader
	log     chan string
	waited  bool
}

// supOpts are how superviseTool starts a supervisor.
type supOpts struct {
	grace     time.Duration // 1 s when zero
	env       []string      // added to the supervisor's environment
	dir       string
	noStarted bool // the test calls HostPipes.Started itself
	noLog     bool // the test reads HostPipes.Log itself
}

// testPipe is a pipe closed when the test ends.
func testPipe(t *testing.T) (r, w *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = r.Close()
		_ = w.Close()
	})
	return r, w
}

// newSupervisorCmd is SupervisorCommand for this test binary with the
// tool's streams as test pipes.
func newSupervisorCmd(t *testing.T, o supOpts, argv ...string) (*supervised, [3]*os.File) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	inR, inW := testPipe(t)
	outR, outW := testPipe(t)
	errR, errW := testPipe(t)
	if o.grace == 0 {
		o.grace = time.Second
	}
	stdio := [3]*os.File{inR, outW, errW}
	cmd, pipes, err := SupervisorCommand(SupervisorTestConfig, exe, o.grace, argv, stdio)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(cmd.Env, o.env...)
	cmd.Dir = o.dir
	s := &supervised{cmd: cmd, pipes: pipes, toolIn: inW, toolOut: outR, toolErr: errR}
	t.Cleanup(func() {
		_ = pipes.HostEnd.Close() // an end: the supervisor ends the tool's tree and exits
		if !s.waited && cmd.Process != nil {
			_ = cmd.Wait()
		}
		_ = pipes.Lines.Close() // L32: the read end of the lines pipe
	})
	return s, stdio
}

// superviseTool starts a supervisor of argv.
func superviseTool(t *testing.T, o supOpts, argv ...string) *supervised {
	t.Helper()
	s, stdio := newSupervisorCmd(t, o, argv...)
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for _, f := range stdio {
		_ = f.Close()
	}
	if !o.noStarted {
		if err := s.pipes.Started(); err != nil {
			t.Fatal(err)
		}
	}
	if !o.noLog {
		s.log = make(chan string, 1)
		go func() {
			b, _ := io.ReadAll(s.pipes.Log)
			s.log <- string(b)
		}()
	}
	return s
}

// next is the supervisor's next line.
func (s *supervised) next(t *testing.T) Line {
	t.Helper()
	l, err := s.pipes.Lines.Next()
	if err != nil {
		t.Fatalf("reading the supervisor's next line: %v", err)
	}
	return l
}

// expect is the supervisor's next line, which must be verb's.
func (s *supervised) expect(t *testing.T, row, verb string) Line {
	t.Helper()
	l := s.next(t)
	if l.Verb != verb {
		t.Fatalf("[%s] the supervisor wrote %+v, want a %s line", row, l, verb)
	}
	return l
}

// rest is the supervisor's lines to the end of its stream, which must end
// with io.EOF.
func (s *supervised) rest(t *testing.T) []Line {
	t.Helper()
	var out []Line
	for {
		l, err := s.pipes.Lines.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("reading the supervisor's lines after %+v: %v", out, err)
		}
		out = append(out, l)
	}
}

// wait waits for the supervisor and returns its exit code, -1 for a signal.
func (s *supervised) wait(t *testing.T) int {
	t.Helper()
	s.waited = true
	err := s.cmd.Wait()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatalf("waiting for the supervisor: %v", err)
	}
	return s.cmd.ProcessState.ExitCode()
}

// logText is the supervisor's whole log, once it has ended.
func (s *supervised) logText() string { return <-s.log }

// toolOutput is the tool's whole standard output, once every writer is gone.
func (s *supervised) toolOutput(t *testing.T) string {
	t.Helper()
	b, err := io.ReadAll(s.toolReader())
	if err != nil {
		t.Fatalf("reading the tool's output: %v", err)
	}
	return string(b)
}

// toolReader reads the tool's standard output.
func (s *supervised) toolReader() *bufio.Reader {
	if s.toolRd == nil {
		s.toolRd = bufio.NewReader(s.toolOut)
	}
	return s.toolRd
}

// toolReady waits for the tool's "ready" line, which it writes once its
// traps are set.
func (s *supervised) toolReady(t *testing.T) {
	t.Helper()
	if line, err := s.toolReader().ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the tool said %q, %v; want ready", line, err)
	}
}

// ignoresTerm is a tool that ignores SIGTERM, says ready once it does, and
// sleeps, so that only the ladder's SIGKILL ends it.
const ignoresTerm = "trap '' TERM; echo ready; exec sleep 30"

// verbs are the lines' verbs.
func verbs(ls []Line) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.Verb
	}
	return out
}

// lineOf is the first line of verb, or false.
func lineOf(ls []Line, verb string) (Line, bool) {
	i := slices.IndexFunc(ls, func(l Line) bool { return l.Verb == verb })
	if i < 0 {
		return Line{}, false
	}
	return ls[i], true
}

// hookEvents are the events of the "hook <op> <pid> <sig>" lines of a
// supervisor's log (0064-MADR L15).
func hookEvents(log string) []Event {
	var out []Event
	for line := range strings.Lines(log) {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] != "hook" {
			continue
		}
		pid, err := strconv.Atoi(f[2])
		if err != nil {
			continue
		}
		e := Event{Op: f[1], Pid: pid}
		if len(f) > 3 {
			e.Sig = f[3]
		}
		out = append(out, e)
	}
	return out
}

// dumped reports whether a line of text begins with "goroutine ", as the
// runtime's dump of a goroutine does.
func dumped(text string) bool {
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "goroutine ") {
			return true
		}
	}
	return false
}

// IfAsked returns at once without the sentinel (0064-MADR S4); were it not
// to, the test binary would serve or exit here.
func TestIfAskedReturnsWithoutSentinel(t *testing.T) {
	if _, ok := os.LookupEnv(SupervisorTestConfig.Sentinel); ok {
		t.Fatal("the sentinel is set in the test process")
	}
	r := record(t)
	IfAsked(SupervisorTestConfig)
	if evs := r.events(); len(evs) > 0 {
		t.Fatalf("[S4] IfAsked without the sentinel did something: %v", evs)
	}
}

// Under the sentinel IfAsked serves and exits the process: the host's code
// after it never runs (0064-MADR S4).
func TestIfAskedServesAndExits(t *testing.T) {
	s := superviseTool(t, supOpts{env: []string{afterHook}}, "/bin/sh", "-c", "exit 0")
	ls := s.rest(t)
	code := s.wait(t)
	log := s.logText()
	if strings.Contains(log, "after IfAsked") || code != 0 {
		t.Fatalf("[S4] the supervisor exited %d, its log %q: the host's code after IfAsked ran", code, log)
	}
	if !slices.Equal(verbs(ls), []string{"ready", "started", "exit"}) {
		t.Fatalf("[S4] the supervisor served %v", ls)
	}
}

// The sentinel without descriptors 3 and 4 as pipes: one message naming the
// variable, exit 2, and the host's code after the hook never runs
// (0064-MADR S7; 0087 R89).
func TestHookRefusesSentinelWithoutPipes(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"closed", "regular file"} {
		t.Run(c, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), exe, SupervisorTestConfig.Name, SupervisorTestConfig.LeadingFlag+"=100", "--",
				"/bin/sh", "-c", "exit 0")
			cmd.Env = append(os.Environ(), SupervisorTestConfig.Sentinel+"=1", afterHook)
			if c == "regular file" {
				f, err := os.CreateTemp(t.TempDir(), "fd")
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				cmd.ExtraFiles = []*os.File{f, f}
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != 2 || !strings.Contains(stderr.String(), "unset "+SupervisorTestConfig.Sentinel) {
				t.Fatalf("[S7] with fds 3 and 4 %s, the sentinel exited %d and wrote %q; want 2 and a message naming the variable",
					c, code, stderr.String())
			}
		})
	}
}

// The ready line carries the host's build id, from the Config's BuildID,
// which the supervisor, the host's binary, calls (0064-MADR S5).
func TestSupervisorReadyCarriesHostBuildID(t *testing.T) {
	s := superviseTool(t, supOpts{grace: 1234 * time.Millisecond}, "/bin/sh", "-c", "exit 0")
	ready := s.expect(t, "S5", "ready")
	if ready.BuildID != testBuildID || ready.Major != ProtocolVersion || ready.Grace != 1234*time.Millisecond {
		t.Fatalf("[S5] ready = %+v, want the host's build id %q, major %d and the grace 1234ms", ready, testBuildID, ProtocolVersion)
	}
	s.rest(t)
	s.wait(t)
}

// A tool that cannot be started: failed in place of started, then exit 0
// (0064-MADR X10).
func TestSupervisorToolStartFails(t *testing.T) {
	s := superviseTool(t, supOpts{}, "/nonexistent/proctree-tool")
	ls := s.rest(t)
	code := s.wait(t)
	f, ok := lineOf(ls, "failed")
	if !ok || !slices.Equal(verbs(ls), []string{"ready", "failed"}) || !strings.Contains(f.Text, "nonexistent") || code != 0 {
		t.Fatalf("[X10] lines %+v, exit %d; want ready then a failed line naming the tool, and exit 0", ls, code)
	}
}

// The host closes every one of its ends: the supervisor's writes fail, its
// SIGPIPE is notified, and it ends the tool's tree, reaps the tool and
// exits 0 (0064-MADR X12).
func TestSupervisorOutlivesHost(t *testing.T) {
	s := superviseTool(t, supOpts{noLog: true}, "sleep", "30")
	s.expect(t, "X12", "ready")
	tool := s.expect(t, "X12", "started").Pid
	_ = s.pipes.HostEnd.Close()
	_ = s.pipes.Lines.Close()
	_ = s.pipes.Log.Close()
	if code := s.wait(t); code != 0 {
		t.Fatalf("[X12] with the host's ends closed the supervisor exited %d (%v), want 0", code, s.cmd.ProcessState)
	}
	if err := syscall.Kill(tool, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("[X12] the tool %d is still there (%v) after the supervisor's exit", tool, err)
	}
}

// An end before the tool's start: no tool, nothing more written, exit 0
// (0064-MADR X13). The test seam holds the start until the end is latched.
func TestSupervisorEndBeforeStart(t *testing.T) {
	s := superviseTool(t, supOpts{env: []string{seamEnv + "=hold-start"}}, "sleep", "30")
	s.expect(t, "X13", "ready")
	_ = s.pipes.HostEnd.Close()
	ls := s.rest(t)
	if code := s.wait(t); len(ls) > 0 || code != 0 {
		t.Fatalf("[X13] after an end before the start the supervisor wrote %+v and exited %d, want nothing and 0", ls, code)
	}
}

// An end latched during the start runs the ladder at once after Watch
// (0064-MADR X13). The test seam sends SIGTERM between the start and Watch.
func TestSupervisorEndDuringStart(t *testing.T) {
	s := superviseTool(t, supOpts{env: []string{seamEnv + "=end-during-start"}}, "sleep", "30")
	ls := s.rest(t)
	code := s.wait(t)
	e, ok := lineOf(ls, "exit")
	if !slices.Equal(verbs(ls), []string{"ready", "started", "exit"}) || !ok || DecodeExit(e.Status).Signal != syscall.SIGTERM || code != 0 {
		t.Fatalf("[X13] lines %+v, exit %d; want the tool ended by the ladder's SIGTERM at once", ls, code)
	}
}

// The supervisor marks every descriptor from 3 up close-on-exec and closes
// none (0064-MADR X14). The test seam lists them before and after, on fd 2.
func TestSupervisorMarksNotCloses(t *testing.T) {
	s := superviseTool(t, supOpts{env: []string{seamEnv + "=report-fds"}}, "/bin/sh", "-c", "exit 0")
	s.rest(t)
	s.wait(t)
	log := s.logText()
	i := strings.Index(log, "fds before ")
	if i < 0 {
		t.Fatalf("[X14] no report of the descriptors in the log %q", log)
	}
	report := log[i : i+strings.IndexByte(log[i:], '\n')]
	f := strings.Fields(strings.NewReplacer("[", " ", "]", " ").Replace(report))
	bi, ai, ui := slices.Index(f, "before"), slices.Index(f, "after"), slices.Index(f, "unmarked")
	// Every descriptor open before the marking is open after it: the runtime
	// may open its own during it (the poller's, at the listing's first open),
	// so the check is that none closed, not that none was added.
	b, a, u := f[bi+1:ai], f[ai+1:ui], f[ui+1:]
	closed := slices.DeleteFunc(slices.Clone(b), func(fd string) bool { return slices.Contains(a, fd) })
	if len(closed) > 0 || len(u) > 0 || !slices.Contains(a, "3") {
		t.Fatalf("[X14] descriptors before the marking %v, after %v, closed %v, not close-on-exec %v; want none closed, none unmarked",
			b, a, closed, u)
	}
}

// The tool inherits none of the supervisor's pipes: only 0, 1 and 2
// (0087 R65; 0064-MADR U65).
func TestToolInheritsNoSupervisorPipe(t *testing.T) {
	probe := `for fd in 3 4 5 6 7 8 9; do if (eval ": <&$fd") 2>/dev/null; then echo "$fd"; fi; done`
	s := superviseTool(t, supOpts{}, "/bin/sh", "-c", probe)
	s.rest(t)
	s.wait(t)
	if out := s.toolOutput(t); out != "" {
		t.Fatalf("[U65] the tool inherited the descriptors %q", strings.Fields(out))
	}
}

// The supervisor closes its copies of fds 5 to 7 once the tool has started:
// a tool that closes its own output ends it while it still runs (0087 R65;
// 0064-MADR U65).
func TestSupervisorClosesToolStdio(t *testing.T) {
	s := superviseTool(t, supOpts{}, "/bin/sh", "-c", "exec >&- 2>&- <&-; exec sleep 30")
	s.expect(t, "U65", "ready")
	s.expect(t, "U65", "started")
	for _, f := range []*os.File{s.toolOut, s.toolErr} {
		if err := f.SetReadDeadline(time.Now().Add(readBound)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadAll(f); err != nil {
			t.Fatalf("[U65] the tool's output, which it has closed, is held open: %v", err)
		}
	}
	_ = s.pipes.HostEnd.Close()
	s.rest(t)
	s.wait(t)
}

// The sentinel is not in the tool's environment (0087 R69; 0064-MADR U69).
func TestSupervisorStripsSentinel(t *testing.T) {
	s := superviseTool(t, supOpts{}, "/bin/sh", "-c", `echo "${`+SupervisorTestConfig.Sentinel+`-unset}"`)
	s.rest(t)
	s.wait(t)
	if out := s.toolOutput(t); out != "unset\n" {
		t.Fatalf("[U69] the tool's sentinel is %q, want it unset", out)
	}
}

// The tool's argv is the supervisor's after its first "--", a "--" of the
// tool's kept; its environment is the supervisor's; its directory the
// supervisor's (0087 R57; 0064-MADR U57).
func TestSupervisorPassesArgvEnvDir(t *testing.T) {
	dir := t.TempDir()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := superviseTool(t, supOpts{dir: dir, env: []string{"PROCTREE_TEST_VALUE=v"}},
		"/bin/sh", "-c", `printf '%s|' "$@"; echo; pwd -P; echo "$PROCTREE_TEST_VALUE"`, "sh", "a", "--", "b")
	s.rest(t)
	s.wait(t)
	if out, want := s.toolOutput(t), "a|--|b|\n"+real+"\nv\n"; out != want {
		t.Fatalf("[U57] the tool printed %q, want %q", out, want)
	}
}

// The lines come in order, ready, started, exit, and the supervisor's own
// standard error is the host's log, never the tool's output (0087 R57;
// 0064-MADR U57).
func TestSupervisorProtocolOrder(t *testing.T) {
	s := superviseTool(t, supOpts{}, "/bin/sh", "-c", "echo to-stderr >&2; exit 0")
	ls := s.rest(t)
	s.wait(t)
	toolErr, _ := io.ReadAll(s.toolErr)
	log := s.logText()
	if !slices.Equal(verbs(ls), []string{"ready", "started", "exit"}) {
		t.Fatalf("[U57] the supervisor wrote %+v, want ready, started, exit", ls)
	}
	if string(toolErr) != "to-stderr\n" || strings.Contains(log, "to-stderr") {
		t.Fatalf("[U57] the tool's standard error %q, the supervisor's log %q: want the tool's own stream only", toolErr, log)
	}
}

// The tool's status is relayed raw on the exit line, never re-raised: the
// supervisor exits 0 whatever the tool's end (0087 R16; 0064-MADR U16, L1).
func TestSupervisorRelaysStatus(t *testing.T) {
	for _, c := range []struct {
		script string
		want   WaitStatus
	}{
		{"exit 0", WaitStatus{Code: 0, Exited: true}},
		{"exit 3", WaitStatus{Code: 3, Exited: true}},
		{"kill -TERM $$", WaitStatus{Code: -1, Signal: syscall.SIGTERM}},
		{"kill -KILL $$", WaitStatus{Code: -1, Signal: syscall.SIGKILL}},
		{"kill -QUIT $$", WaitStatus{Code: -1, Signal: syscall.SIGQUIT}},
		{"kill -ABRT $$", WaitStatus{Code: -1, Signal: syscall.SIGABRT}},
		{"kill -SEGV $$", WaitStatus{Code: -1, Signal: syscall.SIGSEGV}},
		{"kill -USR1 $$", WaitStatus{Code: -1, Signal: syscall.SIGUSR1}},
		{"kill -PIPE $$", WaitStatus{Code: -1, Signal: syscall.SIGPIPE}},
	} {
		t.Run(c.script, func(t *testing.T) {
			s := superviseTool(t, supOpts{}, "/bin/sh", "-c", "ulimit -c 0; "+c.script)
			ls := s.rest(t)
			code := s.wait(t)
			e, ok := lineOf(ls, "exit")
			if !ok {
				t.Fatalf("[U16] no exit line: %+v", ls)
			}
			got := DecodeExit(e.Status)
			got.CoreDumped = false
			if got != c.want || code != 0 || dumped(s.logText()) {
				t.Fatalf("[U16] the exit line %d is %+v and the supervisor exited %d; want %+v, exit 0 and no dump", e.Status, got, code, c.want)
			}
		})
	}
}

// SIGTERM, SIGINT and SIGHUP each end the tool's tree with the ladder; none
// is ignored; on Linux the process is named cfg.Name (0087 R61; 0064-MADR
// U61).
func TestSupervisorSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			s := superviseTool(t, supOpts{}, "sleep", "30")
			s.expect(t, "U61", "ready")
			tool := s.expect(t, "U61", "started").Pid
			if runtime.GOOS == "linux" {
				comm, err := os.ReadFile("/proc/" + strconv.Itoa(s.cmd.Process.Pid) + "/comm")
				if err != nil || strings.TrimSpace(string(comm)) != SupervisorTestConfig.Name {
					t.Errorf("[U61] the supervisor's comm is %q (%v), want %q", comm, err, SupervisorTestConfig.Name)
				}
			}
			if err := s.cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			ls := s.rest(t)
			code := s.wait(t)
			e, ok := lineOf(ls, "exit")
			evs := of(hookEvents(s.logText()), tool)
			if !ok || DecodeExit(e.Status).Signal != syscall.SIGTERM || code != 0 || index(evs, "group", "SIGTERM") < 0 {
				t.Fatalf("[U61] after %v: lines %+v, exit %d, events %v; want the ladder's SIGTERM to the tool's group", sig, ls, code, evs)
			}
		})
	}
}

// Each signal the runtime would dump on, sent with kill, is an end: every
// goroutine's stack on fd 2, never in the tool's output; the ladder, SIGTERM
// before SIGKILL; an exit line; exit 2 (0064-MADR L5, the owner's D4). On
// macOS a SIGILL sent with kill arrives with a fault's si_code, so it stays
// the runtime's crash, as a real fault is: the dump on fd 2, exit 2, no ladder
// and no exit line (L5 as amended, 2026-12-22); the test then ends the tool's
// group itself, as a host on Q10's path would.
func TestSupervisorFatalSignalsLadder(t *testing.T) {
	sigs := []syscall.Signal{syscall.SIGQUIT, syscall.SIGABRT, syscall.SIGSYS, syscall.SIGTRAP, syscall.SIGILL}
	if runtime.GOOS == "linux" {
		sigs = append(sigs, syscall.Signal(0x10)) // SIGSTKFLT, which only Linux has
	}
	for _, sig := range sigs {
		t.Run(sig.String(), func(t *testing.T) {
			s := superviseTool(t, supOpts{grace: 200 * time.Millisecond}, "/bin/sh", "-c", ignoresTerm)
			s.expect(t, "L5", "ready")
			tool := s.expect(t, "L5", "started").Pid
			s.toolReady(t)
			if err := s.cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			ls := s.rest(t)
			code := s.wait(t)
			log := s.logText()
			evs := of(hookEvents(log), tool)
			_, exited := lineOf(ls, "exit")
			if runtime.GOOS == "darwin" && sig == syscall.SIGILL {
				crashed := strings.HasPrefix(log, "SIGILL: illegal instruction") && dumped(log)
				laddered := index(evs, "group", "") >= 0 || exited
				// The crash leaves the tool's group running: the test ends it, as the host would.
				if err := syscall.Kill(-tool, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
					t.Errorf("ending the tool's group after the crash: %v", err)
				}
				out, _ := io.ReadAll(s.toolReader())
				errOut, _ := io.ReadAll(s.toolErr)
				switch {
				case !crashed || dumped(string(out)+string(errOut)):
					t.Fatalf("[L5] on macOS a kill-sent SIGILL is not the runtime's crash on fd 2 alone: log beginning %q, tool %q",
						log[:min(len(log), 300)], string(out)+string(errOut))
				case laddered:
					t.Fatalf("[L5] on macOS a kill-sent SIGILL laddered: events %v, lines %+v; want the runtime's crash, no ladder", evs, ls)
				case code != 2:
					t.Fatalf("[L5] on macOS after a kill-sent SIGILL the supervisor exited %d, want the runtime's 2", code)
				}
				return
			}
			out, _ := io.ReadAll(s.toolReader())
			errOut, _ := io.ReadAll(s.toolErr)
			term, kill := index(evs, "group", "SIGTERM"), index(evs, "group", "SIGKILL")
			switch {
			case !dumped(log) || dumped(string(out)+string(errOut)):
				t.Fatalf("[L5] after %v the dump is not on fd 2 alone: log %q, tool %q", sig, log, string(out)+string(errOut))
			case term < 0 || kill < 0 || term > kill || !exited:
				t.Fatalf("[L5] after %v no ladder: events %v, lines %+v, the supervisor's end %v, its log beginning %q",
					sig, evs, ls, s.cmd.ProcessState, log[:min(len(log), 300)])
			case code != 2:
				t.Fatalf("[L5] after %v the supervisor exited %d, want 2", sig, code)
			}
		})
	}
}

// A failed StartTime: started <pid> 0 and one warn line naming the error
// (0064-MADR L11).
func TestSupervisorStartTimeUnavailable(t *testing.T) {
	s := superviseTool(t, supOpts{env: []string{seamEnv + "=starttime-fails"}}, "/bin/sh", "-c", "exit 0")
	ls := s.rest(t)
	s.wait(t)
	st, ok := lineOf(ls, "started")
	w, warned := lineOf(ls, "warn")
	if !ok || st.StartTime != 0 || !warned || !strings.Contains(w.Text, "start time") {
		t.Fatalf("[L11] with StartTime failing the supervisor wrote %+v; want started <pid> 0 and a warn naming the error", ls)
	}
}

// A second end during the ladder starts no second ladder: one SIGTERM and
// one SIGKILL to the tool's group, and the exit code 0, since neither end
// was a signal of L5's set (0064-MADR L12).
func TestSupervisorSecondEndIgnored(t *testing.T) {
	s := superviseTool(t, supOpts{grace: 500 * time.Millisecond}, "/bin/sh", "-c", ignoresTerm)
	s.expect(t, "L12", "ready")
	tool := s.expect(t, "L12", "started").Pid
	s.toolReady(t)
	if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = s.pipes.HostEnd.Close()
	if err := s.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	s.rest(t)
	code := s.wait(t)
	evs := of(hookEvents(s.logText()), tool)
	count := func(sig string) int {
		return len(slices.DeleteFunc(slices.Clone(evs), func(e Event) bool { return e.Op != "group" || e.Sig != sig }))
	}
	if count("SIGTERM") != 1 || count("SIGKILL") != 1 || code != 0 {
		t.Fatalf("[L12] after three ends: events %v, exit %d; want one SIGTERM and one SIGKILL to the group, exit 0", evs, code)
	}
}

// A hook set before IfAsked stays set in the supervisor's run: its events
// reach HostPipes.Log as hook lines, in order (0064-MADR L15).
func TestSupervisorHookEventsOnLog(t *testing.T) {
	s := superviseTool(t, supOpts{}, "sleep", "30")
	s.expect(t, "L15", "ready")
	tool := s.expect(t, "L15", "started").Pid
	_ = s.pipes.HostEnd.Close()
	s.rest(t)
	s.wait(t)
	evs := of(hookEvents(s.logText()), tool)
	order := []int{index(evs, "group", "SIGTERM"), index(evs, "group", "SIGCONT"), index(evs, "exit", ""), index(evs, "reap", "")}
	if slices.Contains(order, -1) || !slices.IsSorted(order) {
		t.Fatalf("[L15] the log's hook events %v, want SIGTERM, SIGCONT, exit, reap in order", evs)
	}
}

// The supervisor leads a new session, and the tool a group of its own in it
// (0087 R3, R6; 0064-MADR U3).
func TestSupervisedTreeShape(t *testing.T) {
	s := superviseTool(t, supOpts{}, "sleep", "30")
	s.expect(t, "U3", "ready")
	tool := s.expect(t, "U3", "started").Pid
	sup := s.cmd.Process.Pid
	supSid, err1 := unix.Getsid(sup)
	toolPgid, err2 := unix.Getpgid(tool)
	toolSid, err3 := unix.Getsid(tool)
	if err := errors.Join(err1, err2, err3); err != nil {
		t.Fatal(err)
	}
	if supSid != sup || toolPgid != tool || toolSid != sup {
		t.Fatalf("[U3] the supervisor's session %d (pid %d), the tool's group %d and session %d (pid %d); want the supervisor's own session and the tool's own group in it",
			supSid, sup, toolPgid, toolSid, tool)
	}
}

// SupervisorCommand's layout: the path, argv, the sentinel, a session, the
// null device for 0 and 1, the log pipe for 2, and fds 3 to 7 in the
// protocol's order (0064-MADR X16).
func TestSupervisorCommandLayout(t *testing.T) {
	s, stdio := newSupervisorCmd(t, supOpts{grace: 2500 * time.Millisecond}, "tool", "--", "x")
	cmd, p := s.cmd, s.pipes
	exe, _ := os.Executable()
	wantArgs := []string{SupervisorTestConfig.Name, SupervisorTestConfig.LeadingFlag + "=2500", "--", "tool", "--", "x"}
	switch {
	case cmd.Path != exe || !slices.Equal(cmd.Args, wantArgs):
		t.Fatalf("[X16] path %q args %q, want %q %q", cmd.Path, cmd.Args, exe, wantArgs)
	case !slices.Contains(cmd.Env, SupervisorTestConfig.Sentinel+"=1"):
		t.Fatalf("[X16] the sentinel is not in the supervisor's environment")
	case cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid:
		t.Fatalf("[X16] the supervisor leads no session: %+v", cmd.SysProcAttr)
	case cmd.Stdin != nil || cmd.Stdout != nil:
		t.Fatalf("[X16] the supervisor's standard input or output is not the null device")
	case len(cmd.ExtraFiles) != 5 || cmd.ExtraFiles[2] != stdio[0] || cmd.ExtraFiles[3] != stdio[1] || cmd.ExtraFiles[4] != stdio[2]:
		t.Fatalf("[X16] fds 5 to 7 are not the tool's standard streams: %v", cmd.ExtraFiles)
	}
	if _, err := p.HostEnd.WriteString("x"); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := cmd.ExtraFiles[0].Read(b); err != nil || b[0] != 'x' {
		t.Fatalf("[X16] fd 3 is not the read end of HostEnd's pipe: %q, %v", b, err)
	}
	if _, err := cmd.ExtraFiles[1].Write(EncodeWarn("layout")); err != nil {
		t.Fatalf("[X16] fd 4 is not a write end: %v", err)
	}
	if l, err := p.Lines.Next(); err != nil || l.Verb != "warn" || l.Text != "layout" {
		t.Fatalf("[X16] fd 4 is not the pipe Lines reads: %+v, %v", l, err)
	}
	if _, err := cmd.Stderr.Write([]byte("log\n")); err != nil {
		t.Fatalf("[X16] the supervisor's standard error is not a write end: %v", err)
	}
	if n, err := p.Log.Read(b); err != nil || n != 1 || b[0] != 'l' {
		t.Fatalf("[X16] the supervisor's standard error is not the pipe Log reads: %v", err)
	}
}

// SupervisorCommand refuses, with no command, malformed host inputs
// (0064-MADR L10).
func TestSupervisorCommandRefuses(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ok := [3]*os.File{f, f, f}
	bad := SupervisorTestConfig
	bad.Name = ""
	for _, c := range []struct {
		name  string
		cfg   Config
		exe   string
		grace time.Duration
		argv  []string
		stdio [3]*os.File
	}{
		{"nil stdin", SupervisorTestConfig, "/bin/x", time.Second, []string{"t"}, [3]*os.File{nil, f, f}},
		{"nil stdout", SupervisorTestConfig, "/bin/x", time.Second, []string{"t"}, [3]*os.File{f, nil, f}},
		{"nil stderr", SupervisorTestConfig, "/bin/x", time.Second, []string{"t"}, [3]*os.File{f, f, nil}},
		{"empty argv", SupervisorTestConfig, "/bin/x", time.Second, nil, ok},
		{"empty exe", SupervisorTestConfig, "", time.Second, []string{"t"}, ok},
		{"grace below 1 ms", SupervisorTestConfig, "/bin/x", time.Millisecond - 1, []string{"t"}, ok},
		{"invalid config", bad, "/bin/x", time.Second, []string{"t"}, ok},
	} {
		if cmd, p, err := SupervisorCommand(c.cfg, c.exe, c.grace, c.argv, c.stdio); err == nil || cmd != nil || p != nil {
			t.Errorf("[L10] SupervisorCommand with %s = %v, %v, %v; want an error and no command", c.name, cmd, p, err)
		}
	}
}

// The supervisor writes stuck once, naming what outlived SIGKILL and
// WaitDelay, then exit with the tool's status, and exits only once the
// survivor is gone, so the survivor keeps its reaper (0064-MADR X11, R91').
// The seam lists a sleeping process of the test's, outside the tool's group,
// as the survivor; the supervisor's log shows it saw the survivor gone before
// it reaped the tool.
func TestSupervisorStuckLine(t *testing.T) {
	surv := exec.CommandContext(t.Context(), "sleep", "300")
	if err := surv.Start(); err != nil {
		t.Fatal(err)
	}
	survived := false
	t.Cleanup(func() {
		if !survived {
			_ = surv.Process.Kill()
			_ = surv.Wait()
		}
	})
	s := superviseTool(t, supOpts{grace: 100 * time.Millisecond,
		env: []string{seamEnv + "=survivor", survivorEnv + "=" + strconv.Itoa(surv.Process.Pid)}}, "/bin/sh", "-c", "exit 3")
	s.expect(t, "X11", "ready")
	tool := s.expect(t, "X11", "started").Pid
	stuck := s.expect(t, "X11", "stuck")
	exit := s.expect(t, "X11", "exit")
	if !slices.Equal(stuck.Pids, []int{surv.Process.Pid}) || DecodeExit(exit.Status) != (WaitStatus{Code: 3, Exited: true}) {
		t.Fatalf("[X11] stuck %v and exit %+v; want the survivor %d named, then the tool's exit status 3", stuck.Pids,
			DecodeExit(exit.Status), surv.Process.Pid)
	}
	_ = surv.Process.Kill()
	_ = surv.Wait()
	survived = true
	if ls := s.rest(t); len(ls) > 0 {
		t.Fatalf("[X11] after exit the supervisor wrote %+v, want nothing more", ls)
	}
	code := s.wait(t)
	log := s.logText()
	gone := strings.Index(log, fmt.Sprintf("seam: survivor %d gone", surv.Process.Pid))
	reap := strings.Index(log, fmt.Sprintf("hook reap %d", tool))
	if gone < 0 || reap < gone || code != 0 {
		t.Fatalf("[X11] the supervisor exited %d, its log %q; want it to see the survivor gone, then reap the tool, then exit 0",
			code, log)
	}
}

// The grace is the supervisor's argv's, echoed in ready, and is the
// ladder's after SIGTERM and after the host's end of file alike (0087 R54;
// 0064-MADR U54). The seam writes each timer the ladder makes on fd 2.
func TestSupervisorGraceFromArgs(t *testing.T) {
	for _, grace := range []time.Duration{300 * time.Millisecond, 1300 * time.Millisecond} {
		for _, end := range []string{"SIGTERM", "end of file"} {
			t.Run(fmt.Sprintf("%v/%s", grace, end), func(t *testing.T) {
				s := superviseTool(t, supOpts{grace: grace, env: []string{seamEnv + "=log-timers"}}, "/bin/sh", "-c", ignoresTerm)
				if ready := s.expect(t, "U54", "ready"); ready.Grace != grace {
					t.Fatalf("[U54] ready echoes the grace %v, want %v", ready.Grace, grace)
				}
				s.expect(t, "U54", "started")
				s.toolReady(t)
				if end == "SIGTERM" {
					if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil {
						t.Fatal(err)
					}
				} else {
					_ = s.pipes.HostEnd.Close()
				}
				s.rest(t)
				s.wait(t)
				log := s.logText()
				i := strings.Index(log, "timer ")
				if i < 0 {
					t.Fatalf("[U54] the ladder made no timer: %q", log)
				}
				first := strings.Fields(log[i:])[1]
				if first != grace.String() {
					t.Fatalf("[U54] after %s the ladder's grace was %s, want the argv's %v", end, first, grace)
				}
			})
		}
	}
}

// kernelStartTime reads a process's start time as the kernel gives it, by
// another path than StartTime's: set by the Linux and darwin test files; nil
// elsewhere, where StartTime is unsupported (0064-MADR S18).
var kernelStartTime func(pid int) (uint64, error)

// StartTime is the kernel's start time of the process, the same on two
// reads; elsewhere errors.ErrUnsupported (0087 R18; 0064-MADR S18).
func TestStartTimeMatchesKernel(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	pid := cmd.Process.Pid
	a, errA := StartTime(pid)
	b, errB := StartTime(pid)
	if kernelStartTime == nil {
		if !errors.Is(errA, errors.ErrUnsupported) {
			t.Fatalf("[S18] StartTime here = %d, %v; want errors.ErrUnsupported", a, errA)
		}
		return
	}
	k, errK := kernelStartTime(pid)
	if err := errors.Join(errA, errB, errK); err != nil {
		t.Fatal(err)
	}
	if a == 0 || a != b || a != k {
		t.Fatalf("[S18] StartTime = %d, then %d; the kernel's start time %d; want one non-zero value", a, b, k)
	}
}

// Started closes the host's copies of the supervisor's own ends: Lines then
// reads to io.EOF after the exit line, and Log to end of file, once the
// supervisor has exited (0064-MADR L26).
func TestHostPipesStartedClosesEnds(t *testing.T) {
	s := superviseTool(t, supOpts{noStarted: true, noLog: true}, "/bin/sh", "-c", "read x; exit 0")
	if err := s.pipes.Started(); err != nil {
		t.Fatalf("[L26] Started after Start = %v, want nil", err)
	}
	for i, f := range []*os.File{s.cmd.ExtraFiles[0], s.cmd.ExtraFiles[1], s.cmd.Stderr.(*os.File)} {
		if err := f.Close(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("[L26] the supervisor's end %d is still open after Started: its Close = %v", i, err)
		}
	}
	_ = s.pipes.HostEnd.Close()
	_ = s.toolIn.Close()
	s.wait(t)
	if err := s.pipes.Log.SetReadDeadline(time.Now().Add(readBound)); err != nil {
		t.Fatal(err)
	}
	bound := time.AfterFunc(readBound, func() { _ = s.pipes.Lines.Close() }) // L35: a read held past the bound ends
	defer bound.Stop()
	ls, err := []Line(nil), error(nil)
	for {
		var l Line
		if l, err = s.pipes.Lines.Next(); err != nil {
			break
		}
		ls = append(ls, l)
	}
	if _, exited := lineOf(ls, "exit"); !errors.Is(err, io.EOF) || !exited {
		t.Fatalf("[L26] Lines after the supervisor's exit: %+v, then %v; want exit, then io.EOF", ls, err)
	}
	if _, err := io.ReadAll(s.pipes.Log); err != nil {
		t.Fatalf("[L26] Log does not reach end of file after the supervisor's exit: %v", err)
	}
}

// A second Started closes nothing and returns nil, and the run goes on
// (0064-MADR L27).
func TestHostPipesStartedTwice(t *testing.T) {
	s := superviseTool(t, supOpts{}, "/bin/sh", "-c", "exit 0")
	for range 2 {
		if err := s.pipes.Started(); err != nil {
			t.Fatalf("[L27] Started again = %v, want nil", err)
		}
	}
	if ls := s.rest(t); !slices.Equal(verbs(ls), []string{"ready", "started", "exit"}) {
		t.Fatalf("[L27] after a second Started the supervisor wrote %+v", ls)
	}
	if code := s.wait(t); code != 0 {
		t.Fatalf("[L27] after a second Started the supervisor exited %d", code)
	}
}

// Started before Start closes nothing and returns an error; Start then
// succeeds, and Started after it returns nil (0064-MADR L28).
func TestHostPipesStartedBeforeStart(t *testing.T) {
	s, stdio := newSupervisorCmd(t, supOpts{}, "/bin/sh", "-c", "exit 0")
	if err := s.pipes.Started(); err == nil {
		t.Fatal("[L28] Started before Start = nil, want an error")
	}
	if err := s.cmd.Start(); err != nil {
		t.Fatalf("[L28] Start after an early Started: %v", err)
	}
	for _, f := range stdio {
		_ = f.Close()
	}
	s.expect(t, "L28", "ready")
	if err := s.pipes.Started(); err != nil {
		t.Fatalf("[L28] Started after Start = %v, want nil", err)
	}
	s.rest(t)
	s.wait(t)
}

// Without Started the host's copies stay open, so Lines and Log reach no end
// of file, and Wait does not close them: Log is still readable after Wait,
// and a late Started ends it (0064-MADR L29).
func TestHostPipesWithoutStarted(t *testing.T) {
	s := superviseTool(t, supOpts{noStarted: true, noLog: true}, "/bin/sh", "-c", "exit 0")
	s.expect(t, "L29", "ready")
	s.expect(t, "L29", "started")
	s.expect(t, "L29", "exit")
	if code := s.wait(t); code != 0 {
		t.Fatalf("[L29] without Started the supervisor exited %d", code)
	}
	for i, f := range []*os.File{s.cmd.ExtraFiles[0], s.cmd.ExtraFiles[1], s.cmd.Stderr.(*os.File)} {
		if _, err := unix.FcntlInt(f.Fd(), unix.F_GETFD, 0); err != nil {
			t.Fatalf("[L29] the supervisor's end %d is closed without Started: %v", i, err)
		}
	}
	if err := s.pipes.Started(); err != nil {
		t.Fatal(err)
	}
	if err := s.pipes.Log.SetReadDeadline(time.Now().Add(readBound)); err != nil {
		t.Fatal(err)
	}
	if log, err := io.ReadAll(s.pipes.Log); err != nil || !strings.Contains(string(log), "hook reap") {
		t.Fatalf("[L29] Log after Wait and a late Started: %q, %v; want the supervisor's log to its end", log, err)
	}
}

// leftFds are the descriptors open now that were not open before.
func leftFds(before []int) []int {
	return slices.DeleteFunc(openFds(), func(fd int) bool { return slices.Contains(before, fd) })
}

// closeUnstarted closes every file SupervisorCommand made for a command that
// never started: the supervisor's three ends (L28), HostEnd, Log and Lines.
func closeUnstarted(cmd *exec.Cmd, pipes *HostPipes) error {
	for _, f := range []*os.File{cmd.ExtraFiles[0], cmd.ExtraFiles[1], cmd.Stderr.(*os.File), pipes.HostEnd, pipes.Log} {
		_ = f.Close()
	}
	return pipes.Lines.Close()
}

// After a supervisor's whole run, the host's Started, its wait for the
// supervisor and its closes of HostEnd, Log and Lines leave open no
// descriptor SupervisorCommand made: Lines' Close closes the read end of the
// lines pipe, which nothing else reaches (0064-MADR L32).
func TestLineReaderCloseLeavesNoDescriptor(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	inR, _ := testPipe(t)
	_, outW := testPipe(t)
	_, errW := testPipe(t)
	before := openFds()
	cmd, pipes, err := SupervisorCommand(SupervisorTestConfig, exe, time.Second, []string{"/bin/sh", "-c", "exit 0"},
		[3]*os.File{inR, outW, errW})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := pipes.Started(); err != nil {
		t.Fatal(err)
	}
	logDone := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(pipes.Log)
		logDone <- err
	}()
	var ls []Line
	for {
		l, err := pipes.Lines.Next()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("[L32] the supervisor's lines %+v ended with %v, want io.EOF", ls, err)
			}
			break
		}
		ls = append(ls, l)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("[L32] the supervisor exited with %v", err)
	}
	if err := <-logDone; err != nil {
		t.Fatalf("[L32] reading the supervisor's log: %v", err)
	}
	_ = pipes.HostEnd.Close()
	_ = pipes.Log.Close()
	if err := pipes.Lines.Close(); err != nil {
		t.Fatalf("[L32] Lines.Close = %v, want nil", err)
	}
	if left := leftFds(before); len(left) > 0 {
		t.Fatalf("[L32] after the run and the host's closes of HostEnd, Log and Lines, descriptors %v are still open (lines %+v)", left, ls)
	}
}

// After a Start that failed, Lines' Close closes the read end of the lines
// pipe and returns nil; with the supervisor's three ends, HostEnd and Log
// closed by the host, no descriptor SupervisorCommand made is left
// (0064-MADR L36, L28).
func TestLineReaderCloseAfterFailedStart(t *testing.T) {
	inR, _ := testPipe(t)
	_, outW := testPipe(t)
	_, errW := testPipe(t)
	before := openFds()
	cmd, pipes, err := SupervisorCommand(SupervisorTestConfig, "/nonexistent/proctree-host", time.Second, []string{"sleep", "30"},
		[3]*os.File{inR, outW, errW})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err == nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("a supervisor whose executable does not exist started")
	}
	if err := pipes.Started(); err == nil {
		t.Fatal("[L28] Started after a failed Start = nil, want an error")
	}
	if err := closeUnstarted(cmd, pipes); err != nil {
		t.Fatalf("[L36] Lines.Close after a failed Start = %v, want nil", err)
	}
	if left := leftFds(before); len(left) > 0 {
		t.Fatalf("[L36] after a failed Start and the host's closes, descriptors %v are still open", left)
	}
	if l, err := pipes.Lines.Next(); !errors.Is(err, os.ErrClosed) || l.Verb != "" {
		t.Fatalf("[L36] Next after the Close = %+v, %v; want no line and os.ErrClosed", l, err)
	}
}

// A grace of 2^43 ms less one encodes and decodes to itself through the
// ready line and through the supervisor's flag; a grace of 2^43 ms, which
// neither decoder reads, is refused by both encoders (0064-MADR L31).
func TestGraceBoundRoundTrip(t *testing.T) {
	edge := time.Duration(1<<graceBits-1) * time.Millisecond
	over := time.Duration(1<<graceBits) * time.Millisecond
	if b, err := EncodeReady("id", edge); err != nil {
		t.Errorf("[L31] EncodeReady at 2^43 - 1 ms = %v, want a line", err)
	} else if ls, err := readLines(b); len(ls) != 1 || !errors.Is(err, io.EOF) || ls[0].Grace != edge {
		t.Errorf("[L31] the ready line %q decodes to %+v, then %v; want the grace %v back", b, ls, err, edge)
	}
	if b, err := EncodeReady("id", over); err == nil {
		t.Errorf("[L31] EncodeReady at 2^43 ms = %q, which no LineReader reads back; want an error", b)
	}
	inR, _ := testPipe(t)
	_, outW := testPipe(t)
	_, errW := testPipe(t)
	stdio := [3]*os.File{inR, outW, errW}
	if cmd, pipes, err := SupervisorCommand(SupervisorTestConfig, "/nonexistent/proctree-host", edge, []string{"tool"}, stdio); err != nil {
		t.Errorf("[L31] SupervisorCommand at 2^43 - 1 ms = %v, want a command", err)
	} else {
		_ = closeUnstarted(cmd, pipes)
		if g, argv, err := parseArgs(SupervisorTestConfig, cmd.Args[1:]); err != nil || g != edge || !slices.Equal(argv, []string{"tool"}) {
			t.Errorf("[L31] the supervisor's argv %q parses to %v, %q, %v; want the grace %v back", cmd.Args, g, argv, err, edge)
		}
	}
	if cmd, pipes, err := SupervisorCommand(SupervisorTestConfig, "/nonexistent/proctree-host", over, []string{"tool"}, stdio); err == nil {
		_ = closeUnstarted(cmd, pipes)
		t.Errorf("[L31] SupervisorCommand at 2^43 ms made %q, whose flag the supervisor refuses; want an error", cmd.Args)
	}
}
