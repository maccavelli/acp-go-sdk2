---
status: complete
date: 2026-11-29
associated-madr: "0058-MADR-pin-golangci-lint-2-15-0.md"
---

# Implement 0058: pin golangci-lint v2.15.0

Associated MADR: [0058-MADR-pin-golangci-lint-2-15-0.md](0058-MADR-pin-golangci-lint-2-15-0.md)

## Goal

Every live place that names the `golangci-lint` version names v2.15.0, and the lint gate is clean with it.

## Scope

Approved in advance by the owner's ruling quoted in the MADR: "One short record pair per repository, approved now through CI (Recommended)". A finding whose fix is a real choice, a behaviour change, a new dependency or a release stops the work and goes to the owner.

Files changed:

| File | Place |
| :--- | :--- |
| `Makefile` | the install hint in `lint` |
| `scripts/go-precheck.sh` | the install hint |
| `.github/workflows/ci.yml` | the `go install` line of the lint step |
| `RELEASING.md` | the toolchain list |
| `docs/architecture.md` | the sentence on CI's `GOLANGCI_LINT` |
| `docs/decisions/0003-MADR-install-fleet-agent-workspace.md` | one dated pointer line, added |
| `docs/README.md` | this pair's two rows |

Not changed: any committed record's existing lines, `.golangci.yml`, any Go file, `go.mod`, `go.sum`.

## Implementation Steps

1. Run `make lint` with a v2.15.0 binary on a `git archive` copy of `b8b4145`. Done 2026-11-18: 4 of 4 runs report "0 issues.", exit 0.
2. Move the five pins to v2.15.0.
3. Add the dated pointer line to the 0003 MADR and the two index rows.
4. Run the gates below.

## Verification

gofmt; `go vet ./...` on the host and `GOOS=windows`, both modules; `make lint` with v2.15.0 (host and windows, both modules); `make pre-add-check`; `go mod tidy -diff` in both modules; the full test suite once, with `-race` as CI runs it; `make check-records`, `make markdownlint`, `make disclosure-check`; `actionlint` on `ci.yml` if installed.

## Rollout and Rollback

A tooling pin only, with no release. Rolling back is reverting the change commit.

## Execution record

* 2026-11-18, step 1: the red is clean; no finding to fix.
* 2026-11-29, records-only status audit (steps 2 to 4 and the Verification list). The last entry below closes the open row and sets `complete`.
  * Evidenced at `89083a5`: step 2 landed in `c0e302d` (2026-11-18). `.github/workflows/ci.yml:156`, `Makefile:91`,
    `scripts/go-precheck.sh:119`, `RELEASING.md:16` and `docs/architecture.md:1016` all name v2.15.0; a search of `Makefile`,
    `scripts` and `.github` for a `golangci-lint@v` pin other than v2.15.0 finds none. Step 3: the 0003 MADR pointer line is
    at `docs/decisions/0003-MADR-install-fleet-agent-workspace.md:110`, and this pair's two index rows exist.
  * Evidenced by CI, not by a local gate run: the `vet, gofmt, tidy, lint` step (it installs v2.15.0 and runs `make lint`, which
    lints the host and `GOOS=windows`, both modules) succeeded on `validate (ubuntu-24.04, 1.27.4)` in CI runs `45236923503`
    (`a6495a5`, schedule, 2026-11-23), `46174137836` (`3d8a796`), `46185917549` (`7ca34d7`), `46288084018` and `46297660226`
    (`0e11912`). `ci.yml:156` is v2.15.0 at each of those commits. The `markdownlint, actionlint, records, disclosure, tools`
    step succeeded in the same jobs. Both steps are `skipped` on the other matrix legs by their `runner.os == 'Linux' && !matrix.floor` condition.
  * Not evidenced: steps 2 to 4 have no recorded local gate run. No record shows `make pre-add-check`, `go vet` with `GOOS=windows`
    on its own, or a `-race` suite run for this change. CI does not run `make pre-add-check`, so the MADR's Confirmation row
    "`make pre-add-check`, `make check-records`, `make markdownlint` and CI pass" holds for all but `make pre-add-check`.
  * Why not `complete`: that one row has no evidence. It closes by a recorded `make pre-add-check` run on a tree at or after
    `c0e302d` (through the host queue), or by the owner accepting CI's green lint step alone.
* 2026-11-29, closing run: `make pre-add-check` with no file named (so every check runs, both modules) on a clean `git clone` of
  `89083a5` in a scratch directory, through `run-heavy` on this Mac, queued 160s behind another run. Exit 0 (`run-heavy` status 0,
  172s). Its one output line: "go-precheck: 327 file(s) gofmt-clean; both modules linted, vetted and tested (-race -shuffle=on,
  uncached), tidy, govulncheck." The script does not print the linter's version; the binary it used is the one on the path,
  which reports `golangci-lint has version 2.15.0 built with go1.27.4`, and `Makefile` and the script name no other. That run
  closes the Confirmation row, so every row now holds: the pins, `make lint` (host and `GOOS=windows`, both modules, by CI),
  `make check-records`, `make markdownlint` and CI, and `make pre-add-check`. Status is `complete`.
