package proctree

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// SupervisorTestConfig is the tests' Config, which TestMain passes to IfAsked
// as a host's main does, as on Unix
// (0064-MADR-export-the-process-tree-and-supervisor.md, S4, L4).
var SupervisorTestConfig = Config{Sentinel: "PROCTREE_TEST_SUPERVISOR", LeadingFlag: "--grace-ms", Name: "proctree-sup",
	BuildID: func() string { return "proctree-test-build-1" }}

// Off Unix the sentinel is refused as on Unix without the supervisor's
// descriptors: one message naming the variable, exit 2, and the host's code
// after the hook never runs (0064-MADR L4).
func TestIfAskedRefusesSentinelOffUnix(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"1", ""} {
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^$")
		cmd.Env = append(os.Environ(), SupervisorTestConfig.Sentinel+"="+value, "PROCTREE_AFTER_HOOK=1")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != 2 || !strings.Contains(stderr.String(), "unset "+SupervisorTestConfig.Sentinel) {
			t.Errorf("[L4] with the sentinel %q set, the test binary exited %d and wrote %q; want 2 and a message naming the variable",
				value, code, stderr.String())
		}
	}
}
