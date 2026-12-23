#!/usr/bin/env python3
"""The machine-wide gate around the heavy part of a local tools/check.sh: tools/checkgate.py run CMD...
At most CHECK_SLOTS runs hold a slot at once; the others wait (never fail) and print once "waiting for N other check(s) on this machine".
A slot is an flock on /tmp/hlc.gate.<i> (CHECK_GATE_PREFIX replaces /tmp/hlc.gate), so a holder that dies frees it at once and the next waiter takes it.
The command runs under nice -n 10, with the widths in CHECK_WIDTH (go test -p, golangci-lint --concurrency) and GOMAXPROCS set to the
cores the 1-minute load leaves idle, read at the start of each heavy step: never below half the cores (a busy machine still gets that
width) and never above all of them. A run on a quiet machine uses the idle cores; nice 10 yields to the person's own work.
Default slots: max(1, cores / 8): one run can fill the cores, so a 12-core Mac gets one, a 32-core one gets four.
A run marked HANDLINE_LANDING (a land_by agent's session) goes first: while one waits, no unmarked waiter takes a free slot.
CI does not use it (GITHUB_ACTIONS set): the command runs as it is.
"""
from __future__ import annotations

import fcntl
import os
import subprocess
import sys
import time
from pathlib import Path

GATE = "/tmp/hlc.gate"
NICE = 10


def default_slots(cores: int) -> int:
    return max(1, cores // 8)


def width(cores: int, load: float = float("inf")) -> int:
    """cores minus the 1-minute load, clamped to [cores/2, cores]; an unknown or high load gives the half."""
    floor = max(1, cores // 2)
    idle = cores - load
    return floor if idle < floor else min(cores, int(idle))


def load_now() -> float:
    try:
        return os.getloadavg()[0]
    except OSError:
        return float("inf")


def _try(path: Path):
    f = open(path, "a")
    try:
        fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
        return f
    except OSError:
        f.close()
        return None


def _first_waits(prefix: str) -> bool:
    """Whether a marked run is waiting: each one holds a lock on its own /tmp/hlc.gate.first.<pid> file; one whose lock is free died."""
    for path in Path(prefix).parent.glob(Path(prefix).name + ".first.*"):
        f = _try(path)
        if f is None:
            return True
        f.close()
        path.unlink(missing_ok=True)
    return False


def acquire(slots: int, prefix: str = GATE, poll: float = 1.0, say=None, first: bool = False):
    """Blocks until one of `slots` slots is free and returns its open file (closing it releases the slot).
    A waiter with `first` set is served before any other: the others leave a free slot alone while it waits."""
    mark = None
    while first and mark is None:  # an unmarked waiter may hold the new file for a moment while it checks it
        mark = _try(Path(f"{prefix}.first.{os.getpid()}"))
    try:
        return _acquire(slots, prefix, poll, say, first)
    finally:
        if mark is not None:
            Path(mark.name).unlink(missing_ok=True)
            mark.close()


def _acquire(slots, prefix, poll, say, first):
    told = False
    while True:
        if not first and _first_waits(prefix):
            time.sleep(poll)
            continue
        held = 0
        for i in range(slots):
            f = _try(Path(f"{prefix}.{i}"))
            if f is not None:
                return f
            held += 1
        if not told and say is not None:
            say(f"waiting for {held} other check(s) on this machine")
            told = True
        time.sleep(poll)


def main(argv: list[str]) -> int:
    if len(argv) < 2 or argv[0] != "run":
        print("usage: checkgate.py run CMD...", file=sys.stderr)
        return 2
    cmd = argv[1:]
    if os.environ.get("GITHUB_ACTIONS") or os.environ.get("CHECK_GATE_HELD"):
        os.execvp(cmd[0], cmd)
    cores = os.cpu_count() or 1
    slots = int(os.environ.get("CHECK_SLOTS") or default_slots(cores))
    start = time.monotonic()
    slot = acquire(slots, os.environ.get("CHECK_GATE_PREFIX") or GATE, first=bool(os.environ.get("HANDLINE_LANDING")), say=lambda m: print(f"tools/checkgate.py: {m}", file=sys.stderr, flush=True))
    waited = time.monotonic() - start
    if waited >= 1:
        print(f"tools/checkgate.py: got the slot after {waited:.0f}s", file=sys.stderr, flush=True)
    wide = str(width(cores, load_now()))
    env = dict(os.environ, CHECK_GATE_HELD="1", CHECK_WIDTH=wide, GOMAXPROCS=wide)
    try:
        return subprocess.call(cmd, env=env, preexec_fn=lambda: os.nice(NICE))
    finally:
        slot.close()


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
