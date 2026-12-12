"""Tests of check_go_pins.py (0063-PLAN-pin-go-1-27-5-and-floor-1-26-12.md, phase 1)."""

from __future__ import annotations

import shutil
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_go_pins as c  # noqa: E402

FLOOR = "1.26.12"
NEWEST = "1.27.5"
ROOT_MOD = f"module example.com/m\n\ngo {FLOOR}\n\ntoolchain go{NEWEST}\n"
GEN_MOD = f"module example.com/m/cmd/generate\n\ngo {FLOOR}\n\ntoolchain go{NEWEST}\n"
CI = f"""jobs:
  test:
    strategy:
      matrix:
        os: [ubuntu-24.04, macos-15]
        go: ['{FLOOR}', '{NEWEST}']
        include:
          - go: '{FLOOR}'
            floor: true
          # a comment
          - os: windows-2025
            go: '{FLOOR}'
            traceback: crash
    runs-on: ${{{{ matrix.os }}}}
"""


class PinTests(unittest.TestCase):
    def tree(self, root_mod=ROOT_MOD, gen_mod=GEN_MOD, ci=CI) -> Path:
        d = Path(tempfile.mkdtemp(prefix="pins-"))
        self.addCleanup(shutil.rmtree, d, ignore_errors=True)
        (d / "cmd/generate").mkdir(parents=True)
        (d / ".github/workflows").mkdir(parents=True)
        (d / "go.mod").write_text(root_mod, encoding="utf-8")
        (d / "cmd/generate/go.mod").write_text(gen_mod, encoding="utf-8")
        (d / ".github/workflows/ci.yml").write_text(ci, encoding="utf-8")
        return d

    def problems(self, **kw) -> list[str]:
        return c.check(self.tree(**kw), FLOOR, NEWEST)

    def test_tree_at_new_pins_passes(self):
        self.assertEqual(self.problems(), [])

    def test_old_toolchain_in_root(self):
        got = self.problems(root_mod=ROOT_MOD.replace(f"toolchain go{NEWEST}", "toolchain go1.27.4"))
        self.assertTrue(got[0].startswith("toolchain: go.mod "), got)
        self.assertEqual(len(got), 2, got)  # the pin line, and the sweep

    def test_old_go_line_in_generate(self):
        got = self.problems(gen_mod=GEN_MOD.replace(f"go {FLOOR}", "go 1.26.11"))
        self.assertTrue(got[0].startswith("go: cmd/generate/go.mod "), got)
        self.assertEqual(len(got), 2, got)  # the pin line, and the sweep

    def test_matrix_floor_differs(self):
        got = self.problems(ci=CI.replace(f"go: ['{FLOOR}', ", "go: ['1.26.11', "))
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("matrix: "), got)

    def test_matrix_newest_differs(self):
        got = self.problems(ci=CI.replace(f"'{NEWEST}']", "'1.27.4']"))
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("matrix: "), got)

    def test_include_entry_differs(self):
        got = self.problems(ci=CI.replace(f"            go: '{FLOOR}'\n            traceback", "            go: '1.26.11'\n            traceback"))
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("include: "), got)

    def test_stray_token_only_the_sweep_catches(self):
        # A comment in ci.yml and a trailing comment line in go.mod: every
        # pin line stays right, so no other check can fail.
        got = self.problems(ci=CI + "# was GOTOOLCHAIN=go1.27.4\n")
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("sweep: "), got)
        got = self.problems(root_mod=ROOT_MOD + "// old: go 1.26.11\n")
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("sweep: go.mod:"), got)

    def test_stray_token_before_a_period_or_in_an_archive_name(self):
        for tail in (
            "# pinned to go1.27.4.\n",
            "# was go 1.26.11.\n",
            "# https://go.dev/dl/go1.27.4.linux-amd64.tar.gz\n",
            "# toolchain@v0.0.1-go1.27.4.darwin-arm64\n",
        ):
            got = self.problems(ci=CI + tail)
            self.assertEqual(len(got), 1, (tail, got))
            self.assertTrue(got[0].startswith("sweep: "), (tail, got))

    def test_sweep_ignores_module_versions_and_pins(self):
        extra = "require example.com/x v1.26.3\n// GOVERSION=go1.27.5 and go 1.26.12\n"
        self.assertEqual(self.problems(root_mod=ROOT_MOD + extra), [])

    def test_no_include_entry(self):
        got = self.problems(ci=CI.replace("include:", "excluded:"))
        self.assertTrue(any(p.startswith("include: ") for p in got), got)

    def test_missing_file_exits_2(self):
        d = self.tree()
        (d / "go.mod").unlink()
        self.assertEqual(c.main(["--root", str(d), "--floor", FLOOR, "--newest", NEWEST]), 2)


if __name__ == "__main__":
    unittest.main()
