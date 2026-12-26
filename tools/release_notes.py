#!/usr/bin/env python3
"""The release notes of a Mac release, from the line each commit carries for the person who uses the app.

  tools/release_notes.py RANGE                   the notes of the commits in RANGE, grouped by kind, newest first
  --repo URL                                     (with any of these) ends each line with a link to the commit it came from, under URL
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
# The notes stay under this many characters (GitHub takes fewer than 125,000, and the release text adds its own lines); HEADING is
# what a kind's heading costs.
TEXT_BUDGET = 100_000
HEADING = 200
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
    return "; ".join(localrefs.scan_message(note[2], "the sentence", comments=False))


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
    """(sha, message) of each commit in the range but merges, newest first."""
    log = git("log", "--no-merges", "--format=%x01%H%n%B", rng)
    return [(c.partition("\n")[0], c.partition("\n")[2]) for c in log.split("\x01")[1:]]


def grouped(rng: str, repo: str = "") -> dict[str, list[str]]:
    """The sentences of each kind that has any, in KINDS' order; a sentence told twice counts once, and one that cannot be
    published is left out, so a commit that got past the checks never stops a release. With `repo`, a sentence ends with a link to
    each commit that said it."""
    kinds: dict[str, str] = {}
    shas: dict[str, list[str]] = {}
    for sha, message in messages(rng):
        for v in trailers(message):
            if (note := NOTE.fullmatch(v)) and not wrong(v):
                kinds.setdefault(note[2], note[1])
                if sha not in shas.setdefault(note[2], []):
                    shas[note[2]].append(sha)
    def line(sentence: str) -> str:
        return sentence + "".join(f" [`{sha[:7]}`]({repo}/commit/{sha})" for sha in shas[sentence]) if repo else sentence
    groups = {title: [line(s) for s, k in kinds.items() if k == kind] for kind, title in KINDS.items()}
    return {title: notes for title, notes in groups.items() if notes}


def bullets(lines: list[str]) -> str:
    return "\n".join(f"- {line}" for line in lines)


def fitted(groups: dict[str, list[str]], budget: int, compare: str) -> tuple[dict[str, list[str]], str]:
    """The groups cut to `budget` characters, the first kinds first, and the closing line that sends the reader to `compare` for
    the lines left out ("" when none was). GitHub refuses a release text of 125,000 characters or more."""
    kept: dict[str, list[str]] = {}
    left, omitted = budget, 0
    for title, lines in groups.items():
        left -= HEADING
        take = []
        for line in lines:
            if left < len(line) + 3:
                break
            left -= len(line) + 3
            take.append(line)
        omitted += len(lines) - len(take)
        if take:
            kept[title] = take
    if not omitted:
        return kept, ""
    rest = f"[the full list of changes]({compare})" if compare else "the commits"
    return kept, f"{omitted} more changes are not listed here; see {rest}."


def notes(rng: str, repo: str = "", compare: str = "") -> str:
    groups, more = fitted(grouped(rng, repo), TEXT_BUDGET, compare)
    return "\n\n".join([f"## {title}\n\n{bullets(lines)}" for title, lines in groups.items()] + ([more] if more else []))


def stable_notes(rng: str, previous: str, highlights: str, repo: str = "", compare: str = "") -> str:
    parts = ["## Highlights", bullets([h.strip() for h in highlights.splitlines() if h.strip()])]
    groups, more = fitted(grouped(rng, repo), TEXT_BUDGET - len(parts[1]), compare)
    if groups:
        parts.append(f"## Everything since {previous}" if previous else "## Everything")
        parts += [f"<details>\n<summary><b>{title} · {len(lines)}</b></summary>\n\n{bullets(lines)}\n\n</details>"
                  for title, lines in groups.items()]
    if more:
        parts.append(more)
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
    p.add_argument("--compare", default="", help="the address of the full list of changes, for the lines left out of a long text")
    p.add_argument("--repo", default="", help="the repository's web address, to link each line to its commit")
    p.add_argument("target")
    a = p.parse_args(argv)
    if a.message:
        return refuse([f"release-note: {p}" for p in problems(Path(a.target).read_text(encoding="utf-8"))])
    if a.check:
        return refuse([f"release-note: commit {sha[:7]}: {p}" for sha, message in messages(a.target) for p in problems(message)])
    repo = a.repo.rstrip("/")
    print(notes(a.target, repo, a.compare) if a.stable is None else stable_notes(a.target, a.stable, sys.stdin.read(), repo, a.compare))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
