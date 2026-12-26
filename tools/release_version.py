#!/usr/bin/env python3
"""The version of a Mac build: 0.<C>.<n>, C the commit count of the built commit on main (`git rev-list --count --first-parent`),
n the build of that commit (0 for the first). The number itself carries code order, so a higher minor is always later code.
Tags (one per line, v0.<minor>.<n>; the old v0.1.N tags parse as minor 1) come on stdin: python3 tools/release_version.py <C> < tags
Prints the version, or exits 1 when C is below the highest existing minor (an old ref). A Stable passes `stable` as the second argument:
it is cut from the Nightly before the newest one, so its C is below the top minor by design, and it is never refused for that (the app
offers only a higher minor, so a Canary or Nightly app never takes it)."""
import re
import sys

TAG = re.compile(r"^v0\.(\d+)\.(\d+)$")


def next_version(count, tags, stable=False):
    seen = [(int(m.group(1)), int(m.group(2))) for t in tags if (m := TAG.match(t.strip()))]
    top = max((minor for minor, _ in seen), default=0)
    if count < top and not stable:
        raise ValueError(f"commit count {count} is below the highest release's {top}: an old ref")
    builds = [n for minor, n in seen if minor == count]
    return f"0.{count}.{max(builds) + 1 if builds else 0}"


if __name__ == "__main__":
    try:
        print(next_version(int(sys.argv[1]), sys.stdin.read().split(), stable=sys.argv[2:] == ["stable"]))
    except (ValueError, IndexError) as e:
        print(f"release_version: {e}", file=sys.stderr)
        sys.exit(1)
