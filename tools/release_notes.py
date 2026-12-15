#!/usr/bin/env python3
"""The release notes a Mac release publishes beside its yml (release-notes.json), which the release's text is made from and older installed apps read.

  tools/release_notes.py VERSION OLD_FILE RANGE > release-notes.json

OLD_FILE is the release's notes so far ('' or a missing file for none); RANGE is the commits since the channel's previous build
(git log's syntax). The new build goes first with the first clause of each commit subject, newest first; a subject that would
carry a local id or a mention is left out (tools/localrefs.py). The oldest builds drop off past KEEP.
"""
from __future__ import annotations

import json
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import localrefs  # noqa: E402

KEEP = 100
TASK_REFS = re.compile(r"\s*\((?:[Tt]\d+(?:,\s*)?)+\)")


def clause(subject: str) -> str:
    """The subject up to its first colon or semicolon, without its task ids or a closing period."""
    s = TASK_REFS.sub("", subject.strip())
    s = re.split(r"[:;]\s", s, maxsplit=1)[0].strip().rstrip(".")
    if not s or localrefs.find(s) or localrefs.mentions(s):
        return ""
    return s[0].upper() + s[1:]


def merge(old: str, version: str, subjects: list[str]) -> dict:
    try:
        builds = json.loads(old).get("builds", []) if old.strip() else []
    except (ValueError, AttributeError):
        builds = []
    notes: list[str] = []
    for s in subjects:
        c = clause(s)
        if c and c not in notes:
            notes.append(c)
    builds = [b for b in builds if isinstance(b, dict) and b.get("version") != version]
    return {"builds": [{"version": version, "notes": notes}, *builds][:KEEP]}


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    version, old_file, rng = argv
    p = Path(old_file) if old_file else None
    old = p.read_text() if p and p.is_file() else ""
    out = subprocess.run(["git", "log", "--no-merges", "--format=%s", rng], capture_output=True, text=True, check=True).stdout
    json.dump(merge(old, version, out.splitlines()), sys.stdout, indent=1, ensure_ascii=False)
    print()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
