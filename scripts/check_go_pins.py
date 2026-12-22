#!/usr/bin/env python3
"""Check that the Go pins agree (0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md, phases 1 and 3).

It reads go.mod, cmd/generate/go.mod and .github/workflows/ci.yml. With --floor
and --newest different it requires:

  go        the `go` line of both modules equals --floor
  toolchain the `toolchain` line of both modules equals go<--newest>
  matrix    the CI matrix line `go: ['<floor>', '<newest>']` lists exactly
            --floor and --newest, in that order
  include   every `include` entry of the matrix that names a go version names
            --floor, and there is at least one
  sweep     no other Go version token, `go 1.X.Y` or `go1.X.Y`, appears in
            those three files (a stray `GOTOOLCHAIN=go1.27.4`, say)

With --floor equal to --newest (one version that is both; the amendment of
2026-12-19 to the 0063 MADR, rows G2 to G7) it requires:

  go        the `go` line of both modules equals that version
  toolchain neither module has a `toolchain` line
  matrix    the CI matrix line lists exactly that version
  include   no `include` entry names a go version
  sweep     as above

It prints one line per failure and reads no network and runs no Go.

Usage: python3 scripts/check_go_pins.py --floor V --newest V [--root DIR]
Exit 0 when every pin agrees; 1 when one does not; 2 when a file cannot be read.
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

MODULES = ("go.mod", "cmd/generate/go.mod")
WORKFLOW = ".github/workflows/ci.yml"
MATRIX_RE = re.compile(r"^\s*go:\s*\[(?P<items>[^\]]*)\]\s*(#.*)?$")
TOKEN_RE = re.compile(r"(?<![\w.])go ?(?P<v>1\.\d+\.\d+)(?!\w|\.\d)")
INCLUDE_RE = re.compile(r"^\s*(?:-\s*)?go:\s*(?P<v>'[^']*'|\"[^\"]*\"|[^\s#]+)\s*(#.*)?$")


def _unquote(s: str) -> str:
    s = s.strip()
    if len(s) >= 2 and s[0] == s[-1] and s[0] in "'\"":
        return s[1:-1]
    return s


def _directive(text: str, name: str) -> str | None:
    """The value of the module directive `name`, or None when absent."""
    m = re.search(rf"^{name}\s+(\S+)\s*$", text, re.MULTILINE)
    return m.group(1) if m else None


def check_modules(root: Path, floor: str, newest: str) -> list[str]:
    problems: list[str] = []
    for rel in MODULES:
        text = (root / rel).read_text(encoding="utf-8")
        go = _directive(text, "go")
        if go != floor:
            problems.append(f"go: {rel} has go line {go!r}, want {floor!r}")
        tc = _directive(text, "toolchain")
        if floor == newest:
            if tc is not None:
                problems.append(f"toolchain: {rel} has toolchain line {tc!r}, want none")
        elif tc != f"go{newest}":
            problems.append(f"toolchain: {rel} has toolchain line {tc!r}, want 'go{newest}'")
    return problems


def check_workflow(root: Path, floor: str, newest: str) -> list[str]:
    problems: list[str] = []
    lines = (root / WORKFLOW).read_text(encoding="utf-8").splitlines()
    matrix: list[list[str]] = []
    includes: list[str] = []
    in_include = False
    for line in lines:
        stripped = line.strip()
        if stripped.startswith("#"):
            continue
        if stripped == "include:":
            in_include = True
            continue
        if in_include:
            m = INCLUDE_RE.match(line)
            if m:
                includes.append(_unquote(m.group("v")))
                continue
            if stripped and not stripped.startswith(("-", "floor:", "experiment:", "traceback:", "os:")):
                in_include = False
        m = MATRIX_RE.match(line)
        if m and not in_include:
            matrix.append([_unquote(x) for x in m.group("items").split(",") if x.strip()])
    if len(matrix) != 1:
        problems.append(f"matrix: {WORKFLOW} has {len(matrix)} `go: [...]` lines, want 1")
    else:
        want = [floor] if floor == newest else [floor, newest]
        if matrix[0] != want:
            problems.append(f"matrix: {WORKFLOW} lists {matrix[0]!r}, want {want!r}")
    if floor == newest:
        for v in includes:
            problems.append(f"include: {WORKFLOW} include entry names go {v!r}, want none")
        return problems
    if not includes:
        problems.append(f"include: {WORKFLOW} has no include entry naming a go version")
    for v in includes:
        if v != floor:
            problems.append(f"include: {WORKFLOW} include entry names {v!r}, want {floor!r}")
    return problems


def check_sweep(root: Path, floor: str, newest: str) -> list[str]:
    """A Go version token in the pinned files that is neither pin: `go 1.X.Y` or `go1.X.Y`.

    A module version such as v1.26.3 has no `go` before it and is not matched.
    """
    problems: list[str] = []
    for rel in (*MODULES, WORKFLOW):
        text = (root / rel).read_text(encoding="utf-8")
        for n, line in enumerate(text.splitlines(), 1):
            for m in TOKEN_RE.finditer(line):
                if m.group("v") not in (floor, newest):
                    problems.append(f"sweep: {rel}:{n} names Go {m.group('v')}, neither {floor} nor {newest}")
    return problems


def check(root: Path, floor: str, newest: str) -> list[str]:
    return check_modules(root, floor, newest) + check_workflow(root, floor, newest) + check_sweep(root, floor, newest)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent)
    ap.add_argument("--floor", required=True)
    ap.add_argument("--newest", required=True)
    args = ap.parse_args(argv)
    try:
        problems = check(args.root, args.floor, args.newest)
    except OSError as e:
        print(f"check_go_pins: {e}", file=sys.stderr)
        return 2
    for p in problems:
        print(p)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
