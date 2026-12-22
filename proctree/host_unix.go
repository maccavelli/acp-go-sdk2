//go:build unix

package proctree

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// HostPipes are the host's ends of a supervisor's pipes, which
// SupervisorCommand makes (0064-MADR-export-the-process-tree-and-supervisor.md,
// X16). HostEnd is the write end of the pipe the supervisor reads as fd 3:
// closing it, or the host's death, is the supervisor's end of file, an end
// like SIGTERM. Lines reads the supervisor's protocol lines from fd 4. Log
// reads the supervisor's own standard error, for the host's log.
//
// The host calls Started once Start has returned, which closes the host's
// copies of the supervisor's own ends; until it does, Lines and Log reach no
// end of file, even once the supervisor has exited, since this process still
// holds a writer of each, and Wait does not close them: os/exec closes only
// what it made (L26, L29). A host that abandons a command whose Start failed
// closes cmd.ExtraFiles[0], cmd.ExtraFiles[1] and cmd.Stderr itself (L28).
// Once done with the supervisor, after a run or a failed Start, the host
// closes HostEnd, Log and Lines, whose Close closes the read end of the
// lines pipe; it then holds no descriptor SupervisorCommand made (L32, L36).
type HostPipes struct {
	HostEnd *os.File
	Lines   *LineReader
	Log     *os.File

	cmd *exec.Cmd
	// ends are the supervisor's own ends, which the host's process holds a
	// copy of until Started: fd 3's read end, fd 4's write end and the write
	// end of the supervisor's standard error.
	ends   [3]*os.File
	mu     sync.Mutex
	closed bool
}

// Started closes the host's copies of the supervisor's own ends, fd 3's read
// end (cmd.ExtraFiles[0]), fd 4's write end (cmd.ExtraFiles[1]) and the write
// end of its standard error (cmd.Stderr), so that Lines and Log reach end of
// file once the supervisor and what it started are gone (0064-MADR L26, L9).
// The host calls it once Start has returned. A second call closes nothing and
// returns nil (L27). Called before Start, or after a Start that failed, it
// closes nothing and returns an error (L28).
func (p *HostPipes) Started() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed { // L27: once
		return nil
	}
	if p.cmd.Process == nil { // L28: not started, or Start failed
		return errors.New("proctree: HostPipes.Started: the supervisor has not been started")
	}
	p.closed = true
	return errors.Join(p.ends[0].Close(), p.ends[1].Close(), p.ends[2].Close())
}

// SupervisorCommand builds the command that starts a supervisor: this
// process's executable, exe, re-executed with argv cfg.Name, then
// cfg.LeadingFlag=<grace in whole milliseconds>, then "--", then the tool's
// argv verbatim; the caller's environment plus the sentinel; a new session
// (Setsid, 0087 R3, R6) and no Pdeathsig (R71); standard input and output the
// null device, standard error a pipe whose read end is HostPipes.Log; fd 3
// the read end of the pipe whose write end is HostPipes.HostEnd, fd 4 the
// write end of the pipe HostPipes.Lines reads, and fds 5, 6 and 7 the tool's
// standard input, output and error (0064-MADR X16). The caller sets Dir,
// starts the command, and then calls HostPipes.Started; it closes its own
// copies of stdio as it would for any child. SupervisorCommand returns an
// error and no command for an invalid Config, an empty exe or argv, a nil
// stdio entry, which would leave the tool's 0, 1 or 2 closed, a grace below
// 1 ms, which the flag's milliseconds would round to 0 (L10), or a grace of
// 2^43 ms or more, which the supervisor cannot read back from its flag (L31).
func SupervisorCommand(cfg Config, exe string, grace time.Duration, argv []string, stdio [3]*os.File) (*exec.Cmd, *HostPipes, error) {
	switch err := cfg.validate(); {
	case err != nil:
		return nil, nil, err
	case exe == "":
		return nil, nil, errors.New("proctree: SupervisorCommand: no executable")
	case len(argv) == 0:
		return nil, nil, errors.New("proctree: SupervisorCommand: no tool argv")
	case grace < time.Millisecond:
		return nil, nil, fmt.Errorf("proctree: SupervisorCommand: a grace of %v is below 1 ms", grace)
	case grace.Milliseconds() >= 1<<graceBits: // L31: the supervisor's flag could not carry it back
		return nil, nil, fmt.Errorf("proctree: SupervisorCommand: a grace of %v is 2^%d ms or more", grace, graceBits)
	}
	for i, f := range stdio {
		if f == nil { // L10: a hole would leave the tool's descriptor closed
			return nil, nil, fmt.Errorf("proctree: SupervisorCommand: the tool's descriptor %d is nil", i)
		}
	}
	var made []*os.File
	pipe := func() (r, w *os.File, err error) {
		if r, w, err = os.Pipe(); err == nil {
			made = append(made, r, w)
		}
		return r, w, err
	}
	hostR, hostW, err1 := pipe()
	linesR, linesW, err2 := pipe()
	logR, logW, err3 := pipe()
	if err := errors.Join(err1, err2, err3); err != nil {
		for _, f := range made {
			_ = f.Close() //nolint:errcheck // a pipe never handed out
		}
		return nil, nil, fmt.Errorf("proctree: SupervisorCommand: %w", err)
	}
	cmd := &exec.Cmd{
		Path: exe,
		Args: append([]string{cfg.Name, fmt.Sprintf("%s=%d", cfg.LeadingFlag, grace.Milliseconds()), "--"}, argv...),
		Env:  append(os.Environ(), cfg.Sentinel+"=1"),
		// A session of its own, so that no signal to the host's group or
		// terminal reaches it (0087 R3, R6); no Pdeathsig, since its end is the
		// host's end of file, not a signal (R71).
		SysProcAttr: &syscall.SysProcAttr{Setsid: true},
	}
	cmd.Stderr = logW
	cmd.ExtraFiles = []*os.File{hostR, linesW, stdio[0], stdio[1], stdio[2]} // fds 3 to 7: fdHost, fdLines, fdStdin, fdStdout, fdStderr
	return cmd, &HostPipes{HostEnd: hostW, Lines: NewLineReader(linesR), Log: logR, cmd: cmd,
		ends: [3]*os.File{hostR, linesW, logW}}, nil
}
