//go:build !unix

package proctree

import (
	"errors"
	"time"
)

// ErrProofFailed is wrapped in EndGroup's Report.Err, with proof's error,
// when proof failed before a signal and nothing more was sent. EndGroup never
// calls proof here.
var ErrProofFailed = errors.New("proctree: the group's proof failed")

// EndGroup has no process group to end here: it returns a Report whose Err
// is errors.ErrUnsupported, and calls nothing (0064-MADR U18).
func EndGroup(int, time.Duration, func() error) Report {
	return Report{Err: errors.ErrUnsupported}
}
