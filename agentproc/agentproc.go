// Package agentproc starts an ACP agent as a child process, connects to it
// over the child's standard input and output, and stops it, with the
// processes it started, in bounded steps
// (0027-MADR-agent-process-helper.md). It runs an agent written in Go in this
// process too, on a goroutine joined by pipes, with the same lifecycle
// (0042-MADR-in-process-agent-runner.md, item 1).
package agentproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	acp "github.com/maccavelli/acp-go-sdk2"
)

// defaultGrace is how long each step of Close waits for the agent when
// Command.Grace is zero or less.
const defaultGrace = 5 * time.Second

// ErrTerminated is joined to Wait's error when Close sent SIGTERM to the
// agent's process group, or, for an InProcess agent, cancelled Serve's context
// with it, before the agent's exit was seen. So an agent that exits at its
// input's end just as the grace ends can be reported with ErrTerminated alone,
// as terminated with a status of 0: its exit error is nil, and Wait returns
// ErrTerminated by itself.
var ErrTerminated = errors.New("agentproc: agent terminated")

// ErrKilled is joined to Wait's error when Close or Kill killed the agent's
// process group or ended its job, or killed the agent itself where there is
// neither, or, for an InProcess agent, cancelled Serve's context with it and
// closed its pipes.
var ErrKilled = errors.New("agentproc: agent killed")

// Command is an agent to start as a child process.
//
// StderrTailLines is the cap on the lines of the agent's standard error that
// the tail keeps, as StderrTail is on its bytes. Either one above zero turns
// the tail on, and a cap of zero is no cap on that measure.
type Command struct {
	// Cmd is the agent's command. It must not have been started, and its
	// Stdin and Stdout must be nil: Start connects them to pipes it owns.
	// Its Path, Args, Env, Dir and Stderr are the caller's; a nil Stderr
	// discards the agent's log, as os/exec does.
	Cmd *exec.Cmd

	// Grace is how long each step of Close waits for the agent to exit.
	// Zero or less means 5 seconds.
	Grace time.Duration

	// ConnectionOptions configure the connection to the agent.
	ConnectionOptions []acp.ConnectionOption

	// OutputTap, when set, receives a copy of every byte the agent writes to
	// its standard output, in order, as the connection reads it and before it
	// is decoded: a line too long or not JSON included, through the end of
	// the output. A goroutine of the tap's own calls Write, so the connection
	// never waits for it, and Write's error is ignored. Should the tap fall
	// 32 MiB behind, it is detached: what it received is the stream's
	// beginning, and DroppedTapBytes counts the rest. Wait waits up to the
	// grace for the tap to write what it was given. Write must return, and
	// must not retain p (0030-MADR-record-initialize-on-arrival.md, the
	// amendment of 2026-10-21).
	OutputTap io.Writer

	// InputTap, when set, receives a copy of what the connection writes to
	// the agent's standard input, as OutputTap does of its output. A writer
	// set as both taps is called from two goroutines, and must be safe for
	// concurrent use; the two streams have no order between them.
	InputTap io.Writer

	// StderrTail and StderrTailLines, when either is positive, keep the end
	// of what the agent writes to its standard error, for Process.StderrTail:
	// at most StderrTail bytes and at most StderrTailLines lines, a cap of zero
	// being no cap. The tail starts at a line's beginning, unless its last line
	// alone is longer than the byte cap, which keeps that line's end; so the
	// byte cap bounds the memory the tail holds. Start then sets Cmd.Stderr to
	// a writer of its own, which forwards every byte to the caller's
	// Cmd.Stderr when that is set, and returns its result; os/exec copies to
	// it on a goroutine, which Cmd.WaitDelay bounds
	// (0042-MADR-in-process-agent-runner.md, item 3).
	StderrTail      int
	StderrTailLines int

	// JoinStderrTail, with a cap set, joins a *StderrError holding the tail to
	// Wait's error, when that error is not nil and the tail is not empty;
	// errors.Is and errors.As read the rest of the error as before.
	JoinStderrTail bool

	// readHook, when set with OutputTap, is called before each read of the
	// agent's output. Only this package's tests set it, to hold the
	// connection's reader back behind the agent
	// (0041-PLAN-close-the-gaps-the-consumers-wait-on.md, phase 3).
	readHook func()
}

