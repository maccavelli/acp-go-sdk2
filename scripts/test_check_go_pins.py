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


ONE = "1.27.5"
ONE_ROOT_MOD = f"module example.com/m\n\ngo {ONE}\n"
ONE_GEN_MOD = f"module example.com/m/cmd/generate\n\ngo {ONE}\n"
ONE_CI = f"""jobs:
  test:
    strategy:
      matrix:
        os: [ubuntu-24.04, macos-15]
        go: ['{ONE}']
        include:
          # a comment
          - os: windows-2025
            traceback: crash
    runs-on: ${{{{ matrix.os }}}}
"""


class OneVersionTests(unittest.TestCase):
    """The equal mode: --floor and --newest are the same version (G7)."""

    tree = PinTests.tree

    def one(self, root_mod=ONE_ROOT_MOD, gen_mod=ONE_GEN_MOD, ci=ONE_CI) -> list[str]:
        return c.check(self.tree(root_mod=root_mod, gen_mod=gen_mod, ci=ci), ONE, ONE)

    def test_one_version_tree_passes(self):
        self.assertEqual(self.one(), [])

    def test_toolchain_line_left_in(self):
        got = self.one(root_mod=ONE_ROOT_MOD + f"\ntoolchain go{ONE}\n")
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("toolchain: go.mod "), got)
        got = self.one(gen_mod=ONE_GEN_MOD + f"\ntoolchain go{ONE}\n")
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("toolchain: cmd/generate/go.mod "), got)

    def test_go_line_differs(self):
        got = self.one(root_mod=ONE_ROOT_MOD.replace(f"go {ONE}", "go 1.26.12"))
        self.assertEqual(len(got), 2, got)  # the pin line, and the sweep
        self.assertTrue(got[0].startswith("go: go.mod "), got)

    def test_matrix_of_two_versions(self):
        got = self.one(ci=ONE_CI.replace(f"go: ['{ONE}']", f"go: ['1.26.12', '{ONE}']"))
        self.assertTrue(any(p.startswith("matrix: ") for p in got), got)

    def test_include_entry_names_a_go_version(self):
        got = self.one(ci=ONE_CI.replace("          - os: windows-2025\n", f"          - os: windows-2025\n            go: '{ONE}'\n"))
        self.assertEqual(len(got), 1, got)
        self.assertTrue(got[0].startswith("include: "), got)

    def test_main_exit_codes(self):
        d = self.tree(root_mod=ONE_ROOT_MOD, gen_mod=ONE_GEN_MOD, ci=ONE_CI)
        self.assertEqual(c.main(["--root", str(d), "--floor", ONE, "--newest", ONE]), 0)
        (d / "go.mod").write_text(ONE_ROOT_MOD + f"\ntoolchain go{ONE}\n", encoding="utf-8")
        self.assertEqual(c.main(["--root", str(d), "--floor", ONE, "--newest", ONE]), 1)


if __name__ == "__main__":
    unittest.main()
