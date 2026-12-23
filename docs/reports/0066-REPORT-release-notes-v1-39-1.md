# Release notes for v1.39.1, against v1.39.0

Observed 2026-12-23 on the working tree over `ce1c09a`, for
[0064-PLAN-export-the-process-tree-and-supervisor.md](../decisions/0064-PLAN-export-the-process-tree-and-supervisor.md),
P5. This report drafts the text of the GitHub release for `v1.39.1`, as `RELEASING.md` describes it. It decides
nothing. It is committed before the tag, so the tagged tree holds it. `make api` is run again on the release commit
before the tag.

Each statement names its source: a record, the changelog, or a command whose output is quoted here.

Summary:

- No exported change. `make api` against `v1.39.0`: "0 incompatible, 0 compatible"; packages `unstable`, `remote`
  and `proctree`: 0 incompatible, not gated. `go doc -short ./proctree` and the declarations of `go doc -all
  ./proctree` are those of `v1.39.0` under `GOOS` `linux`, `darwin`, `freebsd`, `windows`, `js` and `wasip1`.
  `scripts/api_breaks.json` is unchanged.
- The release is a patch, `v1.39.1`: it fixes how `proctree` decides that a process has ended, on Linux and Windows
  ([0064-MADR-export-the-process-tree-and-supervisor.md](../decisions/0064-MADR-export-the-process-tree-and-supervisor.md),
  rows L37 to L41).
- The ACP schema pin stays `1.35.0`.

The section "Release text" is what goes into the GitHub release.

## Release text

### v1.39.1

A patch to `proctree`, the process tree that `agentproc` and `clienthost` run on and that a host may import: a tree's
end no longer reads a process as gone while it still runs and holds the tree's descriptors. The record is
[0064-MADR-export-the-process-tree-and-supervisor.md](../decisions/0064-MADR-export-the-process-tree-and-supervisor.md),
rows L37 to L41. `make api` reports no change against `v1.39.0`.

#### Fixed

- **Linux: a process whose main thread has exited is live while its other threads run.** Its `/proc/<pid>/stat`
  reads `Z`, its main thread's state, while `num_threads` is above 1. `End`'s ladder, `EndGroup` and the supervisor's
  reaping of adopted children now count a process as ended only when its stat reads `Z` or `X` with `num_threads` 1
  or less, both from one read. Such a process now gets the whole grace and SIGKILL; before, it was read as gone, sent
  nothing and named nowhere, and the descriptors it held stayed open after `End` returned.
- **Linux: a process that cannot be read counts as live.** A stat or status read that fails for a reason other than
  the process's end (`EACCES`, as `hidepid=1` gives for another user's process; a field that does not parse) now keeps
  the process in the listing and names it in `Report.ListErr`, and the ladder fails safe: the whole grace, SIGKILL,
  `WaitDelay`, then the reap. Such a process is never signalled by its process ID. On a host where such reads fail,
  every stop waits the whole grace and `WaitDelay`.
- **Windows: `End` waits for every process of the job.** It freezes the job, so that a start in it fails, lists its
  members, holds a handle on each that is still the job's, terminates the job, and waits up to `WaitDelay` for every
  one, not only the leader; what remains is named in `Report.Survivors` and waited for off the call. A freeze or a
  listing that fails is reported in `Report.ListErr`, the job is still terminated, and `End` waits the whole
  `WaitDelay`; a member it may not open is named in `Report.NoHandle`.
- **Windows: an `Attach` tree's `End` waits for its members**, and still never reaps the leader, which its caller
  reaps. After `Release`, `End` waits for the leader alone, up to `WaitDelay`.

#### What changes on the wire

- Nothing. No ACP type, method or encoding changes.

#### For maintainers

- **Tests.** Each of rows L37 to L41 has its tests, and each of the PLAN's sixteen planted breaks for them was seen
  to fail a test, on the Linux machine or the Windows laptop; the PLAN's execution record lists them.

## Sources not in the release text

- **`make api`,** run on this Mac in the working tree against `v1.39.0`, exit 0: "against v1.39.0: 0 incompatible, 0
  compatible"; "reported packages unstable, remote, proctree: 0 incompatible, not gated".
- **The changelog:** `CHANGELOG.md`, `Unreleased`.
- **The records:** the MADR and PLAN 0064, rows L37 to L41 and the owner's rulings of 2026-12-22, and the PLAN's
  "Phase P5, pass 1 (2026-12-23)".
- **Tag and publish** are the owner's, by `RELEASING.md`'s "Tag and Publish": the annotated tag, the GitHub release
  whose body `tools/release_body.py` extracts from this report, and the checks after it.
