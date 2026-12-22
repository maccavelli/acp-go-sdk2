package clienthost

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	acp "github.com/maccavelli/acp-go-sdk2"
	"github.com/maccavelli/acp-go-sdk2/acptest"
	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// readyWait bounds how long a child may take to start and say it is ready.
const readyWait = 30 * time.Second

// newTerminals is a Terminals running testCommand, closed when the test ends.
func newTerminals(t *testing.T) *Terminals {
	t.Helper()
	terms := &Terminals{Command: testCommand}
	t.Cleanup(func() { _ = terms.Close() })
	return terms
}

// create creates a terminal running mode with env, failing the test on an
// error.
func create(t *testing.T, terms *Terminals, mode string, limit *uint64, env ...acp.EnvVariable) acp.TerminalId {
	t.Helper()
	resp, err := terms.CreateTerminal(t.Context(), acp.CreateTerminalRequest{SessionId: "s", Command: mode, Env: env, OutputByteLimit: limit})
	if err != nil {
		t.Fatalf("CreateTerminal(%s) = %v", mode, err)
	}
	return resp.TerminalId
}

// waitExit waits for id's exit, failing the test on an error or after
// readyWait.
func waitExit(t *testing.T, terms *Terminals, id acp.TerminalId) acp.WaitForTerminalExitResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), readyWait)
	defer cancel()
	resp, err := terms.WaitForTerminalExit(ctx, acp.WaitForTerminalExitRequest{SessionId: "s", TerminalId: id})
	if err != nil {
		t.Fatalf("WaitForTerminalExit(%s) = %v", id, err)
	}
	return resp
}

// awaitReady waits until id's output says "ready".
func awaitReady(t *testing.T, terms *Terminals, id acp.TerminalId) {
	t.Helper()
	deadline := time.Now().Add(readyWait)
	for {
		resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: id})
		if err != nil {
			t.Fatalf("TerminalOutput(%s) = %v", id, err)
		}
		if strings.Contains(resp.Output, "ready") {
			return
		}
		if resp.ExitStatus != nil || time.Now().After(deadline) {
			t.Fatalf("%s did not say it was ready: %+v", id, resp)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// code is the JSON-RPC code of err, or 0.
func code(err error) int {
	if re, ok := errors.AsType[*acp.RequestError](err); ok {
		return re.Code
	}
	return 0
}

// TestTerminalOutputAndExit requires a terminal to keep its command's
// standard output and standard error, to report its exit code by
// terminal/wait_for_exit and by terminal/output once it has exited, and no
// exit status before (0041-PLAN-close-the-gaps-the-consumers-wait-on.md,
// phase 8).
func TestTerminalOutputAndExit(t *testing.T) {
	t.Parallel()
	terms := newTerminals(t)
	id := create(t, terms, "write", nil, acp.EnvVariable{Name: outEnv, Value: "out\n"}, acp.EnvVariable{Name: errEnv, Value: "err\n"},
		acp.EnvVariable{Name: exitEnv, Value: "3"})
	exit := waitExit(t, terms, id)
	if exit.ExitCode == nil || *exit.ExitCode != 3 || exit.Signal != nil {
		t.Errorf("WaitForTerminalExit = %+v, want exit code 3 and no signal", exit)
	}
	resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: id})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Output, "out\n") || !strings.Contains(resp.Output, "err\n") || resp.Truncated {
		t.Errorf("TerminalOutput = %q, truncated %v; want both streams, not truncated", resp.Output, resp.Truncated)
	}
	if resp.ExitStatus == nil || resp.ExitStatus.ExitCode == nil || *resp.ExitStatus.ExitCode != 3 {
		t.Errorf("TerminalOutput's exit status = %+v, want exit code 3", resp.ExitStatus)
	}
	running := create(t, terms, "sleep", nil)
	awaitReady(t, terms, running)
	if resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: running}); err != nil ||
		resp.ExitStatus != nil {
		t.Errorf("TerminalOutput of a running command = %+v, %v; want no exit status", resp, err)
	}
}