// Process is a running agent and the connection to it. Its methods are safe
// for concurrent use.
type Process struct {
	agent agent // a child process, or an InProcess's serve function
	grace time.Duration
	conn  *acp.ClientSideConnection

	// done is closed once the agent's wait has returned, which the watcher
	// alone calls (os/exec: "Wait must not be called concurrently").
	done chan struct{}

	mu          sync.Mutex
	exited      bool  // the agent's wait has returned: no signal is sent from then on
	waitErr     error // what the agent's wait returned
	ended       error // ErrTerminated or ErrKilled, when Close ended the agent so
	exitedFirst bool  // the connection was still open when the agent's exit was seen
	returned    bool  // Wait has returned once
	result      error // Wait's error, made at its first return and returned by every later one

	// goroutines counts the watcher and the monitor, which Wait waits for.
	goroutines sync.WaitGroup

	// closeOnce runs Close's steps once, so concurrent callers share one
	// sequence of graces and send no signal twice. Each step is idempotent by
	// itself, so no test can tell its absence
	// (0027-PLAN-agent-process-helper.md, the deviation during step 2).
	closeOnce sync.Once

	// hurry is closed, once (hurryOnce), by Kill, KillContext, Abandon, and
	// the end of CloseContext's context during the steps: Close's steps then
	// wait no more, and send no SIGTERM, but kill.
	hurry     chan struct{}
	hurryOnce sync.Once

	// abandonNow is closed, once (abandonOnce), by Abandon alone, never by
	// hurryUp: an InProcess agent's Serve that has not returned once killed
	// is then abandoned at once, without the abandonment's grace. A child's
	// Process has no reader of it
	// (0067-MADR-abandon-an-in-process-agent-on-demand.md).
	abandonNow  chan struct{}
	abandonOnce sync.Once

	// connWaitBegan and connWaitEnded mark the span in which Wait waits on
	// the connection's goroutines, after the watcher has closed it: what
	// still runs in that span is the connection's handlers. Each is set once
	// and never cleared (0042-MADR-in-process-agent-runner.md, the amendment
	// of 2026-10-30, X2).
	connWaitBegan, connWaitEnded atomic.Bool

	// outTap and inTap are the taps of the agent's output and input, nil
	// when unset; their goroutines are not in goroutines, and Wait drains
	// them once, up to the grace (drainOnce).
	outTap, inTap *tap
	drainOnce     sync.Once

	// waitOnce starts, once, the goroutine WaitContext, CloseContext and
	// KillContext wait through, which runs Wait and then closes waited.
	waitOnce sync.Once
	waited   chan struct{}

	// stderr keeps the end of a Command's agent's standard error, nil unless
	// a cap is set; joinStderr is Command.JoinStderrTail.
	stderr     *tailWriter
	joinStderr bool
}

