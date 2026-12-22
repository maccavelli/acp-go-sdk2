//go:build unix

package proctree

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Config is what a host passes to IfAsked and SupervisorCommand
// (0064-MADR-export-the-process-tree-and-supervisor.md, S5): Sentinel, the
// environment variable whose presence, whatever its value, asks this process
// to serve as a supervisor; LeadingFlag, the supervisor's first argument,
// which carries the grace as LeadingFlag=<milliseconds>; Name, the
// supervisor's argv[0] and, on Linux, its process name, at most 15 bytes; and
// BuildID, the host's own identity, which the supervisor, the host's binary
// re-executed, writes in its ready line, one token of printable ASCII without
// spaces of at most 256 bytes. A Config is valid when every string is
// non-empty, Name is at most 15 bytes, and BuildID is not nil (L10).
type Config struct {
	Sentinel    string
	LeadingFlag string
	Name        string
	BuildID     func() string
}

// maxName is Name's bound: Linux's comm keeps 15 bytes.
const maxName = 15

func (c Config) validate() error {
	switch {
	case c.Sentinel == "":
		return errors.New("proctree: Config.Sentinel is empty")
	case c.LeadingFlag == "":
		return errors.New("proctree: Config.LeadingFlag is empty")
	case c.Name == "":
		return errors.New("proctree: Config.Name is empty")
	case len(c.Name) > maxName:
		return fmt.Errorf("proctree: Config.Name %q is longer than %d bytes", c.Name, maxName)
	case c.BuildID == nil:
		return errors.New("proctree: Config.BuildID is nil")
	}
	return nil
}

// IfAsked serves as the supervisor when the host's environment asks it to,
// and otherwise returns at once, touching nothing (0064-MADR S4). The host
// calls it first in its main, before anything else sets up signal handling or
// opens files; its imported packages' init functions have run by then, and
// must install no signal handler, open no terminal and write nothing to fds 0
// to 2 (L3). It panics on an invalid Config, before it reads the environment,
// so that the host's first run shows the mistake (L10). Under the sentinel it
// never returns: with fds 3 and 4 both pipes it serves and exits the process,
// 0 once the tool's tree is gone, or 2 after a signal that would otherwise
// have dumped the runtime (L5); without them it writes one message to
// standard error naming the variable to unset, and exits 2 (S7). A hook set
// with SetHook before IfAsked stays set in the supervisor's run, so a host's
// main may set one that writes each event to fd 2, which the host reads from
// HostPipes.Log (L15).
func IfAsked(cfg Config) {
	if err := cfg.validate(); err != nil {
		panic(err)
	}
	if _, ok := os.LookupEnv(cfg.Sentinel); !ok {
		return
	}
	if !isPipe(fdHost) || !isPipe(fdLines) { // S7, 0087 R89
		_, _ = fmt.Fprintf(os.Stderr, "%s: the environment variable %s is set, but this process was not started as a supervisor; unset %s\n",
			cfg.Name, cfg.Sentinel, cfg.Sentinel)
		os.Exit(2)
	}
	os.Exit(serve(cfg))
}

