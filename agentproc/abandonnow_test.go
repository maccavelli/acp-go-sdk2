package agentproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"sync"
	"testing"
	"time"

	acp "github.com/maccavelli/acp-go-sdk2"
)

// The tests of Process.Abandon (0067-MADR-abandon-an-in-process-agent-on-demand.md,
// the state table; 0067-PLAN, the row-to-test map). They wait on no clock:
// each calls the method under test directly, waits for its Serve's own
// events on channels, and sets Grace to an hour wherever a broken seam must
// hang rather than pass late, so that go test's -timeout names it.

// abandonGrace is the grace of every test here whose row is not about the
// grace's value: long enough that a wait the seam should cut short hangs.
const abandonGrace = time.Hour

// hold keeps a test's Serve from returning, ignoring its input, its context
// and its pipes, until free is called, which the test's cleanup does.
type hold struct {
	release  chan struct{}
	returned chan struct{} // closed as the Serve that waited on the hold returns
	free     func()
}

func newHold() *hold {
	h := &hold{release: make(chan struct{}), returned: make(chan struct{})}
	h.free = sync.OnceFunc(func() { close(h.release) })
	return h
}

// stuck is a Serve that ignores every step until the hold is freed.
func (h *hold) stuck(context.Context, io.Reader, io.Writer) error {
	defer close(h.returned)
	<-h.release
	return nil
}

// startAbandonable starts serve in process under grace, as given, with a
// connection that logs nothing, and closes it when the test ends. When h is
// not nil, its free is registered after that Close, so it runs first, as
// TestInProcessAbandon orders its cleanups.
func startAbandonable(t *testing.T, grace time.Duration, h *hold, serve func(context.Context, io.Reader, io.Writer) error) *Process {
	t.Helper()
	p, err := (&InProcess{Grace: grace, Serve: serve,
		ConnectionOptions: []acp.ConnectionOption{acp.WithLogger(slog.New(slog.DiscardHandler))}}).Start(&testClient{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if h != nil {
		t.Cleanup(h.free)
	}
	return p
}

// wantAbandoned fails the test unless err has ErrKilled and ErrAbandoned and
// Done is closed.
func wantAbandoned(t *testing.T, p *Process, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrKilled) || !errors.Is(err, ErrAbandoned) {
		t.Errorf("%s = %v, want ErrKilled and ErrAbandoned", what, err)
	}
	if !isClosed(p.Done()) {
		t.Errorf("Done is open after %s returned an abandonment", what)
	}
}

// TestAbandonEndsTheGrace requires Close, after Abandon, of a Serve that
// ignores its input, its context and its pipes, to return at once with
// ErrKilled and ErrAbandoned, its Done closed, under any grace (A2, A8).
func TestAbandonEndsTheGrace(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		grace time.Duration
	}{
		{"an hour", abandonGrace},
		{"the maximum", time.Duration(math.MaxInt64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHold()
			p := startAbandonable(t, tc.grace, h, h.stuck)
			p.Abandon()
			wantAbandoned(t, p, "Close", p.Close())
			h.free()
			<-h.returned
		})
	}
}

// TestAbandonDuringClose requires Abandon, while Close waits in its first
// step, to end that wait, the kill to follow at once, and the abandonment to
// be recorded at once (A3). Serve closes a channel once it has seen its input
// end, and only then does the test call Abandon. The second step's wait is
// the same exitedWithin, cut short by the same hurry; it is reached only
// after a grace of real time, so no test here waits for it (the ruling of
// 2026-12-27 on Phase 1, pass 1).
func TestAbandonDuringClose(t *testing.T) {
	t.Parallel()
	t.Run("step1", func(t *testing.T) {
		t.Parallel()
		h := newHold()
		sawEOF := make(chan struct{})
		p := startAbandonable(t, abandonGrace, h, func(ctx context.Context, in io.Reader, out io.Writer) error {
			_, _ = io.Copy(io.Discard, in)
			close(sawEOF)
			return h.stuck(ctx, in, out)
		})
		closed := make(chan error, 1)
		go func() { closed <- p.Close() }()
		<-sawEOF
		p.Abandon()
		wantAbandoned(t, p, "Close", <-closed)
	})
}