// Start starts the agent and connects client to it over the agent's
// standard input and output. On Unix the agent runs in a process group of
// its own, and on Windows in a job object, so that stopping it stops the
// processes it started.
//
// Should this process die without Close, the agent's input ends, which ends
// an agent that exits at its input's end. Beyond that, on Windows the job
// ends the agent and every process it started; on Linux and FreeBSD the
// kernel sends the agent the SIGKILL that Start sets as its Pdeathsig, unless
// the caller set one, and a process it started ends only at its input's end;
// elsewhere nothing more ends them. On Windows, a process the agent's tree
// starts with CREATE_BREAKAWAY_FROM_JOB is outside the job, as one that
// starts a session of its own is outside the process group on Unix: what
// ends the job or the group does not end it, and it is the agent's to end.
// Start starts the agent from a goroutine
// locked to its OS thread until the agent has exited, since Linux sends a
// Pdeathsig when the thread that started the child ends
// (0029-MADR-unix-client-death-pdeathsig.md), and a Pdeathsig has nothing
// left to act on once the agent has exited
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1b). When
// Cmd.WaitDelay is zero, Start sets it to half the grace, so that an agent
// that exits within it is seen to exit even while a process it started
// holds a Stderr writer that is not a file. Start refuses, starting
// nothing, a nil Cmd or client, a Cmd already started, or one whose Stdin or
// Stdout is set.
//
// The process and the connection are tied. When the agent exits, what is
// left of its process group is sent SIGTERM and SIGCONT and then, at once,
// SIGKILL, or its job is ended, before the agent is reaped
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1), and the
// connection is closed once it has read to the end of the agent's output, or
// after the grace. A process of the agent's that survives SIGKILL holds
// neither Wait nor Close: they return with the agent's own status, and the
// agent is reaped once that process is gone (X1b). When the connection ends
// first, the agent is stopped as Close stops it.
func (c *Command) Start(client acp.Client) (*Process, error) {
	cmd := c.Cmd
	switch {
	case cmd == nil:
		return nil, errors.New("agentproc: Command.Cmd is nil")
	case client == nil:
		return nil, errors.New("agentproc: the client is nil")
	case cmd.Process != nil:
		return nil, errors.New("agentproc: Command.Cmd has already been started")
	case cmd.Stdin != nil:
		return nil, errors.New("agentproc: Command.Cmd.Stdin is set; Start connects it")
	case cmd.Stdout != nil:
		return nil, errors.New("agentproc: Command.Cmd.Stdout is set; Start connects it")
	}
	if err := prepare(cmd); err != nil {
		return nil, err
	}
	grace := c.Grace
	if grace <= 0 {
		grace = defaultGrace
	}
	// Pipes the helper owns, not StdoutPipe: Wait closes a StdoutPipe once
	// the agent exits, which can lose the agent's last output
	// (0027-MADR-agent-process-helper.md, P1, P2).
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("agentproc: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("agentproc: %w", err), inR.Close(), inW.Close())
	}
	cmd.Stdin, cmd.Stdout = inR, outW
	var stderr *tailWriter
	if c.StderrTail > 0 || c.StderrTailLines > 0 {
		stderr = &tailWriter{next: cmd.Stderr, bytes: c.StderrTail, lines: c.StderrTailLines}
		cmd.Stderr = stderr
	}
	// Half the grace: an agent seen to exit only after WaitDelay is seen
	// within Close's first step, not reported as killed
	// (0027-PLAN-agent-process-helper.md, the deviation during step 4).
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = grace / 2
	}
	ch := &childAgent{cmd: cmd}
	p := &Process{agent: ch, grace: grace, done: make(chan struct{}), hurry: make(chan struct{}),
		abandonNow: make(chan struct{}), stderr: stderr, joinStderr: c.JoinStderrTail}
	started, proceed := make(chan error, 1), make(chan bool, 1)
	p.goroutines.Go(func() { p.run(ch, started, proceed) })
	if err := <-started; err != nil {
		p.goroutines.Wait()
		return nil, errors.Join(fmt.Errorf("agentproc: starting the agent: %w", err), inR.Close(), inW.Close(),
			outR.Close(), outW.Close())
	}
	// The agent holds its own ends now; with the parent's closed, its output
	// ends when it and the processes it started have closed theirs.
	if err := errors.Join(inR.Close(), outW.Close()); err != nil {
		return nil, p.giveUp(proceed, err, inW, outR)
	}
	t, err := watchTree(cmd)
	if err != nil {
		return nil, p.giveUp(proceed, err, inW, outR)
	}
	// Set before proceed, which run receives before it watches.
	ch.stdin = &sharedClose{File: inW}
	ch.tree = t
	in, out, inTap, outTap := streams(ch.stdin, outR, c.InputTap, c.OutputTap, c.readHook)
	p.inTap, p.outTap = inTap, outTap
	p.conn = acp.NewClientSideConnection(client, in, out, c.ConnectionOptions...)
	proceed <- true
	p.goroutines.Go(p.monitor)
	return p, nil
}

