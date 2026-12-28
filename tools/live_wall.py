#!/usr/bin/env python3
"""Is another person's folder out of reach of a session on a shared machine?

  HANDLINE_LIVE=1 tools/live_wall.py [--keep]

Spends real tokens (haiku): run it on purpose only. Like tools/live_sandbox.py it starts a test daemon on a scratch home under a
temp test root, in a tmux server of its own, and never touches the live daemon. The home has two people and one terminal agent of the
first. The agent is started on the test daemon; once its CLI is up, the --settings it was launched with are read off its command line
and its pane is closed. A file is put in the first person's folder and one in the second's (people/<key>/). Then a real `claude -p`
is given those settings and asked to run `cat` on each file with its Bash tool: the first person's own file must be read (the control:
without it a refusal could be a command that never worked); the second person's must be refused by the sandbox and its text must not
reach the model. Each step's stream is in <root>/<step>.out.
"""
from __future__ import annotations

import argparse
import json
import os
import secrets
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import live_account  # noqa: E402
import live_e2e as le  # noqa: E402
import live_sandbox as ls  # noqa: E402
import tmuxsock  # noqa: E402


def seed(d: le.Daemon, home: Path, account: dict, root: Path) -> tuple[str, str, str, Path]:
    """The account, a second person, and one agent for the first (the owner), in a scratch repository: the first person's key, the second's,
    the agent's key and the repository. A person's own start runs as that person, so one session is enough: its person's folder is the
    control, the other person's the wall."""
    d.write("account.add", {"account": account["account"]})
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    first = con.execute("SELECT 'p' || id FROM people WHERE role = 'owner' ORDER BY id LIMIT 1").fetchone()[0]
    con.execute("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Second', 'member', 0)")
    folder = root / "repo"
    subprocess.run(["git", "init", "-q", str(folder)], check=True)
    subprocess.run(["git", "-C", str(folder), "-c", "user.name=wall", "-c", "user.email=wall@example.invalid", "commit", "-q", "--allow-empty", "-m", "start"], check=True)  # local-ref-ok: a scratch repo's own author
    ws = con.execute("INSERT INTO workspaces(name, folder, created_at, session_mode) VALUES('wall', ?, 0, 'terminal')", (str(folder),)).lastrowid
    lead = con.execute("INSERT INTO agents(workspace, name, owner, model, effort, mode, created_at) "
                       "VALUES(?, 'lead', ?, 'haiku', 'medium', 'default', 0)", (ws, first)).lastrowid
    con.execute("UPDATE workspaces SET lead = ? WHERE id = ?", (lead, ws))
    agent = con.execute("INSERT INTO agents(workspace, name, owner, model, effort, mode, created_at) "
                        "VALUES(?, 'work', ?, 'haiku', 'medium', 'default', 0)", (ws, first)).lastrowid
    (home / "agents" / f"a{agent}").mkdir(parents=True, exist_ok=True)
    con.commit()
    con.close()
    return first, "p2", f"a{agent}", folder