// TestAbandonDuringKill requires Abandon, while Kill waits in the
// abandonment's grace, to end it: Kill returns with ErrKilled and
// ErrAbandoned (A4).
func TestAbandonDuringKill(t *testing.T) {
	t.Parallel()
	h := newHold()
	sawKill := make(chan struct{})
	var cause error
	p := startAbandonable(t, abandonGrace, h, func(ctx context.Context, in io.Reader, out io.Writer) error {
		<-ctx.Done()
		cause = context.Cause(ctx)
		close(sawKill)
		return h.stuck(ctx, in, out)
	})
	killed := make(chan error, 1)
	go func() { killed <- p.Kill() }()
	<-sawKill
	if !errors.Is(cause, ErrKilled) {
		t.Errorf("Serve's context ended with %v before Abandon, want ErrKilled", cause)
	}
	p.Abandon()
	wantAbandoned(t, p, "Kill", <-killed)
}

// TestAbandonAfterTheEnd requires Abandon after the agent has ended, Serve
// returned and Wait returned, to change nothing: Wait, and Close, return
// Serve's own error, as before (A5).
func TestAbandonAfterTheEnd(t *testing.T) {
	t.Parallel()
	p := startAbandonable(t, abandonGrace, nil, func(context.Context, io.Reader, io.Writer) error { return errServe })
	before := p.Wait()
	if !errors.Is(before, errServe) {
		t.Fatalf("Wait = %v before Abandon, want Serve's own error", before)
	}
	p.Abandon()
	for _, stop := range []struct {
		name string
		f    func() error
	}{{"Close", p.Close}, {"Wait", p.Wait}} {
		err := stop.f()
		if err != before || !errors.Is(err, errServe) || errors.Is(err, ErrAbandoned) || errors.Is(err, ErrKilled) { //nolint:errorlint // the same error value is the row
			t.Errorf("%s after Abandon = %v, want Serve's own error, %v, as Wait returned before", stop.name, err, before)
		}
	}
}

// TestAbandonRacingServeReturn requires, when Serve returns as Abandon lands
// after the kill, Kill's error to hold ErrKilled and exactly one of Serve's
// error and ErrAbandoned, whichever the race gives (A6). In the even rounds,
// Kill and Abandon race a Serve that returns on its first failed read; in the
// odd rounds, that Serve holds its return until Done, so the abandonment must
// decide, and a seam that ignores Abandon hangs: a race alone cannot tell it
// from the contract, since Serve's error is one of the two answers.
func TestAbandonRacingServeReturn(t *testing.T) {
	t.Parallel()
	for i := range 50 {
		held := i%2 == 1
		t.Run(fmt.Sprintf("round %d", i), func(t *testing.T) {
			procs := make(chan *Process, 1)
			p := startAbandonable(t, abandonGrace, nil, func(ctx context.Context, in io.Reader, out io.Writer) error {
				err := readUntilFailure(ctx, in, out)
				if held {
					<-(<-procs).Done()
				}
				return err
			})
			procs <- p
			killed := make(chan error, 1)
			go func() { killed <- p.Kill() }()
			p.Abandon()
			err := <-killed
			served, abandoned := errors.Is(err, io.ErrClosedPipe), errors.Is(err, ErrAbandoned)
			switch {
			case !errors.Is(err, ErrKilled) || served == abandoned:
				t.Errorf("Kill = %v, want ErrKilled and exactly one of Serve's io.ErrClosedPipe and ErrAbandoned", err)
			case held && !abandoned:
				t.Errorf("Kill = %v, want ErrAbandoned: Serve returns only after Done", err)
			}
		})
	}
}