// run starts the agent and then watches it, on one goroutine locked to its
// OS thread until the agent has exited: on Linux the kernel sends a
// Pdeathsig when the thread that started the child ends, which can be long
// before the process ends (0029-MADR-unix-client-death-pdeathsig.md, D12 to
// D14), and once the agent has exited a Pdeathsig has nothing left to act
// on, so the thread is not held for the reap, which a process that survives
// SIGKILL can put off (0064-MADR-export-the-process-tree-and-supervisor.md,
// X1b). It reports Cmd.Start's error on started; then, as proceed says, it
// watches the agent, or kills it and reaps it.
func (p *Process) run(ch *childAgent, started chan<- error, proceed <-chan bool) {
	runtime.LockOSThread()
	// Unlocked once the agent has exited, by watch, or here when run returns
	// first. An earlier unlock would leave the thread free while run waits for
	// Start's word, which no test can catch
	// (0029-PLAN-unix-client-death-pdeathsig.md, the deviation during step 2).
	locked := true
	unlock := func() {
		if locked {
			locked = false
			runtime.UnlockOSThread()
		}
	}
	defer unlock()
	if err := ch.cmd.Start(); err != nil {
		started <- err
		return
	}
	started <- nil
	if !<-proceed {
		_ = ch.cmd.Process.Kill() //nolint:errcheck // the agent may have exited; Wait reaps it either way.
		_ = ch.cmd.Wait()         //nolint:errcheck // its exit is not why Start failed.
		return
	}
	p.watch(unlock)
}

// giveUp has run kill and reap an agent Start has started but cannot
// connect, waits for it, closes the parent's ends of its pipes, and returns
// why.
func (p *Process) giveUp(proceed chan<- bool, why error, files ...*os.File) error {
	proceed <- false
	p.goroutines.Wait()
	errs := []error{fmt.Errorf("agentproc: %w", why)}
	for _, f := range files {
		errs = append(errs, f.Close())
	}
	return errors.Join(errs...)
}

// sharedClose is the agent's input, which both the connection's Close and
// Close's first step close, at times at once when the connection's end
// stops the agent: it is closed once, and every caller gets that result.
type sharedClose struct {
	*os.File
	once sync.Once
	err  error
}

// Close closes the file the first time, and returns that result each time.
func (f *sharedClose) Close() error {
	f.once.Do(func() { f.err = f.File.Close() })
	return f.err
}

// agent is what a Process runs and stops, through the steps of Close and the
// watcher: a child process, or a serve function run in this process
// (0042-MADR-in-process-agent-runner.md, item 1, A2).
type agent interface {
	closeInput() error       // Close's first step: end the agent's input
	terminate() error        // its second: ask the agent to stop
	kill() error             // its third: stop the agent
	exited() <-chan struct{} // closed once the agent has ended, before reap
	reap() (err error)       // end what is left of the agent, and return its error; the watcher alone calls it, once, after exited
}

// childAgent is a Command's agent: the child process, its input, and its
// process group or job.
type childAgent struct {
	cmd   *exec.Cmd
	stdin *sharedClose // the write end of the agent's standard input
	tree  procTree     // the agent's process group or job, per platform
}

func (c *childAgent) closeInput() error       { return c.stdin.Close() }
func (c *childAgent) terminate() error        { return c.tree.Terminate() }
func (c *childAgent) kill() error             { return c.tree.Kill() }
func (c *childAgent) exited() <-chan struct{} { return c.tree.Exit() }

// reap ends what is left of the agent's process group or job, with no grace,
// since Close's own steps gave the agent its grace, and reaps the agent after
// the last group signal (0064-MADR-export-the-process-tree-and-supervisor.md,
// X1); with a process that survives SIGKILL, the reap goes on off the call
// and the error is the agent's own status (X1b).
func (c *childAgent) reap() error {
	r := c.tree.End(0)
	c.tree.Release()
	return reportError(r)
}

