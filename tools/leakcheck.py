#!/usr/bin/env python3
"""What a test run left behind. tools/check.sh gives the run a directory of its own and points TMPDIR and TMUX_TMPDIR
into it, so every temp home, tmux socket and scratch binary the run makes is under it. It is in /tmp, not the per-user
TMPDIR, so a socket under it still fits in the 104 bytes a socket path holds:
    run="$(tools/leakcheck.py begin $$)"   prints the directory, owned by pid $$; TMPDIR is <run>/tmp, TMUX_TMPDIR <run> itself.
It is the checkout's own slot (/tmp/hlc.w<hash of its path>) when free, else the first free of a few fixed slots, /tmp/hlc.0 to
/tmp/hlc.3, else a new one: go test keys a cached result on TMPDIR, so a second run on one checkout, which gets the same slot,
reuses what the first passed.
    tools/leakcheck.py end [--interrupted] "$run"   exit 1, naming each, when the run left any of:
- a process whose command line names the directory (a daemon on a temp home, a fake claude, a test binary);
- a tmux server still answering on a socket under <run>/tmux-<uid>;
- a file or directory under <run>/tmp (but node's compile cache, which node keeps there on purpose), unless --interrupted:
  a test stopped by a signal runs no cleanups, and its files go with the run's directory;
- an entry in the real ~/.config/handline/protected named after a home under the directory (a test that wrote the
  real store, not its own).
    run="$(tools/leakcheck.py begin --dir DIR $$)"   the same, in DIR emptied first, unless a live run owns DIR (then a new one)
tools/leakcheck.py run [--dir DIR] CMD... does both around one command, and exits 1 if it failed, was stopped or left anything. With --dir
the run's directory is DIR, emptied first, not a new one: CI's Go job keeps the same TMPDIR each run, as go test's cache needs.
Nothing is killed when something is left, and its directory stays only while a process or tmux server still runs in it; the report names the rest.
A new run removes the directories of runs older than a day whose owner has exited and that no process names: ones whose processes have
stopped since, and runs killed before end could run.
"""
from __future__ import annotations

import contextlib
import hashlib
import fcntl
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

PROTECTED = Path.home() / ".config" / "handline" / "protected"


def slug(path: Path) -> str:
    """The protected store's name for a home (handline/infra/protected.root_for)."""
    return re.sub(r"[^A-Za-z0-9]", "-", str(path))


KEEP_S = 24 * 3600
SLOTS = [Path(f"/tmp/hlc.{i}") for i in range(4)]
LOCK = Path("/tmp/hlc.lock")


def own_slot(tree: Path | None = None) -> Path:
    """The slot of this checkout, named by its path: a second run on the tree gets the TMPDIR the first had, so go test's cached
    results hold, even while other checkouts run on the fixed slots."""
    tree = Path(__file__).resolve().parent.parent if tree is None else tree
    return Path("/tmp") / f"hlc.w{hashlib.sha256(str(tree).encode()).hexdigest()[:8]}"


@contextlib.contextmanager
def locked(lock: Path = LOCK):
    """The runs' one lock, held while a run picks its directory and writes its owner, and while a sweep removes: a directory another run
    has just made, before its owner is written, is never taken for a dead one."""
    with open(lock, "a") as f:
        fcntl.flock(f, fcntl.LOCK_EX)
        try:
            yield
        finally:
            fcntl.flock(f, fcntl.LOCK_UN)


def names(run: Path) -> set[str]:
    """The ways a process may spell run's path: /tmp is /private/tmp on macOS."""
    return {str(run.resolve()), str(run.resolve()).removeprefix("/private")}


def alive(run: Path) -> bool:
    """Whether the process that owns run (the pid new_run wrote) is still running."""
    try:
        os.kill(int((run / "owner").read_text()), 0)
    except (OSError, ValueError):
        return False
    return True


