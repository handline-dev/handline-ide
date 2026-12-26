"""Tests of tools/release_notes.py and its commit-msg hook: python3 -m unittest tools/test_release_notes.py"""
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TRAILER = "Co-Authored-By: A <a@example.com>"


class ReleaseNotesTest(unittest.TestCase):
    def setUp(self):
        self.dir = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)
        # Outside any hook's or person's git settings. The hook's identity check asks gh for the account: a stub answers, so an
        # identity this run was sent (a run on a lent Mac) is not passed on.
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_") and k != "HANDLINE_PUSH_IDENTITY"}
        self.env |= {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1", "PATH": f"{self.dir}/bin:{os.environ['PATH']}"}
        email = "1+a@users.noreply.github.com"
        (self.dir / "bin").mkdir()
        (self.dir / "bin" / "gh").write_text(f"#!/bin/sh\necho {email}\n")
        (self.dir / "bin" / "gh").chmod(0o755)
        self.repo = self.dir / "repo"
        for path in ("tools/release_notes.py", "tools/localrefs.py", "tools/localrefs.allow", "tools/githooks/commit-msg"):
            (self.repo / path).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / path, self.repo / path)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "a")
        self.git("config", "user.email", email)
        self.commit("Start")
        self.git("tag", "start")

    def git(self, *args):
        return subprocess.run(["git", "-C", str(self.repo), *args], env=self.env, capture_output=True, text=True, check=True).stdout

    def commit(self, subject, *lines):
        """A commit made past the hook, with the lines as its trailers."""
        self.git("commit", "-q", "--no-verify", "--allow-empty", "-m", "\n".join([subject, "", *lines, TRAILER]))

    def tool(self, *args, stdin=""):
        return subprocess.run([sys.executable, "tools/release_notes.py", *args], cwd=self.repo, env=self.env, input=stdin,
                              capture_output=True, text=True)

    def test_repo_links_each_line_to_its_commits(self):
        self.commit("a", "Release-note: new: A button.")
        self.commit("b", "Release-note: new: A button.", "Release-note: fixed: A read.")
        sha = {s: self.git("rev-parse", f"HEAD~{n}").strip() for n, s in ((1, "a"), (0, "b"))}
        out = self.tool("--repo", "https://github.com/o/r/", "start..HEAD").stdout
        link = lambda s: f"[`{sha[s][:7]}`](https://github.com/o/r/commit/{sha[s]})"
        self.assertEqual(out, f"## New\n\n- A button. {link('b')} {link('a')}\n\n## Fixed\n\n- A read. {link('b')}\n")

    def test_groups_in_order_newest_first_without_what_no_user_sees(self):
        self.commit("a", "Release-note: fixed: Old fix.")
        self.commit("b", "Release-note: new: A button.", "Release-note: fixed: Said twice.")
        self.commit("c", "Release-note: none")
        self.commit("d")
        self.commit("e", "Release-note: broken: Unknown kind.")
        self.commit("e2", "Release-note: fixed: Cards of T123 open.")  # local-ref-ok
        self.commit("f", "Release-note: improved: A page.")
        self.commit("g", "Release-note: fixed: Said twice.")
        self.assertEqual(self.tool("start..HEAD").stdout,
                         "## New\n\n- A button.\n\n## Improved\n\n- A page.\n\n## Fixed\n\n- Said twice.\n- Old fix.\n")
        self.commit("h", "Release-note: faster: A read.")
        self.assertEqual(self.tool("-1").stdout, "## Faster\n\n- A read.\n")

    def test_stable_opens_with_its_highlights_and_closes_each_kind(self):
        self.commit("a", "Release-note: new: One.", "Release-note: new: Two.", "Release-note: fixed: Three.")
        got = self.tool("--stable", "0.1.4", "start..HEAD", stdin="First thing.\n\n  Second thing.\n").stdout
        self.assertEqual(got, "## Highlights\n\n- First thing.\n- Second thing.\n\n## Everything since 0.1.4\n\n"
                              "<details>\n<summary><b>New · 2</b></summary>\n\n- One.\n- Two.\n\n</details>\n\n"
                              "<details>\n<summary><b>Fixed · 1</b></summary>\n\n- Three.\n\n</details>\n")
        self.assertEqual(self.tool("--stable", "0.1.4", "HEAD..HEAD", stdin="Only.\n").stdout, "## Highlights\n\n- Only.\n")

    def test_a_long_range_is_cut_to_fit_and_points_to_the_full_list(self):
        sys.path.insert(0, str(ROOT / "tools"))
        import release_notes
        groups = {"New": [f"{n:05} {'x' * 90}" for n in range(1500)], "Fixed": ["Last."]}
        kept, more = release_notes.fitted(groups, release_notes.TEXT_BUDGET, "https://x/compare/a...b")
        self.assertLess(sum(len(line) + 3 for lines in kept.values() for line in lines), release_notes.TEXT_BUDGET)
        self.assertEqual(kept["New"][:2], groups["New"][:2])
        self.assertNotIn("Fixed", kept)
        self.assertEqual(more, f"{1501 - len(kept['New'])} more changes are not listed here; see [the full list of changes](https://x/compare/a...b).")
        self.assertEqual(release_notes.fitted({"New": ["A."]}, release_notes.TEXT_BUDGET, "u"), ({"New": ["A."]}, ""))

    def test_check_names_the_commits_without_a_usable_line(self):
        self.commit("Good", "Release-note: none")
        self.commit("fixup! Good")
        self.assertEqual(self.tool("--check", "start..HEAD").returncode, 0)
        self.commit("Local", "Release-note: fixed: Cards of T123 open.")  # local-ref-ok
        self.assertIn("task id: T123", self.tool("--check", "-1").stderr)  # local-ref-ok
        self.git("reset", "-q", "--hard", "HEAD^")
        self.commit("Bad")
        r = self.tool("--check", "start..HEAD")
        self.assertEqual(r.returncode, 1)
        self.assertIn(f"commit {self.git('rev-parse', '--short', 'HEAD').strip()}: no Release-note line", r.stderr)
        self.assertEqual(r.stderr.count("release-note: commit"), 1)

    def hook(self, message):
        """What the hook says to a commit with this message; nothing when it lets it through."""
        r = subprocess.run(["git", "-c", "core.hooksPath=tools/githooks", "commit", "-q", "--allow-empty", "-m", message],
                           cwd=self.repo, env=self.env, capture_output=True, text=True)
        self.assertEqual(r.returncode != 0, r.stderr != "", r.stderr)
        return r.stderr

    def test_the_hook_lets_a_usable_line_through(self):
        for lines in (["Release-note: none"], ["Release-note: new: A button.", "Release-note: fixed: A label."],
                      [f"Release-note: faster: {'x' * 100}"]):
            self.assertEqual(self.hook("\n".join(["Subject", "", "Why.", "", *lines, TRAILER])), "", lines)
        for subject in ("fixup! Subject", "squash! Subject", "amend! Subject"):
            self.assertEqual(self.hook(subject), "", subject)

    def test_the_hook_refuses_with_the_format_and_an_example(self):
        for lines, why in (([TRAILER], "no Release-note line"),
                           (["Release-note: feature: A button.", TRAILER], "`<kind>: <sentence>`: feature: A button."),
                           (["Release-note: A button.", TRAILER], "`<kind>: <sentence>`: A button."),
                           (["Release-note: fixed:", TRAILER], "`<kind>: <sentence>`: fixed:"),
                           ([f"Release-note: new: {'x' * 101}", TRAILER], "101 characters, over 100"),
                           (["Release-note: none", "", TRAILER], "outside the last paragraph")):
            said = self.hook("\n".join(["Subject", "", *lines]))
            self.assertIn(why, said)
            self.assertIn("Release-note: <kind>: <sentence>", said)
            self.assertIn("Example:\n\n  Release-note: fixed: ", said)

    def test_the_hook_lets_a_merge_through(self):
        self.git("switch", "-q", "-c", "side", "start")
        self.commit("Side")
        self.git("switch", "-q", "main")
        self.commit("Main")
        self.git("-c", "core.hooksPath=tools/githooks", "merge", "-q", "--no-ff", "-m", "Bring side in", "side")
        self.assertEqual(len(self.git("log", "-1", "--format=%P").split()), 2)


if __name__ == "__main__":
    unittest.main()