// watch owns the agent's end, on run's locked thread for a child, which
// unlock releases once the agent has exited. When the agent has exited, watch
// marks it so, so that Close's steps send nothing from then on, ends what is
// left of the agent, the child's process group or job, since a launcher's
// descendants outlive it (0027-MADR-agent-process-helper.md, P8), reaps it,
// records the result, and closes done; then it gives the connection up to
// the grace to read to the end of the agent's output, or until Kill, and
// closes it. It alone closes the connection once the agent has run, whether
// or not Close was called
// (0041-MADR-close-the-gaps-the-consumers-wait-on.md, item 1).
func (p *Process) watch(unlock func()) {
	<-p.agent.exited()
	unlock()
	p.mu.Lock()
	// Seen before the tree's end, which can end what a process the agent
	// started holds of its output.
	select {
	case <-p.conn.Done():
	default:
		p.exitedFirst = true
	}
	p.exited = true
	p.mu.Unlock()
	err := p.agent.reap()
	p.mu.Lock()
	p.waitErr = err
	p.mu.Unlock()
	close(p.done)
	t := time.NewTimer(p.grace)
	defer t.Stop()
	select {
	case <-p.conn.Done():
	case <-p.hurry:
	case <-t.C:
	}
	_ = p.conn.Close() //nolint:errcheck // Close of a connection reports nothing Wait does not.
}

// monitor stops the agent when the connection ends while the agent runs: an
// agent without its connection cannot be reached.
func (p *Process) monitor() {
	select {
	case <-p.done:
	case <-p.conn.Done():
		p.closeOnce.Do(p.stop)
	}
}

// Conn returns the connection to the agent.
func (p *Process) Conn() *acp.ClientSideConnection { return p.conn }

// Done returns a channel that is closed once the agent process has exited
// and what was left of its process group or job has been killed; for an
// InProcess agent, once Serve has returned, or been abandoned.
func (p *Process) Done() <-chan struct{} { return p.done }

// Wait blocks until the agent process has exited and the connection's
// goroutines have returned, and the taps have written what they were given,
// or the grace has passed, and then returns the agent's error, the same each
// time: nil for an exit of status 0 of its own, otherwise the error
// exec.Cmd.Wait returned, joined with ErrTerminated or ErrKilled when Close
// or Kill ended the agent so. For an InProcess agent, the agent's error is
// Serve's, or ErrAbandoned, joined the same way. An agent's error that
// already wraps that sentinel, as a Serve that returns its context's cause
// does, is returned as it is, so the sentinel is said once. Under
// Command.JoinStderrTail, a non-nil error also has a *StderrError holding the
// tail joined. It does not stop the agent.
//
// Wait waits for the connection's goroutines without bound, as
// acp.Connection.Wait does: a client handler that ignores its context holds
// it, and Close and Kill, until the handler returns. CloseContext and
// KillContext bound that wait.
func (p *Process) Wait() error {
	<-p.done
	p.goroutines.Wait()
	p.connWaitBegan.Store(true)
	_ = p.conn.Wait() //nolint:errcheck // the connection's end is not the agent's; Conn().Err() reports it.
	p.connWaitEnded.Store(true)
	p.drainOnce.Do(p.drainTaps)
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.returned { // L24: made once, at the first return, and the same error after
		p.result = p.agentError()
		p.returned = true
	}
	return p.result
}

// waitError is Wait's error: the one it returned, once it has returned, and
// otherwise the error it would make now
// (0064-MADR-export-the-process-tree-and-supervisor.md, L24). The caller
// holds mu.
func (p *Process) waitError() error {
	if p.returned {
		return p.result
	}
	return p.agentError()
}

