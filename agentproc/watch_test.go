package agentproc

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// leftover is a shell agent's command: a member of its group that ignores
// SIGTERM and holds file descriptor 3, the test's pipe, then what the agent
// does itself.
func leftover(then string) string {
	return `trap '' TERM; sleep 600 </dev/null >/dev/null 2>&1 & ` + then
}

// startLeftover starts /bin/sh running script as an agent, with the writing
// end of a pipe as its file descriptor 3, which the leftover the script
// starts holds; it returns the agent and the reading end, which reads end of
// file once the agent and the leftover have both ended.
func startLeftover(t *testing.T, script string, grace time.Duration) (*Process, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.ExtraFiles = []*os.File{w}
	p, err := (&Command{Cmd: cmd, Grace: grace}).Start(&testClient{})
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p, r
}

// leftoverGone reports whether every holder of the pipe's writing end has
// ended, the leftover included: the read returns end of file. It is read once
// Wait or Close has returned, after End, whose SIGKILL and wait leave no live
// member, so the end of file is already due: a read deadline of 5 s bounds
// it, and a leftover End did not end fails the test with its [X1] line, not
// at go test -timeout (0064-MADR-export-the-process-tree-and-supervisor.md,
// L19).
func leftoverGone(t *testing.T, r *os.File) bool {
	t.Helper()
	if err := r.SetReadDeadline(time.Now().Add(readBound)); err != nil {
		t.Fatalf("setting the read deadline: %v", err)
	}
	n, err := io.Copy(io.Discard, r)
	return n == 0 && err == nil
}

// readBound bounds a read whose end of file is already due (0064-MADR L19).
const readBound = 5 * time.Second

// TestAgentLeftoverIgnoringTermDies requires a member of the agent's group,
// or job, that ignores SIGTERM to end when the agent exits of itself: End,
// at the agent's exit, ends what is left of its tree
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1).
func TestAgentLeftoverIgnoringTermDies(t *testing.T) {
	t.Parallel()
	if !hasGroups {
		if !hasTree {
			t.Skip("no tree of processes to end on this platform")
		}
		// Windows: the job's end stops the beat the agent left. The agent
		// says it is ready once its beat has written, and then exits at once,
		// so the beat is not checked running here, as TestDescendantsEnded does.
		beat := filepath.Join(t.TempDir(), "beat")
		cmd := agentCmd("parent-exit")
		cmd.Env = append(cmd.Env, beatEnv+"="+beat)
		p := startCmdGrace(t, cmd, "parent-exit", &testClient{}, exitGrace)
		if fi, err := os.Stat(beat); err != nil || fi.Size() == 0 {
			t.Fatalf("the agent's beat never wrote: %v", err)
		}
		if _, err := within(t, exitGrace+slack, "Wait", p.Wait); err != nil {
			t.Errorf("[X1] Wait = %v, want nil: the agent exits of itself", err)
		}
		if beating(beat) {
			t.Error("[X1] the agent's leftover still runs after its exit")
		}
		return
	}
	p, r := startLeftover(t, leftover("exit 0"), exitGrace)
	if _, err := within(t, exitGrace+slack, "Wait", p.Wait); err != nil {
		t.Errorf("[X1] Wait = %v, want nil: the agent exits of itself", err)
	}
	if !leftoverGone(t, r) {
		t.Error("[X1] the agent's leftover, which ignores SIGTERM, still runs after the agent's exit")
	}
}

// TestCloseInputEndWithStubbornLeftover requires an agent that exits at its
// input's end, leaving a member of its group that ignores SIGTERM, to close
// with no error and no signal of Close's own, the leftover ended by End
// (0064-MADR X1).
func TestCloseInputEndWithStubbornLeftover(t *testing.T) {
	t.Parallel()
	if !hasGroups {
		t.Skip("a process group's leftover: Unix")
	}
	p, r := startLeftover(t, leftover("read x; exit 0"), exitGrace)
	_, err := within(t, exitGrace+slack, "Close", p.Close)
	if err != nil {
		t.Errorf("[X1] Close = %v, want nil: the agent exits at its input's end", err)
	}
	if !leftoverGone(t, r) {
		t.Error("[X1] the agent's leftover, which ignores SIGTERM, still runs after Close")
	}
}

