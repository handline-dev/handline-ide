"""Tests of the merge drivers (.gitattributes, tools/git-setup.sh, tools/merge-structural.sh) and the post-rewrite hook, on a scratch
repo holding the repo's contract: python3 -m unittest tools/test_merge_drivers.py"""
import json
import os
import shutil
import subprocess
import tempfile
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SPEC = "contract/spec/webtab.json"


class Rebase(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir)
        self.env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
                    "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"}
        for path in (".gitattributes", "tools/git-setup.sh", "tools/merge-structural.sh", "tools/githooks/post-rewrite",
                     "contract/generate.py"):
            os.makedirs(os.path.dirname(os.path.join(self.dir, path)), exist_ok=True)
            shutil.copy2(os.path.join(ROOT, path), os.path.join(self.dir, path))
        shutil.copytree(os.path.join(ROOT, "contract/spec"), os.path.join(self.dir, "contract/spec"))
        for d in ("go/protocol/rpc", "go/internal/office"):
            os.makedirs(os.path.join(self.dir, d))
        self.git("init", "-q", "-b", "main")
        self.run_in(["bash", "tools/git-setup.sh"])
        self.run_in(["python3", "contract/generate.py"])
        self.commit("base")

    def run_in(self, argv, check=True):
        return subprocess.run(argv, cwd=self.dir, env=self.env, capture_output=True, text=True, check=check)

    def git(self, *args, check=True):
        return self.run_in(["git", *args], check=check)

    def commit(self, msg):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", msg)

    def write(self, path, text):
        with open(os.path.join(self.dir, path), "w") as f:
            f.write(text)

    def read(self, path):
        with open(os.path.join(self.dir, path)) as f:
            return f.read()

    def edit_spec(self, change):
        spec = json.loads(self.read(SPEC))
        change(spec["methods"])
        self.write(SPEC, json.dumps(spec, indent=1, ensure_ascii=False) + "\n")
        self.run_in(["python3", "contract/generate.py"])

    def method(self, name):
        def add(methods):
            m = json.loads(json.dumps(methods[0]))
            m["name"] = name
            return m
        return add

    def branches(self, upstream, work):
        """Commits upstream on main and work on a branch from the base, then rebases the branch onto main."""
        self.git("checkout", "-q", "-b", "work")
        work()
        self.commit("work")
        self.git("checkout", "-q", "main")
        upstream()
        self.commit("upstream")
        self.git("checkout", "-q", "work")
        return self.git("rebase", "main", check=False)

    def test_methods_added_in_different_places_settle_and_the_tip_is_regenerated(self):
        first, last = self.method("webtab.alpha"), self.method("webtab.zeta")
        r = self.branches(lambda: self.edit_spec(lambda ms: ms.insert(0, first(ms))),
                          lambda: self.edit_spec(lambda ms: ms.append(last(ms))))
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("post-rewrite:", r.stdout + r.stderr)
        names = [m["name"] for m in json.loads(self.read(SPEC))["methods"]]
        self.assertEqual((names[0], names[-1]), ("webtab.alpha", "webtab.zeta"))
        self.assertEqual(self.git("status", "--porcelain", "--untracked-files=no").stdout, "")
        self.assertEqual(self.run_in(["python3", "contract/generate.py", "--check"], check=False).returncode, 0)
        self.assertIn("webtab.zeta", self.read("go/protocol/rpc/methods_gen.go"))
        self.assertIn("webtab.alpha", self.read("go/protocol/rpc/methods_gen.go"))

    def test_both_sides_changing_one_method_stop_with_a_conflict(self):
        def summary(text):
            return lambda: self.edit_spec(lambda ms: ms[0].update(summary=text))
        r = self.branches(summary("Upstream's words."), summary("The branch's words."))
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("<<<<<<<", self.read(SPEC))

    def test_a_clean_line_merge_is_left_unformatted(self):
        os.makedirs(os.path.join(self.dir, "go/x"))
        base = 'package x\n\nimport (\n\t"os"\n\t"fmt"\n)\n\nfunc A() {}\n\n\n\n\n\nfunc B() {}\n'
        self.write("go/x/x.go", base)
        self.commit("go")
        r = self.branches(lambda: self.write("go/x/x.go", base.replace("A() {}", "A() { fmt.Println() }")),
                          lambda: self.write("go/x/x.go", base.replace("B() {}", "B() { os.Exit(0) }")))
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn('\t"os"\n\t"fmt"\n', self.read("go/x/x.go"))

    @unittest.skipUnless(shutil.which("mergiraf"), "mergiraf is not installed")
    def test_go_imports_and_adjacent_functions_settle(self):
        os.makedirs(os.path.join(self.dir, "go/x"))
        base = 'package x\n\nimport (\n\t"fmt"\n)\n\nfunc A() { fmt.Println() }\n'
        self.write("go/x/x.go", base)
        self.commit("go")

        def add(pkg, fn):
            return lambda: self.write("go/x/x.go", base.replace('\t"fmt"\n', f'\t"fmt"\n\t"{pkg}"\n')
                                      + f"\nfunc {fn}() {{ _ = {pkg}.ToUpper }}\n")
        r = self.branches(add("strings", "B"), add("bytes", "C"))
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        got = self.read("go/x/x.go")
        for want in ('"strings"', '"bytes"', "func B()", "func C()"):
            self.assertIn(want, got)
        self.assertEqual(self.run_in(["gofmt", "-l", "go/x/x.go"]).stdout, "")


if __name__ == "__main__":
    unittest.main()
