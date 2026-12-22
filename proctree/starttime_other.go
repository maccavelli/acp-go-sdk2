//go:build !linux && !darwin

package proctree

import "errors"

// StartTime is the start time of process pid, an opaque value of which only
// equality matters: two reads of one process give one value, and a reused
// pid gives another (0087 R18, R57; 0064-MADR S18). On Linux it is field 22
// of /proc/<pid>/stat, in clock ticks since boot; on darwin kern.proc.pid's
// P_starttime, as seconds times 10^6 plus microseconds; elsewhere, as here,
// errors.ErrUnsupported.
func StartTime(int) (uint64, error) { return 0, errors.ErrUnsupported }
