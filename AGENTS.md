# AGENTS.md

Instructions for AI coding agents working in this repository. All agents read
this file. A repository-local `CLAUDE.md` / `.claude/rules/` / `.grok/rules/` /
`.opencode/rules.md` / `.codex/rules/` / `.kilo/agent/` wins only where it is
more specific than this file.

This repository is the Go SDK for the Agent Client Protocol, module
`github.com/maccavelli/acp-go-sdk2`. How the tree is put together now is documented
in `docs/architecture.md`. The documentation index is `docs/README.md`. The
language floor is the `go` line in `go.mod` and `cmd/generate/go.mod`.

## Dependencies

No dependency may be added without a MADR in this repository that names it.
Lockfiles change in the same commit as the first import, and are cleaned in
the commit that removes the last. `go mod tidy -diff` is clean at every commit.

## MADR and PLAN before mutating work

**Whenever the user asks for an MADR and a plan, load the
`madr-and-plan-writing` skill first** and follow it for authoring, naming and
review. This applies both to writing a fresh pair and to amending an existing
one.

The name is exact — it is the `name:` field of the skill. A mistyped call
returns `Unknown skill`, and an agent that proceeds without the skill writes
something shaped like a MADR while missing the required headings and the
directory rule below. Verify against the filesystem rather than memory:

```bash
ls -d ~/.claude/skills/*madr* ~/.grok/skills/*madr* ~/.codex/skills/*madr* ~/.agents/skills/*madr* 2>/dev/null
grep '^name:' ~/.claude/skills/*madr*/SKILL.md ~/.grok/skills/*madr*/SKILL.md ~/.codex/skills/*madr*/SKILL.md ~/.agents/skills/*madr*/SKILL.md 2>/dev/null
```

**Read-only investigation is allowed with no pair.** Reading, searching,
`git log` / `git show` / `git diff`, and existing tests or diagnostics that
do not write the tree do not need a MADR.

**Mutating work is not.** Before the first write, name the
`docs/decisions/NNNN-MADR-*` / `docs/decisions/NNNN-PLAN-*` pair being
executed, or stop and write one.

Mutating means: creating, editing, or deleting files; staging or committing
(except the bootstrap exception below); dependency or lockfile changes;
CI / config / hook changes; builds or installers that write the tree,
`$HOME`, or a live service; generating committed artifacts.

Order:

1. Investigate (read-only).
2. Write or amend the MADR (`status: proposed` unless the owner already
   decided). Present it. Do not implement.
3. Write or amend the PLAN. Present it.
4. Mutate **only after** the owner explicitly approves execution
   (`proceed`, `execute the plan`, `do phase N`). Stay inside that PLAN.
5. Anything discovered mid-execution that is out of scope waits: amend the
   pair, re-approve, then continue. Completing a phase is not permission to
   invent the next unwritten one.

Follow-up vs greenfield:

- **Same topic** (debug, leftover phase, bug found in that plan's live
  run): amend that number. Add a PLAN phase or an amendment in the MADR. Do
  not silently rewrite historical rationale.
- **Greenfield**: next unused `NNNN`, new MADR, new PLAN, same slug. No
  mutation until that PLAN is approved.

Bootstrap exception: authoring `docs/decisions/NNNN-MADR-*`,
`docs/decisions/NNNN-PLAN-*`, this file, and the per-agent pointers
(`.claude/rules/`, `.grok/rules/`, `.opencode/rules.md`, `.codex/rules/`,
`.kilo/agent/`) does not require a *prior* pair. Putting source, tests, CI,
or product config in that same commit is a violation.

Commits and pushes on a protected branch follow `sysadmin-git-branch-gates`:
per-turn authorization, or a session grant from the owner's own message in this
conversation, within its words. Each tag needs the owner's word in that turn.
Each push that triggers a release or deployment needs the owner's word in that
turn; no session grant covers either. A push to an unprotected branch still
needs the owner's word in that turn.

When the user asks where a document belongs, load `documentation-writing`.

## Records

```text
docs/decisions/NNNN-MADR-short-slug.md
docs/decisions/NNNN-PLAN-short-slug.md
docs/reports/NNNN-REPORT-short-slug.md
docs/reports/NNNN-GATES-short-slug.md
```

- `NNNN` is a zero-padded 4-digit number, one sequence across
  `docs/decisions/` and `docs/reports/`. A MADR and its PLAN share the same
  number and the same slug.
