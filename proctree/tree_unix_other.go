//go:build unix && !linux && !darwin

package proctree

import (
	"errors"
	"syscall"
)

// watchExit reaps the leader through Wait, on a Unix with no wait that
// leaves the leader unreaped in this package (0087 R38): the reap comes
// first here, and End then runs the whole ladder with the listing
// unsupported, which is R82's fail-safe (0064-MADR X5). The status is the
// reap's, and Terminate and Kill send nothing once it is done (L21).
func watchExit(t *Tree) error { return reapFirst(t) }

// listGroup cannot list a group here; the ladder fails safe (0087 R82).
func listGroup(int) ([]member, error) { return nil, errors.ErrUnsupported }

// openPidfd is unsupported here.
func openPidfd(int) (int, error) { return -1, errors.ErrUnsupported }

// signalMember has no listing to act on here.
func signalMember(member, syscall.Signal, *Report) {}
