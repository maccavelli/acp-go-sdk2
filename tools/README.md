# Verification tools

What a PLAN's steps run before their record, beyond `make pre-add-check`
([0031-MADR-verification-tools-in-repository.md](../docs/decisions/0031-MADR-verification-tools-in-repository.md)).
Python 3 and its standard library; each tool is run as `python3 tools/<tool>.py`
and prints its usage with `--help`.

## Setting up

| Variable | For | Value |
| :--- | :--- | :--- |
| `ACP_LINUX_HOST` | `remote.py --host linux`, the `linux` gate | an SSH host or alias with Go |
| `ACP_WINDOWS_HOST` | `remote.py --host windows`, the `windows` gate, `leftovers.py` | an SSH host or alias with Go and Git's bash |
| `DISCLOSURE_DENY` | `idscan.py` | the push guard's deny list; unset, `~/.config/git/disclosure-deny` |
| `ACP_TOOLS_CACHE` | every tool's cache | unset, the user's cache directory, under `acp-go-sdk2-tools` |

No host name, account or path of a machine belongs in this directory: the
hosts come from the variables, and the identifiers from the deny list. A tool
that needs a variable that is unset stops and names it.

Logs go to `.cache/tools/<tool>/`, which git ignores; `--out DIR` puts them
elsewhere. Caches, Go's and the planted breaks' copies of the tree, go to the
cache directory, outside the tree.

## The tools

