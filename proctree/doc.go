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
//   - The tree: Attach, once the process has started, returns the Tree that
//     Terminate, Kill and End act on. The ladder that ends a tree in steps
//     arrives with the record's second phase.
//   - The supervisor, a process of the host's own that ends a tree for it,
//     arrives with the record's third phase.
//
// Comments cite rows as 0087 R<n>: those are the rows of the host record that
// specified the ladder, which the record above links.
//
// A caller calls Prepare on the Cmd before starting it, and Attach once it
// has started; Terminate, Kill and End then act on the Tree Attach returns.
package proctree
