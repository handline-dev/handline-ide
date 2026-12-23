#!/usr/bin/env python3
"""Which trees a full local tools/check.sh run already passed.

  check_passed.py lookup <plan>   prints when HEAD's tree passed with this plan and exits 0; exits 1 for a miss
  check_passed.py record <plan>   notes that HEAD's tree passed with this plan

<plan> is what the run would do (kind, apps, whether the whole suite). The records live in the repository's common git dir, which
every worktree of the clone shares, one line a tree, and are dropped after a day. A lookup trusts a clean working tree only: the caller
asks git for that.
"""
import os
import subprocess
import sys
import time

MAX_AGE_S = 24 * 3600


def git(*args: str) -> str:
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout.strip()


def records_path() -> str:
    return os.path.join(os.path.abspath(git("rev-parse", "--git-common-dir")), "check-passed")


def load(path: str, now: float) -> list[tuple[str, str, int]]:
    try:
        lines = open(path).read().splitlines()
    except FileNotFoundError:
        return []
    kept = []
    for line in lines:
        key, _, stamp = line.rpartition(" ")
        if key and stamp.isdigit() and now - int(stamp) < MAX_AGE_S:
            tree, _, plan = key.partition(" ")
            kept.append((tree, plan, int(stamp)))
    return kept


def main(argv: list[str]) -> int:
    if len(argv) != 3 or argv[1] not in ("lookup", "record"):
        print(__doc__, file=sys.stderr)
        return 2
    verb, plan = argv[1], argv[2]
    tree, path, now = git("rev-parse", "HEAD^{tree}"), records_path(), time.time()
    records = load(path, now)
    if verb == "lookup":
        stamps = [s for t, p, s in records if (t, p) == (tree, plan)]
        if not stamps:
            return 1
        print(time.strftime("%Y-%m-%d %H:%M", time.localtime(max(stamps))))
        return 0
    records = [r for r in records if r[:2] != (tree, plan)] + [(tree, plan, int(now))]
    tmp = f"{path}.{os.getpid()}"
    with open(tmp, "w") as f:
        f.write("".join(f"{t} {p} {s}\n" for t, p, s in records))
    os.replace(tmp, path)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