// agentError is the error Wait returns, made from what the watcher recorded
// once done is closed, with the stderr tail as it then is. The caller holds
// mu.
func (p *Process) agentError() error {
	var err error
	switch {
	case p.ended == nil:
		err = p.waitErr
	case p.waitErr == nil:
		err = p.ended
	case errors.Is(p.waitErr, p.ended):
		// The agent's own error says it already: a Serve that returns its
		// context's cause, as acp.ServeAgent does
		// (0042-MADR-in-process-agent-runner.md, the amendment of 2026-10-30,
		// X3).
		err = p.waitErr
	default:
		err = fmt.Errorf("%w: %w", p.ended, p.waitErr)
	}
	// The tail is final once the agent's tree is reaped, when Cmd.Wait has
	// returned, and with it os/exec's copy to the tail's writer: at done,
	// unless a process of the agent's survived SIGKILL, when the reap and that
	// copy go on after done (0064-MADR X1b, L17). Wait keeps the error it made
	// first (L24).
	if err != nil && p.joinStderr && p.stderr != nil {
		if tail := p.stderr.tail(); tail != "" {
			err = errors.Join(err, &StderrError{Tail: tail})
		}
	}
	return err
}

// StderrTail returns the end of the agent's standard error that
// Command.StderrTail and StderrTailLines kept, final once the agent's tree is
// reaped: by Wait's return, unless a process of the agent's survived SIGKILL,
// when the reap, and os/exec's last copy into the tail, go on after Wait
// returns (0064-MADR-export-the-process-tree-and-supervisor.md, X1b, L17). It
// is empty when neither cap is set, and for an InProcess agent, which has no
// standard error (0042-MADR-in-process-agent-runner.md, item 3).
func (p *Process) StderrTail() string {
	if p.stderr == nil {
		return ""
	}
	return p.stderr.tail()
}

// WaitContext is Wait bounded by ctx: it returns Wait's error once Wait
// would, or context.Cause(ctx) when ctx ends first, leaving the agent as it
// was; it does not stop the agent. The first call, of WaitContext,
// CloseContext or KillContext, starts one goroutine, which runs Wait and ends
// when Wait returns; every later call shares it, so a caller may wait again
// (0041-MADR-close-the-gaps-the-consumers-wait-on.md, item 6).
func (p *Process) WaitContext(ctx context.Context) error {
	if p.endedFirst(ctx) {
		return context.Cause(ctx)
	}
	return p.Wait()
}

// endedFirst waits until Wait has returned or ctx has ended, and reports
// whether ctx ended first; when both have, Wait's return wins.
func (p *Process) endedFirst(ctx context.Context) bool {
	done := p.waitDone()
	select {
	case <-done:
		return false
	case <-ctx.Done():
		select {
		case <-done:
			return false
		default:
			return true
		}
	}
}

// waitDone returns a channel closed once Wait has returned, starting, the
// first time, the goroutine that runs it.
func (p *Process) waitDone() <-chan struct{} {
	p.waitOnce.Do(func() {
		p.waited = make(chan struct{})
		go func() {
			_ = p.Wait() //nolint:errcheck // its callers call Wait again, which then returns at once.
			close(p.waited)
		}()
	})
	return p.waited
}

// ExitedFirst reports whether the agent's exit was seen while the connection
// was still open: the agent exited, of itself or stopped by Close or Kill,
// before the connection ended. It is false when the connection ended first,
// as when the agent closed its output, or the client the connection, while
// the agent ran; then the agent was stopped as Close stops it, and its exit
// status says how it took that. An agent's output ends as it exits, unless a
// process it started holds it, so the two ends can come together, and either
// can be seen first. For an InProcess agent, the exit is Serve's return.
// ExitedFirst is false until Wait has returned, and final from then on
// (0041-MADR-close-the-gaps-the-consumers-wait-on.md, item 7).
func (p *Process) ExitedFirst() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.returned && p.exitedFirst
}

// drainTaps ends the taps' streams and waits, from one timer of the grace,
// for each tap to write what it was given; a tap still writing when the grace
// has passed is abandoned, and what it has not written is counted as dropped
// (0030-MADR-record-initialize-on-arrival.md, the amendment of 2026-10-21,
// question 11).
func (p *Process) drainTaps() {
	t := time.NewTimer(p.grace)
	defer t.Stop()
	expired := false
	for _, tp := range []*tap{p.outTap, p.inTap} {
		if tp == nil {
			continue
		}
		tp.end()
		if !expired {
			select {
			case <-tp.done:
				continue
			case <-t.C:
				expired = true
			}
		}
		tp.abandon()
	}
}