// TestAbandonGraceDefault requires a zero or negative Grace to resolve to the
// 5 s default, as before, and Abandon to end it as any other grace (A7).
func TestAbandonGraceDefault(t *testing.T) {
	t.Parallel()
	for _, grace := range []time.Duration{0, -1} {
		t.Run(fmt.Sprint(grace), func(t *testing.T) {
			t.Parallel()
			h := newHold()
			p := startAbandonable(t, grace, h, h.stuck)
			if got := p.agent.(*inProcessAgent).grace; p.grace != defaultGrace || got != defaultGrace {
				t.Errorf("Grace %v resolved to %v (the agent's %v), want the default, %v", grace, p.grace, got, defaultGrace)
			}
			p.Abandon()
			wantAbandoned(t, p, "Close", p.Close())
		})
	}
}

// TestCloseContextKeepsTheAbandonmentGrace requires Kill, and CloseContext
// with a context already cancelled, with no Abandon, to keep the
// abandonment's grace: a Serve that returns once its pipes close reports its
// own error, not ErrAbandoned, and the hurry has not closed abandonNow, which
// a receive that does not block reads at once after the call (A9).
func TestCloseContextKeepsTheAbandonmentGrace(t *testing.T) {
	t.Parallel()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		stop func(*Process) error
	}{
		{"Kill", (*Process).Kill},
		{"CloseContext", func(p *Process) error { return p.CloseContext(cancelled) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := startAbandonable(t, abandonGrace, nil, readUntilFailure)
			err := tc.stop(p)
			if isClosed(p.abandonNow) {
				t.Errorf("abandonNow is closed after %s with no Abandon: the hurry must not end the abandonment's grace", tc.name)
			}
			if !errors.Is(err, ErrKilled) || !errors.Is(err, io.ErrClosedPipe) || errors.Is(err, ErrAbandoned) {
				t.Errorf("%s = %v, want ErrKilled joined to Serve's io.ErrClosedPipe, and not ErrAbandoned", tc.name, err)
			}
		})
	}
}

// TestAbandonWithCloseContext requires CloseContext with a context already
// cancelled, after Abandon, to return at once with context.Canceled,
// ErrKilled and ErrAbandoned (A10). A client handler that ignores its context
// holds Wait, so the context's end is seen before Wait's return, every run.
func TestAbandonWithCloseContext(t *testing.T) {
	t.Parallel()
	c := newHungClient()
	h := newHold()
	p := hungInProcess(abandonGrace, func(ctx context.Context, agent acp.Agent, in io.Reader, out io.Writer) error {
		served := make(chan struct{})
		go func() {
			defer close(served)
			_ = acp.ServeAgent(ctx, agent, in, out)
		}()
		err := h.stuck(ctx, in, out)
		<-served
		return err
	})(t, c)
	releaseClient := sync.OnceFunc(func() { close(c.release) })
	t.Cleanup(releaseClient)
	t.Cleanup(h.free)
	<-c.entered
	p.Abandon()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	err := p.CloseContext(cancelled)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("CloseContext = %v, want context.Canceled, its context's cause", err)
	}
	wantAbandoned(t, p, "CloseContext", err)
}

// TestAbandonConcurrent requires Abandon from several goroutines at once,
// beside Close, Kill, CloseContext and Wait, to panic nowhere and race on
// nothing, and every caller to get the same error, ErrKilled and ErrAbandoned
// (A11). It runs under GOMAXPROCS=2 go test -race -count=50.
func TestAbandonConcurrent(t *testing.T) {
	t.Parallel()
	h := newHold()
	p := startAbandonable(t, abandonGrace, h, h.stuck)
	calls := []func() error{p.Close, p.Kill, p.Wait, func() error { return p.CloseContext(context.Background()) }}
	errs := make([]error, len(calls))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(p.Abandon)
	}
	for i, call := range calls {
		wg.Go(func() { errs[i] = call() })
	}
	wg.Wait()
	for i, err := range errs {
		if err != errs[0] { //nolint:errorlint // the same error value is the row
			t.Errorf("call %d = %v, want call 0's, %v: every caller gets Wait's one error", i, err, errs[0])
		}
	}
	wantAbandoned(t, p, "Close", errs[0])
}

