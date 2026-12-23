"""Tests of tools/localrefs.py; the pr-rules workflow runs them: python3 -m unittest tools/test_localrefs.py"""
import os
import subprocess
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import localrefs  # noqa: E402


def diff(path: str, *lines: str) -> str:
    return f"+++ b/{path}\n@@ -0,0 +1,{len(lines)} @@\n" + "".join(f"+{l}\n" for l in lines)


class Mentions(unittest.TestCase):
    def test_what_github_would_notify(self):
        self.assertEqual(localrefs.mentions("ask @human, (@vitejs and @types/node"), ["human", "vitejs", "types"])
        self.assertEqual(localrefs.mentions("`@human` a@human.com x/@y @@z"), [])


class Messages(unittest.TestCase):
    def test_a_bare_mention_outside_code_is_refused(self):
        got = localrefs.scan_message("Ask @human first\n\nthen `@human`\n```\n@human\n```\n", "m")
        self.assertEqual(got, ["m:1: mention: @human"])

    def test_our_own_handles_pass(self):
        self.assertEqual(localrefs.scan_message("thanks @handline-dev and @nightee99", "m"), [])

    def test_task_and_message_ids_are_refused_in_the_subject_too(self):
        got = localrefs.scan_message("My turn: ask cards (T6721)\n\nfrom msg_3e39bfa", "m")
        self.assertEqual(got, ["m:1: task id: T6721", "m:3: message id: msg_3e39bfa"])
        self.assertTrue(localrefs.scan_message("Two at once (T12, T345)", "m"))

    def test_the_subject_git_writes_for_a_merge_passes(self):
        self.assertEqual(localrefs.scan_message("Merge branch 'story/t6670-x' into main", "m"), [])
        self.assertEqual(localrefs.scan_message("Merge origin/main into story/t6670-x", "m"), ["m:1: task id: t6670"])


ME = "7+someone@users.noreply.github.com"


class Emails(unittest.TestCase):
    def test_only_the_pushing_accounts_own_noreply_address_passes(self):
        for email in ("1+x@users.noreply.github.com", "handline@users.noreply.github.com", "t@t", "me@corp.test",
                      "noreply@example.com", "8+someone@users.noreply.github.com", ""):
            self.assertEqual(localrefs.scan_emails([("author", email)], "c", ME), [f"c: author email: {email} (expected {ME})"])
        self.assertEqual(localrefs.scan_emails([("author", ME), ("committer", ME)], "c", ME), [])

    def test_a_collaborators_noreply_passes_and_another_noreply_or_plain_email_does_not(self):
        asked = []

        def collaborators():
            asked.append(1)
            return {"9+mate@users.noreply.github.com"}

        mate, stranger = "9+mate@users.noreply.github.com", "10+stranger@users.noreply.github.com"
        self.assertEqual(localrefs.scan_emails([("author", mate), ("committer", mate)], "c", ME, collaborators), [])
        self.assertEqual(localrefs.scan_emails([("author", stranger)], "c", ME, collaborators),
                         [f"c: author email: {stranger} (expected {ME})"])
        self.assertEqual(localrefs.scan_emails([("author", "me@corp.test")], "c", ME, collaborators),
                         [f"c: author email: me@corp.test (expected {ME})"])
        asked.clear()
        localrefs.scan_emails([("author", ME)], "c", ME, collaborators)
        self.assertEqual(asked, [])

    def test_ident_sees_a_config_flag_or_env_override_on_the_next_commit(self):
        script = os.path.join(os.path.dirname(os.path.abspath(__file__)), "localrefs.py")
        base = {k: v for k, v in os.environ.items() if not k.startswith(("GIT_AUTHOR_", "GIT_COMMITTER_", "GIT_CONFIG_"))}
        cases = [({"GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": ME, "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": ME}, 0),
                 ({"GIT_CONFIG_PARAMETERS": "'user.name'='a' 'user.email'='1+x@users.noreply.github.com'"}, 1),
                 ({"GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": ME}, 1),
                 ({"GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": ME, "GIT_COMMITTER_NAME": "a",
                   "GIT_COMMITTER_EMAIL": "handline@users.noreply.github.com"}, 1)]
        for env, want in cases:
            r = subprocess.run([sys.executable, script, "ident", "--identity", ME], env={**base, **env}, capture_output=True, text=True)
            self.assertEqual(r.returncode, want, (env, r.stderr))


    def test_the_identity_a_lent_run_is_sent_stands_for_gh_and_must_be_a_noreply(self):
        script = os.path.join(os.path.dirname(os.path.abspath(__file__)), "localrefs.py")
        env = {**os.environ, "GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": ME, "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": ME,
               "PATH": "/usr/bin:/bin"}  # no gh on it: the sent identity is the only answer
        for sent, want in ((ME, 0), ("8+someone@users.noreply.github.com", 1), ("me@corp.test", 1)):
            r = subprocess.run([sys.executable, script, "ident"], env={**env, "HANDLINE_PUSH_IDENTITY": sent}, capture_output=True, text=True)
            self.assertEqual(r.returncode, want, (sent, r.stderr))
        self.assertIn("not a noreply address", r.stderr)


class Diff(unittest.TestCase):
    def test_a_mention_in_prose_is_refused(self):
        got = localrefs.scan_diff(diff("docs/a.md", "a comment naming @human opens an ask", "write `@human`"), [])
        self.assertEqual(got, ["docs/a.md:1: mention in prose: @human"])
        got = localrefs.scan_diff(diff("contract/spec/tasks.json", '"description": "names @human"'), [])
        self.assertEqual(got, ["contract/spec/tasks.json:1: mention in prose: @human"])
        self.assertEqual(localrefs.scan_diff(diff("contract/fixtures/a.json", '"text": "@human which one?"'), []), [])

    def test_a_comment_is_prose_and_a_literal_is_code(self):
        lines = ('const AT = /@human\\b/; // a comment that names @human', 'if s == "@human" {', "   * asks @human",
                 'x = "@human"  # names @human')
        got = localrefs.scan_diff(diff("a.ts", *lines[:1]) + diff("a.go", *lines[1:3]) + diff("a.py", lines[3]), [])
        self.assertEqual(got, ["a.ts:1: mention in prose: @human", "a.go:2: mention in prose: @human",
                               "a.py:1: mention in prose: @human"])

    def test_only_the_names_that_collide(self):
        self.assertEqual(localrefs.scan_diff(diff("docs/a.md", "see @types/node"), []), [])


if __name__ == "__main__":
    unittest.main()
