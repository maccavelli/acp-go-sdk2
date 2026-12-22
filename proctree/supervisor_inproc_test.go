//go:build unix

package proctree

import (
	"fmt"
	"io"
	"os"
	"slices"
	"testing"
	"time"
)

// inproc is the supervisor's run driven in this process through supervise,
// its unexported entry, so that the fake clock and the sys seam reach it
// (0064-MADR-export-the-process-tree-and-supervisor.md, X11b, R91'): fd 3 and
// fd 4 are pipes, the tool's descriptors the null device, its signals the
// test's channel.
type inproc struct {
	hostW  *os.File // closing it is the host's end of file
	linesR *os.File
	lines  *LineReader
	code   chan int
}

// superviseInProc runs supervise of argv with grace on a goroutine.
func superviseInProc(t *testing.T, grace time.Duration, argv ...string) *inproc {
	t.Helper()
	hostR, hostW := testPipe(t)
	linesR, linesW := testPipe(t)
	var stdio [3]*os.File
	for i := range stdio {
		f, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		stdio[i] = f // supervise closes them once the tool has started
	}
	sigs := make(chan os.Signal, 1)
	p := &inproc{hostW: hostW, linesR: linesR, lines: NewLineReader(linesR), code: make(chan int, 1)}
	args := append([]string{fmt.Sprintf("%s=%d", SupervisorTestConfig.LeadingFlag, grace.Milliseconds()), "--"}, argv...)
	go func() {
		p.code <- supervise(SupervisorTestConfig, args,
			supervisorIO{host: hostR, lines: linesW, log: io.Discard, stdio: stdio, sigs: sigs})
	}()
	t.Cleanup(func() { close(sigs) })
	return p
}

// expect is the run's next line, which must be verb's and come within
// readBound: an event already due when the test reads it.
func (p *inproc) expect(t *testing.T, row, verb string) Line {
	t.Helper()
	if err := p.linesR.SetReadDeadline(time.Now().Add(readBound)); err != nil {
		t.Fatal(err)
	}
	l, err := p.lines.Next()
	if err != nil || l.Verb != verb {
		t.Fatalf("[%s] the supervisor's next line is %+v, %v; want a %s line", row, l, err, verb)
	}
	return l
}

// From its receipt of the end, the supervisor writes stuck once the clock
// has passed grace + WaitDelay, and before grace + 2 × WaitDelay: the clock
// is moved by the grace's timer and the post-SIGKILL wait's, and never
// further (0064-MADR X11b, the owner's D5).
func TestSupervisorStuckWithinOneWaitDelay(t *testing.T) {
	c := fakeClock(t)
	clear := withSurvivor(t)
	const grace = time.Second
	p := superviseInProc(t, grace, "sleep", "30")
	p.expect(t, "X11b", "ready")
	p.expect(t, "X11b", "started")
	_ = p.hostW.Close() // the end
	c.WaitTimers(1)     // the grace's timer, made at the end
	c.Advance(grace)
	c.WaitTimers(1) // the wait after SIGKILL
	c.Advance(WaitDelay)
	// The clock now stands at grace + WaitDelay after the end.
	if err := p.linesR.SetReadDeadline(time.Now().Add(readBound)); err != nil {
		t.Fatal(err)
	}
	l, err := p.lines.Next()
	if err != nil || l.Verb != "stuck" || !slices.Contains(l.Pids, survivor) {
		t.Fatalf("[X11b] with the clock at grace + WaitDelay after the end the supervisor wrote %+v, %v; want stuck naming the survivor, before grace + 2 × WaitDelay",
			l, err)
	}
	p.expect(t, "X11b", "exit")
	clear()
	if code := <-p.code; code != 0 {
		t.Fatalf("[X11b] the run returned %d once the survivor was gone, want 0", code)
	}
}

// The supervisor writes exit from Report.Status when the ladder returns,
// while a survivor of SIGKILL still holds the reap, and returns only once
// the survivor is gone (0087 R91; 0064-MADR R91').
func TestSupervisorExitBeforeSurvivorsReaped(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r, "wait")
	clear := withSurvivor(t)
	p := superviseInProc(t, time.Second, "/bin/sh", "-c", "exit 3")
	p.expect(t, "R91'", "ready")
	p.expect(t, "R91'", "started")
	if stuck := p.expect(t, "R91'", "stuck"); !slices.Contains(stuck.Pids, survivor) {
		t.Fatalf("[R91'] stuck names %v, want the survivor", stuck.Pids)
	}
	if exit := p.expect(t, "R91'", "exit"); exit.Status != 768 {
		t.Fatalf("[R91'] exit %d while the survivor remains, want 768, the tool's exit status 3", exit.Status)
	}
	select {
	case code := <-p.code:
		t.Fatalf("[R91'] the run returned %d while the survivor remains, want it to keep its reaper", code)
	default:
	}
	clear()
	if code := <-p.code; code != 0 {
		t.Fatalf("[R91'] the run returned %d once the survivor was gone, want 0", code)
	}
}