// isPipe reports whether fd is an open pipe.
func isPipe(fd int) bool {
	var st unix.Stat_t
	return unix.Fstat(fd, &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFIFO
}

// The supervisor's setup calls and the test seams, unexported package
// variables: their defaults are what every Unix does, and supervisor_linux.go
// sets the Linux ones in an init, so that darwin and the other Unix systems
// build with no file of their own.
var (
	fdDir          = "/dev/fd"                         // where this process's descriptors are listed
	nameSelf       = func(string) error { return nil } // Linux: /proc/self/comm (0087 R61; X15)
	subreaper      = func() error { return nil }       // Linux: PR_SET_CHILD_SUBREAPER (R63)
	adoptedSignals []os.Signal                         // Linux: SIGCHLD (R85)
	moreFatal      []os.Signal                         // Linux: SIGSTKFLT (L5)
	reapAdopted    = func(leader int) {}               // Linux: reap the zombies of adopted children by pid (R85)
	endAdopted     = func(leader int) {}               // Linux: the end's rounds over adopted children (R63, R85)
	markAll        = markCloseOnExec                   // X14; a test fails it (R90)
	startTimeOf    = StartTime                         // a test fails it (L11)
	beforeStart    = func(*supervision) {}             // a test holds the start (X13)
	duringStart    = func(*supervision) {}             // a test ends the run during the start (X13)
)

// fatalSignals are the signals the runtime turns into a dump and exit 2 when
// they are sent with kill; the supervisor catches each and runs the ladder
// first (0064-MADR L5, the owner's D4). On macOS a SIGILL sent with kill is
// the runtime's crash all the same: the kernel delivers it with a fault's
// si_code, so the runtime dumps and exits 2 before it can be caught, and no
// ladder runs (L5 as amended).
func fatalSignals() []os.Signal {
	return append([]os.Signal{syscall.SIGQUIT, syscall.SIGABRT, syscall.SIGSYS, syscall.SIGTRAP, syscall.SIGILL}, moreFatal...)
}

// serve is the supervisor's process: its signals (step 1), then the run
// through supervise, which takes its descriptors.
func serve(cfg Config) int {
	sigs := make(chan os.Signal, 32)
	signal.Notify(sigs, syscall.SIGPIPE) // X12: first, so a write to a host gone ends nothing
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	if len(adoptedSignals) > 0 { // Notify with no signal would take every one
		signal.Notify(sigs, adoptedSignals...)
	}
	signal.Notify(sigs, fatalSignals()...)
	sio := supervisorIO{
		host:  os.NewFile(fdHost, "supervisor-host"),
		lines: os.NewFile(fdLines, "supervisor-lines"),
		log:   os.Stderr,
		stdio: [3]*os.File{
			os.NewFile(fdStdin, "tool-stdin"), os.NewFile(fdStdout, "tool-stdout"), os.NewFile(fdStderr, "tool-stderr"),
		},
		sigs:       sigs,
		setup:      setup,
		unsetenv:   func() { _ = os.Unsetenv(cfg.Sentinel) }, //nolint:errcheck // an unset of a set variable
		endAdopted: endAdopted,
	}
	return supervise(cfg, os.Args[1:], sio)
}

// setup marks every descriptor from 3 up close-on-exec, which ends the
// supervisor before ready when it fails (0087 R65, R90; X14), and then, on
// Linux, names the process and makes it its children's subreaper, a refusal
// of either being a warning (R61, R63, R90).
func setup(name string) ([]string, error) {
	if err := markAll(); err != nil {
		return nil, fmt.Errorf("marking descriptors close-on-exec: %w", err)
	}
	var warns []string
	if err := nameSelf(name); err != nil {
		warns = append(warns, "setting the process name: "+err.Error())
	}
	if err := subreaper(); err != nil {
		warns = append(warns, "becoming the children's subreaper: "+err.Error())
	}
	return warns, nil
}

// markCloseOnExec marks every descriptor of this process from 3 up
// close-on-exec, closing none, since the runtime holds some (0064-MADR X14).
func markCloseOnExec() error {
	d, err := os.Open(fdDir)
	if err != nil {
		return err
	}
	names, err := d.Readdirnames(-1)
	_ = d.Close() //nolint:errcheck // a directory read only
	if err != nil {
		return err
	}
	for _, name := range names {
		fd, err := strconv.Atoi(name)
		if err != nil || fd < 3 {
			continue
		}
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if errors.Is(err, unix.EBADF) { // the listing's own descriptor, closed since
			continue
		}
		if err != nil {
			return fmt.Errorf("descriptor %d: %w", fd, err)
		}
		if _, err := unix.FcntlInt(uintptr(fd), unix.F_SETFD, flags|unix.FD_CLOEXEC); err != nil {
			return fmt.Errorf("descriptor %d: %w", fd, err)
		}
	}
	return nil
}

// supervisorIO is what the run is given: its descriptors as files, its
// signals, and the process's own setup, which a test driving the run in this
// process leaves out (0064-MADR X11b, R91').
type supervisorIO struct {
	host       io.Reader   // fd 3: the host's end of file is an end
	lines      io.Writer   // fd 4: the protocol's lines
	log        io.Writer   // fd 2: the host's log
	stdio      [3]*os.File // fds 5, 6 and 7: the tool's 0, 1 and 2, closed once it has started
	sigs       <-chan os.Signal
	setup      func(name string) ([]string, error) // nil in this process's tests
	unsetenv   func()                              // nil in this process's tests
	endAdopted func(leader int)                    // nil in this process's tests
}

// supervise is the supervisor's run from its setup on, steps 2 to 11 of the
// record's run, returning the process's exit code.
func supervise(cfg Config, args []string, sio supervisorIO) int {
	fail := func(format string, a ...any) int {
		_, _ = fmt.Fprintf(sio.log, cfg.Name+": "+format+"\n", a...) //nolint:errcheck // the log may be gone (X12)
		return 2
	}
	var warns []string
	if sio.setup != nil { // steps 2 and 3
		w, err := sio.setup(cfg.Name)
		if err != nil {
			return fail("%v", err)
		}
		warns = w
	}
	grace, argv, err := parseArgs(cfg, args) // step 4
	if err != nil {
		return fail("%v", err)
	}
	if sio.unsetenv != nil { // step 5 (0087 R69)
		sio.unsetenv()
	}
	ready, err := EncodeReady(cfg.BuildID(), grace) // S5: the host's build id
	if err != nil {
		return fail("%v", err)
	}
	s := &supervision{grace: grace, argv: argv, lines: &lineWriter{w: sio.lines}, log: sio.log, stdio: sio.stdio,
		endAdopted: sio.endAdopted, endc: make(chan struct{})}
	s.lines.write(ready) // step 6
	for _, w := range warns {
		s.lines.write(EncodeWarn(w))
	}
	go s.watchHost(sio.host) // step 7: the latch, from here on
	go s.watchSignals(sio.sigs)
	return s.run()
}

// parseArgs reads the supervisor's own argv: exactly LeadingFlag=<grace in
// milliseconds>, then "--", then the tool's argv, the first "--" ending the
// supervisor's own (0087 R57).
func parseArgs(cfg Config, args []string) (time.Duration, []string, error) {
	i := slices.Index(args, "--")
	if i != 1 || len(args) < 3 {
		return 0, nil, fmt.Errorf("malformed arguments %q: want %s=<grace-ms> -- <tool> [args...]", args, cfg.LeadingFlag)
	}
	ms, ok := strings.CutPrefix(args[0], cfg.LeadingFlag+"=")
	n, err := number(ms, graceBits)
	if !ok || err != nil || n < 1 {
		return 0, nil, fmt.Errorf("malformed grace %q: want %s=<milliseconds>", args[0], cfg.LeadingFlag)
	}
	return time.Duration(n) * time.Millisecond, args[i+1:], nil //nolint:gosec // G115: bounded to graceBits
}

// supervision is one run of the supervisor.
type supervision struct {
	grace      time.Duration
	argv       []string
	lines      *lineWriter
	log        io.Writer
	stdio      [3]*os.File
	endAdopted func(leader int)

	// The latch (0064-MADR X13, L12): endc is closed at the first end, which
	// ended records; a second end changes nothing but fatal.
	mu     sync.Mutex
	ended  bool
	endc   chan struct{}
	tree   *Tree
	fatal  atomic.Bool  // a signal of L5's set arrived: the exit code is 2
	leader atomic.Int64 // the tool's pid once started, for the reaping of adopted children
}

// end latches an end: SIGTERM, SIGINT, SIGHUP, a signal of L5's set, or the
// host's end of file. It is set once (L12).
func (s *supervision) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended { // L12: no second ladder
		return
	}
	s.ended = true
	close(s.endc)
}

