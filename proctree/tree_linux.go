package proctree

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The si_code of a child's waitid siginfo (sys/wait.h).
const (
	cldExited = 1
	cldKilled = 2
	cldDumped = 3
)

// watchExit returns once the leader has exited, leaving it unreaped:
// waitid with WNOWAIT (0087 R40). The siginfo it fills carries the leader's
// status, which it records (0087 R91).
func watchExit(t *Tree) error {
	var info unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, t.pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err == nil {
			t.status = statusOfSiginfo(&info)
		}
		return err
	}
}

// statusOfSiginfo is a child's waitid siginfo as a WaitStatus. x/sys names
// only si_signo, si_errno and si_code; si_status is the third 32-bit field
// of the union after them (si_pid, si_uid, si_status), which starts at the
// first offset aligned for a pointer: 16 on a 64-bit system, 12 on a 32-bit
// one.
func statusOfSiginfo(info *unix.Siginfo) *WaitStatus {
	union := uintptr(12)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		union = 16
	}
	status := *(*int32)(unsafe.Add(unsafe.Pointer(info), union+8)) //nolint:gosec // G103: the kernel's siginfo layout, which x/sys does not name
	switch info.Code {
	case cldExited:
		return statusOfWait(syscall.WaitStatus(uint32(status&0xff) << 8))
	case cldKilled:
		return statusOfWait(syscall.WaitStatus(uint32(status & 0x7f)))
	case cldDumped:
		return statusOfWait(syscall.WaitStatus(uint32(status&0x7f) | 0x80))
	}
	return nil
}

// listGroup lists the live members of group pgid through /proc, zombies
// dropped (0087 R67).
func listGroup(pgid int) ([]member, error) {
	d, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	names, err := d.Readdirnames(-1)
	_ = d.Close() //nolint:errcheck // a directory read only
	if err != nil {
		return nil, err
	}
	var out []member
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		st, err := readStat(pid)
		if err != nil || st.pgid != pgid || st.zombie {
			continue
		}
		uid, err := readUID(pid)
		if err != nil {
			continue
		}
		st.uid = uid
		out = append(out, st.member)
	}
	return out, nil
}

type procStat struct {
	member
	zombie bool
}

// readStat reads a process's group, state and start time from
// /proc/<pid>/stat (proc(5): fields 3, 5 and 22).
func readStat(pid int) (procStat, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return procStat{}, err
	}
	_, rest, ok := bytes.CutLast(b, []byte(")"))
	if !ok {
		return procStat{}, fmt.Errorf("proctree: /proc/%d/stat: no command field", pid)
	}
	f := bytes.Fields(rest)
	if len(f) < 20 {
		return procStat{}, fmt.Errorf("proctree: /proc/%d/stat: %d fields", pid, len(f))
	}
	pgid, err := strconv.Atoi(string(f[2]))
	if err != nil {
		return procStat{}, err
	}
	start, err := strconv.ParseUint(string(f[19]), 10, 64)
	if err != nil {
		return procStat{}, err
	}
	st := procStat{zombie: f[0][0] == 'Z' || f[0][0] == 'X'}
	st.pid, st.pgid, st.start = pid, pgid, start
	return st, nil
}

// readUID is a process's real user, the first of its status Uid line.
func readUID(pid int) (uint32, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0, err
	}
	for line := range bytes.Lines(b) {
		if rest, ok := bytes.CutPrefix(line, []byte("Uid:")); ok {
			f := bytes.Fields(rest)
			if len(f) == 0 {
				break
			}
			u, err := strconv.ParseUint(string(f[0]), 10, 32)
			return uint32(u), err
		}
	}
	return 0, fmt.Errorf("proctree: /proc/%d/status: no Uid line", pid)
}

// openPidfd opens a pidfd for pid.
func openPidfd(pid int) (int, error) { return unix.PidfdOpen(pid, 0) }

// signalMember signals one member of this process's user through a pidfd:
// the handle opened, the member's group and start time re-read while it is
// held, and the signal sent on it, so it cannot reach a reused pid (0087
// R83). A member whose pidfd cannot be opened is named in r.NoHandle and
// not signalled by its pid (0064-MADR X9); one gone since its listing is
// not.
func signalMember(m member, sig syscall.Signal, r *Report) {
	fd, err := sys.pidfdOpen(m.pid)
	if err != nil {
		if !errors.Is(err, unix.ESRCH) {
			r.NoHandle = addPid(r.NoHandle, m.pid) // X9: named, never signalled by pid
		}
		return
	}
	defer unix.Close(fd) //nolint:errcheck // a handle only
	st, err := readStat(m.pid)
	emit(Event{Op: "recheck", Pid: m.pid})
	if err != nil || st.zombie || st.pgid != m.pgid || st.start != m.start {
		return
	}
	emit(Event{Op: "member", Pid: m.pid, Sig: sigName(sig)})
	_ = unix.PidfdSendSignal(fd, sig, nil, 0) //nolint:errcheck // a member gone since is the goal
}
