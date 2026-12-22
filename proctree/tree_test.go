//go:build unix || windows

package proctree_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// helperEnv selects what the test binary does when it is run as a helper:
// "parent" starts a "child" of itself, prints the child's pid, and waits;
// "child" sleeps.
const helperEnv = "PROCTREE_HELPER"

// afterHookEnv marks a supervisor's run: the host's code after IfAsked says
// so on standard error and exits 3, which IfAsked must never let it reach
// under the sentinel (0064-MADR-export-the-process-tree-and-supervisor.md, S4).
const afterHookEnv = "PROCTREE_AFTER_HOOK"

// TestMain calls IfAsked first, as a host's main does, with the tests'
// Config, so that this test binary, re-executed through SupervisorCommand,
// is the supervisor; under the sentinel it first sets a hook that writes each
// event to fd 2, the host's log (0064-MADR L15).
func TestMain(m *testing.M) {
	if _, ok := os.LookupEnv(proctree.SupervisorTestConfig.Sentinel); ok {
		proctree.SetHook(func(e proctree.Event) {
			_, _ = fmt.Fprintf(os.Stderr, "hook %s %d %s\n", e.Op, e.Pid, e.Sig)
		})
	}
	proctree.IfAsked(proctree.SupervisorTestConfig)
	if os.Getenv(afterHookEnv) != "" {
		_, _ = os.Stderr.WriteString("the host's code after IfAsked ran\n")
		os.Exit(3)
	}
	switch os.Getenv(helperEnv) {
	case "parent":
		child := exec.CommandContext(context.Background(), os.Args[0])
		child.Env = append(os.Environ(), helperEnv+"=child")
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString(strconv.Itoa(child.Process.Pid) + "\n")
		_ = child.Wait()
		os.Exit(0)
	case "child":
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// startTree starts the parent helper as a tree its caller reaps, and returns
// it with the pid of the grandchild it started.
func startTree(t *testing.T) (*exec.Cmd, *proctree.Tree, int) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=parent")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := proctree.Prepare(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	tree, err := proctree.Attach(cmd.Process)
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	t.Cleanup(tree.Release)
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	return cmd, tree, pid
}

// gone waits up to 5 s for pid to exit.
func gone(pid int) bool {
	for range 50 {
		if !alive(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// Stopping the tree stops the grandchild too, which stopping only the
// process it started would not (0064-MADR S3). Windows has no signal for
// Terminate to send (X2).
func TestTerminateReachesGrandchild(t *testing.T) {
	if !proctree.HasGroups {
		t.Skip("no signal to send: Terminate returns errors.ErrUnsupported here (0064-MADR X2)")
	}
	cmd, tree, child := startTree(t)
	if !alive(child) {
		t.Fatal("the grandchild did not start")
	}
	if err := tree.Terminate(); err != nil {
		t.Fatalf("[S3] Terminate: %v", err)
	}
	_ = cmd.Wait()
	if !gone(child) {
		t.Fatalf("[S3] grandchild %d outlived Terminate", child)
	}
}

func TestKillReachesGrandchild(t *testing.T) {
	cmd, tree, child := startTree(t)
	if err := tree.Kill(); err != nil {
		t.Fatalf("[S3] Kill: %v", err)
	}
	_ = cmd.Wait()
	if !gone(child) {
		t.Fatalf("[S3] grandchild %d outlived Kill", child)
	}
}

// IfAsked panics on an invalid Config, before it reads the environment, on
// Unix and on Windows alike (0064-MADR L10).
func TestConfigValidated(t *testing.T) {
	long := proctree.SupervisorTestConfig
	long.Name = strings.Repeat("n", 16)
	fifteen := proctree.SupervisorTestConfig
	fifteen.Name = strings.Repeat("n", 15)
	cases := map[string]proctree.Config{"16-byte Name": long}
	for _, field := range []string{"Sentinel", "LeadingFlag", "Name", "BuildID"} {
		c := proctree.SupervisorTestConfig
		switch field {
		case "Sentinel":
			c.Sentinel = ""
		case "LeadingFlag":
			c.LeadingFlag = ""
		case "Name":
			c.Name = ""
		case "BuildID":
			c.BuildID = nil
		}
		cases["empty "+field] = c
	}
	for name, c := range cases {
		if !panics(func() { proctree.IfAsked(c) }) {
			t.Errorf("[L10] IfAsked with %s did not panic", name)
		}
	}
	if panics(func() { proctree.IfAsked(fifteen) }) {
		t.Errorf("[L10] IfAsked with a 15-byte Name panicked")
	}
}

// panics reports whether f panics.
func panics(f func()) (p bool) {
	defer func() { p = recover() != nil }()
	f()
	return false
}
