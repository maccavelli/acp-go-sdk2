package proctree

import (
	"os/exec"
	"testing"
)

// Watch of a command not started, and Attach of no process, return an error
// and no tree, and dereference no nil pointer (0064-MADR L13).
func TestWatchRefusesUnstarted(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("[L13] a refusal panicked: %v", p)
		}
	}()
	for name, cmd := range map[string]*exec.Cmd{"not started": exec.Command("x"), "nil": nil} {
		if tr, err := Watch(cmd); err == nil || tr != nil {
			t.Errorf("[L13] Watch of a command %s = %v, %v; want an error and no tree", name, tr, err)
		}
	}
	if tr, err := Attach(nil); err == nil || tr != nil {
		t.Errorf("[L13] Attach(nil) = %v, %v; want an error and no tree", tr, err)
	}
}