// isEnded reports whether an end has been latched.
func (s *supervision) isEnded() bool {
	select {
	case <-s.endc:
		return true
	default:
		return false
	}
}

// watchHost latches an end at the host's end of file on fd 3, or a failed
// read of it.
func (s *supervision) watchHost(host io.Reader) {
	_, _ = io.Copy(io.Discard, host) //nolint:errcheck // any end of the read is the host's end
	s.end()
}

// watchSignals handles the supervisor's signals: SIGPIPE is nothing (X12);
// SIGCHLD, on Linux, reaps the adopted children that are zombies (R85); a
// signal of L5's set writes every goroutine's stack to fd 2 and is an end
// whose exit code is 2; any other is an end (0087 R61).
func (s *supervision) watchSignals(sigs <-chan os.Signal) {
	for sig := range sigs {
		switch {
		case sig == syscall.SIGPIPE:
		case slices.Contains(adoptedSignals, sig):
			reapAdopted(int(s.leader.Load()))
		case slices.Contains(fatalSignals(), sig):
			s.fatal.Store(true)
			s.dump()
			s.end()
		default:
			s.end()
		}
	}
}

// dump writes every goroutine's stack to fd 2, the host's log (L5).
func (s *supervision) dump() {
	buf := make([]byte, 1<<20)
	_, _ = s.log.Write(buf[:runtime.Stack(buf, true)]) //nolint:errcheck // the log may be gone (X12)
}