// TestTerminalOutputByteLimit requires a terminal whose command writes past
// its outputByteLimit, in writes that split its characters, to keep valid
// UTF-8 of at most the limit, the output's end, and to say it truncated, for
// characters of 2, 3 and 4 bytes; and MaxOutputBytes to bound a larger
// limit.
func TestTerminalOutputByteLimit(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		char     string
		limit    uint64
		maxBytes int
	}{{"é", 101, 0}, {"€", 101, 0}, {"😀", 101, 0}, {"😀", 1 << 20, 102}} {
		terms := newTerminals(t)
		terms.MaxOutputBytes = c.maxBytes
		limit := c.limit
		id := create(t, terms, "repeat", &limit, acp.EnvVariable{Name: charEnv, Value: c.char}, acp.EnvVariable{Name: countEnv, Value: "5000"})
		waitExit(t, terms, id)
		resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: id})
		if err != nil {
			t.Fatal(err)
		}
		bound := int(c.limit)
		if c.maxBytes > 0 && c.maxBytes < bound {
			bound = c.maxBytes
		}
		switch {
		case !utf8.ValidString(resp.Output):
			t.Errorf("%q: the output is not valid UTF-8", c.char)
		case len(resp.Output) > bound || len(resp.Output) < bound-(utf8.UTFMax-1):
			t.Errorf("%q: kept %d bytes, want at most %d and at least %d", c.char, len(resp.Output), bound, bound-(utf8.UTFMax-1))
		case resp.Output != strings.Repeat(c.char, len(resp.Output)/len(c.char)):
			t.Errorf("%q: the output is not whole characters of the stream", c.char)
		case !resp.Truncated:
			t.Errorf("%q: truncated = false", c.char)
		}
	}
}

// TestTerminalKill requires terminal/kill to end a running command and keep
// the terminal: its exit is SIGKILL on Unix and status 1 on Windows, its
// output stays readable, a second kill does nothing, and release then
// forgets it.
func TestTerminalKill(t *testing.T) {
	t.Parallel()
	terms := newTerminals(t)
	id := create(t, terms, "sleep", nil)
	awaitReady(t, terms, id)
	if _, err := terms.KillTerminal(t.Context(), acp.KillTerminalRequest{SessionId: "s", TerminalId: id}); err != nil {
		t.Fatalf("KillTerminal = %v", err)
	}
	exit := waitExit(t, terms, id)
	switch {
	case runtime.GOOS == "windows":
		if exit.ExitCode == nil || *exit.ExitCode != 1 {
			t.Errorf("WaitForTerminalExit after kill = %+v, want exit code 1", exit)
		}
	case exit.Signal == nil || *exit.Signal != "SIGKILL" || exit.ExitCode != nil:
		t.Errorf("WaitForTerminalExit after kill = %+v, want signal SIGKILL", exit)
	}
	if resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: id}); err != nil ||
		!strings.Contains(resp.Output, "ready") || resp.ExitStatus == nil {
		t.Errorf("TerminalOutput after kill = %+v, %v; want the output and the exit status", resp, err)
	}
	if _, err := terms.KillTerminal(t.Context(), acp.KillTerminalRequest{SessionId: "s", TerminalId: id}); err != nil {
		t.Errorf("a second KillTerminal = %v, want nil", err)
	}
	if _, err := terms.ReleaseTerminal(t.Context(), acp.ReleaseTerminalRequest{SessionId: "s", TerminalId: id}); err != nil {
		t.Errorf("ReleaseTerminal = %v", err)
	}
}