| Tool | What it does |
| :--- | :--- |
| `gates.py [--all] [GATE...]` | the gate set, one gate at a time; no gate named, every gate but the hosts'; `--all` adds the hosts' gates, so every gate runs |
| `floor.py` | `go vet` and `go test -race` in both modules at the `go` line's toolchain |
| `platforms.py [--tree DIR]` | `golangci-lint` for Linux and FreeBSD, and `go vet` per platform, over `./agentproc/...`, `./clienthost/...` and `./internal/...`; `--tree DIR` checks the tree `DIR` names, by default this repository |
| `remote.py tree --host H` | the tree's tests on a test host. `--host` names the test host, `linux` or `windows`, whose SSH host or alias `ACP_LINUX_HOST` or `ACP_WINDOWS_HOST` gives; `tree`, `pkg` and `test` each require it, and it has no default |
| `remote.py pkg --host H [--goarch ARCH] [--tree DIR] PKG [FLAG...]` | one package's test binary, built here for the host's operating system and the architecture `--goarch` names, `amd64` by default, from the tree `--tree` names, by default the repository, and run there with the flags |
| `remote.py test --host H [--module DIR] [--tree DIR] [--timeout S] -- ARG...` | the tree copied to a test host, the one `--tree` names, by default the repository, and `go test ARG...` run there in the module directory `--module` names, `.` by default, each argument quoted, so `-race`, `-run`, `-count` and packages are passed as given; `-race` is refused before the copy when the host's `go env CGO_ENABLED` is not `1`. `--timeout` is the seconds the remote `go test` may take, 3600 by default. Each `remote.py` run removes its remote directory, after a pass, a failure or a timeout (exit 124), and checks it is gone: one left behind is named, exit 3 |
| `leftovers.py [--name IMAGE ...]` | test binaries left running on the Windows host: a process whose image name ends in `.test.exe`, or is exactly one that `--name` gives, compared whole and without case; exit 0 when none is left, 1 when one is, 2 when the list could not be read |
| `idscan.py [--all \| --range A..B \| --paths F...]` | identifiers, by the place they are found; `--all` scans every tracked file, `--paths` the files named, and `--range` the lines each commit in `A..B` adds, by commit, path and line; with none of the three it scans the files changed since `HEAD` and the untracked ones |
| `plants.py SPEC.json [--tree DIR] [--keep]` | planted breaks, each in its own copy of the tree, here or on a host, under `-race` or in another module when the plant asks; `--tree DIR` copies the tree `DIR` names, by default the repository, and `--keep` keeps the scratch copies, which are removed after the run by default |
| `release_body.py VERSION REV` | a release's body, from its release-notes report |
| `publication.py VERSION COMMIT BODY` | ten checks of a release's publication; its two CI checks read the CI workflow's (`ci.yml`) runs alone, main's head's own from any ref or its nearest docs-safe ancestor's, and the tag's |
| `consumer.py VERSION` | a module at the floor that uses the release: `agentproc`'s taps, `ClientRefusals`, `AgentRefusals`, `Kind`, `IsMethodNotFound`, `PickPermissionOption`, `CompactionTimeline`, `ExtensionMux`, `TraceMeta`, and an elicitation form's `Fields`, `ParseValue` and `Check`, `Process.WaitContext`, `EndedCleanly`, `ToolCallTimeline`, `clienthost`'s `Files` and `Terminals`, an `InProcess` agent through `ServeAgent` with a `Transcript` as its taps, and a child's stderr tail, and in its `go test`, `acptest.Connect` with `WithElicitationCheck` and `PresentNotice`, and a transcript read with `ReadRecords`, checked with `ValidateGolden` and `Decode`, and replayed with `ConnectReplay`, and a `ScriptAgent` served through `remote.NewHandler` and dialled over `ws://` and `http://`, and an `InProcess` agent closed through `Process.CloseContext`, another under a bound with a client handler that ignores its context, its error read with `errors.Is` for `acp.ErrHandlersRunning`, and a client connection with `WithNotificationOverflowPolicy(acp.OverflowCloseConnection)`, the opt-out from the default `OverflowBlock`, and `WithMaxQueuedBytes` with its `QueuedBytes`, and a `RequestId` that refuses `{}`, and `WithReceivingMiddleware`, `WithSendingMiddleware` and `WithObserver` counting what they see, with `RequestIDFromContext`, a refusal over `WithMaxConcurrentRequests` and a misuse read with `errors.Is` for `acp.ErrSendingMiddleware`, and in its `go test` a `ToolCallStream` written through `io.WriteString`, finished, and read back with `ToolCallTimeline`, and an `acptest` pair whose agent advertises `sessionCapabilities.systemPrompt`: an append `SystemPrompt` the agent is given, an override one refused with a `*CapabilityError`, and `Negotiated`'s `AllowsValue` of both, and an `InProcess` agent whose `Serve` ignores every step, under an hour's `Grace`, given up with `Process.Abandon` and closed, its error read with `errors.Is` for `agentproc.ErrAbandoned`, so `v1.40.0` or later |
| `consumer_probe.py [--tree DIR] [--run PATTERN]` | the consumer before the tag: `consumer.py`'s program and test in a module at the floor that requires the SDK through a `replace` onto the repository, or onto `DIR`, such as a planted break's copy; `--tree DIR` is the tree the `replace` names, by default the repository; tidied, vetted, built, run, tested and built for Windows; run by the step that changes `consumer.py`; it says nothing of the proxy or the checksum database, which `consumer.py VERSION` checks after the tag; `--run PATTERN` is the run pattern of its `go test`, and every test runs by default |
| `interop.py [--ts REV] [--py REV] [--tree DIR] [PAIR...]` | package `remote` against the official TypeScript and Python SDKs, each cloned at a pinned revision into the cache: `example/remote dial` against each one's example server, and their example clients against `example/remote serve`, over Streamable HTTP and WebSocket, eight pairs; `--ts REV` is the revision of the TypeScript SDK to clone, by default the one pinned in `interop.py`; `--py REV` is the Python SDK's, by default the one pinned there; `--tree DIR` builds `example/remote` from the tree `DIR` names, such as a planted break's copy, by default the repository; needs `node`, `npm`, `npx` and `uv`, and `localhost:8000` free; macOS or Linux |
| `watch_ci.py REV [--branch B]` | every CI run of a commit, or of one branch, waited for, watched, and read once every job has settled (`--settle`, 180 s, `--every`, 10 s); it waits up to `--minutes` minutes for the commit's first run, 20 by default, and `--more` seconds for further runs once one has appeared, 30 by default |
| `ci_jobs.py tally \| failure RUN \| env RUN VAR` | CI's job history, the CI workflow's (`ci.yml`) runs alone: every job's first attempt counted by job and conclusion; each failed job's step, seed and crash; a variable's value in each step's environment, checked with `--expect` and `--others`; `tally` reads the runs of `--branch`, `main` by default, the most recent `--runs` of them, 40 by default; `--created` is passed to `gh run list --created` as given, such as `'<2026-10-22T20:00:00Z'`, and is not set by default; `--markdown` also prints the groups as a table; `--attempt N` limits `failure` to attempt N, every attempt by default, and `env` to attempt N, the run's latest by default. Each log is read by its job id, so it is that job's own attempt |
| `find.py lines \| files` | lines or files, without `grep`; a path named that is no file, or is a directory, exits 2 saying so |
| `procs.py TEXT...` | processes, without `pgrep` |

`gates.py --help` lists the gates. A plant in `plants.py`'s list is:

```json
{"name": "Kill running Close",
 "edits": [{"file": "agentproc/agentproc.go", "old": "...", "new": "..."}],
 "pkg": "./agentproc", "run": "^TestKill$", "want": "Kill took longer than",
 "host": "windows"}
```

`host` is optional. Each `old` must occur once in its file, and the plant
must fail its test with `want` in the output.

Three more keys are optional: `timeout`, `go test`'s `-timeout` (`300s`);
`"race": true`, the test under `-race`; and `"module": "cmd/generate"`, the
directory of the copy, holding a `go.mod`, that `go test` runs in (`.`). A
host plant that sets `race` or `module` runs through `remote.py test`, one
that sets neither through `remote.py pkg`. A key not named here is refused.

```json
{"name": "change path without the lock",
 "edits": [{"file": "toolstream.go", "old": "...", "new": "..."}],
 "pkg": ".", "run": "^TestToolCallStreamConcurrent$",
 "want": "race detected during execution of test",
 "race": true, "host": "linux"}
```

## Testing the tools

`make check-tools` compiles every tool and runs `tools/test_tools.py`, which
needs neither a host nor the network; CI runs it in its records step. What
needs a host or the network is run by the step that changes it, and recorded
in its PLAN.