- **Next number** comes from `python3 scripts/check_records.py --next`.
  Never reuse a number, never renumber an existing record, never leave a gap
  deliberately.
- `make check-records` validates naming, pairing, placement, and every
  relative link in the records and the unnumbered docs: the root `README.md`,
  `docs/README.md`, `docs/architecture.md`, `docs/guides/`, `RELEASING.md`,
  `CHANGELOG.md`, `tools/README.md` and this file. It reads the files git
  tracks or would, not those `.gitignore` ignores. If Make is absent, run
  `python3 scripts/check_records.py --check-all`.
- Cite records by full filename, never by number alone. Cite another
  repository's record by repository and filename; a relative link cannot reach
  it.
- `docs/README.md` indexes every record by hand. Update it in the same change.

## Pre-add checks

- Before staging Go files, or any file a Go build or test reads, run
  `make pre-add-check FILES="..."` with the changed files. It runs
  `scripts/go-precheck.sh`: `gofmt` on the named `.go` files; then, for both
  modules whole, `golangci-lint` with `.golangci.yml` for the host and for
  `GOOS=windows`, `go vet`, `go test -race -shuffle=on`, uncached, as CI runs
  it, `go mod tidy -diff`, and `govulncheck` at the version pinned in
  `.github/workflows/ci.yml`. When every named file is docs-safe, the paths
  CI ignores, no Go check runs. With no file named, `gofmt` covers every
  tracked and untracked `.go` file
  (0047-MADR-pre-add-check-full-coverage.md). `GO_PRECHECK_SKIP_VULN=1` skips
  the vulnerability check offline. A file that fails is not committed.
- Before every commit, run `make check-records`, `make markdownlint` and
  `make disclosure-check`.
- The verification tools a PLAN's steps run, the gate set, the test hosts,
  planted breaks and the release checks, are in `tools/`; `tools/README.md`
  says how. Before committing a change to them, to `scripts/`, or to a
  workflow, run `make check-tools`.
- A file that fails is not committed.

## CI routing

- `.github/workflows/ci.yml` runs every check. A change to the docs-safe paths
  alone, its `paths-ignore` (`docs/**`, `AGENTS.md`, `RELEASING.md`,
  `CHANGELOG.md`, `tools/README.md` and the agent-rule files), runs
  `.github/workflows/docs.yml` instead: `make markdownlint`,
  `make check-records` and `make disclosure-check`, the targets CI runs too. A
  change to any other file runs CI; a `v*` tag and the schedule always do.
- The root `README.md` is not docs-safe: `docs_test.go` reads it. A Markdown
  file that code starts to read leaves the set, in both workflows.
  `scripts/check_ci_filters.py`, in `make check-tools`, fails when the two
  workflows' paths, gates or pins disagree, or when CI ignores a file that Go
  code names (0037-MADR-align-docs-ci-and-disclosure-gates.md).

## Identifiers

Nothing committed carries a hostname, account name, org-internal path, or a
real-machine absolute path. Use placeholders (`<user>`, `/home/<user>/...`).

- When recording an identifier scan in a record or a commit, describe what was
  scanned for ("the local account name", "the hostname domain"); never quote
  it.
- Pushes to GitHub pass through a global pre-push disclosure guard. Before
  asking the owner to push, fetch, then run the guard itself over the outgoing
  commits with `make push-guard` (`python3 scripts/push_guard.py`; `--remote`
  and `--branch` default to `origin` and `main`). It exits with the guard's
  status, and 1 when the guard is missing.

- Never bypass it with `--no-verify`.
- `make disclosure-check` (`scripts/check_disclosure.py`) is the portable part,
  run in CI and in the Docs workflow: it refuses a real user-home path in any
  tracked file, and prints only file, line and category. It carries no private
  data, so it does not replace `make push-guard`.

## Commits

`git commit --no-edit`. Never pass `-m` / `--message` / `-F`. The global
`prepare-commit-msg` hook writes the message from the staged diff.

The owner commits on `main` most of the time. At a commit point the agent
runs the pre-add checks and may stage what passed. It commits or pushes on
`main` only with the owner's explicit permission in that turn, naming the
act: permission to commit is not permission to push, and permission given
in one turn does not carry to the next. Without it, the agent stops with the
changes staged, and the owner commits. An agent does not merge into `main`.
On any other branch, an agent commits only on a branch the owner names in
that turn, `feature/<slug>` by default, and only after an explicit ask.