// TestTerminalEndsTree requires kill and release to end the processes the
// command started: the "parent" command's beat grandchild stops.
func TestTerminalEndsTree(t *testing.T) {
	t.Parallel()
	if !proctree.HasTree {
		t.Skip("no tree of processes to end on this platform")
	}
	for name, end := range map[string]func(*Terminals, acp.TerminalId) error{
		"kill": func(terms *Terminals, id acp.TerminalId) error {
			_, err := terms.KillTerminal(context.Background(), acp.KillTerminalRequest{SessionId: "s", TerminalId: id})
			return err
		},
		"release": func(terms *Terminals, id acp.TerminalId) error {
			_, err := terms.ReleaseTerminal(context.Background(), acp.ReleaseTerminalRequest{SessionId: "s", TerminalId: id})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			terms := newTerminals(t)
			beat := filepath.Join(t.TempDir(), "beat")
			id := create(t, terms, "parent", nil, acp.EnvVariable{Name: beatEnv, Value: beat})
			awaitReady(t, terms, id)
			if !beating(beat) {
				t.Fatal("the beat grandchild is not writing: the test proves nothing")
			}
			if err := end(terms, id); err != nil {
				t.Fatalf("%s = %v", name, err)
			}
			if beating(beat) {
				t.Errorf("the command's grandchild still runs after %s", name)
			}
		})
	}
}

// shTerminals is a Terminals whose every command is /bin/sh running script,
// with stdin, when not nil, as its standard input and fd3 as its file
// descriptor 3; it is closed when the test ends.
func shTerminals(t *testing.T, script string, stdin, fd3 *os.File) *Terminals {
	t.Helper()
	terms := &Terminals{Command: func(context.Context, acp.CreateTerminalRequest) (*exec.Cmd, error) {
		cmd := exec.Command("/bin/sh", "-c", script)
		if stdin != nil {
			cmd.Stdin = stdin
		}
		if fd3 != nil {
			cmd.ExtraFiles = []*os.File{fd3}
		}
		return cmd, nil
	}}
	t.Cleanup(func() { _ = terms.Close() })
	return terms
}

// leftover is a terminal command's script: a member of its group that
// ignores SIGTERM and holds file descriptor 3, then what the command does
// itself.
func leftover(then string) string {
	return `trap '' TERM; sleep 600 </dev/null >/dev/null 2>&1 & ` + then
}

// pipe is an os.Pipe closed when the test ends.
func pipe(t *testing.T) (r, w *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	return r, w
}

// ended reports whether every holder of the pipe's writing end has ended:
// the read returns end of file. It is read once the terminal's exit is
// recorded, after End, whose SIGKILL and wait leave no live member, so the
// end of file is already due: a read deadline of 5 s bounds it, and a
// leftover End did not end fails the test with its [X1] line, not at go test
// -timeout (0064-MADR-export-the-process-tree-and-supervisor.md, L19).
func ended(t *testing.T, r *os.File) bool {
	t.Helper()
	if err := r.SetReadDeadline(time.Now().Add(readBound)); err != nil {
		t.Fatalf("setting the read deadline: %v", err)
	}
	n, err := io.Copy(io.Discard, r)
	return n == 0 && err == nil
}

// readBound bounds a read whose end of file is already due (0064-MADR L19).
const readBound = 5 * time.Second

// TestTerminalLeftoverIgnoringTermDies requires a member of the command's
// group that ignores SIGTERM to end when the command exits of itself: End,
// at the command's exit, ends what is left of its tree
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1).
func TestTerminalLeftoverIgnoringTermDies(t *testing.T) {
	t.Parallel()
	if !proctree.HasGroups {
		t.Skip("a process group's leftover: Unix")
	}
	r, w := pipe(t)
	terms := shTerminals(t, leftover("exit 0"), nil, w)
	id := create(t, terms, "sh", nil)
	_ = w.Close()
	exit := waitExit(t, terms, id)
	if exit.ExitCode == nil || *exit.ExitCode != 0 {
		t.Errorf("[X1] WaitForTerminalExit = %+v, want exit code 0", exit)
	}
	if !ended(t, r) {
		t.Error("[X1] the command's leftover, which ignores SIGTERM, still runs after the command's exit")
	}
}