// DroppedTapBytes reports how many bytes of the agent's output and of its
// input OutputTap and InputTap did not receive: zero for a complete copy, or
// a tap unset. It is final once Wait has returned. A tap that falls 32 MiB
// behind, or is still writing when Wait's grace has passed, receives the
// stream's beginning, and the rest is counted here.
func (p *Process) DroppedTapBytes() (output, input uint64) {
	if p.outTap != nil {
		output = p.outTap.droppedBytes()
	}
	if p.inTap != nil {
		input = p.inTap.droppedBytes()
	}
	return output, input
}

// Close stops the agent and returns Wait's error. It closes the agent's
// standard input and waits up to the grace for the agent to exit. On Unix it
// then sends SIGTERM to the agent's process group and waits up to the grace
// again. It then kills the group, or on Windows ends the job, or kills the
// agent where there is neither. Once the agent has exited, the connection
// reads to the end of the agent's output, up to the grace from the exit, and
// is closed. A second call returns the same error. Kill cuts a Close in
// progress short. For an InProcess agent, the steps are InProcess's. Like
// Wait, Close waits without bound for a client handler that ignores its
// context; CloseContext bounds it.
func (p *Process) Close() error {
	p.closeOnce.Do(p.stop)
	return p.Wait()
}

// CloseContext is Close bounded by ctx. It runs Close's steps and returns
// Wait's error once Wait would return. Should ctx end during the steps, the
// steps left run as Kill's do: no more waiting, no SIGTERM, the kill. Should
// it end before Wait would return, CloseContext returns context.Cause(ctx),
// joined with acp.ErrHandlersRunning when the connection's handlers are what
// still runs, and with the agent's error, final once the agent has ended, as
// Wait gives it. The agent has ended by then, and Done is closed; what still
// runs is left to finish, and Wait, or WaitContext, returns the whole error
// once it has. CloseContext returns at most the kill's own bound, a grace,
// after ctx ends. When ctx ends, a Close in progress elsewhere is cut short
// too, as Kill cuts it (0042-MADR-in-process-agent-runner.md, the amendment
// of 2026-10-30, X1).
func (p *Process) CloseContext(ctx context.Context) error {
	// For the steps alone: a context that ends once they are done changes
	// nothing in the process.
	stop := context.AfterFunc(ctx, p.hurryUp)
	p.closeOnce.Do(p.stop)
	stop()
	return p.waitBounded(ctx)
}

// Kill stops the agent at once and returns Wait's error. It runs Close's
// steps without their waits: it closes the agent's standard input, kills the
// agent's process group, or on Windows ends its job, or kills the agent where
// there is neither, so that the processes the agent started end with it, and
// closes the connection; Wait's error then has ErrKilled joined. An agent that
// has already exited is sent nothing. A Close in progress stops waiting and
// kills, and Close and Kill, called during or after it, return the same error
// (0030-MADR-record-initialize-on-arrival.md, the amendment of 2026-10-21,
// question 7). For an InProcess agent, Kill waits up to the grace for Serve
// to return before it abandons it; only Abandon cuts that wait short. Like
// Wait, Kill waits without bound for a client handler that ignores its
// context; KillContext bounds it.
func (p *Process) Kill() error {
	p.hurryUp()
	p.closeOnce.Do(p.stop)
	return p.Wait()
}

// KillContext is Kill bounded by ctx, as CloseContext is Close: Kill's steps,
// then Wait's error, or, should ctx end first, context.Cause(ctx) joined as
// CloseContext's is.
func (p *Process) KillContext(ctx context.Context) error {
	p.hurryUp()
	p.closeOnce.Do(p.stop)
	return p.waitBounded(ctx)
}

