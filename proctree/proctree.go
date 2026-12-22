package proctree

import "errors"

// ErrPgidSet is Prepare's refusal, on Unix, of a Cmd that would join a
// process group other processes share.
var ErrPgidSet = errors.New("proctree: SysProcAttr.Pgid is set; the process needs a process group of its own")

// ErrSuspended is Prepare's refusal, on Windows, of a Cmd the caller would
// start suspended itself, since Attach resumes it.
var ErrSuspended = errors.New("proctree: SysProcAttr.CreationFlags has CREATE_SUSPENDED; Prepare starts the process suspended itself")
