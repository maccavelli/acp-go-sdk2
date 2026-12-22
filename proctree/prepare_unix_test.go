//go:build unix

package proctree_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// sessionHelperEnv makes this test binary, re-executed by
// TestWithSessionLeadsSession, print its session ID, its process group ID
// and its process ID and exit, from TestSessionHelper.
const sessionHelperEnv = "PROCTREE_SESSION_HELPER"

// setPdeathsig sets SysProcAttr.Pdeathsig to sig where the field exists
// (Linux and FreeBSD), by reflection, so this file builds on every Unix, as
// 0064-MADR X5's vets compile it. It reports whether the field exists.
func setPdeathsig(a *syscall.SysProcAttr, sig syscall.Signal) bool {
	f := reflect.ValueOf(a).Elem().FieldByName("Pdeathsig")
	if !f.IsValid() {
		return false
	}
	f.Set(reflect.ValueOf(sig))
	return true
}

// TestPrepareKeepsCallerFields pins 0064-MADR X3 on Unix: Prepare keeps
// every SysProcAttr field the caller set, in the caller's own SysProcAttr,
// and changes only what the group needs: Setpgid, unless Setsid is set, which
// WithSession sets alone (U6). A set Pgid is refused with ErrPgidSet and
// leaves the Cmd as it was. Each failure names its rows.
func TestPrepareKeepsCallerFields(t *testing.T) {
	cred := &syscall.Credential{Uid: 1, Gid: 1} // never used to start a process here
	callerAttr := func() *syscall.SysProcAttr {
		a := &syscall.SysProcAttr{Credential: cred, Noctty: true}
		setPdeathsig(a, syscall.SIGUSR1)
		return a
	}
	cases := []struct {
		name string
		rows string
		attr func() *syscall.SysProcAttr
		opts []proctree.Option
		want func(syscall.SysProcAttr) syscall.SysProcAttr
	}{
		{"caller fields, a group", "[X3]", callerAttr, nil,
			func(a syscall.SysProcAttr) syscall.SysProcAttr { a.Setpgid = true; return a }},
		{"caller fields, WithBreakaway a no-op", "[X3]", callerAttr, []proctree.Option{proctree.WithBreakaway()},
			func(a syscall.SysProcAttr) syscall.SysProcAttr { a.Setpgid = true; return a }},
		{"caller's Setsid kept, no Setpgid", "[X3]", func() *syscall.SysProcAttr { a := callerAttr(); a.Setsid = true; return a }, nil,
			func(a syscall.SysProcAttr) syscall.SysProcAttr { return a }},
		{"caller fields, WithSession sets Setsid alone", "[X3,U6]", callerAttr, []proctree.Option{proctree.WithSession()},
			func(a syscall.SysProcAttr) syscall.SysProcAttr { a.Setsid = true; return a }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			attr := c.attr()
			want := c.want(*attr)
			cmd := exec.Command("true")
			cmd.SysProcAttr = attr
			if err := proctree.Prepare(cmd, c.opts...); err != nil {
				t.Fatalf("%s Prepare: %v", c.rows, err)
			}
			if cmd.SysProcAttr != attr {
				t.Fatalf("%s Prepare replaced the caller's SysProcAttr", c.rows)
			}
			if got := *cmd.SysProcAttr; !reflect.DeepEqual(got, want) {
				t.Errorf("%s SysProcAttr after Prepare:\n got %+v\nwant %+v", c.rows, got, want)
			}
		})
	}
	t.Run("no SysProcAttr, a group", func(t *testing.T) {
		cmd := exec.Command("true")
		if err := proctree.Prepare(cmd); err != nil {
			t.Fatalf("[X3] Prepare: %v", err)
		}
		if want := (syscall.SysProcAttr{Setpgid: true}); cmd.SysProcAttr == nil || !reflect.DeepEqual(*cmd.SysProcAttr, want) {
			t.Errorf("[X3] SysProcAttr after Prepare = %+v, want %+v", cmd.SysProcAttr, want)
		}
	})
	t.Run("a set Pgid refused", func(t *testing.T) {
		attr := callerAttr()
		attr.Pgid = 1
		want := *attr
		cmd := exec.Command("true")
		cmd.SysProcAttr = attr
		if err := proctree.Prepare(cmd, proctree.WithSession()); !errors.Is(err, proctree.ErrPgidSet) {
			t.Fatalf("[X3] Prepare = %v, want ErrPgidSet", err)
		}
		if cmd.SysProcAttr != attr || !reflect.DeepEqual(*cmd.SysProcAttr, want) {
			t.Errorf("[X3] SysProcAttr after a refusal:\n got %+v\nwant %+v", *cmd.SysProcAttr, want)
		}
	})
}

// TestWithSessionLeadsSession pins 0064-MADR U6 (0087 R6): a process
// Prepare readied with WithSession leads a session of its own, its getsid(0)
// its own process ID; one readied without it leads only a process group, in
// this process's session.
func TestWithSessionLeadsSession(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("[U6] os.Executable: %v", err)
	}
	own, err := unix.Getsid(0)
	if err != nil {
		t.Fatalf("[U6] getsid(0): %v", err)
	}
	run := func(t *testing.T, opts ...proctree.Option) (sid, pgid, pid int) {
		t.Helper()
		cmd := exec.Command(exe, "-test.run=^TestSessionHelper$", "-test.count=1")
		cmd.Env = append(os.Environ(), sessionHelperEnv+"=1")
		if err := proctree.Prepare(cmd, opts...); err != nil {
			t.Fatalf("[U6] Prepare: %v", err)
		}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("[U6] the helper: %v", err)
		}
		f := strings.Fields(string(out))
		if len(f) < 3 {
			t.Fatalf("[U6] the helper printed %q, want its session, group and process IDs", out)
		}
		n := make([]int, 3)
		for i := range n {
			if n[i], err = strconv.Atoi(f[i]); err != nil {
				t.Fatalf("[U6] the helper printed %q: %v", out, err)
			}
		}
		return n[0], n[1], n[2]
	}
	t.Run("WithSession", func(t *testing.T) {
		sid, pgid, pid := run(t, proctree.WithSession())
		if sid != pid {
			t.Errorf("[U6] the helper's getsid(0) = %d, want its pid %d: it does not lead a session", sid, pid)
		}
		if pgid != pid {
			t.Errorf("[U6] the helper's getpgid(0) = %d, want its pid %d", pgid, pid)
		}
	})
	t.Run("without", func(t *testing.T) {
		sid, pgid, pid := run(t)
		if sid != own {
			t.Errorf("[U6] the helper's getsid(0) = %d, want this process's session %d", sid, own)
		}
		if pgid != pid {
			t.Errorf("[U6] the helper's getpgid(0) = %d, want its pid %d: it does not lead a group", pgid, pid)
		}
	})
}

// TestSessionHelper is the helper TestWithSessionLeadsSession starts: under
// sessionHelperEnv it prints its session ID, its process group ID and its
// process ID, and exits; otherwise it does nothing.
func TestSessionHelper(*testing.T) {
	if os.Getenv(sessionHelperEnv) == "" {
		return
	}
	sid, err := unix.Getsid(0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "getsid:", err)
		os.Exit(1)
	}
	pgid, err := unix.Getpgid(0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "getpgid:", err)
		os.Exit(1)
	}
	fmt.Println(sid, pgid, os.Getpid())
	os.Exit(0)
}