// code is the supervisor's exit code: 2 after a signal of L5's set, else 0.
func (s *supervision) code() int {
	if s.fatal.Load() {
		return 2
	}
	return 0
}

// run starts the tool, unless an end came first, and ends its tree at the
// first end or the tool's exit (steps 8 to 11).
func (s *supervision) run() int {
	beforeStart(s)
	if s.isEnded() { // X13: no tool, nothing more written
		return s.code()
	}
	cmd := &exec.Cmd{Path: s.argv[0], Args: s.argv}
	if lp, err := exec.LookPath(s.argv[0]); err == nil {
		cmd.Path = lp
	} else {
		cmd.Err = err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.stdio[0], s.stdio[1], s.stdio[2]
	err := Prepare(cmd) // a group of its own; no Pdeathsig (0087 R71)
	if err == nil {
		err = cmd.Start()
	}
	if err != nil { // X10
		s.lines.write(EncodeFailed(err.Error()))
		s.closeStdio()
		return s.code()
	}
	// L30: the tool's pid is recorded as soon as it exists, so that a SIGCHLD
	// from here on reaps adopted children around it; before this, the reaper
	// reaps nothing, since any child may then be the tool.
	pid := cmd.Process.Pid
	s.leader.Store(int64(pid))
	duringStart(s)
	tree, err := Watch(cmd)
	if err != nil { // a started command is always watched
		s.lines.write(EncodeFailed(err.Error()))
		return s.code()
	}
	if s.endAdopted != nil {
		tree.beforeReap = func() { s.endAdopted(pid) } // R85: the end's rounds before the leader's reap
	}
	s.mu.Lock()
	s.tree = tree
	s.mu.Unlock()
	start, stErr := startTimeOf(pid)
	if stErr != nil { // L11: 0 is no start time
		start = 0
	}
	if b, err := EncodeStarted(pid, start); err == nil {
		s.lines.write(b)
	}
	if stErr != nil {
		s.lines.write(EncodeWarn(fmt.Sprintf("reading the start time of pid %d: %v", pid, stErr)))
	}
	s.closeStdio() // 0087 R65
	select {
	case <-s.endc:
	case <-tree.Exit():
	}
	rep := tree.End(s.grace)
	if len(rep.Survivors) > 0 { // X11
		if b, err := EncodeStuck(rep.Survivors); err == nil {
			s.lines.write(b)
		}
	}
	var ee *exec.ExitError
	if rep.Err != nil && !errors.As(rep.Err, &ee) {
		s.lines.write(EncodeWarn("ending the tool's tree: " + rep.Err.Error()))
	}
	status := rep.Status // R91': the status is known whether or not the reap went off the call
	if status == nil {   // the leader is itself a survivor
		<-tree.Exit()
		status = tree.exitStatus()
	}
	if status != nil {
		s.lines.write(EncodeExit(encodeStatus(*status)))
	}
	<-tree.Reaped() // X11: the survivors keep their reaper
	return s.code()
}

// closeStdio closes the supervisor's copies of the tool's descriptors.
func (s *supervision) closeStdio() {
	for _, f := range s.stdio {
		_ = f.Close() //nolint:errcheck // the tool holds its own
	}
}