// TestAbandonAloneStopsNothing requires Abandon, with no Close or Kill and
// the connection up, to start no stop: Serve's context is not cancelled, and
// when Serve returns of itself, Wait returns its own error with no sentinel
// joined, and the connection is closed (A12).
func TestAbandonAloneStopsNothing(t *testing.T) {
	t.Parallel()
	ret := make(chan struct{})
	var ctxErr error
	p := startAbandonable(t, abandonGrace, nil, func(ctx context.Context, _ io.Reader, _ io.Writer) error {
		<-ret
		ctxErr = context.Cause(ctx)
		return errServe
	})
	p.Abandon()
	close(ret)
	err := p.Wait()
	if !errors.Is(err, errServe) || errors.Is(err, ErrKilled) || errors.Is(err, ErrTerminated) || errors.Is(err, ErrAbandoned) {
		t.Errorf("Wait = %v, want Serve's own error with no sentinel joined", err)
	}
	if ctxErr != nil {
		t.Errorf("Serve's context had ended with %v when it returned: Abandon must start no stop", ctxErr)
	}
	if !isClosed(p.Conn().Done()) {
		t.Error("the connection is open after Wait returned")
	}
}

// TestAbandonChildHurriesAsKill requires Abandon on a child agent's Process
// to be Kill's hurry alone: Close of a child that ignores its input's end and
// SIGTERM, under an hour's grace, kills it at once, with ErrKilled, no
// ErrTerminated and no ErrAbandoned (A13).
func TestAbandonChildHurriesAsKill(t *testing.T) {
	t.Parallel()
	w := &readyWriter{ready: make(chan struct{})}
	cmd := agentCmd("stubborn")
	cmd.Stderr = w
	p, err := (&Command{Cmd: cmd, Grace: abandonGrace}).Start(&testClient{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	<-w.ready
	p.Abandon()
	err = p.Close()
	if !errors.Is(err, ErrKilled) || errors.Is(err, ErrTerminated) || errors.Is(err, ErrAbandoned) {
		t.Errorf("Close = %v, want ErrKilled, without ErrTerminated or ErrAbandoned", err)
	}
}

// TestAbandonThenConnectionEnds requires the connection's end after Abandon,
// while a Serve that ignores every step still runs, to stop the agent as the
// hurried Close does: the kill at once, no grace waited, and Wait's error
// with ErrKilled and ErrAbandoned (A20).
func TestAbandonThenConnectionEnds(t *testing.T) {
	t.Parallel()
	h := newHold()
	p := startAbandonable(t, abandonGrace, h, h.stuck)
	p.Abandon()
	_ = p.Conn().Close() // the stop's error is Wait's
	wantAbandoned(t, p, "Wait", p.Wait())
}

// TestAwaitEndKeepsAReturnedServesError requires awaitEnd, with Serve already
// returned, the agent already killed and Abandon already called, to record
// Serve's own error and not ErrAbandoned (A6's re-read of returned). Every
// channel the selects read is ready and a select picks at random, so only the
// re-read keeps the error: the call repeats 200 times, and a build without
// the re-read passes them all with a probability of about 1e-25. No clock is
// involved: the grace is an hour and is never waited.
func TestAwaitEndKeepsAReturnedServesError(t *testing.T) {
	t.Parallel()
	for round := range 200 {
		abandonNow := make(chan struct{})
		g := &inProcessAgent{
			grace:      time.Hour,
			returned:   make(chan struct{}),
			killed:     make(chan struct{}),
			ended:      make(chan struct{}),
			err:        errServe,
			abandonNow: abandonNow,
		}
		close(g.returned)
		close(g.killed)
		close(abandonNow)
		g.awaitEnd()
		if !isClosed(g.ended) {
			t.Fatalf("round %d: ended is open after awaitEnd returned", round)
		}
		if !errors.Is(g.result, errServe) || errors.Is(g.result, ErrAbandoned) {
			t.Fatalf("round %d: awaitEnd recorded %v, want Serve's own error, as Serve had returned before the abandonment was read", round, g.result)
		}
	}
}
