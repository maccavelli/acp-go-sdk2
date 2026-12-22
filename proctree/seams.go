package proctree

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// WaitDelay is the ladder's bound after SIGKILL: End waits this long for the
// tree to empty before it names what is left in Report.Survivors and reaps
// the leader off the call (0087 R84), and on Windows for the leader after the
// job is terminated (0087 R92).
const WaitDelay = 2 * time.Second

// Timer is a timer on the clock SetClock sets: C fires once, at its time;
// Stop prevents that and reports whether it did.
type Timer interface {
	C() <-chan time.Time
	Stop() bool
}

// Clock makes the timers of the ladder and of a caller's own bounds (0087
// R54). It is a test seam: production runs on the real clock.
type Clock interface {
	NewTimer(d time.Duration) Timer
}

type realClock struct{}

type realTimer struct{ t *time.Timer }

func (realClock) NewTimer(d time.Duration) Timer { return realTimer{time.NewTimer(d)} }
func (r realTimer) C() <-chan time.Time          { return r.t.C }
func (r realTimer) Stop() bool                   { return r.t.Stop() }

var clock atomic.Pointer[Clock]

// NewTimer is a timer of d on the clock set.
func NewTimer(d time.Duration) Timer {
	if c := clock.Load(); c != nil {
		return (*c).NewTimer(d)
	}
	return realClock{}.NewTimer(d)
}

// SetClock makes c the clock of every timer made after it, nil the real one,
// and returns what restores the clock it replaced. The clock is
// process-wide: only a test sets it, and never in parallel with another test
// that runs a timer.
func SetClock(c Clock) (restore func()) {
	var p *Clock
	if c != nil {
		p = &c
	}
	old := clock.Swap(p)
	return func() { clock.Store(old) }
}

// FakeClock is a Clock that moves only when a test advances it. Its zero
// value is ready to use.
type FakeClock struct {
	mu     sync.Mutex
	cond   *sync.Cond
	now    time.Duration
	timers []*fakeTimer
}

type fakeTimer struct {
	c       *FakeClock
	at      time.Duration
	ch      chan time.Time
	stopped bool
	fired   bool
}

// NewTimer is a timer that fires once the clock has advanced d.
func (c *FakeClock) NewTimer(d time.Duration) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{c: c, at: c.now + d, ch: make(chan time.Time, 1)}
	if d <= 0 {
		t.fire()
		return t
	}
	c.timers = append(c.timers, t)
	c.wake()
	return t
}

// Advance moves the clock by d and fires every timer then due.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += d
	c.timers = slices.DeleteFunc(c.timers, func(t *fakeTimer) bool {
		if t.at > c.now {
			return false
		}
		t.fire()
		return true
	})
}

// WaitTimers blocks until at least n timers are pending: made, not yet fired
// and not stopped. A test calls it before Advance, so that the timer it means
// to fire exists.
func (c *FakeClock) WaitTimers(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.timers) < n {
		c.waiter().Wait()
	}
}

func (c *FakeClock) waiter() *sync.Cond {
	if c.cond == nil {
		c.cond = sync.NewCond(&c.mu)
	}
	return c.cond
}

func (c *FakeClock) wake() {
	if c.cond != nil {
		c.cond.Broadcast()
	}
}

func (t *fakeTimer) fire() {
	t.fired = true
	t.ch <- time.Unix(0, 0).Add(t.at)
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }

func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	if t.fired || t.stopped {
		return false
	}
	t.stopped = true
	t.c.timers = slices.DeleteFunc(t.c.timers, func(o *fakeTimer) bool { return o == t })
	return true
}

// Event is one step a tree's end took, for a test's recording hook. Op is
// one of a fixed vocabulary, which is part of the package's contract:
// "group" (a signal to a process group, Pid its ID), "leader" (a signal to
// the leader alone, through its process), "recheck" (a member, or EndGroup's
// group, checked again at once before a signal), "member" (a signal to one
// member, after its recheck), "grace" (the grace begun after SIGTERM), "wait"
// (the wait begun after SIGKILL), "exit" (the leader's exit seen, unreaped),
// "reap" (the leader reaped), "job" (a Windows job terminated) and "unlock"
// (StartLocked's goroutine released its thread). Sig names the signal of a
// signal step, such as "SIGTERM".
type Event struct {
	Op  string
	Pid int
	Sig string
}

var hook atomic.Pointer[func(Event)]

// SetHook makes h the recording hook every tree calls at each step, nil for
// none, and returns what restores the hook it replaced. The hook is
// process-wide: only a test sets it, and h must not block a step it does not
// mean to hold.
func SetHook(h func(Event)) (restore func()) {
	var p *func(Event)
	if h != nil {
		p = &h
	}
	old := hook.Swap(p)
	return func() { hook.Store(old) }
}

func emit(e Event) {
	if h := hook.Load(); h != nil {
		(*h)(e)
	}
}
