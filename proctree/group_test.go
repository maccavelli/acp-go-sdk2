package proctree

import (
	"errors"
	"testing"
	"time"
)

// recordingSys, where there are process groups, replaces the system calls
// with ones that record each group signal and send none, and list no
// member, for the test; it returns what reads the signals recorded.
// group_unix_test.go sets it; it is nil elsewhere.
var recordingSys func(t *testing.T) (sent func() []int)

// EndGroup refuses, sending nothing and calling no proof, a pgid of 1 or
// less and a nil proof; where there is no process group it returns
// errors.ErrUnsupported (0064-MADR U18). The refusals run only through the
// recording system calls, which never signal.
func TestEndGroupRefuses(t *testing.T) {
	if recordingSys == nil {
		if HasGroups {
			t.Fatal("[U18] no recording system calls where there are process groups: the test proves nothing")
		}
		called := false
		if r := EndGroup(100, time.Second, func() error { called = true; return nil }); !errors.Is(r.Err, errors.ErrUnsupported) || called {
			t.Fatalf("[U18] EndGroup here = %+v, proof called %v; want errors.ErrUnsupported and no call", r, called)
		}
		return
	}
	sent := recordingSys(t)
	for _, pgid := range []int{1, 0, -1} {
		called := false
		if r := EndGroup(pgid, 0, func() error { called = true; return nil }); r.Err == nil || called {
			t.Errorf("[U18] EndGroup(%d) = %+v, proof called %v; want a refusal and no call", pgid, r, called)
		}
	}
	if r := EndGroup(1<<30, 0, nil); r.Err == nil {
		t.Errorf("[U18] EndGroup with a nil proof = %+v, want a refusal", r)
	}
	if s := sent(); len(s) > 0 {
		t.Errorf("[U18] a refused EndGroup signalled the groups %v", s)
	}
}
