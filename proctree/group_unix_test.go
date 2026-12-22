//go:build unix

package proctree

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func init() {
	recordingSys = func(t *testing.T) func() []int {
		t.Helper()
		var mu sync.Mutex
		var sent []int
		withSys(t, func(s *sysOps) {
			s.killGroup = func(pg int, _ syscall.Signal) error {
				mu.Lock()
				defer mu.Unlock()
				sent = append(sent, pg)
				return nil
			}
			s.list = func(int) ([]member, error) { return nil, nil }
		})
		return func() []int {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(sent)
		}
	}
}

// startOrphanGroup starts the "orphan" helper, which starts a "grouptail"
// leading a session and a process group of its own and exits, so the
// group's leader is not this process's child. It returns the group's ID and
// the reading end of the grouptail's standard output, which reads end of
// file once the grouptail has ended; the group is killed when the test ends.
func startOrphanGroup(t *testing.T) (int, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), helper0087+"=orphan")
	cmd.Stdout = w
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	// The orphan's pid line, and the grouptail's "ready" once it ignores
	// SIGTERM, in either order.
	br := bufio.NewReader(r)
	pgid, ready := 0, false
	for pgid == 0 || !ready {
		line, err := br.ReadString('\n')
		if err != nil {
			_ = cmd.Wait()
			t.Fatalf("the orphan helpers said %q, %v", line, err)
		}
		if line == "ready\n" {
			ready = true
		} else if pgid, err = strconv.Atoi(strings.TrimSpace(line)); err != nil || pgid <= 1 {
			t.Fatalf("the orphan helper said %q", line)
		}
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the orphan helper: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-pgid, syscall.SIGKILL) })
	return pgid, r
}

// EndGroup, while its proof holds, runs the ladder on a group whose leader
// is not this process's child: a recheck right before each of SIGTERM,
// SIGCONT and SIGKILL, and the group ends, its held pipe reading end of file
// (0064-MADR U18; 0087 R18).
func TestEndGroupProvenLadder(t *testing.T) {
	c, r := fakeClock(t), record(t)
	drive(t, c, r)
	pgid, out := startOrphanGroup(t)
	rep := EndGroup(pgid, testGrace, func() error { return nil })
	readAll(t, out)
	if rep.Err != nil {
		t.Fatalf("[U18] EndGroup with a proof that holds = %+v", rep)
	}
	evs := of(r.events(), pgid)
	for _, sig := range []string{"SIGTERM", "SIGCONT", "SIGKILL"} {
		if i := index(evs, "group", sig); i < 1 || evs[i-1].Op != "recheck" {
			t.Fatalf("[U18] no recheck right before the group's %s: %v", sig, evs)
		}
	}
}

// When EndGroup's proof fails, nothing more is sent, and Report.Err wraps
// ErrProofFailed: at its first call, nothing at all; at the SIGKILL's
// recheck, SIGTERM and SIGCONT but no SIGKILL (0064-MADR U18).
func TestEndGroupProofFails(t *testing.T) {
	why := errors.New("the group is no longer the one meant")
	for _, c := range []struct {
		name   string
		failAt int
		sent   []string
	}{
		{"at the first call", 1, nil},
		{"at the SIGKILL's recheck", 3, []string{"SIGTERM", "SIGCONT"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fc, r := fakeClock(t), record(t)
			drive(t, fc, r)
			pgid, _ := startOrphanGroup(t)
			calls := 0
			rep := EndGroup(pgid, testGrace, func() error {
				calls++
				if calls == c.failAt {
					return why
				}
				return nil
			})
			if !errors.Is(rep.Err, ErrProofFailed) || !errors.Is(rep.Err, why) {
				t.Fatalf("[U18] EndGroup's Err = %v, want ErrProofFailed with the proof's error", rep.Err)
			}
			var sent []string
			for _, e := range of(r.events(), pgid) {
				if e.Op == "group" || e.Op == "member" {
					sent = append(sent, e.Sig)
				}
			}
			if !slices.Equal(sent, c.sent) {
				t.Fatalf("[U18] EndGroup sent %v with the proof failing at call %d, want %v", sent, c.failAt, c.sent)
			}
		})
	}
}

// EndGroup refuses this process's own process group, sending nothing and
// calling no proof (0064-MADR L23). It runs through the recording system
// calls, which never signal, and fails, not passes, when this process's own
// group is 1 or less, where the older refusal would hide the check.
func TestEndGroupRefusesOwnGroup(t *testing.T) {
	own, err := unix.Getpgid(0)
	if err != nil {
		t.Fatal(err)
	}
	if own <= 1 {
		t.Fatalf("[L23] this process's own group is %d: the refusal of a pgid of 1 or less would hide the own-group check", own)
	}
	r := record(t)
	sent := recordingSys(t)
	called := false
	rep := EndGroup(own, testGrace, func() error { called = true; return nil })
	if rep.Err == nil || called || len(sent()) > 0 {
		t.Fatalf("[L23] EndGroup of this process's own group %d = %+v, proof called %v, signalled %v; want a refusal, no call and no signal",
			own, rep, called, sent())
	}
	if evs := r.events(); len(evs) > 0 {
		t.Fatalf("[L23] EndGroup of this process's own group emitted %v", evs)
	}
}