// TestKillTerminalNotBlockedByEnd requires terminal/kill to return while End
// runs at the command's exit, since End runs outside the terminal's lock: a
// recording hook holds End in its grace while KillTerminal is called
// (0064-MADR L8). It is not parallel: it sets proctree's process-wide hook.
func TestKillTerminalNotBlockedByEnd(t *testing.T) {
	if !proctree.HasGroups {
		t.Skip("a grace to hold End in: Unix")
	}
	in, inW := pipe(t)
	terms := shTerminals(t, "read x; "+leftover("exit 0"), in, nil)
	var mu sync.Mutex
	pid := 0
	held, hold := make(chan struct{}, 1), make(chan struct{})
	var once sync.Once
	t.Cleanup(proctree.SetHook(func(e proctree.Event) {
		mu.Lock()
		p := pid
		mu.Unlock()
		if p != 0 && e.Pid == p && e.Op == "grace" {
			held <- struct{}{}
			<-hold
		}
	}))
	t.Cleanup(func() { once.Do(func() { close(hold) }) })
	id := create(t, terms, "sh", nil)
	term, err := terms.get(id)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	pid = term.cmd.Process.Pid
	mu.Unlock()
	if _, err := inW.WriteString("go\n"); err != nil {
		t.Fatal(err)
	}
	<-held
	// A KillTerminal held by End fails at go test -timeout.
	if _, err := terms.KillTerminal(t.Context(), acp.KillTerminalRequest{SessionId: "s", TerminalId: id}); err != nil {
		t.Errorf("[L8] KillTerminal during End = %v, want nil: the command has exited", err)
	}
	once.Do(func() { close(hold) })
	if exit := waitExit(t, terms, id); exit.ExitCode == nil || *exit.ExitCode != 0 {
		t.Errorf("[L8] WaitForTerminalExit = %+v, want exit code 0", exit)
	}
}

// survivorTree stands for a tree with a member that survives SIGKILL: its
// End returns the command's exit status 3 with a survivor named, and its
// Reaped stays open until the test ends, when the real tree's End reaps the
// command.
type survivorTree struct {
	procTree
	reaped chan struct{}
}

func (s *survivorTree) End(time.Duration) proctree.Report {
	return proctree.Report{Status: &proctree.WaitStatus{Code: 3, Exited: true}, Survivors: []int{1 << 30}}
}

func (s *survivorTree) Reaped() <-chan struct{} { return s.reaped }

func (*survivorTree) Release() {}

// TestTerminalExitWithSurvivor requires the terminal's exit to be recorded
// when End returns, its exit code the command's own from the report, while a
// survivor of SIGKILL keeps the reap off the call and Reaped open (0064-MADR
// X1b). It is not parallel: it replaces watchTree.
func TestTerminalExitWithSurvivor(t *testing.T) {
	if !proctree.HasGroups {
		t.Skip("a survivor of SIGKILL: Unix")
	}
	old := watchTree
	t.Cleanup(func() { watchTree = old })
	var fake *survivorTree
	watchTree = func(cmd *exec.Cmd) (procTree, error) {
		tr, err := old(cmd)
		if err != nil {
			return nil, err
		}
		fake = &survivorTree{procTree: tr, reaped: make(chan struct{})}
		t.Cleanup(func() {
			tr.End(0)
			tr.Release()
			close(fake.reaped)
		})
		return fake, nil
	}
	terms := shTerminals(t, "exit 3", nil, nil)
	id := create(t, terms, "sh", nil)
	// An exit recorded only at the reap fails at go test -timeout.
	exit, err := terms.WaitForTerminalExit(t.Context(), acp.WaitForTerminalExitRequest{SessionId: "s", TerminalId: id})
	if err != nil || exit.ExitCode == nil || *exit.ExitCode != 3 || exit.Signal != nil {
		t.Errorf("[X1b] WaitForTerminalExit = %+v, %v; want the command's own exit code 3", exit, err)
	}
	select {
	case <-fake.Reaped():
		t.Error("[X1b] Reaped closed: the survivor proves nothing")
	default:
	}
}

