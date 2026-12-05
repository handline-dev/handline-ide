#!/usr/bin/env python3
"""The Go daemon's migrations (go/kit/store/migrations/), one NNNN_name.sql file per step:

    python3 tools/go_schema.py --check               exit 1 unless the steps run 0100_base, 0101, 0102, ... with no number twice
    python3 tools/go_schema.py --renumber [--base REF]
                                                     when a step this branch committed since REF (default origin/main, else main)
                                                     shares or precedes a number of REF's, git mv the branch's steps after REF's
                                                     last, in their order, keeping their names; print each move

The files are the schema's source: the Go store learns its steps from their names. An additive step (one that only adds, so code a
step behind may still use the database) has `-- additive` as its first line."""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
REL = "go/kit/store/migrations"
OUT = ROOT / REL
BASE = 100
STEP = re.compile(r"^(\d{4})_(.+)\.sql$")
MARK = "-- additive"


def steps() -> list[tuple[int, str]]:
    """(number, file name) of every .sql file, by name."""
    out = []
    for p in sorted(OUT.glob("*.sql")):
        m = STEP.match(p.name)
        out.append((int(m.group(1)) if m else -1, p.name))
    return out


def problems() -> list[str]:
    out = [f"{p.name} is not named NNNN_name.sql" for p in sorted(OUT.iterdir()) if not STEP.match(p.name)]
    for p in sorted(OUT.glob("*.sql")):
        first = p.read_text().split("\n", 1)[0].rstrip("\r")
        if first != MARK and first.startswith("--") and "additive" in first and len(first) < 20:
            out.append(f"{p.name}: an additive step's first line is exactly {MARK}")
    if out:
        return out
    got = steps()
    if not got or got[0][1] != f"{BASE:04d}_base.sql":
        out.append(f"the first step is {BASE:04d}_base.sql")
    seen: dict[int, str] = {}
    for n, name in got:
        if n in seen:
            out.append(f"{name} and {seen[n]} share number {n}")
        seen[n] = name
    for want, n in enumerate(sorted(seen), BASE):
        if n != want:
            out.append(f"step {want} is missing (the next is {n})")
            break
    return out


def git(*args: str) -> subprocess.CompletedProcess:
    return subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True)


def base_ref(argv: list[str]) -> str | None:
    if "--base" in argv:
        return argv[argv.index("--base") + 1]
    for ref in ("origin/main", "main"):
        if git("rev-parse", "--verify", "-q", ref).returncode == 0:
            return ref
    return None


def renumber(ref: str) -> list[str]:
    """Moves the steps this branch added since ref (committed, not untracked) after ref's last when one of them shares or precedes a
    number of ref's, with git mv; returns the moves."""
    listed = git("ls-tree", "--name-only", f"{ref}:{REL}")
    added = git("diff", "-M", "--diff-filter=A", "--name-only", ref, "HEAD", "--", REL)
    if listed.returncode != 0 or added.returncode != 0:
        return []
    theirs = [int(m.group(1)) for m in map(STEP.match, listed.stdout.split()) if m]
    if not theirs:
        return []
    last = max(theirs)
    ours = sorted((int(m.group(1)), m.string) for m in (STEP.match(Path(p).name) for p in added.stdout.split()) if m)
    if not ours or ours[0][0] > last and len({n for n, _ in ours}) == len(ours):
        return []
    moves = [(name, f"{last + 1 + i:04d}_{STEP.match(name).group(2)}.sql") for i, (_, name) in enumerate(ours)]
    moves = [(name, new) for name, new in moves if new != name]
    for name, _ in moves:  # through a temporary name, so a move onto a name another move frees cannot clash
        git("mv", f"{REL}/{name}", f"{REL}/{name}.moving")
    for name, new in moves:
        git("mv", f"{REL}/{name}.moving", f"{REL}/{new}")
    return [f"{name} -> {new}" for name, new in moves]


def main(argv: list[str]) -> int:
    if "--check" in argv:
        bad = problems()
        for line in bad:
            print(f"go_schema: {line}", file=sys.stderr)
        return 1 if bad else 0
    if "--renumber" in argv:
        ref = base_ref(argv)
        for line in renumber(ref) if ref else []:
            print(line)
        return 0
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
