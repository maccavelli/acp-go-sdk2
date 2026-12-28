# Release notes for v1.40.0, against v1.39.1

Observed 2026-12-27 on the working tree over `2e9f7fa`, for
[0067-PLAN-abandon-an-in-process-agent-on-demand.md](../decisions/0067-PLAN-abandon-an-in-process-agent-on-demand.md),
Phase 3. This report drafts the text of the GitHub release for `v1.40.0`, as `RELEASING.md` describes it. It decides
nothing. It is committed before the tag, so the tagged tree holds it. `make api` is run again on the release commit
before the tag.

Each statement names its source: a record, the changelog, or a command whose output is quoted here.

Summary:

- One exported addition: `(*agentproc.Process).Abandon`. `make api` against `v1.39.1`: "0 incompatible, 1 compatible";
  packages `unstable`, `remote` and `proctree`: 0 incompatible, not gated. `scripts/api_breaks.json` is unchanged.
- The release is a minor, `v1.40.0`: an exported addition with no incompatible change.
- The default is unchanged: a program that never calls `Abandon` behaves as before, `Kill`'s abandonment grace included.
- The ACP schema pin stays `1.35.0`.

The section "Release text" is what goes into the GitHub release.

## Release text

### v1.40.0

A minor release to `agentproc`: a caller can now end the abandonment's grace on demand, so a test of the abandon path
waits on no clock. The record is
[0067-MADR-abandon-an-in-process-agent-on-demand.md](../decisions/0067-MADR-abandon-an-in-process-agent-on-demand.md).
`make api` reports 0 incompatible and 1 compatible change against `v1.39.1`.

#### Added

- **`agentproc`: `(*Process).Abandon`.** It gives up waiting on the agent. The steps of `Close` and `Kill`, in progress
  or to come, wait no more, send no SIGTERM, and kill, as under `Kill`. For an `InProcess` agent it also ends the
  abandonment's grace: a `Serve` that has not returned once killed is abandoned at once, with `ErrKilled` and
  `ErrAbandoned` joined, while a `Serve` that has already returned keeps its own error. `Abandon` starts no stop:
  `Close`, `Kill` or their `Context` forms stop the agent, and a connection's end after `Abandon` kills at once. For a
  child agent it is `Kill`'s hurry alone. It is safe to call more than once and from several goroutines.

#### What changes on the wire

- Nothing. No ACP type, method or encoding changes.

#### For maintainers

- **Default unchanged.** A program that never calls `Abandon` sees no change, `Kill`'s abandonment grace included.
- **Tests.** Each decided row of the MADR has its test, and each planted break of the PLAN was seen to fail the test it
  names; the PLAN's execution record lists them.

## Sources not in the release text

- **`make api`,** run on this Mac in the working tree against `v1.39.1`, exit 0: "against v1.39.1: 0 incompatible, 1
  compatible"; "compatible: agentproc: (*Process).Abandon: added"; "reported packages unstable, remote, proctree: 0
  incompatible, not gated".
- **The changelog:** `CHANGELOG.md`, `v1.40.0`.
- **The records:** the MADR and PLAN 0067, rows A1 to A17 and A20, and the PLAN's "Phase 3, pass 1 (2026-12-27)".
- **Tag and publish** are the owner's, by `RELEASING.md`'s "Tag and Publish": the annotated tag, the GitHub release
  whose body `tools/release_body.py` extracts from this report, and the checks after it.