// Abandon gives up waiting on the agent. Close's and Kill's steps, in
// progress or to come, wait no more, send no SIGTERM, and kill, as under
// Kill, and the connection is closed at the agent's exit at once. For an
// InProcess agent it also ends the abandonment's grace: a Serve that has not
// returned once killed is abandoned at once, and Wait's error has ErrKilled
// and ErrAbandoned joined, while a Serve that has already returned keeps its
// own error. Abandon is the one way to cut that grace short.
//
// Abandon starts no stop and returns nothing: Close, Kill, CloseContext or
// KillContext stop the agent, and Wait returns its error, as before. The
// hurry outlives the call, so a later end of the connection, which stops the
// agent as Close does, kills at once. An agent that returns or exits of
// itself after Abandon, with no stop, reports its own error. For a child
// agent, Abandon is Kill's hurry alone: no grace is waited, no SIGTERM is
// sent, and Wait's error has ErrKilled joined, never ErrAbandoned. Abandon
// after the agent has ended changes nothing. It is not the give-up Start
// makes of a child it cannot connect
// (0067-MADR-abandon-an-in-process-agent-on-demand.md).
func (p *Process) Abandon() {
	p.abandonOnce.Do(func() { close(p.abandonNow) })
	p.hurryUp()
}

// hurryUp makes Close's steps, in progress or to come, wait no more and send
// no SIGTERM, but kill, and the watcher close the connection at once.
func (p *Process) hurryUp() { p.hurryOnce.Do(func() { close(p.hurry) }) }

// waitBounded is the wait CloseContext and KillContext end with, once the
// steps have run and Done is closed: Wait's error, or, should ctx end first,
// its cause joined with acp.ErrHandlersRunning while Wait waits on the
// connection's goroutines, and with the agent's error. A context that ends
// before that wait, while the connection reads to the end of the agent's
// output, or after it, while the taps drain, joins no sentinel: each of those
// is bounded by the grace already.
func (p *Process) waitBounded(ctx context.Context) error {
	if !p.endedFirst(ctx) {
		return p.Wait()
	}
	errs := []error{context.Cause(ctx)}
	// Began, then ended: each is set once and never cleared, so the wait had
	// begun, and had not ended, when ended was read.
	if p.connWaitBegan.Load() && !p.connWaitEnded.Load() {
		errs = append(errs, acp.ErrHandlersRunning)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return errors.Join(append(errs, p.waitError())...)
}

// stop runs Close's steps once.
func (p *Process) stop() {
	// The agent's input only: the connection keeps reading what the agent
	// writes before it exits (0027-MADR-agent-process-helper.md, A6).
	_ = p.agent.closeInput() //nolint:errcheck // a failed close leaves the agent to the next steps.
	switch {
	case p.exitedWithin(p.grace):
	case !p.hurried() && p.signal(p.agent.terminate, ErrTerminated) && p.exitedWithin(p.grace):
	default:
		p.signal(p.agent.kill, ErrKilled)
		<-p.done // WaitDelay bounds it once the agent has exited
	}
	// The watcher closes the connection: once it has read to the end of the
	// agent's output, up to the grace from the agent's exit, or at once after
	// Kill. Closing it here would lose what the agent wrote last and the
	// connection had not yet read
	// (0041-PLAN-close-the-gaps-the-consumers-wait-on.md, phase 2).
}

// exitedWithin reports whether the agent has exited within d, and false at
// once when Kill hurries Close's steps. It reads the agent's exit, not done,
// which closes only once the agent is reaped
// (0064-MADR-export-the-process-tree-and-supervisor.md, X1).
func (p *Process) exitedWithin(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-p.agent.exited():
		return true
	case <-p.hurry:
		return false
	case <-t.C:
		return false
	}
}

// hurried reports whether Kill has been called.
func (p *Process) hurried() bool {
	select {
	case <-p.hurry:
		return true
	default:
		return false
	}
}

// signal sends what send sends, unless the agent has exited, and records
// why the agent ended. It reports whether it sent anything.
func (p *Process) signal(send func() error, why error) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exited {
		return false
	}
	if err := send(); err != nil {
		return false
	}
	p.ended = why
	return true
}
