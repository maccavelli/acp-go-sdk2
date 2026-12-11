---
status: proposed
date: 2026-12-11
associated-madr: "0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md"
---

# Implement 0063: pin Go 1.27.5 as the toolchain and move the floor to Go 1.26.12

Associated MADR: [0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md](0063-MADR-pin-go-1-27-5-and-floor-1-26-12.md)

## Goal

Move every pin of the toolchain to go1.27.5 and, by the owner's answer to the MADR's row S3, the floor to go1.26.12, so
that `govulncheck` passes at both versions in CI. The model is
[0055-PLAN-pin-go-1-27-4-and-floor-1-26-11.md](0055-PLAN-pin-go-1-27-4-and-floor-1-26-11.md). The steps below assume
S3's recommended option; a different answer changes steps 2.3 to 2.6 and is recorded as a deviation.

## Scope

**Preconditions.** The MADR is `accepted` with rows S3 and S16 answered. The owner approves this PLAN. The pair and its
two index rows are committed alone (bootstrap exception).

**Files changed.**

| Phase | Files |
| :--- | :--- |
| 1 | `go.mod`; `cmd/generate/go.mod`; `.github/workflows/ci.yml`; `README.md` (lines 20-21); `cmd/generate/internal/mutate/mutate_test.go`; `docs/README.md` (line 220 and the two rows of this pair); `CHANGELOG.md` (`Unreleased`) |
| 2 | this PLAN's execution record; the MADR's status |

**Not changed:** `go.sum`; any `.go` file but the two fixtures; `tools/test_tools.py` (S11); the Makefile (S8); the two
CI pin-check steps; `docs/README.md:170`-`:171` (history).

**Out of scope:** the `x/net` and `x/crypto` modules (S13); the machines' `GOTOOLCHAIN` (S19); a release, unless S16's
answer asks for one, and then only its notes report and the tag, the owner's.

## Implementation Steps

### Phase 0: re-ground

At HEAD, with each result recorded: `git status --porcelain` (clean, else S20); `git grep -n -E '1\.27\.4|1\.26\.11'`
outside the records finds exactly the places of the MADR's table (T1-T5, F1-F5, H1, D1); `ci.yml` lines 59-69 (matrix
and `include`), 74, 86-88, 89-104, 141-146; `Makefile:60`-`:65`; `go version` prints `go1.27.5` here and the
exit statuses of `govulncheck` at go1.26.11 (1) and go1.26.12 (0) still hold. A difference is a deviation: stop.
Exit criterion: no blocker; each cited line read at HEAD.

### Phase 1: the build (one pass, a fresh worker)

1. `go mod edit -toolchain=go1.27.5` in the root and in `cmd/generate` (S1, S2); with S3 option 1,
   `go mod edit -go=1.26.12` in each. `go mod tidy` in each module; `go.sum` must not change.
2. `ci.yml`: `go: ['1.26.12', '1.27.5']` (`:59`) and `go: '1.26.12'` in the two `include` entries (`:61`, `:68`)
   (S4, S5).
3. `README.md:20`-`:21` (S9); the two fixtures at `mutate_test.go:92` and `:287` (S12).
4. `docs/README.md:220` and this pair's two rows (S10); `CHANGELOG.md`: one bullet under `## Unreleased` (S17).
5. Check (each command's output to a scratch file, its exit status read before any filter):
   * `git grep -n -E '1\.27\.4|1\.26\.11'` outside the records finds only H1 and D1 (the MADR's Confirmation).
   * `go mod tidy -diff` prints nothing in both modules; `go.sum` is unchanged (`git diff --stat`).
   * `govulncheck@v1.9.0 ./...` (the version `ci.yml:143` pins) in both modules at go1.27.5, and with
     `GOTOOLCHAIN=go1.26.12`: four runs, each exit 0 (S14).
   * CI's two pin-check steps, copied from `ci.yml:89`-`:104` to a scratch Python or bash file taking the tree and
     the two versions: both pass on the tree; "the newest is the toolchain line" fails on a copy whose `go.mod` says
     `toolchain go1.27.4`; "the floor is the go line" fails on a copy whose `cmd/generate/go.mod` says
     `go 1.26.11`. The two failing runs are the plants, and their failure text goes in the execution record.
   * `actionlint .github/workflows/ci.yml` exit 0 (S7).
   * `make test` under `GOTOOLCHAIN=go1.26.12` passes the root's leak guard (S8).
6. Gates, one heavy run per host at a time, `-race` never on WSL:
   * here: `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- make pre-add-check FILES="go.mod
     cmd/generate/go.mod .github/workflows/ci.yml README.md cmd/generate/internal/mutate/mutate_test.go"`, exit 0
     (includes `-race` and `govulncheck`);
   * `make check-tools`, `make check-records`, `make markdownlint`, `make disclosure-check`, each exit 0 (S11);
   * `python3 tools/gates.py floor api tidy nojsonv2 winvet platforms` through `run-heavy`, exit 0;
   * the Linux and Windows hosts: `python3 tools/gates.py linux windows` through `scripts/run-on-host`, each log's `go
     version` line naming go1.27.5. A host not reached is recorded as not run, with the reason, not as a pass.
   * `go version -m` is not run: this repository builds no shipped binary.
7. Stage by path (S20), show `git diff --cached`, and stop. The owner commits and pushes.

Exit criterion: no blocker; every decided row S1-S12, S14, S17 checked; both plants caught.

### Phase 2: CI, on the owner's push

`python3 tools/watch_ci.py <rev>` (with `--settle 900`, as 0055's record found necessary): the six jobs pass at
`1.26.12` and `1.27.5`. If CI picks a different Go (a job shows another `go version`, or a pin check fails), stop and
report: it means a pin was missed or the matrix and a `toolchain` line disagree; do not edit the matrix to match a
job. S16: if the owner chose a release, the notes report and the tag follow under their own steps.
Exit criterion: no blocker; S18 checked; this PLAN set `complete`.

## Verification

* Both `go.mod` files read the `toolchain go1.27.5` and, by S3, `go 1.26.12`; `go.sum` unchanged.
* `govulncheck` exits 0 in both modules at go1.27.5 and at the floor.
* The two pin checks pass on the tree and fail on the two plants.
* `make pre-add-check` (with `-race`), `make check-tools` and the gates above exit 0.
* CI's six jobs pass on the pushed commit.

## Rollout and Rollback

* **Rollout:** one commit on `main`, by the owner (`AGENTS.md`, "Commits"), then the owner's push. Release per S16.
* **Rollback before a release:** revert the commit. `govulncheck` then fails again at go1.26.11 and in a go1.27.4 job.
* **After a release:** the pins only move forward, by a record like this one.

## Execution record

Not started. Each phase's pass is numbered here, with every command's exit status, any deviation dated, and what was not
done and why.
