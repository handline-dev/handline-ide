#!/usr/bin/env python3
"""The release notes of a Mac release, from the line each commit carries for the person who uses the app.

  tools/release_notes.py RANGE                   the notes of the commits in RANGE, grouped by kind, newest first
  tools/release_notes.py --stable PREVIOUS RANGE the same for a Stable: the highlights on stdin (one per line) first, then each
                                                 kind closed under "Everything since PREVIOUS"
  tools/release_notes.py --check RANGE           refuse the commits in RANGE whose message has no usable line
  tools/release_notes.py --message FILE          the same for one commit message, as the commit-msg hook gets it

The line is a git trailer, in the message's last paragraph beside Co-Authored-By: `Release-note: <kind>: <sentence>`, or
`Release-note: none` when no user sees or feels the change. A commit may carry several. RANGE is git log's syntax.
"""
from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import localrefs  # noqa: E402

KINDS = {"new": "New", "faster": "Faster", "improved": "Improved", "fixed": "Fixed"}
LIMIT = 100
LINE = re.compile(r"^release-note[ \t]*:", re.IGNORECASE | re.MULTILINE)
NOTE = re.compile(rf"({'|'.join(KINDS)}):\s*(\S.*)")
# A commit git folds into another one, whose line is the one that stays.
FOLDED = re.compile(r"(?:fixup|squash|amend)! ")

HINT = f"""Each commit message says what it changes for the person who uses the app, beside Co-Authored-By in its last paragraph:

  Release-note: <kind>: <sentence>     kind: {', '.join(KINDS)}; the sentence: at most {LIMIT} characters, in the words on the screen
  Release-note: none                   when no user sees or feels the change

Example:

  Release-note: fixed: Loading older messages no longer moves what you are reading."""


def git(*args: str, stdin: str | None = None) -> str:
    return subprocess.run(["git", *args], input=stdin, capture_output=True, text=True, check=True).stdout


def trailers(message: str) -> list[str]:
    """The value of each Release-note trailer of a commit message, as git reads trailers."""
    out = git("interpret-trailers", "--parse", "--no-divider", stdin=message)
    return [line.partition(":")[2].strip() for line in out.splitlines() if LINE.match(line)]


def wrong(value: str) -> str:
    """Why a trailer's value cannot go into a release's text, '' when it can: the text is published only when localrefs passes it."""
    if value == "none":
        return ""
    note = NOTE.fullmatch(value)
    if not note:
        return f"not `none` or `<kind>: <sentence>`: {value}"
    if len(note[2]) > LIMIT:
        return f"{len(note[2])} characters, over {LIMIT}: {note[2]}"
    return "; ".join(localrefs.scan_message(note[2], "the sentence", comments=False, subject_tasks=False))


def problems(message: str) -> list[str]:
    """What is wrong with the release notes of one commit message; nothing for one git folds into another commit."""
    if FOLDED.match(message):
        return []
    values = trailers(message)
    if len(LINE.findall(message)) > len(values):
        return ["a Release-note line is outside the last paragraph, where git reads no trailer"]
    if not values:
        return ["no Release-note line"]
    return [why for v in values if (why := wrong(v))]


def messages(rng: str) -> list[tuple[str, str]]:
    """(short sha, message) of each commit in the range but merges, newest first."""
    log = git("log", "--no-merges", "--format=%x01%h%n%B", rng)
    return [(c.partition("\n")[0], c.partition("\n")[2]) for c in log.split("\x01")[1:]]


def grouped(rng: str) -> dict[str, list[str]]:
    """The sentences of each kind that has any, in KINDS' order; a sentence told twice counts once, and one that cannot be
    published is left out, so a commit that got past the checks never stops a release."""
    kinds: dict[str, str] = {}
    for _, message in messages(rng):
        for v in trailers(message):
            if (note := NOTE.fullmatch(v)) and not wrong(v):
                kinds.setdefault(note[2], note[1])
    groups = {title: [s for s, k in kinds.items() if k == kind] for kind, title in KINDS.items()}
    return {title: notes for title, notes in groups.items() if notes}


def bullets(lines: list[str]) -> str:
    return "\n".join(f"- {line}" for line in lines)


def notes(rng: str) -> str:
    return "\n\n".join(f"## {title}\n\n{bullets(lines)}" for title, lines in grouped(rng).items())


def stable_notes(rng: str, previous: str, highlights: str) -> str:
    parts = ["## Highlights", bullets([h.strip() for h in highlights.splitlines() if h.strip()])]
    if groups := grouped(rng):
        parts.append(f"## Everything since {previous}" if previous else "## Everything")
        parts += [f"<details>\n<summary><b>{title} · {len(lines)}</b></summary>\n\n{bullets(lines)}\n\n</details>"
                  for title, lines in groups.items()]
    return "\n\n".join(parts)


def refuse(found: list[str]) -> int:
    if found:
        print("\n".join(found) + f"\n\n{HINT}", file=sys.stderr)
    return 1 if found else 0


def main(argv: list[str]) -> int:
    p = argparse.ArgumentParser(usage=__doc__)
    mode = p.add_mutually_exclusive_group()
    mode.add_argument("--stable", metavar="PREVIOUS")
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--message", action="store_true")
    p.add_argument("target")
    a = p.parse_args(argv)
    if a.message:
        return refuse([f"release-note: {p}" for p in problems(Path(a.target).read_text(encoding="utf-8"))])
    if a.check:
        return refuse([f"release-note: commit {sha}: {p}" for sha, message in messages(a.target) for p in problems(message)])
    print(notes(a.target) if a.stable is None else stable_notes(a.target, a.stable, sys.stdin.read()))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
