---
status: accepted
date: 2026-12-21
decision-makers: the repository owner
consulted: "gobble-cli's 0087-MADR and 0087-PLAN (record pass 8, uncommitted, over `1a9ae0f`), read in full; gobble-cli's `internal/proctree` at `1a9ae0f` (identical to `5cc4f77`); this repository at `9f34f17`; the owner's rulings of 2026-12-10 (Q2, Q9, Q21), 2026-12-16 (Q25), 2026-12-19 and 2026-12-21 (D1 to D7), quoted in the rows; the coordinator's assessment and its missing-case review of this record (2026-12-19, X1 to X20, not committed); the second missing-case review (2026-12-21, record pass 2, blockers B1 to B8 and minors m1 to m14, not committed)"
informed: "gobble-cli (0087's P3 consumes this record), magic-cli-remote (a consumer of agentproc), the coordinator"
---

# Export the process tree, the ladder and the supervisor for host processes

*(Record pass 2, 2026-12-19: the missing-case review's X1 to X20, its lesser cases and its record defects, settled by the
owner's rulings of 2026-12-19 and by this pass. What changed from pass 1 is listed under "Record pass 2, 2026-12-19";
pass 1's superseded rows are under "Superseded at record pass 2". The record stays `proposed` until the owner accepts it.)*

*(Record pass 3, 2026-12-21: the second missing-case review's blockers B1 to B8, settled by the owner's rulings D1 to D7 of
2026-12-21, and its minors m1 to m14, settled by this pass except m5, which is open for the owner. What changed is listed
under "Record pass 3, 2026-12-21"; pass 2's superseded text is struck through in place and kept under "Superseded at record
pass 3".)*

*(Accepted 2026-12-21: the owner ruled X4b, **"Release waits for End (Recommended)"**, and accepted the record, **"Accept;
build it (Recommended)"**. The entries are under "Owner rulings at acceptance, 2026-12-21"; X4's superseded text is struck
through in place.)*

## Context and Problem Statement

gobble-cli's 0087 (stuck and orphaned tool runs) needs, for every Unix tool tree it starts, a process-tree service this SDK
does not export today: a start that ends the tree with the tool, a ladder that ends the tree whole at any end, and a
supervisor process that runs that ladder out of living reach of its caller. 0087's P1 built the ladder in gobble-cli's
`internal/proctree` (`5cc4f77`); its P3 (the supervisor, and since 0087's record pass 8 also the Windows start that its P6
held) cannot start before an export exists, and 0087's PLAN blocks P3 on this record and the owner's tag of it.

This repository ships part of it today, but not for this caller:

* `internal/proctree` (`9f34f17`, unchanged since `v1.38.0`) starts a process in a process group of its own on Unix
  (`tree_unix.go:19`-`:34`), in a job object on Windows with a suspended start, job assignment through the process handle and
  a thread-snapshot resume (`tree_windows.go:25`-`:136`), and elsewhere the process alone (`tree_other.go`, `!unix && !windows`).
  It also sets the Linux and FreeBSD death signal (`deathsig_pdeathsig.go`) and holds the two refusals (`proctree.go`). It is
  unexported; `agentproc` and `clienthost` share it through seven `.go` files. Its Windows job allows breakaway
  (`JOB_OBJECT_LIMIT_BREAKAWAY_OK`, `tree_windows.go:77`), which is right for an agent's tree and wrong for gobble's (0087 R4,
  R5). Its callers reap the leader themselves, then call `End()`, which SIGKILLs what is left of the group
  (`agentproc/agentproc.go:346`-`:347`, `clienthost/terminals.go:286`-`:291`; 0027 P8).
* The Unix ladder — wait without reaping (`waitid` `WNOWAIT`, darwin `kqueue` `NOTE_EXIT`), list-and-drop-zombies, `SIGTERM`
  then `SIGCONT`, a grace on a caller's clock, `SIGKILL`, per-member `EPERM` fallback, a report of what could not be done —
  exists only in gobble-cli's `internal/proctree` (`tree_unix.go`, 333 lines; `tree_linux.go`, `tree_darwin.go`,
  `tree_other.go`, `seams.go`, `tree_windows.go`, `doc.go`), built under 0087 P1 and tested there (`ladder_0087_*_test.go`,
  `job_0087_windows_test.go`). Its API is not acp's: `Prepare(*exec.Cmd)` overwrites `SysProcAttr` and returns nothing;
  `Attach(*os.Process)`; `Watch(*exec.Cmd)`, after which "the caller reaps only through End"; `Terminate()` and `Kill()`
  return nothing; `End(grace) Report`; `Release()`.
* The supervisor — the re-executed binary that starts the tool, holds the tool's streams, runs the ladder when the tool ends
  or the host dies, and reports the tool's raw wait status — does not exist anywhere yet. 0087 R57 designs it.

This repository declined to export a process-tree primitive before. 0041's "Not chosen" holds that an exported process-tree
primitive is not ACP's (`0041-MADR-close-the-gaps-the-consumers-wait-on.md`, "Not chosen, and why"), and 0042 kept it
declined. 0029 declines a supervising process on the ground that "a library has no binary of its own to run, and
re-executing the caller's would require its `main` to cooperate" (`0029-MADR-unix-client-death-pdeathsig.md`). Both
declinals are reversed here, by the owner's rulings of 2026-12-10 (Q2: "Export from acp-go-sdk2 (Recommended)"; Q21:
"acp-go-sdk2 (Recommended)" for where the supervisor lives) and of 2026-12-16 (Q25: "Tree start, ladder, supervisor
(Recommended)", re-confirming Q2), relayed in 0087-MADR's rulings table.

On 2026-12-19 the owner ruled how the two APIs meet: **"Adopt gobble's API; move acp onto it (Recommended)"**, and that
this repository's floor rises to Go 1.27 (**"Raise acp-go-sdk2's floor to 1.27"**, then **"go 1.27.5, matrix drops to one
Go (Recommended)"**), since the ladder calls `bytes.CutLast`, which go1.26.12 lacks. The floor is carried by
`0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md`'s amendment of 2026-12-19 (row X19 here).

The question this record answers: **what, exactly, does this repository export, in what shape, what becomes of its own two
callers, and what does the host keep?**

## Decision Drivers

* **One tree, two consumers.** gobble-cli and this repository's own `agentproc` and `clienthost` use one tree and one
  ladder; two copies would drift; the owner ruled the export once (Q2, Q25) and the shape (2026-12-19: gobble's API).
* **The host is not the SDK.** The SDK carries no gobble knowledge: no ledger, no registry, no `/ps`, no exit set, no host
  name outside the host-passed parameters, no 0087 row numbers in behaviour. gobble's records own gobble's policy.
* **The tool must not see the machinery.** The supervisor strips the dispatch sentinel; the tool's descriptors are 0, 1, 2
  and nothing else of the machinery's (0087 R57, R65, R69, R89).
* **A crash-proof tree start.** A host that dies leaves a supervisor that ends the tree (0087 R33, R63), and the tree
  carries no signal the host does not sign for (0087 R3, R71).
* **Plants move with the code.** A plant of code that lives in this repository runs here (0087 R76).
* **The v1 promise.** Exported API is only added. `agentproc`'s and `clienthost`'s exported shapes, including
  `ErrTerminated` and `ErrKilled`, which magic-cli-remote and gobble-cli consume, are kept; behaviour changes are recorded
  here, tested, and named in the release notes.
* **The record reverses two prior declinals, so it names them.** 0041 and 0029 stand as history; this record supersedes the
  passages, with dated notes there.

## Considered Options

* **A. Export one package, `proctree`, holding the tree start, the ladder and the supervisor**, on gobble's API, with this
  repository's callers moved onto it.
* **B. Port about 80 lines into gobble and export nothing.** gobble owns a second copy of the Windows start, the Unix ladder
  and the supervisor; this SDK keeps its internal copy. The two diverge on the first fix to either.
* **C. Export pieces piecemeal** (tree now, ladder never, supervisor never). Leaves 0087 blocked; the owner ruled the whole
  set (Q25).
* **D. Put the export in a new module.** A second module to version, tag and release for one consumer; the SDK is where
  both halves already live.

## Decision Outcome

Chosen option: **A**, because the owner ruled it (Q2, 2026-12-10; Q21, 2026-12-10; Q25, 2026-12-16, "Tree start, ladder,
supervisor"; 2026-12-19, "Adopt gobble's API; move acp onto it"), and because B and C were on the table in those rulings and
were not taken.

### What is exported

**One package, `proctree`, at the module root** (`github.com/maccavelli/acp-go-sdk2/proctree`). `internal/proctree` ceases
to exist; `agentproc` and `clienthost` import the exported package (S1). The package doc comment marks it **Stability:
beta**: the API may change in a minor release with a record, and a host pins the exact module version. *(2026-12-21, D7, the
owner: **"Beta, breaks reported (Recommended)"**.)* `proctree` stays beta while gobble-cli's 0087 is in flight, and is added to
`scripts/check_api.py`'s `REPORTED` list beside `unstable` and `remote`: `make api` lists its incompatible changes and does
not fail on them. A later record drops beta and moves `proctree` to `PACKAGES`, gated, once gobble-cli's 0087 P4 has landed
(S12). The beta label is a documentation convention the Go toolchain does not enforce: a host on `@latest` can meet a listed
break in a minor release, which is why a host pins the version. Cited rows in its
comments read `0087 R<n>`; the doc says once that those are the rows of the host record that specified the ladder, which
this record links; no host is named (S9).

**Layer 1 — the tree start** (promoted from `internal/proctree`, widened):

* `type Option`; `WithBreakaway()` — on Windows the job allows breakaway (`JOB_OBJECT_LIMIT_BREAKAWAY_OK`); the default is
  none (0087 R4, R5); a no-op elsewhere (S2). `WithSession()` — on Unix the start sets `Setsid` alone, so the tree leads a new
  session with no controlling terminal (0087 R6); a no-op on Windows (U6).
* `Prepare(cmd *exec.Cmd, opts ...Option) error` — acp's preserving contract (X3): it keeps every field the caller set in
  `SysProcAttr` (`Setsid`, `Pdeathsig`, `Credential`, `Noctty`, `CreationFlags`); refuses a set `Pgid` with `ErrPgidSet`;
  sets `Setpgid` unless `Setsid` is set (after `setsid` a `setpgid` fails with `EPERM`); on Windows starts the process
  suspended and refuses a caller's `CREATE_SUSPENDED` with `ErrSuspended`; elsewhere does nothing.
* `SetDeathSignal(cmd *exec.Cmd)` — Linux and FreeBSD `Pdeathsig: SIGKILL` unless the caller chose one; nothing elsewhere
  (kept from `internal/proctree`, exported because `agentproc` uses it and `StartLocked` does).
* ~~`StartLocked(cmd *exec.Cmd, opts ...Option) (t *Tree, unlock func(), err error)` — the locked start (0087 R71, U71): locks
  the calling goroutine to its OS thread, calls `Prepare` and `SetDeathSignal`, starts the command, and `Watch`es it. The
  caller keeps that goroutine until `<-t.Reaped()` (X8) and then calls `unlock`; on any failure the thread is unlocked before
  it returns. The lock covers start to reap, which a Linux `Pdeathsig` needs.~~ *(Superseded 2026-12-21, D2.)*
* `StartLocked(cmd *exec.Cmd, opts ...Option) (*Tree, error)` — the locked start (0087 R71; U71 as amended by U71b; the
  owner, 2026-12-21, D2: **"Return when End returns (Recommended)"**). It starts a goroutine of its own, which locks itself to
  its OS thread, calls `Prepare` and `SetDeathSignal`, starts the command and `Watch`es it, and hands the result back;
  `StartLocked` returns as soon as the start and the `Watch` are done, or failed. The owning goroutine stays locked until
  `<-t.Exit()` closes, then unlocks and ends; on a failed start it unlocks at once. A Linux `Pdeathsig` acts on the leader
  only, and once the leader has exited it has nothing left to act on, so a lock held to `Exit` covers all it can; holding it
  to the reap bought nothing and kept a caller from returning past a survivor of SIGKILL (0087 R84). The caller never holds
  a lock and gets no `unlock`. A `cmd` already started is refused with `exec`'s error, the thread unlocked (L13).
* The Windows start: `Watch` and `Attach` create a kill-on-close job (0087 R4, U4), assign the process through the handle
  `os.Process.WithHandle` gives, then resume it by a thread snapshot (0087 R5, U5). `Watch` waits on that handle, duplicated
  with `SYNCHRONIZE`, never on a process opened by its pid (L6). `AttachDelay` (an `atomic.Int64`, zero but in a test) stays
  exported as the late-assignment test seam R5's test needs.
* `HasGroups`, `HasTree`, `ErrPgidSet`, `ErrSuspended` as today.

**Layer 2 — the ladder and the `Tree`** (ported from gobble-cli `5cc4f77`, 0087 P1, merged with acp's tree):

* `Watch(cmd *exec.Cmd, opts ...Option) (*Tree, error)` — the leader's exit is watched without reaping it; the caller reaps
  only through `End`. `Attach(p *os.Process, opts ...Option) (*Tree, error)` — a tree whose leader the caller reaps; its
  `End` sends SIGTERM to the group once on Unix and terminates the job on Windows, never waits and never reaps; its `Exit` and
  `Reaped` are nil channels (S20). *(Record pass 3, m6.)* `Watch` of a `cmd` whose `Process` is nil (not started) and
  `Attach(nil)` return an error and make no tree; neither dereferences a nil pointer (L13).
* `(*Tree).Exit() <-chan struct{}` — closed when the leader has exited, unreaped. `(*Tree).Reaped() <-chan struct{}` — closed
  once the leader has been reaped, on `End`'s call or off it (X8).
* `(*Tree).Terminate() error` and `(*Tree).Kill() error` — acp's error-returning shapes (X2). On Unix each signals the group
  under the lock the reap takes, never after the reap, with the per-member fallback on `EPERM`; `Kill` also signals the leader
  itself. On Windows `Terminate` returns `errors.ErrUnsupported` (no signal exists) and `Kill` terminates the job, falling back
  to the process. Elsewhere `Terminate` returns `errors.ErrUnsupported` and `Kill` kills the process. *(Record pass 3, m7.)*
  On Unix, once `End` has returned or the leader has been reaped, `Terminate` and `Kill` send nothing and return nil, as
  today's `ESRCH`-is-nil does (L14).
* `(*Tree).End(grace time.Duration) Report` — on a `Watch` tree, the ladder (0087 R7): SIGTERM then SIGCONT to the group
  (R62); a wait up to `grace` on the clock seam while the leader or a live member other than a zombie remains (R67), a group
  it cannot list counting as live (R82); SIGKILL; the reap, after the last group signal (R40); what is still there `WaitDelay`
  after the SIGKILL is reported and reaped off the call (R84). On darwin the signal serialises against the reap under one
  mutex (R39). A second `End` returns the first's report. On Windows, the job terminated, then the reap (R4: no grace),
  ~~unbounded~~ *(2026-12-21, D1, R92':)* bounded by `WaitDelay`: a leader still running `WaitDelay` after `TerminateJobObject` is
  named in `Survivors`, `End` returns, and the wait and the reap go on off the call, `Reaped` closing once they are done.
  *(2026-12-21, D1, R91':)* Whenever the leader has exited by the time `End` returns, `Report.Status` carries its wait
  status, whether or not the reap went off the call: on Linux from the `waitid` `WNOWAIT` siginfo the watcher already
  receives (`si_code` `CLD_EXITED`, `CLD_KILLED` or `CLD_DUMPED` with `si_status`), on darwin from `NOTE_EXITSTATUS` on the
  same kqueue registration, on other Unix and `tree_none.go` from the reap, which comes first there, and on Windows from
  `GetExitCodeProcess`. While the leader still runs it is nil (unknown); it is never an invented 0.
* `(*Tree).Release()` — closes the Windows job's handle once; a no-op on Unix; ~~after it every method is a no-op under the
  tree's lock (X4)~~ *(2026-12-21, the owner: **"Release waits for End (Recommended)"**; X4 as amended by X4b:)* on Windows it
  takes the tree's lock, so it waits for an in-flight `End` or `Kill` and closes the handle after it; after it `Terminate`,
  `Kill` and a second `Release` do nothing, and a later `End` terminates nothing but still waits for and reaps the leader.
  `End` terminates and never closes.
* ~~`Report{Err error; Unsignalled []int; NoHandle []int; ListErr error; Survivors []int}`~~ *(2026-12-21, D1:)*
  `Report{Err error; Status *WaitStatus; Unsignalled []int; NoHandle []int; ListErr error; Survivors []int}` and
  `Report.String()`: `NoHandle` names own-user members the Linux fallback could not signal because no pidfd could be opened
  (X9); `Status` is the leader's status of row R91'. `WaitStatus{Code int; Signal syscall.Signal; Exited bool; CoreDumped bool}` (L1) moves from the
  Unix-only protocol file to one built on every GOOS, since `Report` carries it; on Windows only `Code` and `Exited` are set.
* `EndGroup(pgid int, grace time.Duration, proof func() error) Report` — *(2026-12-21, D3, the owner: **"Export a
  proof-gated group ladder (Recommended)"**; row U18)* the ladder on a process group whose leader is not the caller's
  child, for 0087 R18 ("Prove, then ladder"). `proof` is the caller's check that the group is still the one it means (gobble
  compares the leader's pid and `StartTime` with its `started` line); `EndGroup` calls it at once before every signal it
  sends — SIGTERM, SIGCONT, SIGKILL, and each per-member fallback signal (R41, R83) — recording a `recheck` event on the hook
  each time. While `proof` returns nil the ladder runs as `Watch`'s does: SIGTERM then SIGCONT to `-pgid`, a wait up to
  `grace` on the clock seam while the group lists a live member other than a zombie (R67; an unlistable group counts as live,
  R82), SIGKILL, then a wait up to `WaitDelay` for the listing to show none, the rest named in `Survivors` (R84). When
  `proof` returns an error, nothing more is signalled and `Report.Err` wraps the new `ErrProofFailed` with it. It never waits
  on or reaps a process (none is its caller's child) and returns no `Tree`. It refuses, signalling nothing and calling no
  `proof`, a `pgid` of 1 or less (a `kill(-1)` or `kill(0)` would reach far beyond the group) and a nil `proof`. On other
  Unix the listing is unsupported (`ListErr`, the full grace, R82). On Windows, js, wasip1 and plan9 it returns
  `Report{Err: errors.ErrUnsupported}` and calls nothing.
* `WaitDelay = 2 * time.Second`, exported as the ladder's documented post-SIGKILL bound, which the supervisor uses too; there
  is no exported `KillGrace` (X6).
* The test seams, exported and documented as such, beta, process-wide (X7): `Clock`, `Timer`, `NewTimer`, `SetClock`,
  `FakeClock`; `Event` and `SetHook`, the recording hook. The `sys` indirection stays unexported; this package's own tests
  replace it, and it gains the pidfd open (X9). *(Record pass 3:)* the hook's `Event.Op` vocabulary is a contract, stated in
  the package doc and in S19: `group`, `leader`, `recheck`, `member`, `grace`, `wait`, `exit`, `reap`, `job`, and `unlock`
  (new, U71b: `StartLocked`'s owning goroutine released its thread). In the supervisor, a process of its own, the hook is
  observed by the pattern of L15: the host's (or the test binary's) `main` calls `SetHook` before `IfAsked` with a hook that
  writes each event to fd 2 as one line, `hook <op> <pid> <sig>`, which reaches the host through `HostPipes.Log`.
* Platforms (X5): Linux and darwin as ported; other Unix (FreeBSD and the rest) watch the leader by `cmd.Wait`, so the leader
  is reaped first, as R38 records for those systems, and `End` then runs the full ladder with the listing unsupported, which
  is R82's fail-safe: full grace, then SIGKILL to the group, `ListErr` set; js, wasip1 and plan9 build through
  `tree_none.go` (`!unix && !windows`), which has the whole API: `Watch`'s goroutine reaps with `cmd.Wait`, `End` kills the
  process if it has not exited and returns the wait's error.

**Layer 3 — the supervisor** (new; 0087 R57-R69, R85, R89, R90, R80 as far as the SDK owns them; Unix only):

* **The hook** (S4): `IfAsked(cfg Config)`, called first in the host's `main`, before anything else sets up signal handling or
  opens files. It returns only when the dispatch sentinel (an environment variable the host names) is not set. When it is
  set: with descriptors 3 and 4 both pipes (`fstat`, `S_IFIFO`) it serves the supervisor and exits the process (0 after
  `exit`, R16); without them it writes one message to standard error naming the variable to unset and exits 2 (0087 R89,
  S7). It never returns under the sentinel. On a system other than Unix the sentinel is refused the same way, exit 2 (L4).
* **`Config`**: `Sentinel`, `LeadingFlag`, `Name` (strings), and `BuildID func() string` — the host's own identity function,
  which the supervisor, being the host's binary re-executed, calls to fill its `ready` line, and which the host compares
  (0087 R75, R80; S5). A build id is one token of printable ASCII without spaces, at most 256 bytes; any other value ends the
  supervisor before `ready`, which the host reads as a failed start. *(Record pass 3, m2; row L10.)* A `Config` is valid
  when `Sentinel`, `LeadingFlag` and `Name` are non-empty, `Name` is at most 15 bytes (Linux's `comm` keeps 15) and `BuildID`
  is not nil; `IfAsked` panics on an invalid `Config` at once, before it reads the environment, so the host's first run
  shows the mistake. The sentinel counts as set when the variable is present, whatever its value (`os.LookupEnv`, not
  `Getenv`).
* **The host's half** (X16): `SupervisorCommand(cfg Config, exe string, grace time.Duration, argv []string, stdio [3]*os.File)
  (*exec.Cmd, *HostPipes, error)` builds the supervisor's command: `Path` the host's executable, argv `cfg.Name`, then
  `cfg.LeadingFlag=<grace-ms>`, then `--`, then the tool's argv verbatim; the environment the caller's plus the sentinel; a new
  session (`Setsid`, 0087 R3, R6), no `Pdeathsig` (R71); its stdin and stdout the null device; its stderr a pipe; `ExtraFiles`
  in the protocol's order (fd 3 the read end of the host's pipe, fd 4 the write end of the lines pipe, fds 5, 6, 7 the tool's
  stdin, stdout, stderr). `HostPipes` returns the host's ends: `HostEnd` (closing it, or the host's death, is the supervisor's
  end-of-file signal), `Lines` (a `*LineReader` over fd 4) and `Log` (the supervisor's stderr, for the host's log). The caller
  sets `Dir` and starts it. The fd numbers are unexported constants used only by the two halves. *(Record pass 3, m2; row
  L10.)* `SupervisorCommand` returns an error and no command for an invalid `Config`, an empty `exe`, an empty `argv`, a nil
  entry in `stdio` (an `ExtraFiles` hole would leave the tool's fd 0, 1 or 2 closed, for its next open to take), or a `grace`
  below 1 ms (which the millisecond flag would round to 0).
* **The supervisor's run**, in this order:
  1. `signal.Notify` for SIGPIPE first (X12), then SIGTERM, SIGINT and SIGHUP (R61) and, on Linux, SIGCHLD (R85); never
     `signal.Ignore`. ~~SIGQUIT is not handled: the runtime's dump goes to fd 2, the host's log, and the supervisor exits 2 with
     no ladder, as `killall -9` would; the host takes Q10's path (L5).~~ *(2026-12-21, D4, the owner: **"Catch all, dump,
     ladder (Recommended)"**; L5 amended.)* Also notified: SIGQUIT, SIGABRT, SIGSYS, SIGTRAP and SIGILL, and on Linux
     SIGSTKFLT, the signals the Go runtime would otherwise turn into a dump and exit 2 with no ladder when they are sent with
     `kill`. Each is an end (the latch of step 7) that first writes every goroutine's stack (`runtime.Stack(buf, true)`) to
     fd 2, the host's log, then runs the ladder as any end does, writes `stuck` and `exit` as step 11 says, and exits 2, not 0,
     once the survivors are gone. A synchronous fault in the supervisor's own code is still the runtime's crash (Q10's path).
  2. Mark every descriptor from 3 up close-on-exec (`F_SETFD`, over `/dev/fd`, or `/proc/self/fd` on Linux), never closing
     one, since the runtime holds some (X14, R65). A failed mark ends the supervisor before `ready` (R90).
  3. Linux: write `cfg.Name` to `/proc/self/comm`, which names the thread-group leader whatever thread runs it (X15, R61);
     set `PR_SET_CHILD_SUBREAPER` (R63). A refusal of either is one `warn` line, and the run goes on (R90).
  4. Parse its own argv: exactly `cfg.LeadingFlag=<grace-ms>`, then `--`, then the tool's argv (the first `--`; a `--` among
     the tool's arguments stays the tool's, R57). A malformed self-invocation ends it before `ready` with one line on fd 2.
  5. Remove the sentinel from its environment (R69).
  6. Write `ready <protocol-major> <build-id> <grace-ms>`.
  7. A latch (X13) records any end — SIGTERM, SIGINT, SIGHUP, or end of file on fd 3 — from here on. If it is set before the
     tool's start, the tool is not started, nothing more is written, and the supervisor exits 0. *(Record pass 3, m4; row
     L12.)* The latch is set once: a second end (SIGTERM then fd 3's end of file, a double SIGINT, `killall` during the
     ladder) starts no second ladder and changes nothing but the exit code of D4's signals, which is 2 whenever one of them
     arrived.
  8. Start the tool in a group of its own (`Prepare`), no `Pdeathsig`, its stdio fds 5, 6, 7, its directory the supervisor's
     own. A start that fails writes `failed <text>` in place of `started` and the supervisor exits 0 (X10). Otherwise `Watch`
     it, write `started <pid> <start time>` (`StartTime`), and close its own copies of fds 5, 6 and 7 (R65). An end latched
     during the start runs the ladder at once. *(Record pass 3, m3; row L11.)* If `StartTime` fails (a `/proc` read error;
     `errors.ErrUnsupported` on other Unix), the line is `started <pid> 0` and one `warn` line names the error; 0 means "no
     start time", which a host reads as no proof (0087 R18 then reports only).
  9. While the tree runs, on each SIGCHLD (Linux), list its children (`/proc/self/task/*/children`) and reap by pid with
     `WNOHANG` each adopted child the listing shows a zombie, never the leader (R85).
  10. At any end — the latch, or the leader's exit — run the ladder with the grace from its argv (R54), the leader's reap held
      until, on Linux, the end's rounds of R85 are done: list, SIGKILL every adopted child, reap each by pid, until a listing
      shows no child but the leader; then reap the leader (R40, R63). Never `wait4(-1)` or `waitid(P_ALL, …)`.
  11. If the report names survivors, write `stuck <pid>[ <pid>…]` once (X11). Write `exit <raw wait status>` ~~when the leader
      is reaped~~ *(2026-12-21, D1, R91':)* as soon as the leader's status is known: when the ladder returns with
      `Report.Status` set, whether or not the reap went off the call, so a survivor no longer withholds the tool's status from
      the host; if the leader is itself a survivor, when it exits. A siginfo status is encoded as the `wait(2)` word
      (`CLD_EXITED`: code << 8; `CLD_KILLED`: the signal; `CLD_DUMPED`: the signal | 0x80). Exit 0 only once the survivors are
      gone, so they keep their reaper (2 after a signal of D4). Every write error after fd 3 has read end of file is ignored
      (X12). The tool's status is never re-raised (R16).
      *(2026-12-21, D5, the owner: **"R58 waits grace + 2×WaitDelay (Recommended)"**; row X11b.)* The supervisor's time to
      `stuck`: measured from its receipt of the end, the ladder sends SIGKILL at most `grace` later, and `stuck` is written
      one `WaitDelay` and one listing after the SIGKILL, so by `grace + WaitDelay +` one listing. A host that sent SIGTERM
      must allow `grace + 2 × WaitDelay` before it SIGKILLs the supervisor (gobble-cli's 0087 R58, amended there); the second
      `WaitDelay` is the margin for the signal's delivery and the listing. With the exported `WaitDelay` of 2 s the host
      waits `grace + 4 s`.
* **The wire format, v1** (S17). The supervisor's argv as above. Lines on fd 4, one per line, LF-terminated, UTF-8, at most
  4096 bytes with the LF (L2):

  ```text
  ready <protocol-major> <build-id> <grace-ms>   once, before the tool starts
  started <pid> <start-time>                     once, after the tool's start
  failed <text>                                  in place of started, when the tool cannot be started; then exit 0
  warn <text>                                    any time
  stuck <pid>[ <pid>...]                         at most once, after the post-SIGKILL wait
  exit <status>                                  last, once, when the tool started; the decimal raw wait status word
  ```

  `warn` and `failed` text has CR and LF replaced by spaces and invalid UTF-8 by U+FFFD at encoding, and is cut on a rune
  boundary to fit the line bound; all fd 4 writes go through one mutex. The decoder refuses an unknown verb, a malformed field
  and an over-long line (`ErrLineTooLong`); the host treats each as R57's malformed line. `ProtocolVersion = 1`; a `ready`
  whose major differs is a failed start (S6). `DecodeExit(status uint32) WaitStatus` with `WaitStatus{Code int; Signal
  syscall.Signal; Exited bool; CoreDumped bool}` splits the word as `wait(2)` does; both sides call it (L1).
* **`StartTime(pid int) (uint64, error)`** (S18): `/proc/<pid>/stat` field 22 on Linux; on darwin `P_starttime` from
  `unix.SysctlKinfoProc("kern.proc.pid", pid)`, as seconds times 10^6 plus microseconds, the value the ladder's
  `kinfoMember` already computes; `errors.ErrUnsupported` elsewhere. The value is opaque: only equality matters. (No cgo:
  `golang.org/x/sys@v0.49.0/unix` has no `proc_pidinfo` wrapper.)
* **Encoders and decoder**: `EncodeReady`, `EncodeStarted`, `EncodeFailed`, `EncodeWarn`, `EncodeStuck`, `EncodeExit`;
  `NewLineReader(r io.Reader) *LineReader`, `(*LineReader).Next() (Line, error)`. Fuzzed here as `FuzzSupervisorProtocol`,
  which 0087's gate g14 names `FuzzSupervisorProtocol_0087` (the name map below). *(Record pass 3, m1; row L9.)* At the end
  of the stream `Next` returns `io.EOF` after a final LF, and `io.ErrUnexpectedEOF` for a last line with no LF (a
  supervisor killed mid-write); that partial line is never returned as a line. A host that reads either before an `exit`
  line treats it as R57's failed supervisor.

**What the host keeps**: the registry, the ledger and sweep, `/ps` and the exit set, the bounds at their sources (0087 R9,
R11, R15), `KillGrace` and its other graces, the run directory and its link, the comparison of the `ready` build id with its
own, the main program's call of `IfAsked` with its parameters, *(record pass 3, D3)* 0087 R18's proof function (the
comparison of the `started` line's pid and start time, a start time of 0 being no proof, L11) and its call of `EndGroup`,
whose ladder is this package's, and every test and plant of its own code. No `tool/supervise`
package is made anywhere (0087 R59). The host's imported packages' `init` functions run in the supervisor before `IfAsked`;
the host keeps them from installing signal handlers, opening terminals or writing to fds 0 to 2 (L3).

### What becomes of `agentproc` and `clienthost` (X1, X2, X4, L7, L8)

Both move to `Watch` (the owner, 2026-12-19: **"Move acp's callers onto Watch"**):

* `agentproc`: the `agent` interface's `wait() error` and `end()` become `exited() <-chan struct{}` and `reap() error`.
  A child's `exited` is `tree.Exit()`; its `reap` is `tree.End(0).Err`, then `tree.Release()`. The watcher, on `run`'s locked
  goroutine, waits on `exited`, marks the agent exited under `p.mu` (so Close's steps send nothing from then on), reaps, records
  the result, and closes `done`; `run` then ~~blocks on `<-tree.Reaped()` before it unlocks its thread (X8)~~ *(2026-12-21,
  D2; X1b)* unlocks its thread once `tree.Exit()` has closed, and does not wait for `Reaped`. `Wait` and `Close` return
  when `End` returns: with an own-user member that survives SIGKILL (a descendant in uninterruptible sleep) the reap goes on
  off the call, and the result is the leader's status from `Report.Status` (R91'). When `Report.Err` is nil and `Status` is
  a non-zero exit or a signal, `reap` returns an error whose text is what `os.ProcessState.String` gives (`exit status 3`,
  `signal: killed`); it is not an `*exec.ExitError`, which only `cmd.Wait` can make (named in the release notes). Close's steps
  read the agent's exit, not `done`: `exitedWithin` selects on `exited`. The in-process agent maps its serve function's end to
  both. `attachTree` becomes `watchTree`, `proctree.Watch` with `WithBreakaway()`, which keeps 0030's breakaway job.
* `clienthost`: `start` calls `proctree.Watch(cmd, proctree.WithBreakaway())` (L7: the terminal keeps today's breakaway job);
  `wait` waits on `tree.Exit()`, sets `ended` under `term.mu`, then calls `tree.End(0)` **outside** `term.mu` (L8), takes the
  status from the reap, and calls `tree.Release()`. *(2026-12-21, D1, D2; X1b)* When the reap went off the call, the
  terminal's `ExitCode` and `Signal` come from `Report.Status` (R91'), and the terminal's exit is recorded when `End`
  returns, not at the reap.
* **The grace at the leader's own exit is 0.** `End(0)` sends SIGTERM and SIGCONT to what is left of the group, finds it empty
  or SIGKILLs it at once, then reaps: what 0027 P8 asked (a leftover dies with its agent or command) with the reap after the
  last group signal (R40) and R67's empty-group check. Close's own steps already gave the agent its grace.
* **Tests that pinned the old order** (the leader reaped before the group's SIGKILL): `TestStderrHeldByDescendant`
  (`agentproc/agentproc_test.go:271`) expected `exec.ErrWaitDelay` because the descendant holding `Cmd.Stderr` was killed only
  after the reap. Under `Watch` the descendant is in the group and dies before the reap, so the writer is released by the
  kill. Its assertion becomes: `Close` returns within the first step, with neither `ErrTerminated` nor `ErrKilled`, and without
  `exec.ErrWaitDelay`. `WaitDelay`'s path keeps its test in a new `TestStderrHeldByEscapedDescendant`, whose descendant
  leaves the group (a new `parent-stderr-escape` helper mode, Unix only, as `parent-escape` is) and holds the writer: `exec.ErrWaitDelay`, no signal, as today.
  `TestEscapedDescendantDoesNotHoldWait`, `TestTapKeepsCloseEnding`, `TestKillClosesAtOnce`, `TestDescendantsEnded`,
  `TestCloseLadder`'s Windows assertions (`agentproc_test.go:239`-`:243`, `:254`-`:260`) and `clienthost`'s
  `TestTerminalEndsTree` run unchanged.
* Neither caller surfaces `Report`'s `Survivors`, `Unsignalled`, `NoHandle` or `ListErr` in v1.39.0: they have no logger, and
  their exported shapes do not change (a follow-up, out of scope here).

### Plants move with the code (0087 R76; X17, X18)

Every plant whose code is this package's runs in this repository's PLAN, on a scratch clone of the phase's head, never in the
tree, each on the host its killing test runs on, each failure naming its row: P1 the start's that need no `Tree` (PL6,
PL-X3); P2 the ladder's thirteen (PL39a, PL39b, PL40, PL41, PL54b, PL62, PL66a, PL66b, PL67, PL82, PL83a, PL83b, PL84a), the
Windows start's, whose tests need P2's `Tree` (PL4, PL5, PL-S2a, PL-S2b, PL-L6, PL-L7), and the merge's (PL-X1a, PL-X1b,
PL-X2, PL-X4, PL-X5, PL-X6, PL-X7, PL-X8, PL-X9); P3 the supervisor's
(PL3d, PL16a, PL54, PL57a, PL57b, PL57c, PL61a, PL61b, PL61d, PL63, PL65a, PL65b, PL69, PL71a, PL71b, PL71c, PL85a, PL85b, PL89,
PL90a, PL90b, PL-S5, PL-S6, PL-L2, PL-L4, PL-X10, PL-X11, PL-X12, PL-X13, PL-X14, PL-X15, PL-X16). Two depart from the review's
list, by X16: PL3d (the supervisor left in the host's group) and PL71c (`Pdeathsig` on the supervisor) change
`SupervisorCommand`, which is now this package's, so they move here. And PL4 and PL5, which the review put in P1, run in P2,
where the `Tree` their tests need exists. gobble-cli keeps the plants of its own code (among the supervisor's rows PL3b,
PL16b, PL17a, PL17b, ~~PL18a, PL18b,~~ PL58, PL59a, PL59b, PL61c, PL75, PL76, PL80a, PL80b, PL84b), and its own tests of every
row as integration guards, plus
`TestTreeLadderSupervisorFromSDK_0087` and `TestLadderMovedToSDK_0087` in its P3. Every moved plant runs again at the tag
candidate (X18). No `replace` directive and no `go.work` reaches this module from gobble, in a tree or in a plant run (S11);
the consumer run of X20 uses a `go.work` that lives only in its scratch directory, which is the owner's reading of R76.

*(Record pass 3, 2026-12-21.)* Four more of gobble's plants move here with the code they break: PL18a and PL18b (D3, the
group ladder `EndGroup`, row U18) and PL91 and PL92 (D1, rows R91' and R92'), all in P2. gobble keeps the plant of its own
proof function (the start time not compared) under a name of its own. This pass adds 37 plants so that every decided row
and every test of a row has one that kills it (m8, m9 and the new rows): P1 PL-S12, PL-X3b; P2 PL91, PL92, PL18a, PL18b,
PL-U18c, PL-X1c, PL-X1d, PL-L13, PL-L14, PL-S3a, PL-S3b, PL-S3c, PL-S19, PL-S20, PL-X3c, PL-X3d, PL-X8b, PL-L8, PL-U4b; P3
PL71d, PL-L13b, PL-X11b, PL-L5, PL-L9, PL-L10, PL-L10b, PL-L11, PL-L12, PL-L15, PL-S4, PL-S17, PL-S18, PL-L1, PL-X13b,
PL91b. ~~The open row X4b proposes two more (PL-X4b, PL-X4c), tabled only once the owner decides it.~~ *(2026-12-21, X4b
decided:)* X4b adds two more in P2, PL-X4b and PL-X4c, both Windows, now tabled. Each is in
its row's Plant column and the PLAN's phase table, with its host by the PLAN's host plan of record pass 3 (D6).

### Versioning

The next tag is a minor release, `v1.39.0` (or the next free minor when P4 runs), cut by the owner; nothing here tags. It
carries 0063's floor at `go 1.27.5` (X19), and its release notes name `agentproc`'s and `clienthost`'s behaviour changes (X1;
*record pass 3:* X1b's return past a survivor, whose error is not an `*exec.ExitError`), and `proctree`'s beta status with
`make api`'s listing of its changes (S12, D7).

### Amendments carried here

0041's "Not chosen" entry and 0029's supervising-process passage each gain a dated note pointing at this record. 0030's
breakaway discussion is untouched: the job's breakaway becomes an option, and `agentproc` and `clienthost` pass it.

## State Table

Rows by section: S, pass 1's rows as amended at record pass 2; X, the owner's rulings of 2026-12-19 on the review's cases;
L, the review's lesser cases; U, the 0087 rows whose code this package carries. Phases: P1 the move and `Prepare`, P2 the `Tree`, the ladder,
the Windows start and the callers, P3 the supervisor, P4 records, plant re-runs, the consumer run and the tag. *(Record pass
3, 2026-12-21:)* R91' and R92', 0087's R91 and R92 carried into the export (D1); U18, 0087 R18's group ladder (D3); X1b,
U71b and X11b, the owner's D2 and D5; X4b, ~~open~~ decided by the owner at acceptance, 2026-12-21 (m5); L9 to L15, the second review's minors m1 to m4, m6, m7 and m12.
Rows amended in place, their pass 2 text struck through: S12 (D7), S19 (m9), X1 and X8 (D2), X5 (m9), X11 (R91'), L5
(D4), U71 (D2); plants added to S3, S4, S17, S18, S20, X3, X8, X13, L1, L8, U4 (m8).

| Row | Input or condition | Status | Outcome | Test (phase) | Plant |
| :--- | :--- | :--- | :--- | :--- | :--- |
| S1 | where the package lives | decided (this record) | `proctree` at the module root; `internal/proctree` moved, not duplicated | gate: `git grep -n 'internal/proctree' -- '*.go'` empty, `go list ./proctree` exits 0 (P1) | — |
| S2 | a Windows job's breakaway | decided (0087 R4, R5) | no breakaway by default; `WithBreakaway()` allows it; `agentproc` and `clienthost` pass it | `TestJobNoBreakawayByDefault`, `TestJobBreakawayOption` (Windows, P2) | PL-S2a: `BREAKAWAY_OK` always set; PL-S2b: the option ignored |
| S3 | the ladder's semantics | decided (0087 R7, R39-R41, R62, R66, R67, R82-R84) | ported from gobble-cli `5cc4f77` with its tests, `KillGrace` replaced by a test-local `testGrace` (X6) | `TestGroupSignalsBeforeReap_0087`, `TestLadderContinuesStoppedMember_0087`, `TestLadderSeesZombieOnlyGroupAsEmpty_0087`, `TestLadderUnlistableGroupFailsSafe_0087`, `TestSurvivorOfSIGKILLReported_0087`, `TestStopAfterEndIsNoop_0087`, `TestSignalNeverAfterReap_0087` (both Unix); `TestLinuxGroupSignalRefusedFallback_0087` (Linux); `TestEPERMPerMemberFallback_0087`, `TestNoteExitAttach_0087` (darwin); `TestLadderGraceIsCallerProvided_0087`, `TestTerminateReachesGrandchild`, `TestKillReachesGrandchild` (P2) | the thirteen: PL39a-PL84a (P2 table); *(pass 3, m8)* PL-S3a: `Terminate` signals the leader's pid, not `-pgid` (`TestTerminateReachesGrandchild`); PL-S3b: `Kill` signals the leader only (`TestKillReachesGrandchild`); PL-S3c: a stop after `End` signals the group again (`TestStopAfterEndIsNoop_0087`) |
| S4 | the hook's return | decided (0087 R59; record pass 2 resolves pass 1's contradiction) | `IfAsked(cfg Config)` returns only without the sentinel, at once and touching nothing; under it, serves and exits, or refuses (S7) | `TestIfAskedReturnsWithoutSentinel`, `TestIfAskedServesAndExits` (P3) | *(pass 3, m8)* PL-S4: `IfAsked` returns under the sentinel after serving (the host code after the hook runs) |
| S5 | what the host passes | decided (0087 R54, R57, R59, R75, R80) | `Config{Sentinel, LeadingFlag, Name, BuildID}`, the executable and the grace to `SupervisorCommand`; the `ready` line's build id is `cfg.BuildID()`'s, read in the supervisor, which is the host's binary; a build id outside the token rule ends the supervisor before `ready` | `TestSupervisorReadyCarriesHostBuildID` (P3) | PL-S5: the supervisor reports `debug.ReadBuildInfo`'s module version instead |
| S6 | the protocol's version | decided (0087 R57, R17) | `ProtocolVersion = 1`; `LineReader` reads a `ready` of another major as a failed start | `TestLineReaderRefusesOtherMajor` (P3) | PL-S6: the major not compared |
| S7 | the sentinel without descriptors 3 and 4 | decided (0087 R89) | one message on stderr naming the variable, exit 2; the host's code after the hook never runs | `TestHookRefusesSentinelWithoutPipes` (fds closed; a regular file) (P3) | PL89: the check dropped |
| S8 | Windows and the supervisor | out of scope (0087 R4, R5: Windows gets the start and the job only) | no supervisor on Windows; L4 covers the sentinel there | — | — |
| S9 | gobble names in the package | decided (0087 R75) | no host name in non-test files; P2 rewrites the 13 hits in the copied files (`tree_unix.go` 9; `tree_linux.go`, `tree_darwin.go`, `tree_other.go`, `tree_windows.go` 1 each) | gate: `git grep -n -iE 'gobble\|ledger\|registry' -- 'proctree/' ':!proctree/*_test.go'` empty (P2, P3) | — |
| S10 | the thirteen ladder plants | decided (0087 R76) | each on a scratch clone of P2's head, on its killing test's host (P2's table) | the P2 plant log | the thirteen |
| S11 | `replace`, `go.work`, forks | decided (0087 R75, R76) | none in this tree or in a plant run; gobble consumes the tag; X20's scratch `go.work` is outside both | gate: no `replace` line in either `go.mod`, no `go.work` in the tree (P4) | — |
| S12 | API compatibility and the floor | decided (this record; the floor by X19) *(beta and the gate: the owner, 2026-12-21, D7: **"Beta, breaks reported (Recommended)"**)* | ~~additive exported API; `make api` reports 0 incompatible; the package marked beta; the floor is 0063's (X19), not this record's~~ *(pass 3:)* the gated packages (`""`, `agentproc`, `acptest`, `clienthost`) keep additive exported API and `make api` reports 0 incompatible for them; `proctree` is beta while gobble-cli's 0087 is in flight and is in `scripts/check_api.py`'s `REPORTED`, so its incompatible changes are listed, not blocked; a later record drops beta and moves it to `PACKAGES` once 0087 P4 has landed; the floor is 0063's (X19), not this record's | `make api` (P1, P2, P3, P4: 0 incompatible in the gated packages; `proctree` listed under its reported section); `test_proctree_is_reported_and_not_gated` (`scripts/test_check_api.py`, P1) | PL-S12: `proctree` left out of `REPORTED` (P1) |
| S13 | 0041, 0029, 0030 | decided (this record) | 0041 and 0029 gain dated notes; 0030 untouched | `make check-records` (P4) | — |
| S14 | the tag | decided (this record) | the owner's act; this pair cuts nothing | P4's last step waits for the owner's word | — |
| S17 | the codec | decided (0087 R57, R84; X10, X11) | six verbs as specified; encode then decode returns each line | `TestProtocolRoundTrip`, `FuzzSupervisorProtocol` (60 s, seeds for each verb) (P3) | *(pass 3, m8)* PL-S17: `EncodeWarn` keeps an LF |
| S18 | the child's start time | decided (0087 R18, R57) | `StartTime(pid)`: Linux `/proc` field 22; darwin `kern.proc.pid` `P_starttime`; `ErrUnsupported` elsewhere | `TestStartTimeMatchesKernel` (Linux: equals `/proc`; darwin: equals the ladder's `kinfoMember` start; both: two reads equal) (P3) | *(pass 3, m8)* PL-S18: Linux reads field 21 in place of 22 |
| S19 | the exported names | decided (this record; the assessment's M4) *(pass 3: per GOOS, the second review's m9)* | exactly the names in "What is exported", `AttachDelay` and `SetDeathSignal` included; *(pass 3:)* by GOOS class. Every GOOS: `Option`, `WithBreakaway`, `WithSession`, `Prepare`, `SetDeathSignal`, `HasGroups`, `HasTree`, `ErrPgidSet`, `ErrSuspended`, `Tree` (`Exit`, `Reaped`, `Terminate`, `Kill`, `End`, `Release`), `Watch`, `Attach`, `EndGroup`, `ErrProofFailed`, `Report` (`String`), `WaitStatus`, `WaitDelay`, `Clock`, `Timer`, `NewTimer`, `SetClock`, `FakeClock`, `Event`, `SetHook`, `Config`, `IfAsked`, `StartTime`. Unix only: `StartLocked`, `SupervisorCommand`, `HostPipes`, `ProtocolVersion`, `ErrLineTooLong`, `Line`, `LineReader`, `NewLineReader`, `DecodeExit`, `EncodeReady`, `EncodeStarted`, `EncodeFailed`, `EncodeWarn`, `EncodeStuck`, `EncodeExit`. Windows only: `AttachDelay`. The hook's `Event.Op` vocabulary is part of the list: `group`, `leader`, `recheck`, `member`, `grace`, `wait`, `exit`, `reap`, `job`, `unlock` | gate: ~~`go doc -short ./proctree` lists exactly them~~ `GOOS=<g> go doc -short ./proctree` equals its class's list for `linux`, `darwin`, `freebsd`, `windows`, `js` and `wasip1` (`GOARCH=wasm` for the last two); `TestHookOpVocabulary` (P2: the ops the ladder and `EndGroup` emit are within the list; P3 adds `StartLocked`'s `unlock`) (P1, P2, P3) | *(pass 3)* PL-S19: the ladder's `recheck` op renamed (P2) |
| S20 | an `Attach` tree | decided (the owner's adoption of gobble's API) | `End` sends SIGTERM to the group once (Unix) or terminates the job (Windows); never waits or reaps; `Exit` and `Reaped` are nil | `TestAttachEndTerminatesOnly` (both Unix; Windows) (P2) | *(pass 3, m8)* PL-S20: `Attach`'s `End` runs the full ladder |
| X1 | how `agentproc` and `clienthost` use the tree | decided (the owner, 2026-12-19: **"Move acp's callers onto Watch"**) | both `Watch`; their waits are `<-tree.Exit()`; `End(0)` reaps; Close's steps read the exit; `run` unlocks ~~after `Reaped`~~ *(pass 3, D2, X1b:)* at `Exit`; `TestStderrHeldByDescendant` re-asserted and `TestStderrHeldByEscapedDescendant` added, as "What becomes of" says | `TestAgentLeftoverIgnoringTermDies`, `TestAgentReapAfterGroupSignals` (recording hook), `TestCloseInputEndWithStubbornLeftover`, `TestStderrHeldByEscapedDescendant` (both Unix), `TestTerminalLeftoverIgnoringTermDies`; `TestStderrHeldByDescendant` (re-asserted); the two suites on three OSes (P2) | PL-X1a: the watcher calls `cmd.Wait` itself before `End`; PL-X1b: `End` not called at the leader's exit |
| X1b | an own-user group member survives SIGKILL (uninterruptible sleep) under `agentproc` or `clienthost` | decided (the owner, 2026-12-21, D2: **"Return when End returns (Recommended)"**) | `Wait`, `Close` and the terminal's exit return when `End` returns, with the leader's status from `Report.Status` (R91'); the reap continues off the call; `run` unlocks its thread at `Exit`, never waiting for `Reaped`; a non-zero status with a nil `Report.Err` becomes an error with `os.ProcessState`'s text, not an `*exec.ExitError` | ~~`TestCloseReturnsWithSurvivor` (both Unix; a fake survivor through the `sys` seam, on the fake clock: `Close` returns `WaitDelay` after the group SIGKILL with the leader's status, `Reaped` closes later); `TestTerminalExitWithSurvivor` (both Unix; the same survivor: the terminal's exit code is the leader's)~~ *(2026-12-21, D-A, the owner: **"Callers get their own tree seam (Recommended)"**:)* `childAgent` (`agentproc`) and `terminal` (`clienthost`) hold an unexported interface in place of `*proctree.Tree`; `TestCloseReturnsWithSurvivor` and `TestTerminalExitWithSurvivor` (both Unix) swap in a fake tree whose `End` returns `Report.Status` exit 3 with `Survivors` set and whose `Reaped` stays open: `Close` returns the leader's status, and the terminal's exit code is the leader's, while `Reaped` is still open; proctree's own `TestSurvivorStatusReported` (R91') proves `Status` through the `sys` seam (P2) | PL-X1c: `run` waits for `Reaped` before it unlocks (`Close` does not return; the test fails at `go test -timeout`); PL-X1d: `clienthost`'s `wait` records the exit only after `Reaped` (`TestTerminalExitWithSurvivor`) |
| X2 | `Terminate` and `Kill` results; Windows `Terminate` | decided (the owner: **"Keep acp's error-returning shapes (Recommended)"**) | `Terminate() error`, `Kill() error`; Windows `Terminate` returns `errors.ErrUnsupported`; the job is ended by `Kill` and `End` | `TestTerminateUnsupportedOnWindows` (P2); `TestCloseLadder` (`agentproc_test.go:239`-`:243`, `:254`-`:260`, unchanged) | PL-X2: Windows `Terminate` terminates the job and returns nil |
| X3 | `Prepare`'s contract | decided (the owner: **"acp's preserving Prepare (Recommended)"**) | preserving and refusing, as "What is exported" says; `WithSession` sets `Setsid` alone; "Prepare then no Watch" leaves the Windows process suspended, documented, the caller kills it; "Watch without Prepare" is no error and unprotected, documented | `TestPrepareKeepsCallerFields` (both Unix), `TestPrepareRefusesSuspended`, `TestPrepareWithoutWatchStaysSuspended` (Windows), `TestWatchWithoutPrepare` (both Unix) (P1, P2) | PL-X3: `Prepare` replaces `SysProcAttr`; *(pass 3, m8)* PL-X3b: a caller's `CREATE_SUSPENDED` accepted (`TestPrepareRefusesSuspended`, P1); PL-X3c: `Watch` refuses a command started without `Prepare` (`TestWatchWithoutPrepare`, P2); PL-X3d: `CREATE_SUSPENDED` dropped from `Prepare` (`TestPrepareWithoutWatchStaysSuspended`, P2) |
| X4 | the Windows job handle | decided (the owner: **"End terminates; Release closes once (Recommended)"**) *(amended 2026-12-21 by X4b, the owner: **"Release waits for End (Recommended)"**)* | `End` terminates; `Release` closes once; ~~every method after `Release` is a no-op under the tree's lock~~ *(2026-12-21, X4b:)* `Release` takes the tree's lock, waiting for an in-flight `End` or `Kill`; after it `Terminate`, `Kill` and `Release` do nothing, and `End` terminates nothing but still waits for and reaps the leader; `agentproc` and `clienthost` call `Release` after `End` | `TestReleaseClosesJobOnce` (Windows: 50 trees leave the process's handle count where it began; `Kill` after `Release` returns nil and does nothing) (P2) | PL-X4: `Release` does not close |
| X4b | Windows: `Release` concurrent with an in-flight `End` or `Kill` (a closed, perhaps reused, handle value passed to `TerminateJobObject`); `Release` before `End` on a live tree (kill-on-close ends the tree, `End` is then a no-op, so `cmd.Wait` never runs and the copy goroutines and the process handle leak) (the second review's m5) | decided (the owner, 2026-12-21: **"Release waits for End (Recommended)"**; amends X4) | `Release` waits under the tree's lock for an in-flight `End` or `Kill` and closes the handle after it; an `End` after `Release` terminates nothing but still waits for and reaps the leader | `TestReleaseConcurrentWithEnd` (Windows, `-race`), `TestEndAfterReleaseReaps` (Windows) (P2) | PL-X4b: `Release` without the lock (`TestReleaseConcurrentWithEnd`); PL-X4c: `End` after `Release` returns without the reap (`TestEndAfterReleaseReaps`) |
| X5 | GOOS other than linux, darwin, windows | decided (the owner: **"Keep a full no-tree file (Recommended)"**) | `tree_none.go` with the full API on js, wasip1, plan9; other Unix ladder with the listing unsupported (R82), reap first | gate: `GOOS=wasip1 GOARCH=wasm`, `GOOS=js GOARCH=wasm`, `GOOS=freebsd GOARCH=amd64` *(pass 3, m9: and `GOOS=openbsd`, `netbsd`, `dragonfly`, `solaris`, `illumos` with `GOARCH=amd64`, and `GOOS=aix GOARCH=ppc64`)* `go vet ./proctree/ ./agentproc/ ./clienthost/` exit 0 (P1, P2, P3) | PL-X5: `tree_none.go`'s tag narrowed to `js` (the wasip1 vet fails) |
| X6 | the post-SIGKILL bound | decided (the owner: **"Export WaitDelay; drop only KillGrace (Recommended)"**) | `WaitDelay = 2s` exported, used by the ladder and the supervisor; no `KillGrace`; gobble keeps its own; ported tests use `testGrace` | `TestWaitDelayIsPostKillBound` (fake clock: the "wait" step's timer is `WaitDelay`) (P2) | PL-X6: the post-SIGKILL wait uses the grace |
| X7 | one clock or two | decided (the owner: **"gobble uses the SDK's clock everywhere (Recommended)"**) | one process-wide seam; its interfaces beta; gobble's non-ladder timers move to it at gobble's P3 | `TestFakeClockDrivesLadderAndCallerTimers` (P2) | PL-X7: `NewTimer` ignores the clock set |
| X8 | the locked thread against a reap elsewhere | decided (the owner: **"Add Tree.Reaped() (Recommended)"**) | `Reaped()` closes after the reap, on `End`'s call or R84's off-call reap; ~~`StartLocked`'s and `agentproc`'s locked goroutines block on it~~ *(pass 3, the owner, 2026-12-21, D2: **"Return when End returns (Recommended)"**:)* `StartLocked`'s and `agentproc`'s locked goroutines release their threads at `Exit` and do not wait for it (X1b, U71b); `Reaped` stays for a caller that wants the reap | `TestReapedClosesAfterReap` (`End` on another goroutine), `TestReapedAfterOffCallReap` (P2) | PL-X8: `Reaped` closed at `Exit`; *(pass 3, m8)* PL-X8b: `Reaped` never closed by the off-call reap (`TestReapedAfterOffCallReap`) |
| X9 | Linux with no pidfd | decided (the owner: **"Name them in the report; no pid fallback (Recommended)"**) | a member whose pidfd cannot be opened is named in `Report.NoHandle`, never signalled by pid | `TestPidfdRefusedNamedInReport` (Linux, the `sys` seam) (P2) | PL-X9: the silent return restored |
| X10 | the tool cannot be started under the supervisor | decided (the owner: **"A fifth verb, `failed <text>` (Recommended)"**) | `failed <text>` in place of `started`, then exit 0; the host reports a direct child's start error; a fuzz seed; gobble's 0087 R57 and R90 gain a dated note in gobble's record | `TestSupervisorToolStartFails` (P3) | PL-X10: the supervisor exits 1 with no line |
| X11 | R84's `stuck` line and the supervisor's exit | decided (the owner: **"`stuck <pid>[ <pid>…]`, wait for survivors (Recommended)"**) | `stuck` once, after the post-SIGKILL wait; `exit` ~~when the leader is reaped~~ *(pass 3, D1, R91':)* as soon as the leader's status is known, not at its reap; the supervisor exits only when the survivors are gone | `TestSupervisorStuckLine` (P3) | PL-X11: the supervisor exits right after `exit` |
| X11b | the time from the supervisor's end to its `stuck` line, against the host's kill of the supervisor (the second review's B6) | decided (the owner, 2026-12-21, D5: **"R58 waits grace + 2×WaitDelay (Recommended)"**) | from its receipt of the end, the supervisor writes `stuck` by `grace + WaitDelay +` one listing; the package doc states that a host allows `grace + 2 × WaitDelay` after its SIGTERM before it SIGKILLs the supervisor; gobble-cli's 0087 R58 is amended to that bound in gobble's record (not here) | `TestSupervisorStuckWithinOneWaitDelay` (the supervisor's run driven in-process through its unexported entry, with its descriptors as pipes, the fake clock and a fake survivor through `sys`: `stuck` is written once the clock passes `grace + WaitDelay` after the end, and before `grace + 2 × WaitDelay`) (P3) | PL-X11b: a second `WaitDelay` before `stuck` |
| X12 | the supervisor's stderr, and writes after the host died | decided (the owner: **"R57's fd 2 + SIGPIPE handled (Recommended)"**) | fd 2 is the host's log pipe; no fd 8; SIGPIPE notified first; write errors ignored after fd 3's end of file | `TestSupervisorOutlivesHost` (the host closes every end; the supervisor ladders, reaps, exits 0) (P3) | PL-X12: no `signal.Notify` for SIGPIPE |
| X13 | an end before the tool has started | decided (the owner: **"Latch it; don't start the tool (Recommended)"**) | latched from `ready`; before the start, no tool and exit 0; during it, the ladder right after `Watch` | `TestSupervisorEndBeforeStart`, `TestSupervisorEndDuringStart` (P3) | PL-X13: the latch ignored before the start; *(pass 3, m8)* PL-X13b: the latch read only before the start (an end during it runs no ladder; `TestSupervisorEndDuringStart`) |
| X14 | close-on-exec | decided (the owner: **"Mark close-on-exec; write /proc/self/comm (Recommended)"**) | mark every fd from 3 up, never close one | `TestSupervisorMarksNotCloses` (every fd open before setup is open after, each from 3 up `FD_CLOEXEC`) (P3) | PL-X14: close instead of mark |
| X15 | which thread the name names | decided (the same ruling) | write `/proc/self/comm` | `TestSupervisorNamesLeaderThread` (Linux: the naming run on a second locked thread; `/proc/<pid>/comm` reads the name) (P3) | PL-X15: `prctl(PR_SET_NAME)` on the calling thread |
| X16 | the host's half of the protocol | decided (the owner: **"Export a host-side builder (Recommended)"**) | `SupervisorCommand`, `HostPipes`, `LineReader`; one source for the fd layout | `TestSupervisorCommandLayout` (P3) | PL-X16: two `ExtraFiles` swapped |
| X17 | the moved plants of the start and the supervisor | decided (the owner: **"Plant tables per phase; re-run at the tag (Recommended)"**) | a plant table per phase, as "Plants move with the code" lists, each with its killing test here and its host | the P1, P2 and P3 plant logs | as listed |
| X18 | plants caught at the tag gobble requires | decided (the same ruling) | every moved plant re-run on its host at the tag candidate, P4's final commit, logged | the P4 plant log | as listed |
| X19 | the Go floor | decided (the owner: **"Raise acp-go-sdk2's floor to 1.27"**, then **"go 1.27.5, matrix drops to one Go (Recommended)"**) | carried by `0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md`'s amendment of 2026-12-19 and `0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md` Phase 3, committed before this PLAN's P2 | gate: `go list -m -f '{{.GoVersion}}'` prints `1.27.5` (P0, P2) | — |
| X20 | consumer compatibility before the tag | decided (the owner: **"option 3 + magic-cli-remote"**) | a read-only run of both consumers — gobble-cli's `acpclient` and `acpserver`, magic-cli-remote's `internal/provider/acpagent` and `internal/wirecap` — on scratch clones against the candidate commit, through a `go.work` that lives only in the scratch directory, never in a tree or a plant run, logged before the owner's `v1.39.0` tag; this is the owner's reading of 0087 R76 | the P4 consumer log (each consumer's suite of those packages exits 0) | — |
| L1 | R16's status set; the core bit | decided (the review's recommendation) | `DecodeExit` returns `WaitStatus` with `CoreDumped`; the relay test covers 0, 3, SIGTERM, SIGKILL, SIGQUIT, SIGABRT, SIGSEGV, SIGUSR1, SIGPIPE | `TestDecodeExit` (a table with each, the core bit set and clear) (P3) | *(pass 3, m8)* PL-L1: the core bit mask `0x40` in place of `0x80` |
| L2 | line bounds | decided (the review's recommendation) | 4096 bytes with the LF; sanitised text; `ErrLineTooLong`; one writer mutex | `TestLineBounds` (P3) | PL-L2: the decoder reads an unbounded line |
| L3 | the host's package `init` functions run before the hook | out of scope here (the host's code; gobble's archtest, 0087 R75's `TestTreeLadderSupervisorFromSDK_0087`, guards it) | the package doc states the contract | — | — |
| L4 | the sentinel on a system other than Unix | decided (the review's recommendation) | refused as on Unix: message, exit 2 | `TestIfAskedRefusesSentinelOffUnix` (Windows) (P3) | PL-L4: `IfAsked` returns at once off Unix |
| L5 | SIGQUIT to the supervisor *(pass 3: and SIGABRT, SIGSYS, SIGTRAP, SIGILL, and on Linux SIGSTKFLT, sent with `kill`)* | ~~decided (the review's recommendation: accept)~~ *(pass 3:)* decided (the owner, 2026-12-21, D4: **"Catch all, dump, ladder (Recommended)"**, which keeps 0087 R61's driver: no signal may end the supervisor alone when it can run the ladder) | ~~the runtime's dump to fd 2, exit 2, no ladder; the host's Q10 path~~ *(pass 3:)* each is notified; the supervisor writes every goroutine's stack to fd 2, runs the ladder as for any end, writes `stuck` and `exit` as usual, and exits 2 once the survivors are gone; a synchronous fault in its own code stays the runtime's crash | ~~`TestSupervisorQuitDumpsToLog` (no `exit` line; the dump on fd 2, not in the tool's output)~~ *(pass 3:)* `TestSupervisorFatalSignalsLadder` (both Unix; each signal of the set, on Linux SIGSTKFLT too, sent with `kill` to a supervisor running a tool: a line beginning `goroutine` on fd 2 and not in the tool's output, the recording hook shows SIGTERM before SIGKILL to the tool, an `exit` line, the supervisor's exit code 2) (P3) | *(pass 3)* PL-L5: SIGQUIT and SIGABRT left out of the notify list |
| L6 | Windows `Watch` and the leader's handle | decided (the review's recommendation) | the wait handle comes from `WithHandle`, never `OpenProcess` by pid | `TestWatchNeverOpensByPid` (Windows, a seam that fails an open by pid) (P2) | PL-L6: `Watch` opens the leader by pid |
| L7 | `clienthost`'s job | decided (the review's recommendation: decide it here) | keeps breakaway, as today | `TestTerminalBreakawayKept` (Windows) (P2) | PL-L7: `clienthost` drops `WithBreakaway()` |
| L8 | `End` under `term.mu` | decided (the review's recommendation) | `End` outside the lock; `ended` set under it at the exit | `TestKillTerminalNotBlockedByEnd` (the recording hook holds the ladder; `KillTerminal` returns) (P2) | *(pass 3, m8)* PL-L8: `End` called under `term.mu` |
| L9 | `LineReader` at the end of the stream (the second review's m1) | decided (this record, the review's recommendation) | `io.EOF` after a final LF; `io.ErrUnexpectedEOF` for a last line with no LF, never returned as a line; a host reads either before `exit` as R57's failed supervisor | `TestLineReaderEnds` (P3) | PL-L9: a partial last line returned as a line |
| L10 | malformed host inputs (m2): `SupervisorCommand` with a nil `stdio` entry, an empty `argv` or `exe`, a grace below 1 ms; a `Config` with an empty `Sentinel`, `LeadingFlag` or `Name`, a nil `BuildID`, a `Name` over 15 bytes; a sentinel present with an empty value | decided (this record, the review's recommendation; the empty sentinel: this record) | `SupervisorCommand` returns an error and no command for each; `IfAsked` panics on an invalid `Config` before it reads the environment; the sentinel counts as set when present (`LookupEnv`) | `TestSupervisorCommandRefuses`, `TestConfigValidated` (both Unix; `TestConfigValidated` also on Windows, where `IfAsked` builds) (P3) | PL-L10: a nil `stdio` entry passed into `ExtraFiles`; PL-L10b: a 16-byte `Name` accepted |
| L11 | `StartTime` fails inside the supervisor (m3) | decided (this record, the review's recommendation) | `started <pid> 0` and one `warn` line naming the error; 0 is "no start time", which a host reads as no proof | `TestSupervisorStartTimeUnavailable` (a test hook failing `StartTime`) (P3) | PL-L11: the supervisor ends with no `started` line when `StartTime` fails |
| L12 | a second end during the ladder (m4): SIGTERM then fd 3's end of file, a double SIGINT, `killall` | decided (this record, the review's recommendation) | the latch is set once; no second ladder; only a D4 signal changes the exit code, to 2 | `TestSupervisorSecondEndIgnored` (the recording hook shows one SIGTERM and one SIGKILL to the tool's group after two ends) (P3) | PL-L12: a second ladder started on the second end |
| L13 | `Watch` of an unstarted `cmd`, `Attach(nil)`, `StartLocked` of a started `cmd` (m6) | decided (this record, the review's recommendation) | `Watch` and `Attach` return an error and no tree; `StartLocked` returns `exec`'s error with its thread unlocked; none dereferences a nil pointer | `TestWatchRefusesUnstarted` (every GOOS with a tree) (P2); `TestStartLockedRefusesStarted` (Linux; the hook shows `unlock`) (P3) | PL-L13: the nil check dropped from `Watch` (the test panics); PL-L13b: `StartLocked`'s goroutine left locked on a refused start (P3) |
| L14 | `Terminate` or `Kill` after `End` has returned or after the reap (Unix) (m7) | decided (this record: today's `ESRCH`-is-nil) | nothing sent; nil returned | `TestStopAfterReapReturnsNil` (both Unix) (P2) | PL-L14: `os.ErrProcessDone` returned after the reap |
| L15 | the supervisor's recording-hook events, which happen in another process (m12) | decided (this record, the review's recommendation) | a hook set with `SetHook` before `IfAsked` survives into the supervisor's run; the documented pattern writes each event to fd 2 as `hook <op> <pid> <sig>`, which the host reads from `HostPipes.Log`; this package's `TestMain` uses it, and gobble's guards may | `TestSupervisorHookEventsOnLog` (the `hook` lines of a ladder appear on `HostPipes.Log` in order) (P3) | PL-L15: `IfAsked` resets the hook before serving |
| U3 | the supervised tree's shape | decided (0087 R3, R6, by X16) | the supervisor leads a new session; the tool leads a group of its own under it | `TestSupervisedTreeShape` (both Unix) (P3) | PL3d: `Setsid` dropped from `SupervisorCommand` |
| U4 | the kill-on-close job | decided (0087 R4) | the job ends its processes when its last handle closes | `TestJobEndsGrandchild_0087`, `TestJobDiesWithGobble_0087` (Windows, ported from gobble's `job_0087_windows_test.go`) (P2) | PL4: `KILL_ON_JOB_CLOSE` dropped; *(pass 3, m8)* PL-U4b: `End` terminates the leader alone (`TerminateProcess` in place of `TerminateJobObject`; `TestJobEndsGrandchild_0087`) |
| U5 | the suspended start | decided (0087 R5) | a grandchild started before a late assignment is in the job | `TestJobHoldsEarlyGrandchild` (Windows, `AttachDelay` set) (P2) | PL5: `CREATE_SUSPENDED` dropped |
| U6 | the session start | decided (0087 R6) | `WithSession()` makes the leader a session leader | `TestWithSessionLeadsSession` (both Unix: the helper's `getsid(0)` equals its pid) (P1) | PL6: `Setpgid` in place of `Setsid` |
| U16 | the status relay | decided (0087 R16) | the raw status on `exit`; never re-raised; exit 0 after it | `TestSupervisorRelaysStatus` (L1's set; no output line begins with `goroutine`) (P3) | PL16a: re-raise after `signal.Reset` |
| U18 | a process group whose leader is not the caller's child, after its supervisor died: 0087 R18 ("Prove, then ladder") with no ladder left in the host (0087 R76) (the second review's B4) | decided (the owner, 2026-12-21, D3: **"Export a proof-gated group ladder (Recommended)"**; 0087 R18, the owner, 2026-12-10: "Prove, then ladder (Recommended)") | `EndGroup(pgid int, grace time.Duration, proof func() error) Report`: `proof` called at once before every signal (a `recheck` event each time); while it holds, SIGTERM, SIGCONT, the grace while the group lists a live member (R67, R82), SIGKILL, `WaitDelay`, `Survivors` (R84); when it fails, nothing more is sent and `Report.Err` wraps `ErrProofFailed`; never waits on or reaps a process; a `pgid` of 1 or less, or a nil `proof`, refused with nothing signalled and no `proof` called; `errors.ErrUnsupported` off Unix | `TestEndGroupProvenLadder` (both Unix: a helper starts a group leader with `Setsid` and exits, so the leader is not the test's child; the hook shows `recheck` right before each of SIGTERM, SIGCONT and SIGKILL, and the group's held pipe reads end of file); `TestEndGroupProofFails` (both Unix: a proof failing at its first call sends nothing and `errors.Is(r.Err, ErrProofFailed)`; one failing at the SIGKILL's re-check leaves SIGTERM and SIGCONT sent and no SIGKILL); `TestEndGroupRefuses` (every GOOS; pgids 1, 0 and -1 and a nil proof through the `sys` seam, which records and never signals: nothing sent, `Err` set; Windows and wasip1: `ErrUnsupported`) (P2) | PL18a: no re-check before the SIGKILL (moved from gobble, D3); PL18b: the proof's result ignored (moved from gobble, D3); PL-U18c: the `pgid` check dropped (seen only through the recording `sys` seam) |
| U54 | the grace | decided (0087 R54) | from the supervisor's argv, echoed in `ready`, used for SIGTERM and end of file alike | `TestSupervisorGraceFromArgs` (two graces) (P3) | PL54: a fixed grace |
| U57 | the protocol's order, streams and argv | decided (0087 R57) | lines in order; the supervisor's stderr on fd 2, never the tool's output; argv after the first `--`; environment less the sentinel; the directory the supervisor's | `TestSupervisorProtocolOrder`, `TestSupervisorPassesArgvEnvDir` (P3) | PL57a: `exit` dropped; PL57b: stderr given to the tool; PL57c: split at the last `--` |
| U61 | signals and the name | decided (0087 R61) | SIGTERM, SIGINT, SIGHUP each ladder; none ignored; Linux `comm` is `cfg.Name` | `TestSupervisorSignals` (P3) | PL61a: `signal.Ignore(SIGINT)`; PL61b: SIGTERM only; PL61d: the Linux name not set |
| U63 | the subreaper's end | decided (0087 R63) | adopted children killed and reaped by pid; the leader's reap after its last group signal | `TestSubreaperNeverReapsLeaderEarly` (Linux) (P3) | PL63: `wait4(-1)` |
| U65 | the tool's descriptors | decided (0087 R65) | the tool gets 0, 1, 2 only; the supervisor closes its copies of 5 to 7 after the start | `TestToolInheritsNoSupervisorPipe`, `TestSupervisorClosesToolStdio` (P3) | PL65a: no mark; PL65b: 5 to 7 kept open |
| U69 | the sentinel in the tool's environment | decided (0087 R69) | removed before the tool starts | `TestSupervisorStripsSentinel` (P3) | PL69: left in |
| U71 | the locked start | decided (0087 R71) *(pass 3: the signature amended by U71b, D2)* | `StartLocked` as specified ~~(`(t *Tree, unlock func(), err error)`, the caller holding the lock to `Reaped`)~~ *(pass 3: `(*Tree, error)`, the lock on a goroutine `StartLocked` owns, U71b)*; the supervisor and its tool carry no `Pdeathsig` | `TestStartLockedSetsPdeathsig`, `TestStartLockedSurvivesThreadExit` (Linux), `TestSupervisorHasNoPdeathsig` (Linux) (P3) | PL71a: `Pdeathsig` dropped; PL71b: the start unlocked; PL71c: `Pdeathsig` set by `SupervisorCommand` |
| U71b | an unsupervised Linux call (0087 R71) whose tree has a member that survives SIGKILL must return (0087 R84), and a locked goroutine cannot be handed to another (the second review's B3) | decided (the owner, 2026-12-21, D2: **"Return when End returns (Recommended)"**; amends U71's signature before the first tag) | `StartLocked(cmd *exec.Cmd, opts ...Option) (*Tree, error)` starts a goroutine it owns, locked to its thread from before the start until `Exit` closes, then unlocked (an `unlock` hook event); it returns as soon as the start and the `Watch` are done; the caller holds no lock, gets no `unlock`, and returns when `End` returns while the reap goes on off the call | `TestStartLockedCallerReturnsBeforeReap` (Linux; a fake survivor through `sys`, on the fake clock: `StartLocked` returns before the leader exits; `End` returns `WaitDelay` after the SIGKILL with the survivor named; the hook shows `exit` before `unlock` and `unlock` before the off-call `reap`; the tool's `Pdeathsig` still reads SIGKILL) (P3) | PL71d: the owning goroutine unlocked when `StartLocked` returns (the hook shows `unlock` before `exit`) |
| U85 | adopted children while the tree runs and at its end | decided (0087 R85) | reap zombies by pid on SIGCHLD; at the end, rounds until none but the leader | `TestSubreaperReapsAdoptedDuringTree` (Linux) (P3) | PL85a: no reap on SIGCHLD; PL85b: one listing at the end |
| U90 | setup refused | decided (0087 R90) | refused subreaper or name: `warn`, supervised; failed marking: no `ready` | `TestSupervisorSetupRefused` (Linux, test hooks failing each call) (P3) | PL90a: a refused subreaper ends the supervisor; PL90b: the marking after `ready` |
| R91' | the leader has exited and an own-user member survives SIGKILL, so the reap goes off the call (0087 R91, carried into the export; the second review's B1) | decided (the owner, 2026-12-21, D1: **"Add both to 0064 now (Recommended)"**; 0087 R91, the owner, 2026-12-16: "New 0087 row, built in P2 (Recommended)") | `Report.Status` carries the leader's wait status once it has exited (Linux `waitid` `WNOWAIT` siginfo, darwin `NOTE_EXITSTATUS`, other Unix and `tree_none.go` the reap, Windows `GetExitCodeProcess`), nil while it runs, never an invented 0; the supervisor writes `exit` from it when the ladder returns, not at the reap; `agentproc` and `clienthost` report it (X1b) | `TestSurvivorStatusReported` (both Unix, run on Linux and on this macOS machine since the status's source differs; a fake survivor as `TestSurvivorOfSIGKILLReported_0087` has: a leader that exits 3 gives `Status.Code` 3 with `Survivors` set; a leader still running gives a nil `Status`) (P2); `TestSupervisorExitBeforeSurvivorsReaped` (the supervisor's run in-process as X11b's test drives it: `stuck` then `exit 768` are written while the survivor remains) (P3) | PL91: the status taken from `End`'s nil `Err` (moved from gobble, D1); PL91b: the supervisor writes `exit` only at the reap |
| R92' | Windows: the leader still running after `TerminateJobObject` (0087 R92, carried into the export; B1) | decided (the owner, 2026-12-21, D1: **"Add both to 0064 now (Recommended)"**; 0087 R92, the owner, 2026-12-16: "New row, built in P2 (Recommended)") | `End`'s wait after the terminate is bounded by `WaitDelay`; a leader still there is named in `Survivors`, `End` returns, and the wait and the reap go on off the call, `Reaped` closing after them | `TestWindowsEndBoundedAfterTerminate` (Windows, on the fake clock, with a terminate seam that leaves the leader running: `End` returns `WaitDelay` later with the leader a survivor; `Reaped` closes once it exits) (P2) | PL92: the unbounded wait restored (moved from gobble, D1; `End` does not return; the test fails at `go test -timeout`) |

Counts: ~~60 rows; 58 decided, 2 out of scope (S8, L3), 0 open~~ ~~*(record pass 3:)* 74 rows; 71 decided, 2 out of scope (S8,
L3), 1 open (X4b, the owner's)~~ *(2026-12-21, X4b decided:)* 74 rows; 72 decided, 2 out of scope (S8, L3), 0 open.
Where 0087 and this record differ in wording on a U row, 0087 governs and this record is corrected to match it, except where
the owner's rulings of 2026-12-21 amend a 0087 row (R18's ladder now here, R58's bound, R61's signal set, R71's lock, R91, R92): those amendments go to gobble-cli's record, applied there, not here.

### Name map to 0087

| 0087 name (gobble-cli) | Here |
| :--- | :--- |
| `FuzzSupervisorProtocol_0087` (0087-PLAN P3, gate g14) | `FuzzSupervisorProtocol` |
| `TestSupervisorRelaysStatus_0087` | `TestSupervisorRelaysStatus` |
| `TestSupervisorGraceFromArgs_0087/shell`, `/mcp` | `TestSupervisorGraceFromArgs` (the host's kinds stay gobble's) |
| `TestSupervisorProtocol_0087` | `TestSupervisorProtocolOrder` |
| `TestSupervisorPassesArgvEnvDir_0087` | `TestSupervisorPassesArgvEnvDir` |
| `TestSupervisorSignals_0087` | `TestSupervisorSignals` |
| `TestSubreaperNeverReapsLeaderEarly_0087` | `TestSubreaperNeverReapsLeaderEarly` |
| `TestToolInheritsNoSupervisorPipe_0087`, `TestSupervisorClosesToolStdio_0087` | the same names without `_0087` |
| `TestSupervisorStripsSentinel_0087` | `TestSupervisorStripsSentinel` |
| `TestPdeathsigStartSurvivesThreadExit_0087`, `TestUnsupervisedTreeShape_0087` (its Linux `Pdeathsig` leg), `TestSupervisorHasNoPdeathsig_0087` | `TestStartLockedSurvivesThreadExit`, `TestStartLockedSetsPdeathsig`, `TestSupervisorHasNoPdeathsig` |
| `TestSupervisorKilledAloneProvesThenLadders_0087` (its ladder half; the proof and the warn line stay gobble's) | `TestEndGroupProvenLadder`, `TestEndGroupProofFails` (U18) |
| `TestSurvivorStatusReported_0087` (its status source; the shell's `[exit status 3]` line stays gobble's) | `TestSurvivorStatusReported` (R91') |
| `TestWindowsEndBoundedAfterTerminate_0087` | `TestWindowsEndBoundedAfterTerminate` (R92') |
| `TestSubreaperReapsAdoptedDuringTree_0087` | `TestSubreaperReapsAdoptedDuringTree` |
| `TestHookRefusesSentinelWithoutPipes_0087` | `TestHookRefusesSentinelWithoutPipes` |
| `TestSupervisorSetupRefused_0087` | `TestSupervisorSetupRefused` |
| `TestShellTreeShape_0087` (its supervisor leg) | `TestSupervisedTreeShape` |
| `TestJobHoldsEarlyGrandchild_0087` | `TestJobHoldsEarlyGrandchild` |
| `TestTreeHasNoControllingTerminal_0087` (its `Setsid` leg) | `TestWithSessionLeadsSession` |
| P1's ladder tests and `job_0087_windows_test.go`'s | the same names, ported |

## Consequences

* Good, because the export is singular: one tree, one ladder, one supervisor, used by gobble and by this repository's own
  callers, testable here.
* Good, because gobble's P3 becomes a consumer change: delete the ladder, call the export, keep the guards.
* Good, because the plants move with the code and run again at the tag candidate, so the export is proven before gobble's P3.
* Good, because `agentproc` and `clienthost` gain the ladder's reap order (R40), the empty-group check (R67) and the report.
* Bad, because `agentproc` and `clienthost` change behaviour in a minor release: a leftover gets SIGTERM and SIGCONT before
  its SIGKILL, and a descendant in the group that holds `Cmd.Stderr` is killed before the reap, so `exec.ErrWaitDelay` no
  longer reports it (X1). The release notes say so, and X20 runs both consumers before the tag.
* Bad, because this repository now carries a large Unix-only surface and an uncommon export (a supervisor re-executed from
  the host binary), held beta, documented, fuzzed where parseable.
* Bad, because two repositories' release cadences meet at this tag: gobble's 0087 P3 cannot start before it exists.
* Bad, because a consumer below Go 1.27.5 cannot take `v1.39.0` without raising its `go` line (X19).
* Bad, because 0041 and 0029 said the opposite; the notes in those records say so, with the date.
* *(Record pass 3.)* Good, because a survivor of SIGKILL no longer turns a failed agent, terminal or tool into a success
  (R91'), no caller blocks on one (X1b, U71b), and a host can end an orphaned group without a ladder of its own (U18).
* *(Record pass 3.)* Bad, because `proctree`'s beta breaks are listed by `make api`, not blocked (S12, D7): a host that does
  not pin the version can meet one in a minor release.
* *(Record pass 3.)* Bad, because a hung supervisor is SIGKILLed one `WaitDelay` (2 s) later than before (X11b, D5), and with
  a survivor `agentproc`'s error is not an `*exec.ExitError` (X1b).

## Confirmation

The record is implemented when the PLAN's phases are done and the owner tags the release. Objectively checkable: `make
check-records` passes; every test in the state table green on its hosts, the new timing tests also under `-race -count=50`
with `GOMAXPROCS=2` ~~on Linux and macOS~~ *(record pass 3, D6: on this macOS machine before each phase's commit, and on the
Linux machine in P4's pre-push run)*; every plant in the state table caught on its host in its phase and again at the tag
candidate (X18); `FuzzSupervisorProtocol` runs 60 s without a crash; `make api` reports no incompatible change *(record pass
3: in the gated packages; `proctree`'s listed, S12)*; the GOOS vets of X5 exit 0; *(record pass 3, D6)* P4's full-module
`-race` run on the three hosts (this macOS machine, the native Linux machine, the native Windows laptop; never WSL) exits 0
before the push and the tag; the consumer run of X20 exits 0; X4b is decided by the owner *(done 2026-12-21)*; gobble-cli's
0087 P3 can start.

## Record pass 2, 2026-12-19

Records only. The owner's rulings of 2026-12-19, quoted: process **"Review, one fix pass, then build (Recommended)"**; rows
**"Go through all 20"**; earlier **"Adopt gobble's API; move acp onto it (Recommended)"**, **"Raise acp-go-sdk2's floor to
1.27"**, **"go 1.27.5, matrix drops to one Go (Recommended)"**; then each row's ruling, quoted in its row. What changed from
pass 1, each fact verified at `9f34f17` and gobble-cli `1a9ae0f`:

* The unified `Tree` is designed (assessment B1): gobble's names and `End(grace) Report`, acp's `Prepare`, `Terminate` and
  `Kill` contracts, `Reaped`, `Release` closing once, `tree_none.go`. Pass 1's "import-path-only" copy and its `tree_other.go`
  over acp's are gone (copying it broke `clienthost` on wasip1 and js: `undefined: proctree.Prepare`).
* The callers move onto `Watch` (X1): pass 1's "behaviour unchanged" and "byte-identical" are replaced by the changes and
  their tests.
* The hook's return: pass 1's MADR said "returns true", its PLAN "`os.Exit(0)`"; `IfAsked` now has no result and never returns
  under the sentinel (S4).
* The build id is the host's `BuildID` function (0087 R75, R80; assessment B4), not the supervisor's own `debug.ReadBuildInfo`.
* darwin's start time is read through `kern.proc.pid`, not `proc_pidinfo`, which `x/sys@v0.49.0/unix` lacks (no cgo).
* `KillGrace` and `WaitDelay`: only `KillGrace` goes (X6); pass 1's S15 deleted both, while its own ladder text used
  `WaitDelay`.
* The protocol gains `failed` (X10) and `stuck` (X11, assessment B3); the supervisor's stderr is fd 2, not fd 8 (X12, M1);
  descriptors are marked, never closed (X14, M3); R85's reaping while the tree runs is in (M2).
* The floor is 0063's (X19), not "unchanged".
* `SetDeathSignal` and `AttachDelay` are in the export list (M4); the host-side builder is exported (X16).
* S16's tests "`TestFakeClock*`, `TestTimerSeam*` (ported)" did not exist in gobble's proctree; X7's test is new.
* `tree_unix.go` is 333 lines at `5cc4f77` and `1a9ae0f`, not 308.
* "No row is open" was untrue while X1 to X20 were undecided; it is true now (60 rows, 0 open).
* The rows and tests are one-to-one; the plants are tabled per phase with a host each (X17); PL4 and PL5 run in P2, not P1
  as the review suggested, because P1 has no `Tree` to test them against.
* The PLAN's defects: paths to gobble-cli and go-shared are placeholders (`<gobble-cli>`, `<go-shared>`), not
  `../gobble-cli`, which does not exist beside this checkout; `--next` prints `0065`, not `0064`; seven files import
  `internal/proctree`, not eight; the phantom "Phase 5" row is gone (the tag is P4's last step); draft text and the step
  numbering 7-then-9 are gone; every heavy run names `run-heavy` or `run-on-host` (native Linux, `--no-wsl`; native Windows),
  with the repeat rule (`-race -count=50`, `GOMAXPROCS=2`) for new timing tests; no phase exits on a CI push; the supervisor's
  tests grow the existing `TestMain`, with no second one; `recordTrees` is `record`, and the second helper variable
  `GOBBLE_PROCTREE_0087` is renamed; S9's grep is made true by rewriting the 13 hits in P2; `job_0087_windows_test.go` moves
  here, since gobble's P6 is merged into its P3 and the job's code is this package's.

### Superseded at record pass 2

Pass 1's text of the rows that changed, kept as history:

* S4 (pass 1): "The supervisor is exported: hook, both protocol sides, loop, Linux subreaper and name, descriptor discipline,
  status relay" — split into S4, S6, S7, S17 and the U rows.
* S5 (pass 1): "the supervisor reads its own build id" — replaced by the host's `BuildID`.
* S7 (pass 1): "Sentinel handling: hook serves on sentinel+pipes, exits 2 naming the variable otherwise, returns without cost
  otherwise; the tool's environment is stripped of the sentinel" — split into S4, S7 and U69.
* S12 (pass 1): "Additive API only; `go.mod` floor unchanged; `make api` clean; package marked beta" — the floor clause
  replaced by X19.
* S15 (pass 1): "`KillGrace`/`WaitDelay` stay host-side constants; grace is a per-call parameter" — replaced by X6.
* S16 (pass 1): "The clock seam (`Timer`, `Clock`, `FakeClock`, `SetClock`, `NewTimer`) is exported for tests" — replaced by
  X7.
* S17 (pass 1): "The wire format is v1 as specified above (`ready`/`started`/`warn`/`exit`; …; fd roles fixed; grace as a
  self-contained flag in ms)" — six verbs, fd 2 for stderr, the line bound.
* S18 (pass 1): "`StartLocked` (the locked start) and `StartTime(pid)` (the R18/started value) are exported helpers" — split
  into U71 and S18.
* S2 (pass 1): "The tree start is exported: Unix group and session starts, `Pdeathsig` with the locked start on Linux, Windows
  suspended start + job + resume with a breakaway option" — split into S2, X3, U4, U5, U6 and U71.

## Record pass 3, 2026-12-21

Records only. The second missing-case review of record pass 2 (2026-12-21, read only, not committed) found 8 blockers and 14
minors. The owner ruled each blocker on 2026-12-21; the rulings, quoted, and where each lands:

| Ruling | Blocker | The owner's words | Rows |
| :--- | :--- | :--- | :--- |
| D1 | B1: 0087 R91 and R92 not in the export | **"Add both to 0064 now (Recommended)"** | R91', R92' (new); `Report.Status`; X11's `exit` timing; Layer 2's Windows `End` |
| D2 | B2, B3: callers hang on a survivor; `StartLocked`'s caller-held lock | **"Return when End returns (Recommended)"** | X1b, U71b (new); X1, X8, U71 amended; `StartLocked`'s signature |
| D3 | B4: 0087 R18's proven ladder has no export | **"Export a proof-gated group ladder (Recommended)"** | U18 (new); `EndGroup`, `ErrProofFailed`; PL18a, PL18b moved here |
| D4 | B5: L5 lets SIGQUIT and the async fatal signals end the supervisor alone | **"Catch all, dump, ladder (Recommended)"** | L5 amended; the run's step 1 |
| D5 | B6: the `stuck` line loses the race with 0087 R58's kill | **"R58 waits grace + 2×WaitDelay (Recommended)"** | X11b (new); the run's step 11; 0087 R58's amendment, for gobble's record |
| D6 | B7: the PLAN's hosts predate the 2026-12-20 rulings | **"One host per phase + OS tests (Recommended)"** | the PLAN's host plan, its gates and plant hosts; P4's three-host `-race` run; Confirmation |
| D7 | B8: `make api` cannot see `proctree`; beta against the v1 promise | **"Beta, breaks reported (Recommended)"** (after the owner's question "why is it marked beta? explain.", answered with the package doc's reason, the API's newness and its shaping around 0087 in flight) | S12 amended; `scripts/check_api.py` and its test in P1's Files |

The minors, each settled by this pass unless named open:

* m1 → L9; m2 → L10; m3 → L11; m4 → L12; m6 → L13; m7 → L14; m12 → L15; each with its test and plant.
* m5 → X4b, **open**: it amends X4, an owner-ruled row, so it is put to the owner with the record's acceptance. *(Decided
  2026-12-21: "Release waits for End (Recommended)"; see "Owner rulings at acceptance, 2026-12-21".)*
* m8 → plants added to S3, S4, S17, S18, S20, X3, X8, X13, L1, L8 and U4, so every decided behaviour row and every test of a
  row has a plant that kills it (the rows' Plant column; the PLAN's tables).
* m9 → S19 listed per GOOS class with the hook's `Op` vocabulary, its gate run per GOOS, and `TestHookOpVocabulary` with
  PL-S19; X5's vets add openbsd, netbsd, dragonfly, solaris, illumos and aix.
* m10, m11 → the PLAN: `agentproc/abandon_test.go` in P2's Files; the tagged commit equal to the plant-tested candidate, or a
  later commit shown docs-only by `git diff --stat`.
* m13 → hand-offs to gobble-cli's 0087, to be recorded there as dated notes, not here: R61's Linux name is `/proc/self/comm`
  (X15), not `PR_SET_NAME`; gate g14's fuzz target lives here as `FuzzSupervisorProtocol`; R80 must name a one-token
  encoding of `internal/buildinfo.Identity()`'s `Info`, whose natural string has spaces, or every tree runs unsupervised;
  gobble's own `WaitDelay` duplicates the export's, on which its R64 thresholds depend; `proctree.Prepare` now returns an
  error that `mcpclient/proc.go:49` and `tool/builtin/shell.go:92` drop (errcheck will flag them); both packages are named
  `proctree`, so a file that imports both needs an alias.
* m14 → the rows decided by "this record" or "the review's recommendation" rather than by an owner ruling, for the owner's
  acceptance: S1, S12 (its additive-API clause; beta itself is now D7's), S13, S14, S19, L1, L2, L4, L6, L7, L8, and this
  pass's L9, L10 (including the empty sentinel counted as set), L11, L12, L13, L14, L15. L5 is no longer among them (D4). Two
  accepted risks of X5, pre-existing in both repositories, are named for the same prompt: on other Unix the group is
  signalled after the leader's reap, so its pgid could be reused once the group has emptied; and every `End` there waits the
  full grace, the listing being unsupported.

Outside this pair, listed and not edited: `0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md` Phase 3 step 8 runs three hosts in
one phase, the same defect as B7; D6's correction applies there in 0063's own record pass.

### Superseded at record pass 3

Pass 2's text of the rows and passages that changed, struck through in place above and kept here:

* `StartLocked` (pass 2): "`StartLocked(cmd *exec.Cmd, opts ...Option) (t *Tree, unlock func(), err error)` … The caller keeps
  that goroutine until `<-t.Reaped()` (X8) and then calls `unlock`" — replaced by U71b (D2).
* `agentproc` (pass 2): "`run` then blocks on `<-tree.Reaped()` before it unlocks its thread (X8)" — replaced by X1b (D2).
* X1 (pass 2): "`run` unlocks after `Reaped`"; X8 (pass 2): "`StartLocked`'s and `agentproc`'s locked goroutines block on
  it" — D2.
* Windows `End` (pass 2): "the job terminated, then the reap (R4: no grace)", unbounded — R92' (D1).
* `Report` (pass 2): no status field — R91' (D1).
* Step 11 and X11 (pass 2): "Write `exit <raw wait status>` when the leader is reaped" — R91' (D1).
* Step 1 and L5 (pass 2): "SIGQUIT is not handled: the runtime's dump goes to fd 2, the host's log, and the supervisor exits 2
  with no ladder", decided on "the review's recommendation: accept", test `TestSupervisorQuitDumpsToLog` — D4.
* S12 (pass 2): "additive exported API; `make api` reports 0 incompatible; the package marked beta" — D7.
* S19 (pass 2): one list, gated on the host GOOS — m9.
* Counts (pass 2): "60 rows; 58 decided, 2 out of scope (S8, L3), 0 open".

## Owner rulings at acceptance, 2026-12-21

Records only. Two rulings of the owner, 2026-12-21, quoted:

1. **X4b: "Release waits for End (Recommended)".** `Release` waits under the tree's lock for an in-flight `End` or `Kill`
   and closes the job's handle after it; an `End` after `Release` terminates nothing but still waits for and reaps the
   leader. Row X4b is decided and X4 amended (its pass 3 text struck through in place); Layer 2's `Release` bullet amended.
   Two Windows tests (`TestReleaseConcurrentWithEnd`, `TestEndAfterReleaseReaps`) and two Windows plants (PL-X4b, PL-X4c)
   join the PLAN's P2. Counts: 74 rows, 72 decided, 2 out of scope, 0 open.
2. **Acceptance: "Accept; build it (Recommended)".** The record is `accepted` and its PLAN `in-progress`. The owner accepted
   as written the 18 rows decided by this record or by the review rather than by an owner ruling: S1, S12, S13, S14, S19,
   L1, L2, L4, L6, L7, L8, L9, L10, L11, L12, L13, L14, L15. That acceptance includes the five calls this record's writer
   made, named in the prompt: L10 (a sentinel present with an empty value counts as set); L14 (`Terminate` and `Kill` after
   `End` return nil); X1b (with a survivor, `agentproc`'s error is not an `*exec.ExitError`); L5's addition of SIGSTKFLT on
   Linux; and X5's two accepted risks (on other Unix, a pgid reusable once the group has emptied after the leader's reap,
   and the full grace on every `End` there).

The matching gobble-cli 0087 amendments (R58 to `grace + 2 × WaitDelay`, R18, R61, R64, R71, R76, R91, R92) are gobble-cli's
record's, applied there, not here.

## Owner ruling at P2, 2026-12-21

Records only. P2's first build pass stopped before code: X1b's two caller tests were specified "through the `sys` seam",
which is unexported in `proctree`, so `agentproc`'s and `clienthost`'s tests cannot reach it, and a real survivor of
SIGKILL cannot be made portably. The owner ruled, 2026-12-21, **D-A: "Callers get their own tree seam (Recommended)"**.
`childAgent` and `terminal` hold an unexported interface in place of `*proctree.Tree`; the two tests swap in a fake tree
whose `End` returns `Report.Status` exit 3 with `Survivors` set and whose `Reaped` stays open; PL-X1c and PL-X1d still
apply; `proctree`'s own `TestSurvivorStatusReported` proves `Status` through `sys`. Only X1b's test column is amended,
its old text struck through in place. No exported name, row outcome or plant changes. The same stop's file-layout ruling,
D-B, changes no row and is recorded in the PLAN alone.

## More Information

* gobble-cli `0087-MADR-identify-and-clean-up-stuck-and-orphaned-tool-runs-with-a-registry-and-supervisors.md` — R3-R7, R16,
  R39-R41, R54, R57-R69, R71, R75, R76, R80, R82-R85, R89, R90 *(record pass 3: and R18's ladder, R91, R92)*: the rows this
  export carries. R75 is the export's charter;
  R76 moves the ladder and the plants; its record pass 8 merges its P6 into P3 and records the owner's 0064 rulings.
* gobble-cli `0087-PLAN-identify-and-clean-up-stuck-and-orphaned-tool-runs-with-a-registry-and-supervisors.md` — P3
  consumes this record, its Windows start included; P3 cannot start before the tag.
* gobble-cli `internal/proctree/` at `1a9ae0f` (identical to `5cc4f77`): `tree_unix.go` (the ladder, 333 lines), `seams.go`
  (clock, report, hook), `tree_linux.go`, `tree_darwin.go`, `tree_windows.go`, `tree_other.go`, `doc.go`; tests
  `ladder_0087_{unix,linux,darwin}_test.go`, `job_0087_windows_test.go`, `tree_test.go`, `alive_{unix,windows}_test.go`.
* `internal/proctree/` at this repository's `9f34f17`: `proctree.go`, `tree_unix.go`, `tree_windows.go`, `tree_other.go`,
  `deathsig_pdeathsig.go`, `deathsig_none.go`.
* [0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md](0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md) — the floor, amended
  2026-12-19 (X19).
* [0041-MADR-close-the-gaps-the-consumers-wait-on.md](0041-MADR-close-the-gaps-the-consumers-wait-on.md) — the declined
  export, amended here by reference.
* [0029-MADR-unix-client-death-pdeathsig.md](0029-MADR-unix-client-death-pdeathsig.md) — the supervising process passage,
  amended here by reference.
* [0030-MADR-record-initialize-on-arrival.md](0030-MADR-record-initialize-on-arrival.md) — the suspended start and the
  breakaway job; unchanged; the option is passed by both callers.
* [0027-MADR-agent-process-helper.md](0027-MADR-agent-process-helper.md) — P8, the leftovers' end, kept under `Watch` (X1).
* 0087's probes (its P0, `ab46c97`): the supervisor's private memory and start cost were measured at gobble's size; this
  record takes no cost position beyond "an extra process per tree", which 0087 accepted.
* The PLAN is [0064-PLAN-export-the-process-tree-and-supervisor.md](0064-PLAN-export-the-process-tree-and-supervisor.md).
