package proctree

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// init sets the supervisor's Linux setup: its name, its subreaping and the
// reaping of what it adopts (0087 R61, R63, R85; 0064-MADR X15).
func init() {
	fdDir = "/proc/self/fd"
	nameSelf = writeComm
	subreaper = func() error { return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) }
	adoptedSignals = []os.Signal{syscall.SIGCHLD}
	moreFatal = []os.Signal{syscall.SIGSTKFLT}
	reapAdopted = reapZombieChildren
	endAdopted = killAdoptedRounds
}

// writeComm names the process: /proc/self/comm names the thread-group
// leader, whatever thread writes it, where prctl(PR_SET_NAME) would name the
// calling thread alone (0064-MADR X15).
func writeComm(name string) error { return os.WriteFile("/proc/self/comm", []byte(name), 0) }

// children are this process's children but leader, from every thread's
// children list.
func children(leader int) []int {
	files, _ := filepath.Glob("/proc/self/task/*/children") //nolint:errcheck // a fixed pattern
	var out []int
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // G304: a path of the fixed /proc glob above
		if err != nil {
			continue
		}
		for fld := range bytes.FieldsSeq(b) {
			if pid, err := strconv.Atoi(string(fld)); err == nil && pid != leader {
				out = addPid(out, pid)
			}
		}
	}
	return out
}

// reapZombieChildren reaps, by pid and without waiting, each adopted child
// the listing shows ended, every thread exited, never the leader (0087 R85;
// 0064-MADR L37). Never wait4(-1). While no leader is recorded (0) it reaps
// nothing: any child may then be the leader (0064-MADR L30).
func reapZombieChildren(leader int) {
	if leader == 0 { // L30
		return
	}
	for _, pid := range children(leader) {
		if st, err := readStat(pid); err != nil || !st.ended {
			continue
		}
		var ws unix.WaitStatus
		_, _ = unix.Wait4(pid, &ws, unix.WNOHANG, nil) //nolint:errcheck // one gone since is the goal
	}
}

// killAdoptedRounds is the end's rounds, before the leader's reap: list the
// children, SIGKILL every one but the leader and reap each by pid, until a
// listing shows no child but the leader (0087 R63, R85). Never wait4(-1).
func killAdoptedRounds(leader int) {
	for kids := children(leader); len(kids) > 0; kids = children(leader) {
		for _, pid := range kids {
			_ = unix.Kill(pid, unix.SIGKILL) //nolint:errcheck // a child gone since is the goal
			var ws unix.WaitStatus
			for {
				_, err := unix.Wait4(pid, &ws, 0, nil)
				if !errors.Is(err, unix.EINTR) {
					break
				}
			}
		}
	}
}
