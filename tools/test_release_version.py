"""Tests of tools/release_version.py: python3 -m unittest tools/test_release_version.py"""
import unittest

from release_version import next_version


class ReleaseVersionTest(unittest.TestCase):
    def test_a_new_commit_is_build_zero_and_above_every_old_number(self):
        self.assertEqual(next_version(1450, ["v0.1.902", "v0.1.903"]), "0.1450.0")

    def test_the_same_commit_again_takes_the_next_build(self):
        self.assertEqual(next_version(1450, ["v0.1.903", "v0.1450.0"]), "0.1450.1")
        self.assertEqual(next_version(1450, ["v0.1450.0", "v0.1450.1", "v0.1449.7"]), "0.1450.2")

    def test_an_older_commit_than_the_highest_release_is_refused(self):
        with self.assertRaises(ValueError):
            next_version(1449, ["v0.1450.0"])

    def test_no_tags_starts_at_build_zero(self):
        self.assertEqual(next_version(5, []), "0.5.0")

    def test_a_stable_is_never_refused_for_being_below_a_newer_build(self):
        self.assertEqual(next_version(1449, ["v0.1450.0", "v0.1449.0"], stable=True), "0.1449.1")
        self.assertEqual(next_version(1449, ["v0.1450.0"], stable=True), "0.1449.0")