def sweep_kept(root: Path = Path("/tmp"), lock: Path = LOCK) -> None:
    """Removes the runs' directories under root older than KEEP_S whose owner has exited and that no process names on its command
    line. Nothing is removed when the processes cannot be listed: a sweep never stops a run from starting."""
    old = []
    for p in root.glob("hlc.*"):
        try:
            if p.is_dir() and time.time() - p.stat().st_mtime > KEEP_S and not alive(p):
                old.append(p)
        except OSError:  # another run's sweep took it
            continue
    if not old:
        return
    try:
        ps = subprocess.run(["ps", "-axww", "-o", "command="], capture_output=True, text=True)
    except OSError:
        return
    if ps.returncode != 0 or not ps.stdout:
        return
    with locked(lock):
        for p in old:
            if not mentions(ps.stdout, p) and not alive(p):
                try:
                    remove(p)
                except OSError:
                    pass


def in_use(run: Path) -> bool:
    """Whether run's owner lives, or a process or tmux server a past run left still runs in it."""
    return run.exists() and (alive(run) or bool(processes(run)) or bool(tmux_servers(run)))


def take(at: Path) -> Path | None:
    """at emptied and made anew for this run, or None when it is in use or cannot be: two runs never share a TMPDIR. Unresolved,
    so a socket path under it stays short (/tmp, not /private/tmp)."""
    run = at.absolute()
    if in_use(run):
        return None
    try:
        if run.exists():
            remove(run)
        run.parent.mkdir(parents=True, exist_ok=True)
        run.mkdir()  # atomic: of two runs starting at once, one gets FileExistsError
    except OSError:
        return None
    return run


def new_run(at: Path | None = None, owner: int | None = None, slots: list[Path] | None = None, lock: Path = LOCK) -> Path:
    """A run's directory, owned by the process owner: the shell begin names, or this one for run. at when it is free (take), else the
    checkout's own slot (own_slot) when no at is given, else the first free fixed slot, else a new one."""
    if slots is None:
        slots = [own_slot(), *SLOTS]
    pid = str(os.getpid() if owner is None else owner)
    with locked(lock):
        for place in [at] if at is not None else slots:
            run = take(place)
            if run is not None:
                (run / "tmp").mkdir()
                (run / "owner").write_text(pid)
                return run
    sweep_kept(lock=lock)
    run = Path(tempfile.mkdtemp(prefix="hlc.", dir="/tmp"))
    (run / "tmp").mkdir()
    (run / "owner").write_text(pid)
    return run


def begin(owner: int, at: Path | None = None) -> int:
    print(new_run(at, owner=owner))
    return 0


def mentions(text: str, run: Path) -> bool:
    """Whether text names run as a whole path, so /tmp/hlc.0 is not found in /tmp/hlc.0k3x."""
    return any(re.search(re.escape(n) + r"(?![\w.-])", text) for n in names(run))


def ancestry(pid: int, table: dict[int, int]) -> set[int]:
    """pid and every process above it in table (pid to parent pid)."""
    found = set()
    while pid > 0 and pid not in found:
        found.add(pid)
        pid = table.get(pid, 0)
    return found


def processes(run: Path) -> list[str]:
    """The processes whose command line names run, but not the run's own surroundings: this process, the shell that owns the run and every
    process above either (the shell of whoever started the check, whose command text may name the directory)."""
    out = subprocess.run(["ps", "-axww", "-o", "pid=,ppid=,command="], capture_output=True, text=True).stdout
    rows = []
    for line in out.splitlines():
        parts = line.split(None, 2)
        if len(parts) == 3 and parts[0].isdigit() and parts[1].isdigit():
            rows.append((int(parts[0]), int(parts[1]), parts[2]))
    table = {pid: ppid for pid, ppid, _ in rows}
    around = ancestry(os.getpid(), table)
    try:
        around |= ancestry(int((run / "owner").read_text()), table)
    except (OSError, ValueError):
        pass
    return [f"{pid} {command}" for pid, _, command in rows if pid not in around and mentions(command, run)]


