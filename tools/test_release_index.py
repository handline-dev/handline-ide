"""Tests of tools/release-index.jq, the releases an app of each channel is offered: python3 -m unittest tools/test_release_index.py"""
import copy
import json
import subprocess
import unittest
from pathlib import Path

JQ = Path(__file__).resolve().parent / "release-index.jq"


def release(n, kind, latest=False, draft=False):
    return {"tagName": f"v0.1.{n}", "name": f"Handline 0.1.{n}" + (f" ({kind})" if kind else ""), "isLatest": latest, "isDraft": draft}


RELEASES = [
    release(852, "Nightly"),
    release(860, "Canary"),
    release(850, "", latest=True),
    release(870, "Nightly"),
    release(880, "Canary", draft=True),
    release(99, "Canary"),
]


def offered(channel, releases=RELEASES):
    out = subprocess.run(["jq", "-r", "--arg", "channel", channel, "-f", str(JQ)], input=json.dumps(releases), capture_output=True, text=True, check=True)
    return out.stdout.split()


class ReleaseIndexTest(unittest.TestCase):
    def test_an_app_is_offered_its_own_channel_and_more_stable_ones_newest_first(self):
        self.assertEqual(offered("canary"), ["v0.1.870", "v0.1.860", "v0.1.852", "v0.1.850", "v0.1.99"])
        self.assertEqual(offered("nightly"), ["v0.1.870", "v0.1.852", "v0.1.850"])
        self.assertEqual(offered("stable"), ["v0.1.850"])

    def test_a_newer_stable_reaches_every_channel_and_numbers_sort_as_numbers(self):
        later = copy.deepcopy(RELEASES) + [release(1000, "", latest=True)]
        later[2]["isLatest"] = False
        self.assertEqual(offered("canary", later)[0], "v0.1.1000")
        self.assertEqual(offered("nightly", later)[0], "v0.1.1000")
        self.assertEqual(offered("stable", later), ["v0.1.1000"])