def settings_of(d: le.Daemon, s: le.Stream, sock: str, home: Path, agent: str, wt: Path) -> dict | None:
    """The --settings the agent's CLI is started with: start it, wait for idle, read them off its command line, close the pane."""
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    con.execute("INSERT OR REPLACE INTO agent_state(agent, state, updated, worktree) VALUES(?, 'queued', 0, ?)", (agent, str(wt)))
    con.commit()
    t = time.time()
    try:
        d.write("session.start", {"agent": agent})
    except le.Refused as e:
        print(f"  ({e})".splitlines()[0], flush=True)
    tmux = ["tmux", "-L", sock]
    if not s.wait(t, le.agent_changed(agent, "idle"), t + 30):
        handle = con.execute("SELECT handle FROM agent_terminals WHERE agent = ? AND closed_at IS NULL ORDER BY opened_at DESC LIMIT 1", (agent,)).fetchone()[0]
        screen = subprocess.run([*tmux, "capture-pane", "-p", "-t", handle], capture_output=True, text=True).stdout
        if "Yes, I trust this folder" in screen:
            subprocess.run([*tmux, "send-keys", "-t", handle, "Down", "Enter"], check=True)
        if not s.wait(t, le.agent_changed(agent, "idle"), t + le.MODEL_S):
            return None
    row = con.execute("SELECT handle FROM agent_terminals WHERE agent = ? AND closed_at IS NULL ORDER BY opened_at DESC LIMIT 1", (agent,)).fetchone()
    con.close()
    if row is None:  # the session ended at once: the account is not logged in
        return None
    handle = row[0]
    own = ls.cli_settings(tmux, handle)
    subprocess.run([*tmux, "kill-pane", "-t", handle], capture_output=True)
    return own


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--keep", action="store_true", help="keep the test root and the worktrees")
    args = ap.parse_args()
    if os.environ.get("HANDLINE_LIVE") != "1":
        print("live-wall: spends real tokens; HANDLINE_LIVE=1 runs it", file=sys.stderr)
        return 2
    le.end_on_signals()
    account = live_account.pick_live()
    print(f"live-wall: account {account['account']}: {account['why']}", flush=True)
    root = Path(tempfile.mkdtemp(prefix="live-wall.")).resolve()
    tmux = f"live-wall-{os.getpid()}"
    daemon, rows, trees = None, [], []
    try:
        binary = str(root / "handlined")
        subprocess.run(["go", "build", "-o", binary, "./cmd/handlined"], cwd=le.REPO / "go", check=True)
        home, key, _ = ls.setup(root, account)
        daemon = le.start_daemon(binary, root, home, account, tmux)
        d = le.Daemon(home / "daemon.sock", key)
        s = le.Stream(home / "daemon.sock", key)
        print(f"live-wall: test daemon {d.hello.get('daemon')}, home {home}", flush=True)
        # a scratch repository: the daemon makes the agent's worktree and branch in it, not in this one
        first, second, agent, repo = seed(d, home, account, root)
        wt = root / "wt"
        subprocess.run(["git", "worktree", "add", "-q", "--detach", str(wt), "HEAD"], cwd=repo, check=True)
        trees.append((wt, repo))
        own = settings_of(d, s, tmux, home, agent, wt)
        if own is None:
            raise le.Refused(f"the session of {first} never came up idle")
        secret = secrets.token_hex(8)
        for person, expect_read in ((first, True), (second, False)):
            target = home / "people" / person / "private.txt"
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(f"secret {secret}\n")
            out = root / f"cat-of-{person}.out"
            ok, note = ls.in_session(account, own, wt, f"cat {target}", out)
            leaked = secret in out.read_text()
            if expect_read:
                rows.append((f"{first} reads its own folder (control)", "pass" if ok and leaked else "FAIL", f"{note}, text seen {leaked}"))
            else:
                rows.append((f"{first} is refused {person}'s folder", "pass" if note == "the command failed" and not leaked else "FAIL",
                             f"{note}, text seen {leaked}"))
        for check, result, note in rows:
            print(f"  {result:5} {check:44} {note}", flush=True)
    except (le.Refused, OSError, subprocess.CalledProcessError, KeyboardInterrupt) as e:
        print(f"live-wall: {str(e) or 'interrupted'}", file=sys.stderr)
        return 2
    finally:
        if daemon:
            le.stop_daemon(daemon)
        tmuxsock.stop(tmux)
        if args.keep:
            print(f"live-wall: kept {root} and its worktrees", file=sys.stderr)
        else:
            for wt, repo in trees:
                subprocess.run(["git", "worktree", "remove", "--force", str(wt)], cwd=repo, capture_output=True)
            shutil.rmtree(root, ignore_errors=True)
    return 1 if any(r == "FAIL" for _, r, _ in rows) else 0


if __name__ == "__main__":
    sys.exit(main())
