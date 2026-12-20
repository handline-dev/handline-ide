#!/usr/bin/env python3
"""The run's key check (conformance.py, Keys) fails a known key in a field without x-ref, whole or as a word, and generate.py types x-ref."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import conformance as c
import generate as g

REF = {"type": "string", "x-ref": "account"}
SPEC = {
    "components": {"schemas": {
        "Account": {"type": "object", "properties": {"name": REF, "label": {"type": "string"}}},
    }},
    "methods": [
        {"name": "accounts.list", "result": {"schema": {"type": "object", "properties": {
            "accounts": {"type": "array", "items": {"$ref": "#/components/schemas/Account"}}}}}},
        {"name": "thing.get", "result": {"schema": {"type": "object", "properties": {
            "account": {"oneOf": [REF, {"type": "null"}]},
            "who": REF,
            "owner": {"type": "string"},
            "said": {"type": "string"},
            "data": {"type": "object", "additionalProperties": True},
        }}}},
    ],
}
LIST = ("f", "accounts.list", {"result": {"accounts": [{"name": "account-2", "label": "piotee"}, {"name": "work", "label": "work"}]}})


def problems(*results):
    return c.key_problems([LIST, *(("f", "thing.get", {"result": r}) for r in results)], SPEC)


class Keys(unittest.TestCase):
    def test_a_key_in_a_field_without_x_ref_fails(self):
        got = problems({"account": "account-2", "owner": "account-2"})
        self.assertEqual(len(got), 1)
        self.assertIn('thing.get result.owner: holds account key "account-2"', got[0])

    def test_a_key_named_in_a_sentence_fails(self):
        got = problems({"said": "Type account-2 to confirm."})
        self.assertEqual(len(got), 1)
        self.assertIn('names account key "account-2"', got[0])

    def test_a_key_in_an_error_message_or_hint_fails(self):
        got = c.key_problems([LIST, ("f", "thing.get", {"error": {"message": "account-2 is busy", "data": {"hint": "ask account-2"}}})], SPEC)
        self.assertEqual([g.split(":")[0] for g in got], ["KEY   thing.get error.data.hint", "KEY   thing.get error.message"])

    def test_a_key_field_holds_a_key_or_two_and_its_text_names_none(self):
        self.assertEqual(problems({"who": "account-2"}, {"who": "account-2 → work"}, {"who": "a title"}), [])
        got = problems({"who": "move account-2 off"})
        self.assertEqual(len(got), 1)
        self.assertIn("thing.get result.who: names account key", got[0])

    def test_the_mention_a_path_a_longer_word_and_an_open_object_pass(self):
        self.assertEqual(problems({"said": "@account-2 is in /homes/account-2/x; account-20 and my-account-2 too", "data": {"by": "account-2"}}), [])

    def test_a_key_its_own_row_gives_as_its_name_is_not_known(self):
        self.assertEqual(problems({"said": "logged in on work"}), [])

    def test_with_no_list_answered_nothing_is_known(self):
        self.assertEqual(c.key_problems([("f", "thing.get", {"result": {"owner": "account-2"}})], SPEC), [])


class Types(unittest.TestCase):
    def test_x_ref_is_its_kinds_branded_string(self):
        self.assertEqual(g.ts(REF), "AccountRef")
        self.assertEqual(g.ts({"type": "string", "x-ref": ["agent", "person"]}), "AgentRef | PersonRef")
        self.assertEqual(g.ts({"type": "array", "items": REF}), "AccountRef[]")

    def test_an_unknown_kind_is_refused(self):
        with self.assertRaises(SystemExit):
            g.ts({"type": "string", "x-ref": "device"})

    def test_a_group_imports_the_ref_types_it_uses(self):
        groups = g.parts()
        owner = {n: grp for grp, p in groups.items() for n in p.get("components", {}).get("schemas", {})}
        text = g.gen_group_ts("accounts", groups["accounts"], owner, g.join(groups))
        self.assertRegex(text, r"import type \{[^}]*\bAccountRef\b[^}]*\} from './core.ts';")


if __name__ == "__main__":
    unittest.main()