// reportTree stands for a tree whose End gives what end makes of the real
// tree's own report: the real End runs, so the command is reaped on the call
// unless end names a survivor, and Reaped is the real tree's.
type reportTree struct {
	procTree
	end func(proctree.Report) proctree.Report
}

func (s *reportTree) End(grace time.Duration) proctree.Report { return s.end(s.procTree.End(grace)) }

// TestTerminalUnknownExit requires the terminal's exit to be unknown, with
// neither ExitCode nor Signal set, when the reap went off the call and the
// report has no status or a failed watch; and, when the reap was on the
// call, the command's own status from its ProcessState, though the report's
// Err joins a failed watch (0064-MADR L25). It is not parallel: it replaces
// watchTree.
func TestTerminalUnknownExit(t *testing.T) {
	if !proctree.HasGroups {
		t.Skip("a survivor of SIGKILL: Unix")
	}
	watchErr := errors.New("proctree: watching pid 1: the watch failed")
	code := func(c uint32) *uint32 { return &c }
	for _, c := range []struct {
		name   string
		script string
		end    func(proctree.Report) proctree.Report
		want   *uint32
	}{
		{"off the call, no status", "exit 3", func(proctree.Report) proctree.Report {
			return proctree.Report{Survivors: []int{1 << 30}}
		}, nil},
		{"off the call, a failed watch", "exit 3", func(proctree.Report) proctree.Report {
			return proctree.Report{Err: watchErr, Status: &proctree.WaitStatus{Code: 3, Exited: true}, Survivors: []int{1 << 30}}
		}, nil},
		{"on the call, a failed watch", "exit 0", func(r proctree.Report) proctree.Report {
			r.Err = errors.Join(watchErr, r.Err)
			return r
		}, code(0)},
	} {
		t.Run(c.name, func(t *testing.T) {
			old := watchTree
			t.Cleanup(func() { watchTree = old })
			watchTree = func(cmd *exec.Cmd) (procTree, error) {
				tr, err := old(cmd)
				if err != nil {
					return nil, err
				}
				return &reportTree{procTree: tr, end: c.end}, nil
			}
			terms := shTerminals(t, c.script, nil, nil)
			exit := waitExit(t, terms, create(t, terms, "sh", nil))
			switch {
			case exit.Signal != nil:
				t.Errorf("[L25] WaitForTerminalExit's Signal = %q, want none", *exit.Signal)
			case c.want == nil && exit.ExitCode != nil:
				t.Errorf("[L25] WaitForTerminalExit's ExitCode = %d, want none: the exit is unknown", *exit.ExitCode)
			case c.want != nil && (exit.ExitCode == nil || *exit.ExitCode != *c.want):
				t.Errorf("[L25] WaitForTerminalExit = %+v, want the command's own exit code %d", exit, *c.want)
			}
		})
	}
}

// beating reports whether the beat file grows within 400 ms.
func beating(path string) bool {
	size := func() int64 {
		fi, err := os.Stat(path)
		if err != nil {
			return -1
		}
		return fi.Size()
	}
	before := size()
	time.Sleep(400 * time.Millisecond)
	return size() > before
}

// TestTerminalWaitContext requires terminal/wait_for_exit to return its
// context's cause when the context ends before the command exits, leaving
// the command running.
func TestTerminalWaitContext(t *testing.T) {
	t.Parallel()
	terms := newTerminals(t)
	id := create(t, terms, "sleep", nil)
	why := errors.New("the agent cancelled")
	ctx, cancel := context.WithCancelCause(t.Context())
	time.AfterFunc(100*time.Millisecond, func() { cancel(why) })
	if _, err := terms.WaitForTerminalExit(ctx, acp.WaitForTerminalExitRequest{SessionId: "s", TerminalId: id}); !errors.Is(err, why) {
		t.Errorf("WaitForTerminalExit = %v, want its context's cause", err)
	}
	if resp, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: id}); err != nil ||
		resp.ExitStatus != nil {
		t.Errorf("TerminalOutput after the wait ended = %+v, %v; want the command still running", resp, err)
	}
}

