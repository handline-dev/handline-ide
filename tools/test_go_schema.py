"""Tests of tools/go_schema.py and its renumber in the post-rewrite hook, on a scratch repo: python3 -m unittest tools/test_go_schema.py"""
import os
import shutil
import subprocess
import tempfile
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MIG = "go/kit/store/migrations"


class Schema(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir)
        self.env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
                    "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"}
        for path in ("tools/go_schema.py", "tools/githooks/post-rewrite"):
            os.makedirs(os.path.dirname(os.path.join(self.dir, path)), exist_ok=True)
            shutil.copy2(os.path.join(ROOT, path), os.path.join(self.dir, path))
        os.makedirs(os.path.join(self.dir, MIG))
        self.step("0100_base.sql")
        self.git("init", "-q", "-b", "main")
        self.git("config", "core.hooksPath", "tools/githooks")
        self.commit("base")

    def run_in(self, argv, check=True):
        return subprocess.run(argv, cwd=self.dir, env=self.env, capture_output=True, text=True, check=check)

    def git(self, *args, check=True):
        return self.run_in(["git", *args], check=check)

    def commit(self, msg):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", msg)

    def step(self, name, body="SELECT 1;\n"):
        with open(os.path.join(self.dir, MIG, name), "w") as f:
            f.write(body)

    def steps(self):
        return sorted(os.listdir(os.path.join(self.dir, MIG)))

    def check(self):
        return self.run_in(["python3", "tools/go_schema.py", "--check"], check=False)

    def test_check_passes_whole_steps_and_refuses_a_gap_and_a_shared_number(self):
        self.step("0101_a.sql", "-- additive\nSELECT 1;\n")
        self.assertEqual(self.check().returncode, 0)
        self.step("0103_c.sql")
        r = self.check()
        self.assertEqual(r.returncode, 1)
        self.assertIn("step 102 is missing", r.stderr)
        os.remove(os.path.join(self.dir, MIG, "0103_c.sql"))
        self.step("0101_b.sql")
        r = self.check()
        self.assertEqual(r.returncode, 1)
        self.assertIn("share number 101", r.stderr)

    def test_a_rebase_moves_the_branchs_steps_after_mains_and_leaves_mains(self):
        self.git("checkout", "-q", "-b", "work")
        self.step("0101_b.sql")
        self.step("0102_c.sql")
        self.commit("the branch's steps")
        self.git("checkout", "-q", "main")
        self.step("0101_a.sql")
        self.commit("main's step")
        self.git("checkout", "-q", "work")
        r = self.git("rebase", "main")
        self.assertIn("0101_b.sql -> 0102_b.sql;0102_c.sql -> 0103_c.sql", r.stdout + r.stderr)
        self.assertEqual(self.steps(), ["0100_base.sql", "0101_a.sql", "0102_b.sql", "0103_c.sql"])
        self.assertEqual(self.git("status", "--porcelain").stdout, "")
        self.assertEqual(self.git("rev-list", "--count", "main..HEAD").stdout.strip(), "1")
        self.assertEqual(self.check().returncode, 0)

    def test_a_rebase_leaves_an_untracked_step_and_a_renamed_step_of_mains_alone(self):
        self.step("0101_a.sql")
        self.commit("main's first step")
        self.git("checkout", "-q", "-b", "work")
        self.git("mv", f"{MIG}/0101_a.sql", f"{MIG}/0101_a2.sql")
        self.step("0102_b.sql")
        self.commit("the branch renames main's step and adds one")
        self.git("checkout", "-q", "main")
        self.step("0102_c.sql")
        self.commit("main's step")
        self.git("checkout", "-q", "work")
        self.step("0103_wip.sql")
        r = self.git("rebase", "main")
        self.assertIn("0102_b.sql -> 0103_b.sql", r.stdout + r.stderr)
        self.assertEqual(self.steps(), ["0100_base.sql", "0101_a2.sql", "0102_c.sql", "0103_b.sql", "0103_wip.sql"])
        self.assertEqual(self.git("status", "--porcelain").stdout, f"?? {MIG}/0103_wip.sql\n")

    def test_check_refuses_a_file_that_is_no_step_and_a_mark_that_is_not_exact(self):
        self.step("0101_a.sql", "-- additive \nSELECT 1;\n")
        with open(os.path.join(self.dir, MIG, "notes.txt"), "w") as f:
            f.write("x")
        r = self.check()
        self.assertEqual(r.returncode, 1)
        self.assertIn("notes.txt is not named NNNN_name.sql", r.stderr)
        self.assertIn("0101_a.sql: an additive step's first line is exactly -- additive", r.stderr)

    def test_a_rebase_with_no_shared_number_moves_nothing(self):
        self.git("checkout", "-q", "-b", "work")
        self.step("0102_b.sql")
        self.commit("the branch's step")
        self.git("checkout", "-q", "main")
        self.step("0101_a.sql")
        self.commit("main's step")
        self.git("checkout", "-q", "work")
        r = self.git("rebase", "main")
        self.assertNotIn("post-rewrite", r.stdout + r.stderr)
        self.assertEqual(self.steps(), ["0100_base.sql", "0101_a.sql", "0102_b.sql"])


if __name__ == "__main__":
    unittest.main()