// signalZero sends signal 0 to pid, which succeeds while the process exists,
// a zombie not yet reaped included; child_unix_test.go sets it, since only
// Unix has it.
var signalZero func(pid int) error

// TestAgentReapAfterGroupSignals requires the agent to be reaped only after
// the signals to its group: when each group signal is sent, the agent is not
// yet reaped, and the reap follows them (0064-MADR X1; 0087 R40). It is not
// parallel: it sets proctree's process-wide hook.
func TestAgentReapAfterGroupSignals(t *testing.T) {
	if !hasGroups {
		t.Skip("group signals: Unix")
	}
	var mu sync.Mutex
	var pid int
	var evs []proctree.Event
	reapedFirst := false
	t.Cleanup(proctree.SetHook(func(e proctree.Event) {
		mu.Lock()
		defer mu.Unlock()
		if pid == 0 || e.Pid != pid {
			return
		}
		// A leader not yet reaped, a zombie included, can be signalled.
		if e.Op == "group" && signalZero(pid) != nil {
			reapedFirst = true
		}
		evs = append(evs, e)
	}))
	cmd := exec.Command("/bin/sh", "-c", "read x; exit 0")
	p, err := (&Command{Cmd: cmd, Grace: exitGrace}).Start(&testClient{})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	pid = cmd.Process.Pid
	mu.Unlock()
	if _, err := within(t, exitGrace+slack, "Close", p.Close); err != nil {
		t.Errorf("[X1] Close = %v, want nil", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if reapedFirst {
		t.Fatalf("[X1] the agent was reaped before a signal to its group: %v", evs)
	}
	group, reap := -1, -1
	for i, e := range evs {
		switch {
		case e.Op == "group" && group < 0:
			group = i
		case e.Op == "reap":
			reap = i
		}
	}
	if group < 0 || reap < group {
		t.Fatalf("[X1] want the group signals, then the reap: %v", evs)
	}
}

// TestStderrHeldByEscapedDescendant requires a Cmd.Stderr writer that a
// process the agent started, and that left its group, still holds neither to
// keep Close waiting nor to make it escalate: WaitDelay, which Start sets to
// half the grace, closes it, and Close's error is exec.ErrWaitDelay, with no
// signal (0064-MADR X1, the WaitDelay path TestStderrHeldByDescendant no
// longer takes).
func TestStderrHeldByEscapedDescendant(t *testing.T) {
	t.Parallel()
	if !hasGroups {
		t.Skip("a descendant that leaves the process group: Unix")
	}
	beat := filepath.Join(t.TempDir(), "beat")
	p := startTapped(t, "parent-stderr-escape", []string{beatEnv + "=" + beat}, descendantGrace, nil, nil)
	t.Cleanup(func() { killPidFile(beat + ".pid") })
	_, err := within(t, descendantGrace*3+slack, "Close", p.Close)
	if !errors.Is(err, exec.ErrWaitDelay) || errors.Is(err, ErrTerminated) || errors.Is(err, ErrKilled) {
		t.Errorf("[X1] Close = %v, want exec.ErrWaitDelay, and no signal", err)
	}
}

// survivorTree stands for a tree with a member that survives SIGKILL: its
// End returns the agent's exit status 3 with a survivor named, and its Reaped
// stays open until the test ends, when the real tree's End reaps the agent.
type survivorTree struct {
	procTree
	reaped chan struct{}
}

func (s *survivorTree) End(time.Duration) proctree.Report {
	return proctree.Report{Status: &proctree.WaitStatus{Code: 3, Exited: true}, Survivors: []int{1 << 30}}
}

func (s *survivorTree) Reaped() <-chan struct{} { return s.reaped }

func (*survivorTree) Release() {}

// TestCloseReturnsWithSurvivor requires Close to return when End returns,
// with the agent's own status from the report, while a survivor of SIGKILL
// keeps the reap off the call and Reaped open; the error is not an
// *exec.ExitError (0064-MADR X1b). It is not parallel: it replaces
// watchTree.
func TestCloseReturnsWithSurvivor(t *testing.T) {
	if !hasGroups {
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
	p, err := (&Command{Cmd: exec.Command("/bin/sh", "-c", "read x; exit 3"), Grace: exitGrace}).Start(&testClient{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	err = p.Close() // a Close held for the reap fails at go test -timeout
	var ee *exec.ExitError
	if err == nil || err.Error() != "exit status 3" || errors.As(err, &ee) {
		t.Errorf("[X1b] Close = %v, want the agent's own exit status 3, not an *exec.ExitError", err)
	}
	select {
	case <-fake.Reaped():
		t.Error("[X1b] Reaped closed: the survivor proves nothing")
	default:
	}
}

// reportTree stands for a tree whose End gives report, with the reap off the
// call: Reaped stays open until the test ends, when the real tree's End reaps
// the agent.
type reportTree struct {
	procTree
	report proctree.Report
	reaped chan struct{}
}

func (s *reportTree) End(time.Duration) proctree.Report { return s.report }

func (s *reportTree) Reaped() <-chan struct{} { return s.reaped }

func (*reportTree) Release() {}

// withReportTree makes every tree Start watches a reportTree giving report,
// for the test.
func withReportTree(t *testing.T, report proctree.Report) {
	t.Helper()
	old := watchTree
	t.Cleanup(func() { watchTree = old })
	watchTree = func(cmd *exec.Cmd) (procTree, error) {
		tr, err := old(cmd)
		if err != nil {
			return nil, err
		}
		fake := &reportTree{procTree: tr, report: report, reaped: make(chan struct{})}
		t.Cleanup(func() {
			tr.End(0)
			tr.Release()
			close(fake.reaped)
		})
		return fake, nil
	}
}

// TestCloseUnknownStatusWithSurvivor requires Close to return an error, never
// success, when the tree's report has a survivor and no status: with a nil
// Err, an error saying the agent's status is unknown; with a failed watch in
// Err, that error (0064-MADR L22). It is not parallel: it replaces watchTree.
func TestCloseUnknownStatusWithSurvivor(t *testing.T) {
	if !hasGroups {
		t.Skip("a survivor of SIGKILL: Unix")
	}
	watchErr := errors.New("the watch of the agent failed")
	for _, c := range []struct {
		name   string
		report proctree.Report
	}{
		{"no status, no error", proctree.Report{Survivors: []int{1 << 30}}},
		{"a failed watch", proctree.Report{Err: watchErr, Survivors: []int{1 << 30}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			withReportTree(t, c.report)
			p, err := (&Command{Cmd: exec.Command("/bin/sh", "-c", "read x; exit 0"), Grace: exitGrace}).Start(&testClient{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = p.Close() })
			err = p.Close()
			if err == nil {
				t.Fatalf("[L22] Close = nil with a survivor and no status, want an error")
			}
			if c.report.Err != nil && !errors.Is(err, watchErr) {
				t.Errorf("[L22] Close = %v, want the watch's error", err)
			}
		})
	}
}

// TestWaitSameErrorAfterOffCallReap requires Wait, called again after a
// reap that went off the call, to return the error of its first return,
// though the agent's standard error tail has grown since (0064-MADR L24). It
// is not parallel: it replaces watchTree.
func TestWaitSameErrorAfterOffCallReap(t *testing.T) {
	if !hasGroups {
		t.Skip("a survivor of SIGKILL: Unix")
	}
	withReportTree(t, proctree.Report{Status: &proctree.WaitStatus{Code: 3, Exited: true}, Survivors: []int{1 << 30}})
	cmd := exec.Command("/bin/sh", "-c", "echo first >&2; read x; exit 3")
	p, err := (&Command{Cmd: cmd, Grace: exitGrace, StderrTail: 4096, JoinStderrTail: true}).Start(&testClient{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	first := p.Close()
	if first == nil {
		t.Fatal("[L24] Close = nil, want the agent's exit status 3")
	}
	// os/exec's copy into the tail goes on while the reap is off the call.
	if _, err := p.stderr.Write([]byte("later\n")); err != nil {
		t.Fatal(err)
	}
	if again := p.Wait(); again != first { //nolint:errorlint // the same error value is the row
		t.Errorf("[L24] the second Wait = %q, want the first's %q, the same error", again, first)
	}
}

// killPidFile kills the process whose ID the file holds, when there is one.
func killPidFile(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}
