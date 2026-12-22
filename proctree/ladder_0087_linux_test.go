package proctree

import "testing"

// On Linux a group signal refused with EPERM falls back to each member of
// this process's user, signalled through a pidfd after a re-read on the
// handle; the rest are named. A group signal that succeeds may skip another
// user's members, so the listing after the SIGKILL names them too (0087 R83).
// Each case is a subtest, so each restores the system calls it replaced.
func TestLinuxGroupSignalRefusedFallback_0087(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		rep, evs, leader := perMemberCase(t, true)
		checkPerMember(t, "R83", rep, evs, leader)
	})
	t.Run("partial_delivery", func(t *testing.T) {
		rep, evs, _ := perMemberCase(t, false)
		if len(rep.Unsignalled) != 1 || rep.Unsignalled[0] != otherUser {
			t.Fatalf("[R83] the other user's member left by the SIGKILL is not named: %+v, %v", rep, evs)
		}
	})
}
