package proctree

import "golang.org/x/sys/unix"

// StartTime is the start time of process pid, an opaque value of which only
// equality matters: two reads of one process give one value, and a reused
// pid gives another (0087 R18, R57; 0064-MADR S18). On Linux it is field 22
// of /proc/<pid>/stat, in clock ticks since boot; on darwin kern.proc.pid's
// P_starttime, as seconds times 10^6 plus microseconds; elsewhere
// errors.ErrUnsupported.
func StartTime(pid int) (uint64, error) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, err
	}
	return kinfoMember(p).start, nil
}
