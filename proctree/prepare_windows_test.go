//go:build windows

package proctree_test

import (
	"errors"
	"os/exec"
	"reflect"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/maccavelli/acp-go-sdk2/proctree"
)

// TestPrepareRefusesSuspended pins 0064-MADR X3 on Windows: Prepare refuses,
// with ErrSuspended and the Cmd left as it was, a caller's CREATE_SUSPENDED,
// since Attach resumes the process; otherwise it adds CREATE_SUSPENDED to the
// caller's own SysProcAttr and keeps every other field. WithSession and
// WithBreakaway change nothing Prepare sets here. Each failure names its row.
func TestPrepareRefusesSuspended(t *testing.T) {
	callerAttr := func() *syscall.SysProcAttr {
		return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	}
	t.Run("a caller's CREATE_SUSPENDED refused", func(t *testing.T) {
		attr := callerAttr()
		attr.CreationFlags |= windows.CREATE_SUSPENDED
		want := *attr
		cmd := exec.Command("cmd.exe")
		cmd.SysProcAttr = attr
		if err := proctree.Prepare(cmd); !errors.Is(err, proctree.ErrSuspended) {
			t.Fatalf("[X3] Prepare = %v, want ErrSuspended", err)
		}
		if cmd.SysProcAttr != attr || !reflect.DeepEqual(*cmd.SysProcAttr, want) {
			t.Errorf("[X3] SysProcAttr after a refusal:\n got %+v\nwant %+v", *cmd.SysProcAttr, want)
		}
	})
	for _, c := range []struct {
		name string
		opts []proctree.Option
	}{
		{"caller fields kept", nil},
		{"WithSession and WithBreakaway change nothing", []proctree.Option{proctree.WithSession(), proctree.WithBreakaway()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			attr := callerAttr()
			want := *attr
			want.CreationFlags |= windows.CREATE_SUSPENDED
			cmd := exec.Command("cmd.exe")
			cmd.SysProcAttr = attr
			if err := proctree.Prepare(cmd, c.opts...); err != nil {
				t.Fatalf("[X3] Prepare: %v", err)
			}
			if cmd.SysProcAttr != attr {
				t.Fatalf("[X3] Prepare replaced the caller's SysProcAttr")
			}
			if !reflect.DeepEqual(*cmd.SysProcAttr, want) {
				t.Errorf("[X3] SysProcAttr after Prepare:\n got %+v\nwant %+v", *cmd.SysProcAttr, want)
			}
		})
	}
	t.Run("no SysProcAttr", func(t *testing.T) {
		cmd := exec.Command("cmd.exe")
		if err := proctree.Prepare(cmd); err != nil {
			t.Fatalf("[X3] Prepare: %v", err)
		}
		if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags != windows.CREATE_SUSPENDED {
			t.Errorf("[X3] SysProcAttr after Prepare = %+v, want CreationFlags CREATE_SUSPENDED alone", cmd.SysProcAttr)
		}
	})
}
