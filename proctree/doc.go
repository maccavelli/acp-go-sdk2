// Package proctree runs a process in a process group or job object of its
// own, so that ending it ends the processes it started: on Unix a process
// group whose ID is the process's, on Windows a job object that ends its
// processes when its last handle closes, and elsewhere the process alone.
// agentproc and clienthost share it
// (0041-MADR-close-the-gaps-the-consumers-wait-on.md, question 1;
// 0027-MADR-agent-process-helper.md), and a host that supervises tools of its
// own may import it
// (0064-MADR-export-the-process-tree-and-supervisor.md).
//
// Stability: beta. The API may change in a minor release, with a record that
// lists the change, and a host pins the exact module version: the Go
// toolchain does not enforce the label, so a host on @latest can meet a
// listed break in a minor release. The module's API check lists this
// package's incompatible changes and does not fail on them (the record
// above, S12).
//
// The package has three layers:
//
//   - The tree start: Prepare, with the options WithSession and
//     WithBreakaway, readies a Cmd before it starts, and SetDeathSignal gives
//     it the kernel's death signal where there is one. On Unix, StartLocked
//     starts and watches a Cmd from a goroutine locked to its thread until
//     the leader has exited, which a Linux Pdeathsig needs.
//   - The tree and its ladder: Watch, once the command has started, returns
//     the Tree whose leader's exit Exit reports unreaped, and whose End ends
//     the tree in one ladder at any end: on Unix SIGTERM and SIGCONT to the
//     group, a grace while live members remain (a process is live until
//     every one of its threads has exited, and one that cannot be read
//     counts as live), SIGKILL, and only then the reap; on Windows the job
//     frozen, its members listed and held, the job terminated, a wait for
//     every member, then the reap. What survives
//     SIGKILL is reported, and reaped off the call. Attach is the tree of a
//     process its caller reaps itself. EndGroup runs the ladder on a group
//     whose leader is not this process's child, while the caller's proof
//     holds.
//   - The supervisor, on Unix, a process of the host's own that ends a tree
//     for it. The host's main calls IfAsked first, which serves as the
//     supervisor when the Config's sentinel is set and returns at once
//     otherwise. The host builds the supervisor's command with
//     SupervisorCommand, starts it, calls HostPipes.Started, and reads its
//     protocol from HostPipes.Lines with a LineReader: ready, started or
//     failed, warn, stuck and exit, one line each, ProtocolVersion 1. The
//     supervisor starts the tool in a group of its own, and at any end — the
//     tool's exit, SIGTERM, SIGINT, SIGHUP, the host's end of file on
//     HostPipes.HostEnd, or a signal the runtime would dump on — runs the
//     ladder with the grace the host gave. On macOS a SIGILL sent with kill
//     is the runtime's crash, as a real fault is: the kernel delivers it
//     with a fault's si_code, so the runtime dumps its stacks to the
//     supervisor's log and exits 2 before the signal can be caught, no ladder
//     runs and no exit line is written. The supervisor writes stuck once the clock
//     has passed grace and WaitDelay after the end, and one listing more, so
//     a host that sent SIGTERM allows grace + 2 × WaitDelay before it
//     SIGKILLs the supervisor (0064-MADR X11b). StartTime reads the start
//     time a started line carries.
//
// The host's imported packages' init functions run in the supervisor before
// IfAsked: they must install no signal handler, open no terminal and write
// nothing to fds 0 to 2 (0064-MADR L3).
//
// Comments cite rows as 0087 R<n>: those are the rows of the host record that
// specified the ladder, which the record above links.
//
// A caller calls Prepare on the Cmd before starting it, and Watch once it has
// started; Terminate, Kill and End then act on the Tree Watch returns, and
// Release frees what it holds.
//
// # Test seams
//
// The ladder's timers come from the clock SetClock sets, which a test
// replaces with a FakeClock; NewTimer gives a caller's own timers from the
// same clock. SetHook sets a recording hook, which every tree calls at each
// step with an Event. Both are process-wide and beta, and only a test sets
// them. An Event's Op is one of a fixed vocabulary, which is part of this
// package's contract: "group", "leader", "recheck", "member", "grace",
// "wait", "exit", "reap", "job" and "unlock", as Event describes them. In
// the supervisor, a process of its own, a hook the host's main sets before
// IfAsked stays set, and may write each event to fd 2 as one line, "hook
// <op> <pid> <sig>", which the host reads from HostPipes.Log (0064-MADR L15).
package proctree
