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
// The package has three layers, which the record above adds in phases:
//
//   - The tree start: Prepare, with the options WithSession and
//     WithBreakaway, readies a Cmd before it starts, and SetDeathSignal gives
//     it the kernel's death signal where there is one.
//   - The tree and its ladder: Watch, once the command has started, returns
//     the Tree whose leader's exit Exit reports unreaped, and whose End ends
//     the tree in one ladder at any end: on Unix SIGTERM and SIGCONT to the
//     group, a grace while live members remain, SIGKILL, and only then the
//     reap; on Windows the job terminated, then the reap. What survives
//     SIGKILL is reported, and reaped off the call. Attach is the tree of a
//     process its caller reaps itself. EndGroup runs the ladder on a group
//     whose leader is not this process's child, while the caller's proof
//     holds.
//   - The supervisor, a process of the host's own that ends a tree for it,
//     arrives with the record's third phase.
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
// "wait", "exit", "reap" and "job", as Event describes them.
package proctree