// TestTerminalUnknownID requires every method to answer an id never created,
// and one released, with resource-not-found (-32002).
func TestTerminalUnknownID(t *testing.T) {
	t.Parallel()
	terms := newTerminals(t)
	released := create(t, terms, "write", nil)
	if _, err := terms.ReleaseTerminal(t.Context(), acp.ReleaseTerminalRequest{SessionId: "s", TerminalId: released}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, id := range []acp.TerminalId{"terminal-none", released} {
		errs := map[string]error{}
		_, errs["output"] = terms.TerminalOutput(ctx, acp.TerminalOutputRequest{TerminalId: id})
		_, errs["wait_for_exit"] = terms.WaitForTerminalExit(ctx, acp.WaitForTerminalExitRequest{TerminalId: id})
		_, errs["kill"] = terms.KillTerminal(ctx, acp.KillTerminalRequest{TerminalId: id})
		_, errs["release"] = terms.ReleaseTerminal(ctx, acp.ReleaseTerminalRequest{TerminalId: id})
		for method, err := range errs {
			if code(err) != -32002 {
				t.Errorf("terminal/%s of %s = %v, want resource-not-found (-32002)", method, id, err)
			}
		}
	}
}

// TestTerminalsClose requires Close to end every terminal's command before it
// returns, and to refuse terminal/create from then on.
func TestTerminalsClose(t *testing.T) {
	t.Parallel()
	terms := &Terminals{Command: testCommand}
	var running []*terminal
	for range 3 {
		id := create(t, terms, "sleep", nil)
		awaitReady(t, terms, id)
		term, err := terms.get(id)
		if err != nil {
			t.Fatal(err)
		}
		running = append(running, term)
	}
	if err := terms.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	for i, term := range running {
		if !term.exited() {
			t.Errorf("terminal %d's command runs after Close", i)
		}
	}
	if _, err := terms.CreateTerminal(t.Context(), acp.CreateTerminalRequest{SessionId: "s", Command: "write"}); err == nil {
		t.Error("CreateTerminal after Close = nil, want a refusal")
	}
	if err := terms.Close(); err != nil {
		t.Errorf("a second Close = %v", err)
	}
}

// TestTerminalCommandRefused requires CreateTerminal to refuse, starting
// nothing, a Command's error and a command it cannot run as a terminal's.
func TestTerminalCommandRefused(t *testing.T) {
	t.Parallel()
	why := errors.New("the policy refuses it")
	for name, build := range map[string]func(context.Context, acp.CreateTerminalRequest) (*exec.Cmd, error){
		"an error":   func(context.Context, acp.CreateTerminalRequest) (*exec.Cmd, error) { return nil, why },
		"no command": func(context.Context, acp.CreateTerminalRequest) (*exec.Cmd, error) { return nil, nil },
		"Stdout set": func(ctx context.Context, req acp.CreateTerminalRequest) (*exec.Cmd, error) {
			cmd, err := testCommand(ctx, req)
			cmd.Stdout = os.Stdout
			return cmd, err
		},
	} {
		terms := &Terminals{Command: build}
		if _, err := terms.CreateTerminal(t.Context(), acp.CreateTerminalRequest{SessionId: "s", Command: "write"}); err == nil ||
			(name == "an error" && !errors.Is(err, why)) {
			t.Errorf("%s: CreateTerminal = %v, want a refusal", name, err)
		}
		_ = terms.Close()
	}
}

// TestDirectCommand requires DirectCommand to run the request's command with
// its args, with this process's environment and then the request's env,
// whose entries win, and to refuse a cwd that is not absolute. It is not
// parallel: it sets this process's environment.
func TestDirectCommand(t *testing.T) {
	terms := &Terminals{}
	t.Cleanup(func() { _ = terms.Close() })
	t.Setenv(outEnv, "the process's")
	resp, err := terms.CreateTerminal(t.Context(), acp.CreateTerminalRequest{SessionId: "s", Command: testBinary(), Args: []string{"-test.run=^$"},
		Env: []acp.EnvVariable{{Name: childEnv, Value: "write"}, {Name: outEnv, Value: "the request's"}}})
	if err != nil {
		t.Fatal(err)
	}
	waitExit(t, terms, resp.TerminalId)
	out, err := terms.TerminalOutput(t.Context(), acp.TerminalOutputRequest{SessionId: "s", TerminalId: resp.TerminalId})
	if err != nil || out.Output != "the request's" {
		t.Errorf("TerminalOutput = %q, %v; want the request's env to win", out.Output, err)
	}
	relative := "work"
	if _, err := DirectCommand(t.Context(), acp.CreateTerminalRequest{Command: "x", Cwd: &relative}); code(err) != -32602 {
		t.Errorf("DirectCommand with a relative cwd = %v, want invalid params (-32602)", err)
	}
}

// hostClient is a client that serves the terminal methods with Terminals and
// refuses the other optional methods with Refusals, as the package doc shows.
type hostClient struct {
	Terminals
	Refusals
}

func (*hostClient) SessionUpdate(context.Context, acp.SessionNotification) error { return nil }

func (*hostClient) RequestPermission(context.Context, acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	return acp.RequestPermissionResponse{}, nil
}

// TestTerminalsOverConnection requires a client embedding Terminals and
// Refusals to serve the terminal methods over a connection, and to refuse
// another optional method with method-not-found.
func TestTerminalsOverConnection(t *testing.T) {
	t.Parallel()
	client := &hostClient{Command: testCommand}
	t.Cleanup(func() { _ = client.Close() })
	pair := acptest.Connect(t, &acptest.ScriptAgent{}, client)
	ctx := t.Context()
	if _, err := pair.Client.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{Terminal: true, Fs: acp.FileSystemCapabilities{ReadTextFile: true}}}); err != nil {
		t.Fatal(err)
	}
	created, err := pair.Agent.CreateTerminal(ctx, acp.CreateTerminalRequest{SessionId: "s", Command: "write",
		Env: []acp.EnvVariable{{Name: outEnv, Value: "over the wire"}, {Name: exitEnv, Value: "4"}}})
	if err != nil {
		t.Fatalf("terminal/create = %v", err)
	}
	exit, err := pair.Agent.WaitForTerminalExit(ctx, acp.WaitForTerminalExitRequest{SessionId: "s", TerminalId: created.TerminalId})
	if err != nil || exit.ExitCode == nil || *exit.ExitCode != 4 {
		t.Errorf("terminal/wait_for_exit = %+v, %v; want exit code 4", exit, err)
	}
	out, err := pair.Agent.TerminalOutput(ctx, acp.TerminalOutputRequest{SessionId: "s", TerminalId: created.TerminalId})
	if err != nil || out.Output != "over the wire" {
		t.Errorf("terminal/output = %+v, %v", out, err)
	}
	if _, err := pair.Agent.ReleaseTerminal(ctx, acp.ReleaseTerminalRequest{SessionId: "s", TerminalId: created.TerminalId}); err != nil {
		t.Errorf("terminal/release = %v", err)
	}
	if _, err := pair.Agent.TerminalOutput(ctx, acp.TerminalOutputRequest{SessionId: "s", TerminalId: created.TerminalId}); code(err) != -32002 {
		t.Errorf("terminal/output after release = %v, want resource-not-found (-32002)", err)
	}
	if _, err := pair.Agent.ReadTextFile(ctx, acp.ReadTextFileRequest{SessionId: "s", Path: acptest.Abs("/a.txt")}); !acp.IsMethodNotFound(err) {
		t.Errorf("fs/read_text_file = %v, want method-not-found from Refusals", err)
	}
}
