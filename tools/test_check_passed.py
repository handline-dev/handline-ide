"""Tests of the record of trees tools/check.sh already passed: python3 -m unittest tools/test_check_passed.py"""
import os
import shutil
import subprocess
import tempfile
import time
import unittest
from pathlib import Path

ROOT = Path(__file__).parent.parent
PLAN = "kind=none,apps=no,full="  # what check.sh plans in a repository where HEAD is the base


class CheckPassed(unittest.TestCase):
    def setUp(self):
        self.dir = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir, True)
        (self.dir / "tools").mkdir()
        for name in ("check.sh", "check_passed.py", "leakcheck.py"):
            shutil.copy(ROOT / "tools" / name, self.dir / "tools" / name)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.email", "t@example.com")
        self.git("config", "user.name", "t")
        self.commit("first")

    def git(self, *args):
        return subprocess.run(["git", *args], cwd=self.dir, check=True, capture_output=True, text=True).stdout

    def commit(self, name):
        (self.dir / name).write_text(name)
        self.git("add", ".")
        self.git("commit", "-q", "-m", name)

    def passed(self, verb="lookup", plan=PLAN):
        return subprocess.run(["python3", "tools/check_passed.py", verb, plan], cwd=self.dir, capture_output=True, text=True)

    def check(self):
        env = {k: v for k, v in os.environ.items() if k not in ("GITHUB_ACTIONS", "GITHUB_EVENT_NAME", "CHECK_FULL", "CHECK_ALL")}
        return subprocess.run(["tools/check.sh"], cwd=self.dir, env=env, capture_output=True, text=True, timeout=60)

    def test_a_recorded_tree_passes_at_once(self):
        self.assertEqual(self.passed().returncode, 1)
        self.assertEqual(self.passed("record").returncode, 0)
        r = self.check()
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("check.sh: PASS (this tree passed at ", r.stderr)

    def test_a_changed_tree_is_a_miss(self):
        self.passed("record")
        self.commit("second")
        self.assertEqual(self.passed().returncode, 1)
        self.assertNotIn("this tree passed", self.check().stderr)

    def test_a_dirty_tree_is_a_miss(self):
        self.passed("record")
        (self.dir / "stray").write_text("x")
        self.assertNotIn("this tree passed", self.check().stderr)

    def test_another_plan_is_a_miss(self):
        self.passed("record")
        self.assertEqual(self.passed(plan="kind=go,apps=turbo,full=").returncode, 1)

    def test_a_record_over_a_day_old_is_dropped(self):
        self.passed("record")
        path = Path(self.git("rev-parse", "--absolute-git-dir").strip()) / "check-passed"
        tree = self.git("rev-parse", "HEAD^{tree}").strip()
        path.write_text(f"{tree} {PLAN} {int(time.time()) - 25 * 3600}\n")
        self.assertEqual(self.passed().returncode, 1)


if __name__ == "__main__":
    unittest.main()
