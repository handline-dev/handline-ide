"""Tests of tools/release_notes.py: python3 -m unittest tools/test_release_notes.py"""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import release_notes as rn  # noqa: E402


class ReleaseNotesTest(unittest.TestCase):
    def test_first_clause_without_task_ids(self):
        self.assertEqual(rn.clause("Agents run in Chat: every workspace's sessions run headless (T9771)"), "Agents run in Chat")
        self.assertEqual(rn.clause("Reads cost less; the pool keeps eight (T1, T22)"), "Reads cost less")
        self.assertEqual(rn.clause("fix the 10:30 label."), "Fix the 10:30 label")
        self.assertEqual(rn.clause("Fix X (T12): more"), "Fix X")

    def test_a_subject_with_a_local_id_or_a_mention_is_left_out(self):
        for s in ("Answer msg_ab12cd3 at once", "Hand T123 over: why", "Thanks @someone for it", "(T12)"):
            self.assertEqual(rn.clause(s), "", s)

    def test_the_new_build_goes_first_and_replaces_a_build_of_its_version(self):
        old = json.dumps({"builds": [{"version": "0.1.5", "notes": ["stale"]}, {"version": "0.1.4", "notes": ["Older"]}]})
        got = rn.merge(old, "0.1.5", ["B: x (T1)", "A", "B: y"])
        self.assertEqual(got, {"builds": [{"version": "0.1.5", "notes": ["B", "A"]}, {"version": "0.1.4", "notes": ["Older"]}]})

    def test_no_or_broken_old_notes_start_a_new_file(self):
        for old in ("", "nope", "[]"):
            self.assertEqual(rn.merge(old, "0.1.1", ["A"]), {"builds": [{"version": "0.1.1", "notes": ["A"]}]})

    def test_old_builds_drop_off_past_keep(self):
        old = json.dumps({"builds": [{"version": f"0.1.{i}", "notes": []} for i in range(rn.KEEP + 5, 0, -1)]})
        self.assertEqual(len(rn.merge(old, "0.1.999", [])["builds"]), rn.KEEP)


if __name__ == "__main__":
    unittest.main()