def stores(run: Path, protected: Path = PROTECTED) -> list[Path]:
    """The entries of the real protected store named after a home under run: run's whole path, so another directory whose name
    starts with the slot's (a past scheme's /tmp/hlc-0i9-x beside /tmp/hlc.0, both -tmp-hlc-0...) is not taken for it."""
    if not protected.is_dir():
        return []
    mark = slug(run.resolve())
    return [p for p in sorted(protected.iterdir()) if p.name == mark or p.name.startswith(mark + "-")]


def tmux_servers(run: Path) -> list[str]:
    left = []
    for sock in sorted(run.glob("tmux-*/*")):
        if sock.is_socket() and subprocess.run(["tmux", "-S", str(sock), "list-sessions"], capture_output=True).returncode == 0:
            left.append(str(sock))
    return left


def remove(run: Path) -> None:
    """Go's module cache is read-only on purpose, and a directory without write permission cannot be emptied."""
    def writable(func, path, _exc):
        os.chmod(os.path.dirname(path), 0o700)
        os.chmod(path, 0o700)
        func(path)
    shutil.rmtree(run, onerror=writable)


def end(run: Path, interrupted: bool = False) -> int:
    left = processes(run)
    for _ in range(50 if interrupted else 0):  # what the signal reached may still be exiting
        if not left:
            break
        time.sleep(0.1)
        left = processes(run)
    found = [f"process: {p}" for p in left]
    found += [f"tmux server: {s}" for s in tmux_servers(run)]
    if not interrupted:
        found += [f"temp file: {p}" for p in sorted((run / "tmp").iterdir()) if p.name != "node-compile-cache"]
    found += [f"real protected store: {p}" for p in stores(run)]
    if found:
        print(f"tools/leakcheck.py: the run left {len(found)} thing(s) behind:", file=sys.stderr)
        for line in found:
            print(f"  {line[:300]}", file=sys.stderr)
        if left or tmux_servers(run):  # something still runs in it: the directory stays until that is stopped
            print(f"  (the directory {run} is kept: stop those, then remove it)", file=sys.stderr)
        else:
            remove(run)
        return 1
    remove(run)
    print("tools/leakcheck.py: the run left nothing behind", file=sys.stderr)
    return 0


def run_one(cmd: list[str], at: Path | None = None) -> int:
    """Off a terminal the command runs in a session of its own, and a signal to this process goes to all of it. On a terminal it
    keeps the terminal, which a step may need (stty, a password prompt), and Ctrl-C reaches all of it there already."""
    run = new_run(at)
    group = not sys.stdin.isatty()
    child = subprocess.Popen(cmd, env={**os.environ, "TMPDIR": f"{run}/tmp/", "TMUX_TMPDIR": str(run)}, start_new_session=group)
    stopped = []

    def stop(sig: int, _frame: object) -> None:
        stopped.append(sig)
        if group:
            os.killpg(child.pid, sig)
        else:
            child.send_signal(sig)

    for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, stop)
    rc = child.wait()
    return 1 if end(run, interrupted=bool(stopped)) or rc or stopped else 0


def main(argv: list[str]) -> int:
    if argv[:1] == ["begin"] and len(argv) == 2 and argv[1].isdigit():
        return begin(int(argv[1]))
    if argv[:2] == ["begin", "--dir"] and len(argv) == 4 and argv[3].isdigit():
        return begin(int(argv[3]), Path(argv[2]))
    if argv[:1] == ["end"] and len(argv) == 2:
        return end(Path(argv[1]))
    if argv[:2] == ["end", "--interrupted"] and len(argv) == 3:
        return end(Path(argv[2]), interrupted=True)
    if argv[:2] == ["run", "--dir"] and len(argv) > 3:
        return run_one(argv[3:], Path(argv[2]))
    if argv[:1] == ["run"] and len(argv) > 1:
        return run_one(argv[1:])
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
