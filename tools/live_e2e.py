#!/usr/bin/env python3
"""Drive one real Claude Code agent through a test daemon and time how fast the daemon's event stream reflects each step.

  HANDLINE_LIVE=1 tools/live-e2e.sh [--daemon BINARY] [--json] [--keep]

Spends real tokens: run it only on purpose, never from check.sh or CI. Any agent may run it. It spends the
account tools/live_account.py picks (the most usage headroom now). It never touches the live daemon: it starts its own
on a scratch home under a temp test root, with one haiku agent, added to its database once it runs, in permission mode `default` (the permission step needs a
real prompt), the real shared settings, and the picked account's real config dir (HANDLINE_LIVE_ACCOUNTS: the keychain
keeps the login under that path). Its hooks are that config dir's, so they run the installed hl: a change to `hl hook` shows here
only once it is installed. The agent's own hl and hooks reach the test daemon. --daemon is the handlined to run;
by default this checkout's is built.
It answers yes to every permission prompt the agent raises outside the permission step, so the run is unattended:
the agent works in a scratch checkout, but on this machine and with the real account's config dir.

It subscribes to the agents, tasks, chat and for_you topics and waits on each step's event with a deadline; nothing
is polled. A step the daemon reflects within 5 s is `pass`, later is `slow`, never is `missing`; `merged` is a state the
stream skipped because the next one came in the same scan. A step paced by the model
(the answer, the agent's own message, the task closing) gets MODEL_S instead, and its time is mostly the model's. A missing
step is followed by one agent.get so the table says whether the thing happened without an event. A missing step is a
finding for the table, not a failure: exit 1 only when a step FAILs.

The agent is a terminal agent, on a daemon with -turns-from-hooks, -notification-needs-you and the terminal tick, in a
tmux server of the run's own: a normal turn, a permission question allowed and one denied from its card (the hook's flow),
an Esc pressed mid-turn, session.interrupt mid-turn, and the CLI killed hard mid-turn. Its checkout is a temporary worktree of
this repository, which every account already trusts, so no folder-trust dialog shows and no account's .claude.json is written.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import secrets
import shutil
import signal
import socket
import sqlite3
import subprocess
import sys
import tempfile
import threading
import time
import uuid
from datetime import datetime
from pathlib import Path

import live_account
import tmuxsock

DEADLINE_S = 5.0
SLOW_S = 30.0      # how long past the deadline a step still counts as slow rather than missing
MODEL_S = 120.0
TOPICS = ["agents", "tasks", "chat", "for_you"]
AGENT = "live.e2e"
REPO = Path(__file__).resolve().parent.parent


class Refused(Exception):
    pass


class Daemon:
    """One JSON-RPC connection to the test daemon's socket, said hello to as its founder."""

    def __init__(self, sock: Path, key: str) -> None:
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.connect(str(sock))
        self.file = self.sock.makefile("rb")
        self.next_id = 0
        self.hello = self.call("hello", {"client": "live-e2e", "protocol": 1, "key": key})
        if self.hello.get("role") != "owner":
            raise Refused(f"the daemon took this connection as {self.hello.get('caller')}, not the founder")

    def read(self) -> dict | None:
        line = self.file.readline()
        return json.loads(line) if line else None

    def call(self, method: str, params: dict) -> dict:
        self.next_id += 1
        mid = self.next_id
        self.sock.sendall((json.dumps({"jsonrpc": "2.0", "id": mid, "method": method, "params": params}) + "\n").encode())
        while (msg := self.read()) is not None:
            if msg.get("id") == mid:
                if "error" in msg:
                    raise Refused(f"{method}: {msg['error'].get('message')}")
                return msg["result"]
        raise Refused(f"{method}: the daemon closed the connection")

    def write(self, method: str, params: dict) -> dict:
        return self.call(method, {**params, "request_id": f"live-e2e-{uuid.uuid4()}"})

    def set_agent(self, agent: str, **values: str) -> None:
        """An agent's own settings, one setting.set each."""
        for key, value in values.items():
            self.write("setting.set", {"key": key, "agent": agent, "value": value})


class Stream:
    """A subscribed connection: a reader thread keeps every event with its arrival time and wakes whoever waits. A prompt that opens
    (a for_you.opened of a prompt item) is read whole from prompt.list on a second connection and kept as a prompt.opened event, its
    data the Prompt; one already gone by then is kept as nothing."""

    def __init__(self, sock: Path, key: str) -> None:
        self.conn = Daemon(sock, key)
        self.reads = Daemon(sock, key)
        self.conn.call("subscribe", {"topics": TOPICS})
        self.events: list[tuple[float, dict]] = []
        self.cond = threading.Condition()
        self.closed = False
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self) -> None:
        try:
            while (msg := self.conn.read()) is not None:
                if msg.get("method") == "event":
                    got = [msg["params"], *self._opened(msg["params"])]
                    with self.cond:
                        self.events.extend((time.time(), ev) for ev in got)
                        self.cond.notify_all()
        finally:
            with self.cond:
                self.closed = True
                self.cond.notify_all()

    def _opened(self, ev: dict) -> list[dict]:
        """The prompt a for_you.opened of a prompt item opened (its id is the prompt's), as a prompt.opened event."""
        item = (ev.get("data") or {}).get("item") or {}
        if ev.get("type") != "for_you.opened" or item.get("kind") != "prompt" or not item.get("agent"):
            return []
        try:
            prompts = self.reads.call("prompt.list", {"agent": item["agent"]}).get("prompts") or []
        except (Refused, OSError):  # the reader thread carries on: a step that waits on the prompt reports it missing
            return []
        return [{"type": "prompt.opened", "agent": p.get("agent"), "data": p} for p in prompts if p.get("id") == item.get("id")]

    def wait(self, since: float, pred, until: float) -> tuple[float, dict] | None:
        """The first event at or after `since` that `pred` takes, waiting until `until` for it."""
        i = 0
        with self.cond:
            while True:
                for at, ev in self.events[i:]:
                    if at >= since and pred(ev):
                        return at, ev
                i = len(self.events)
                left = until - time.time()
                if left <= 0 or self.closed:
                    return None
                self.cond.wait(left)

    def states_since(self, agent: str, since: float) -> list[str]:
        with self.cond:
            return [ev["data"].get("state") for at, ev in self.events
                    if at >= since and ev["type"] == "agent.changed" and ev.get("agent") == agent]


def agent_changed(agent: str, state: str):
    return lambda ev: ev["type"] == "agent.changed" and ev.get("agent") == agent and ev["data"].get("state") == state


def landed(req: int | None):
    """A founder message the daemon delivered into the agent's session (chat.send is how a structured session takes input)."""
    return lambda ev: ev["type"] == "chat.message" and ev["data"].get("id") == req and bool(ev["data"].get("landed_at"))


def yes(prompt: dict) -> str:
    """The option that answers yes: a structured prompt offers its own keys (allow, deny)."""
    return next((o["key"] for o in prompt.get("options") or [] if o.get("answer") == "yes"), "yes")


class Answerer:
    """Answers yes to the agent's permission prompts outside the permission step, on a connection of its own: a haiku agent in
    mode default asks before almost any command it improvises, and those prompts are not what a step measures."""

    def __init__(self, sock: Path, key: str, stream: Stream, agent: str) -> None:
        self.d, self.s, self.agent = Daemon(sock, key), stream, agent
        self.on = threading.Event()
        self.on.set()
        self.answered: set[str] = set()
        self.yeses = 0
        threading.Thread(target=self.loop, daemon=True).start()

    def loop(self) -> None:
        seen, since = set(), 0.0
        asks = lambda ev: (ev.get("agent") == self.agent or (ev.get("data") or {}).get("agent") == self.agent) and id(ev) not in seen \
            and (ev["type"] == "prompt.opened" or agent_changed(self.agent, "waiting")(ev))
        while got := self.s.wait(since, asks, time.time() + 3600):
            since, ev = got
            seen.add(id(ev))
            self.on.wait()
            try:
                prompt = self.d.call("agent.get", {"agent": self.agent}).get("prompt")
                if prompt and prompt["id"] not in self.answered:
                    self.answered.add(prompt["id"])
                    self.d.write("prompt.answer", {"agent": self.agent, "prompt": prompt["id"], "choice": yes(prompt)})
                    self.yeses += 1
            except (Refused, OSError):
                pass


class Run:
    def __init__(self, daemon: Daemon, stream: Stream, answerer: Answerer, agent: str) -> None:
        self.d, self.s, self.answerer, self.agent = daemon, stream, answerer, agent
        self.rows: list[dict] = []

    def record(self, row: dict) -> None:
        self.rows.append(row)
        took = f"  {row['seconds']}s" if row.get("seconds") is not None else ""
        print(f"  {row['result']:8} {row['step']}{took}" + (f"  ({row['note']})" if row.get("note") else ""), flush=True)

    def step(self, name: str, since: float, pred, model: bool = False, judge=None) -> dict | None:
        """Wait for one step's event and record it; a missing one is explained by one agent.get. judge(event) may return
        (result, note) to record in place of the timed result."""
        got = self.s.wait(since, pred, since + (MODEL_S if model else DEADLINE_S + SLOW_S))
        row = {"step": name, "paced_by": "model" if model else "daemon", "result": "missing", "seconds": None}
        if got:
            took = got[0] - since
            row.update(result="pass" if model or took <= DEADLINE_S else "slow", seconds=round(took, 2))
            if judge and (verdict := judge(got[1])):
                row["result"], row["note"] = verdict
        else:
            row["note"] = self.explain(since)
        self.record(row)
        return got[1] if got else None

    def explain(self, since: float) -> str:
        v = self.d.call("agent.get", {"agent": self.agent})
        seen = ", ".join(self.s.states_since(self.agent, since)) or "none"
        return f"states seen: {seen}; agent.get: state {v.get('state')}, terminal {v.get('terminal')!r}, session_open {v.get('session_open')}"

    def fail(self, name: str, why: str) -> None:
        self.record({"step": name, "paced_by": "daemon", "result": "FAIL", "seconds": None, "note": why})


def turn_end_at(config_dir: str, root: Path) -> float | None:
    """When the last turn's Stop hook ran, from the transcript's stop_hook_summary entry (millisecond timestamps; the hook rows
    in the database keep whole seconds)."""
    mark = re.sub(r"[^A-Za-z0-9]", "-", root.name)
    files = [f for f in Path(config_dir, "projects").glob(f"*{mark}*/*.jsonl")]
    if not files:
        return None
    at = None
    for line in max(files, key=lambda f: f.stat().st_mtime).read_text().splitlines():
        try:
            e = json.loads(line)
        except ValueError:
            continue
        if e.get("subtype") == "stop_hook_summary" and e.get("timestamp"):
            at = e["timestamp"]
    return datetime.fromisoformat(at.replace("Z", "+00:00")).timestamp() if at else None


def pane(sock: str) -> tuple[str, int | None]:
    """The agent's pane and the CLI under it: the pane runs a shell, and the launch typed claude into it."""
    pane_id, shell = subprocess.run(["tmux", "-L", sock, "list-panes", "-a", "-F", "#{pane_id} #{pane_pid}"],
                                    capture_output=True, text=True).stdout.split()[:2]
    kids = subprocess.run(["pgrep", "-P", shell], capture_output=True, text=True).stdout.split()
    return pane_id, int(kids[0]) if kids else None


def hook_permission(r: Run, work: Path, allow: bool) -> None:
    """A permission question through the PermissionRequest hook: the card shows with the command, and its answer goes back as the
    hook's decision, with no key typed. A deny carries a note the agent reads."""
    d, a = r.d, r.agent
    word = "allow" if allow else "deny"
    nonce = uuid.uuid4().hex[:8]
    r.answerer.on.clear()
    t = time.time()
    d.write("chat.send", {"agent": a, "body": f"Run this Bash command and nothing else: touch e2e-{word}-{nonce}.txt"})
    asked = r.step(f"{word}: permission card from the hook", t,
                   lambda ev: ev["type"] == "prompt.opened" and ev["data"].get("agent") == a and nonce in " ".join(ev["data"].get("lines") or []),
                   model=True)
    if asked:
        prompt = asked["data"]
        r.answerer.answered.add(prompt["id"])
        t = time.time()
        if allow:
            d.write("prompt.answer", {"agent": a, "prompt": prompt["id"], "choice": yes(prompt)})
        else:
            d.write("prompt.answer", {"agent": a, "prompt": prompt["id"], "choice": "deny", "note": f"e2e {nonce}: reply NOTED"})
        if not allow:
            r.step("deny: the agent read the note", t, lambda ev: ev["type"] == "chat.message" and ev["data"].get("from") == a
                   and "NOTED" in (ev["data"].get("body") or ""), model=True)
        r.step(f"{word}: the agent went on to idle", t, agent_changed(a, "idle"), model=True)
        if (work / f"e2e-{word}-{nonce}.txt").exists() != allow:
            r.fail(f"{word}: the answer took effect", f"e2e-{word}-{nonce}.txt {'missing' if allow else 'made'} in {work}")
    r.answerer.on.set()


def terminal_turns(r: Run, sock: str, config_dir: str, root: Path, group: int) -> None:
    """Working and idle from hooks, timed: a normal turn, a permission prompt, an Esc mid-turn, and a CLI killed hard mid-turn."""
    d, a = r.d, r.agent
    t = time.time()
    try:
        d.write("session.start", {"agent": a})
    except Refused as e:
        # Under load hl launch can take longer to become claude than session.start waits to see it; the session still comes up.
        if "no session is running in it after" not in str(e):
            raise
        print(f"live-e2e: session.start stopped waiting before claude was up; the steps below wait on", flush=True)
    r.step("starting shown until ready", t, agent_changed(a, "starting"))
    if not r.step("ready (idle)", t, agent_changed(a, "idle"), model=True):
        return r.fail("terminal turns", "the terminal agent never came up idle; nothing after it can be timed")

    t = time.time()
    req = d.write("chat.send", {"agent": a, "body": "Reply with the single word PONG and nothing else."}).get("request")
    r.step("message landed", t, landed(req))
    r.step("working after the message was sent", t, agent_changed(a, "running"))
    # The founder's message is typed as the person's prompt (-founder-typed), so its reply is the turn's text, read from the transcript.
    reply = r.step("typed message's reply reached the founder chat", t,
                   lambda ev: ev["type"] == "chat.message" and ev["data"].get("from") == a and "PONG" in (ev["data"].get("body") or ""),
                   model=True)
    if reply:
        print(f"live-e2e: founder request {req}, reply {reply['data'].get('id')}: {reply['data'].get('body')!r}", flush=True)
    idle = r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
    replied = None
    for _ in range(25):  # Claude Code writes the hook's summary line after the hook ran, so it can land after the idle it caused
        replied = turn_end_at(config_dir, root)
        if replied:
            break
        time.sleep(0.2)
    if idle and replied:
        took = round(idle[0] - replied, 2)
        r.record({"step": "idle after the Stop hook (transcript time to agent.changed)", "paced_by": "daemon",
                  "result": "pass" if took <= DEADLINE_S else "slow", "seconds": took})
    else:
        r.record({"step": "idle after the Stop hook (transcript time to agent.changed)", "paced_by": "daemon", "result": "missing",
                  "seconds": None, "note": f"idle event {'seen' if idle else 'never'}, Stop in the transcript {'found' if replied else 'not found'}"})

    hook_permission(r, root / "work", allow=True)
    hook_permission(r, root / "work", allow=False)

    long_turn = "Write a 1500-word short story about a lighthouse keeper, in plain prose, with no tools."
    t = time.time()
    d.write("chat.send", {"agent": a, "body": long_turn})
    running = r.s.wait(t, agent_changed(a, "running"), t + MODEL_S)
    time.sleep(3)
    if not running or r.s.wait(running[0], agent_changed(a, "idle"), time.time()):
        r.fail("Esc: idle after the key", "the turn was not running when the Esc was due")
    else:
        t = time.time()
        subprocess.run(["tmux", "-L", sock, "send-keys", "-t", pane(sock)[0], "Escape"], check=True)
        r.step("Esc: idle after the key", t, agent_changed(a, "idle"))

    t = time.time()
    d.write("chat.send", {"agent": a, "body": long_turn})
    running = r.s.wait(t, agent_changed(a, "running"), t + MODEL_S)
    time.sleep(3)
    if not running or r.s.wait(running[0], agent_changed(a, "idle"), time.time()):
        r.fail("kill switch: idle after session.interrupt", "the turn was not running when the interrupt was due")
    else:
        t = time.time()
        d.write("session.interrupt", {"agent": a})
        r.step("kill switch: idle after session.interrupt", t, agent_changed(a, "idle"))

    t = time.time()
    d.write("chat.send", {"agent": a, "body": long_turn})
    running = r.s.wait(t, agent_changed(a, "running"), t + MODEL_S)
    pid = pane(sock)[1]
    if not running or not pid:
        return r.fail("hard kill mid-turn", f"running {bool(running)}, CLI pid {pid}")
    time.sleep(2)
    t = time.time()
    os.kill(pid, signal.SIGKILL)
    gone = r.s.wait(t, lambda ev: agent_changed(a, "idle")(ev) or agent_changed(a, "no_terminal")(ev), t + DEADLINE_S + SLOW_S)
    held = subprocess.run(["lsof", "-g", str(group)], capture_output=True, text=True).stdout
    fds = sum(1 for line in held.splitlines() if line.endswith(".jsonl") and "/projects/" in line)
    r.record({"step": "hard kill mid-turn: leaves running", "paced_by": "daemon",
              "result": ("pass" if gone[0] - t <= DEADLINE_S else "slow") if gone else "missing",
              "seconds": round(gone[0] - t, 2) if gone else None,
              "note": f"states seen: {', '.join(r.s.states_since(a, t)) or 'none'}; transcript fds the daemon still holds: {fds}"})


def session_ids(home: Path, agent: str) -> list[str]:
    """The Claude session ids agent's sessions began with, oldest first, from its SessionStart hooks."""
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        rows = con.execute("SELECT json_extract(payload, '$.session_id') FROM events WHERE agent = ? AND kind = 'SessionStart' ORDER BY id",
                           (agent,)).fetchall()
    finally:
        con.close()
    return [r[0] for r in rows if r[0]]


def worktree_of(home: Path, agent: str) -> str:
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        row = con.execute("SELECT COALESCE(worktree, '') FROM agent_state WHERE agent = ?", (agent,)).fetchone()
    finally:
        con.close()
    return row[0] if row else ""


def pong(r: Run, agent: str, body: str, word: str, name: str) -> float | None:
    """Sends body to agent and waits for its reply with word; the seconds from the send to the message typed, None when it never was."""
    t = time.time()
    req = r.d.write("chat.send", {"agent": agent, "body": body}).get("request")
    typed = r.s.wait(t, landed(req), t + MODEL_S + SLOW_S)
    r.record({"step": f"{name}: send to typed", "paced_by": "daemon+model", "result": "pass" if typed else "missing",
              "seconds": round(typed[0] - t, 2) if typed else None})
    reply = r.s.wait(t, lambda ev: ev["type"] == "chat.message" and ev["data"].get("from") == agent and word in (ev["data"].get("body") or ""),
                     t + MODEL_S + SLOW_S)
    r.record({"step": f"{name}: reply", "paced_by": "model", "result": "pass" if reply else "missing",
              "seconds": round(reply[0] - t, 2) if reply else None})
    return round(typed[0] - t, 2) if typed else None


def closed_wake(r: Run, home: Path, other: str) -> None:
    """A closed agent keeps its own worktree while another wakes in between, and its next message resumes the same conversation there."""
    d, a = r.d, r.agent
    pong(r, a, "Reply with the single word PONG and nothing else.", "PONG", "first message")
    first, folder = session_ids(home, a), worktree_of(home, a)
    t = time.time()
    d.write("session.stop", {"agent": a, "mode": "close"})
    r.step("closed", t, lambda ev: agent_changed(a, "no_terminal")(ev) or agent_changed(a, "idle")(ev))
    time.sleep(3)
    pong(r, other, "Reply with the single word PONG and nothing else.", "PONG", "another agent woken in between")
    seconds = pong(r, a, "Reply with the single word AGAIN and nothing else.", "AGAIN", "the closed agent's next message")
    after, folder2 = session_ids(home, a), worktree_of(home, a)
    resumed = bool(first) and bool(after) and after[-1] == first[-1]
    r.record({"step": "the closed agent resumed the same conversation in the same folder", "paced_by": "daemon",
              "result": "pass" if resumed and folder == folder2 else "FAIL", "seconds": seconds,
              "note": f"sessions {first[-1:] or 'none'} -> {after[-1:] or 'none'}; folder {folder} -> {folder2}; other's folder {worktree_of(home, other)}"})


def chat_socket(home: Path, agent: str) -> Path:
    """Where the agent's Chat holder serves (paths.ChatSocket)."""
    import hashlib
    return home / "chat" / (hashlib.sha256(agent.encode()).hexdigest()[:12] + ".sock")


def said(a: str, word: str):
    return lambda ev: ev["type"] == "chat.message" and ev["data"].get("from") == a and word in (ev["data"].get("body") or "")


def chat_turns(r: Run, home: Path, root: Path, binary: str, account: dict, tmux: str, group: int, key: str) -> tuple[Run, int]:
    """Chat mode: the agent's session runs headless under a holder; a task is taken, a founder message sent mid-turn joins that turn,
    a queued one waits for the turn's end, its hl say reaches the founder, an interrupt stops a turn, and a daemon restart mid-turn
    loses nothing. Returns the run and the daemon group after the restart."""
    d, a = r.d, r.agent
    d.set_agent(a, session_mode="chat", mode="auto")
    t = time.time()
    try:
        d.write("session.start", {"agent": a})
    except Refused as e:
        if "no session is running in it after" not in str(e):
            raise
    if not r.step("ready (idle)", t, agent_changed(a, "idle"), model=True):
        return r, group
    sock = chat_socket(home, a)
    r.record({"step": "the session runs under a Chat holder", "paced_by": "daemon", "result": "pass" if sock.exists() else "FAIL",
              "seconds": None, "note": str(sock)})

    t = time.time()
    tid = d.write("task.new", {"owner": a, "title": "Chat mode check", "body": "Reply with the single word TAKEN, then end your turn."}).get("task")
    r.step("a task is taken and answered", t, said(a, "TAKEN"), model=True)
    r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)

    t = time.time()
    d.write("chat.send", {"agent": a, "body": "Run the Bash command `sleep 20`, then reply with the secret word if I have given you one, else the word NONE."})
    if r.s.wait(t, agent_changed(a, "running"), t + MODEL_S):
        time.sleep(6)
        t2 = time.time()
        req = d.write("chat.send", {"agent": a, "body": "The secret word is PAPAYA.", "delivery": "now"}).get("request")
        r.step("Now: landed mid-turn", t2, landed(req))
        r.step("Now: joined the running turn", t2, said(a, "PAPAYA"), model=True)
    else:
        r.fail("Now: joined the running turn", "the turn never ran")
    r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(2)

    t = time.time()
    d.write("chat.send", {"agent": a, "body": "Run the Bash command `sleep 15`, then reply with the single word SLEPT."})
    if r.s.wait(t, agent_changed(a, "running"), t + MODEL_S):
        time.sleep(3)
        t2 = time.time()
        req = d.write("chat.send", {"agent": a, "body": "Reply with the single word QUEUED.", "delivery": "queue"}).get("request")
        first = r.s.wait(t2, said(a, "SLEPT"), t2 + MODEL_S)
        took = r.s.wait(t2, landed(req), t2 + MODEL_S + SLOW_S)
        ok = bool(first and took and took[0] >= first[0])
        r.record({"step": "Queue: held until the turn ended", "paced_by": "daemon+model", "result": "pass" if ok else "FAIL",
                  "seconds": round(took[0] - t2, 2) if took else None,
                  "note": f"turn reply at {round(first[0] - t2, 2) if first else None}s, landed at {round(took[0] - t2, 2) if took else None}s"})
        r.step("Queue: answered after", t2, said(a, "QUEUED"), model=True)
    else:
        r.fail("Queue: held until the turn ended", "the turn never ran")
    r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(2)

    nonce = uuid.uuid4().hex[:6]
    t = time.time()
    d.write("chat.send", {"agent": a, "body": f"Run exactly this Bash command and nothing else: hl say human 'SAID-{nonce}'"})
    r.step("its hl say reaches the founder", t, said(a, f"SAID-{nonce}"), model=True)
    r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(2)

    t = time.time()
    d.write("chat.send", {"agent": a, "body": "Write a 1500-word short story about a lighthouse keeper, in plain prose, with no tools."})
    if r.s.wait(t, agent_changed(a, "running"), t + MODEL_S):
        time.sleep(3)
        t2 = time.time()
        d.write("session.interrupt", {"agent": a})
        r.step("interrupt: idle after session.interrupt", t2, agent_changed(a, "idle"))
    else:
        r.fail("interrupt: idle after session.interrupt", "the turn never ran")
    time.sleep(3)

    t = time.time()
    d.write("chat.send", {"agent": a, "body": "Run the Bash command `sleep 18`, then run exactly: hl say human 'RESTARTED'"})
    if not r.s.wait(t, agent_changed(a, "running"), t + MODEL_S):
        r.fail("restart mid-turn", "the turn never ran")
        return r, group
    time.sleep(3)
    log = root / "daemon.log"  # the restarted daemon writes it anew
    stop_daemon(group)
    group = start_daemon(binary, root, home, account, tmux)
    d = Daemon(home / "daemon.sock", key)
    s = Stream(home / "daemon.sock", key)
    r2 = Run(d, s, Answerer(home / "daemon.sock", key, s, a), a)
    r2.rows = r.rows
    t2 = time.time()
    r2.step("restart mid-turn: the turn finished", t - 1, said(a, "RESTARTED"), model=True)
    ended = False
    for _ in range(50):
        ended = f"chat: {a}: turn ended" in log.read_text(errors="replace")
        if ended:
            break
        time.sleep(0.2)
    r2.record({"step": "restart mid-turn: the new daemon read the turn's end from the holder", "paced_by": "daemon",
               "result": "pass" if ended else "FAIL", "seconds": round(time.time() - t2, 2), "note": f"daemon log since restart, task {tid}"})
    return r2, group


def new_session(home: Path, agent: str, before: list[str], until: float) -> bool:
    """Waits until agent's sessions began one after those in before."""
    while time.time() < until:
        now = session_ids(home, agent)
        if now and (not before or now[-1] != before[-1]):
            return True
        time.sleep(1)
    return False


def turn_ends(home: Path, agent: str, since: float, until: float) -> int:
    """How many of agent's turns ended (Stop hooks) in [since, until]."""
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        return con.execute("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = 'Stop' AND ts BETWEEN ? AND ?",
                           (agent, int(since), int(until) + 1)).fetchone()[0]
    finally:
        con.close()


def account_of(home: Path, agent: str) -> str:
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        row = con.execute("SELECT COALESCE(account, '') FROM agent_state WHERE agent = ?", (agent,)).fetchone()
    finally:
        con.close()
    return row[0] if row else ""


def chat_life(r: Run, home: Path, root: Path, move_to: str) -> None:
    """Chat mode lifecycle: an idle close and the wake that resumes it, background work that ends and wakes the agent by itself, a folder
    added between turns, a handoff to a fresh session, and (with move_to) an account move in the middle of the conversation."""
    d, a = r.d, r.agent
    d.set_agent(a, session_mode="chat", mode="auto")
    t = time.time()
    try:
        d.write("session.start", {"agent": a})
    except Refused as e:
        if "no session is running in it after" not in str(e):
            raise
    if not r.step("ready (idle)", t, agent_changed(a, "idle"), model=True):
        return
    t = time.time()
    d.write("chat.send", {"agent": a, "body": "Remember the code word KIWI. Reply with the single word NOTED."})
    r.step("first turn", t, said(a, "NOTED"), model=True)
    r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
    first = session_ids(home, a)

    t = time.time()
    d.write("session.stop", {"agent": a, "mode": "close"})
    r.step("idle close", t, lambda ev: agent_changed(a, "no_terminal")(ev) or agent_changed(a, "closed")(ev))
    r.record({"step": "idle close: its holder is gone", "paced_by": "daemon", "result": "pass" if not chat_socket(home, a).exists() else "FAIL",
              "seconds": None})
    time.sleep(2)
    pong(r, a, "What was the code word? Reply with it alone.", "KIWI", "wake")
    after = session_ids(home, a)
    r.record({"step": "wake: the same conversation resumed under a Chat holder", "paced_by": "daemon",
              "result": "pass" if first and after and after[-1] == first[-1] and chat_socket(home, a).exists() else "FAIL",
              "seconds": None, "note": f"sessions {first[-1:]} -> {after[-1:]}"})
    r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(2)

    t = time.time()
    d.write("chat.send", {"agent": a, "body": "Start the Bash command `sleep 12; echo BG-OVER` with run_in_background true, reply with the single "
                                              "word STARTED and end your turn. When it finishes you will be told: then reply with its output."})
    over = r.s.wait(t, said(a, "BG-OVER"), t + MODEL_S)
    stops = turn_ends(home, a, t, over[0]) if over else 0
    r.record({"step": "background: its end woke the agent with no message", "paced_by": "model",
              "result": "pass" if over and stops >= 2 else "FAIL", "seconds": round(over[0] - t, 2) if over else None,
              "note": f"{stops} turn ends from the send to its BG-OVER: the turn that started it, then the one its end began"})
    r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(3)

    folder = root / "given"
    folder.mkdir(exist_ok=True)
    (folder / "secret.txt").write_text("MANGO\n")
    before = session_ids(home, a)
    t = time.time()
    got = d.write("access.grant", {"agent": a, "path": str(folder), "scope": "always"})
    r.record({"step": "folder: given now, between turns", "paced_by": "daemon", "result": "pass" if got.get("applies_from") == "now" else "FAIL",
              "seconds": round(time.time() - t, 2), "note": str(got.get("applies_from"))})
    r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
    pong(r, a, f"Read the file {folder}/secret.txt and reply with its content alone.", "MANGO", "folder")
    after = session_ids(home, a)
    r.record({"step": "folder: the same conversation, resumed with it", "paced_by": "daemon",
              "result": "pass" if before and len(after) > len(before) and after[-1] == before[-1] else "FAIL", "seconds": None,
              "note": f"sessions {before[-1:]} -> {after[-1:]}"})
    r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)

    if move_to:
        d.write("account.add", {"account": move_to})
        before = session_ids(home, a)
        t = time.time()
        d.write("agent.move", {"agent": a, "account": move_to})
        moved = new_session(home, a, before, time.time() + MODEL_S + SLOW_S)
        pong(r, a, "Reply with the single word MOVED.", "MOVED", "account move")
        r.record({"step": "account move: it carries on on the new account under a Chat holder", "paced_by": "daemon",
                  "result": "pass" if moved and account_of(home, a) == move_to and chat_socket(home, a).exists() else "FAIL",
                  "seconds": round(time.time() - t, 2), "note": f"to {account_of(home, a)}; a person's move starts fresh with its handoff note"})
        r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)

    before = session_ids(home, a)
    t = time.time()
    d.write("session.compact", {"agent": a})
    new_session(home, a, before, time.time() + MODEL_S + SLOW_S)
    pong(r, a, "Reply with the single word FRESH.", "FRESH", "handoff")
    after = session_ids(home, a)
    r.record({"step": "handoff: a fresh session under a Chat holder", "paced_by": "daemon",
              "result": "pass" if after and before and after[-1] != before[-1] and chat_socket(home, a).exists() else "FAIL",
              "seconds": round(time.time() - t, 2), "note": f"sessions {before[-1:]} -> {after[-1:]}"})


def holder_is(home: Path, agent: str, chat: bool, until: float) -> bool:
    """Waits until agent's Chat holder is there (chat) or gone."""
    while time.time() < until:
        if chat_socket(home, agent).exists() == chat:
            return True
        time.sleep(1)
    return False


def chat_mode(r: Run, home: Path) -> None:
    """Chat or Terminal: Open terminal on an idle Chat agent resumes its conversation in its terminal, a turn there, a handoff back to
    Chat, a setting change between turns each way, and Open terminal during a turn moving it once the turn ends."""
    d, a = r.d, r.agent
    d.set_agent(a, session_mode="chat", mode="auto")
    t = time.time()
    try:
        d.write("session.start", {"agent": a})
    except Refused as e:
        if "no session is running in it after" not in str(e):
            raise
    if not r.step("ready (idle)", t, agent_changed(a, "idle"), model=True):
        return
    pong(r, a, "Remember the code word MELON. Reply with the single word NOTED.", "NOTED", "first Chat turn")
    r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(2)

    def moved(name: str, before: list[str], chat: bool, t: float, note: str = "") -> None:
        there = holder_is(home, a, chat, time.time() + MODEL_S)
        after = session_ids(home, a)
        r.record({"step": name, "paced_by": "daemon", "result": "pass" if there and before and after and after[-1] == before[-1] else "FAIL",
                  "seconds": round(time.time() - t, 2), "note": f"{note}sessions {before[-1:]} -> {after[-1:]}"})

    before, t = session_ids(home, a), time.time()
    got = d.write("agent.open_terminal", {"agent": a})
    moved("Open terminal while idle: the same conversation in its terminal", before, False, t, f"said {got.get('said')!r}; ")
    pong(r, a, "What was the code word? Reply with it alone.", "MELON", "a turn in the terminal")
    r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)

    before, t = session_ids(home, a), time.time()
    d.write("session.compact", {"agent": a})
    new_session(home, a, before, time.time() + MODEL_S + SLOW_S)
    pong(r, a, "Reply with the single word FRESH.", "FRESH", "handoff")
    r.record({"step": "handoff: the next session is back in Chat", "paced_by": "daemon",
              "result": "pass" if holder_is(home, a, True, time.time() + 10) and session_ids(home, a)[-1:] != before[-1:] else "FAIL",
              "seconds": round(time.time() - t, 2)})
    r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)
    time.sleep(2)

    for mode, chat in (("terminal", False), ("chat", True)):
        before, t = session_ids(home, a), time.time()
        d.set_agent(a, session_mode=mode)
        moved(f"setting {mode} between turns: moved, same conversation", before, chat, t)
        pong(r, a, f"Reply with the single word {mode.upper()}.", mode.upper(), f"a turn after the move to {mode}")
        r.s.wait(time.time() - 1, agent_changed(a, "idle"), time.time() + MODEL_S)
        time.sleep(2)

    before, t = session_ids(home, a), time.time()
    d.write("chat.send", {"agent": a, "body": "Run the Bash command `sleep 15`, then reply with the single word SLEPT."})
    if not r.s.wait(t, agent_changed(a, "running"), t + MODEL_S):
        r.fail("Open terminal during a turn", "the turn never ran")
        return
    time.sleep(3)
    got = d.write("agent.open_terminal", {"agent": a})
    still = chat_socket(home, a).exists()
    slept = r.s.wait(t, said(a, "SLEPT"), t + MODEL_S)
    r.record({"step": "Open terminal during a turn: answered at once, the turn left to end", "paced_by": "daemon",
              "result": "pass" if "when its turn ends" in (got.get("said") or "") and still and slept else "FAIL", "seconds": None,
              "note": f"said {got.get('said')!r}"})
    moved("Open terminal during a turn: moved once it ended", before, False, t)


def prompts_for(r: Run, since: float, until: float) -> list[dict]:
    """The prompts the agent's asks raised from since to until, as prompt.list showed them when they opened."""
    return [ev["data"] for at, ev in list(r.s.events) if since <= at <= until and ev["type"] == "prompt.opened"
            and ev["data"].get("agent") == r.agent]


def ask_once(r: Run, name: str, body: str, nonce: str, answer, until_word: str | None = None) -> dict | None:
    """Sends body, waits for the prompt whose lines carry nonce, checks it came from the stream, answers it with answer(prompt) and
    waits for the agent to say until_word (or go idle); records how many prompts the ask raised."""
    d, a = r.d, r.agent
    t = time.time()
    d.write("chat.send", {"agent": a, "body": body})
    asked = r.step(f"{name}: one prompt, from the stream", t, lambda ev: ev["type"] == "prompt.opened" and ev["data"].get("agent") == a
                   and nonce in " ".join(ev["data"].get("lines") or []), model=True,
                   judge=lambda ev: None if ev["data"].get("source") == "stream" else ("FAIL", f"source {ev['data'].get('source')}"))
    if not asked:
        return None
    prompt = asked["data"]
    r.answerer.answered.add(prompt["id"])
    t2 = time.time()
    choice = answer(prompt)
    if choice is None:
        r.fail(f"{name}: the prompt offers the answer", f"options {[o.get('key') for o in prompt.get('options') or []]}")
        return None
    d.write("prompt.answer", {"agent": a, "prompt": prompt["id"], **choice})
    if until_word:
        r.step(f"{name}: the agent read the answer", t2, said(a, until_word), model=True)
    r.s.wait(t2, agent_changed(a, "idle"), time.time() + MODEL_S)
    raised = [p for p in prompts_for(r, t, time.time()) if nonce in " ".join(p.get("lines") or [])]
    r.record({"step": f"{name}: no second prompt for the ask", "paced_by": "daemon", "result": "pass" if len(raised) == 1 else "FAIL",
              "seconds": None, "note": f"{len(raised)} prompt(s)"})
    time.sleep(2)
    return prompt


def chat_asks(r: Run, root: Path) -> None:
    """Chat mode asks: a Bash ask allowed and one denied with a reason the model quotes, the same command allowed always and then run
    with no ask, and AskUserQuestion answered with an option and with typed text, each ask one prompt."""
    d, a, work = r.d, r.agent, root / "work"
    d.set_agent(a, session_mode="chat", mode="default")
    t = time.time()
    try:
        d.write("session.start", {"agent": a})
    except Refused as e:
        if "no session is running in it after" not in str(e):
            raise
    if not r.step("ready (idle)", t, agent_changed(a, "idle"), model=True):
        return
    r.answerer.on.clear()
    try:
        asks(r, d, a, work)
    finally:
        r.answerer.on.set()


def asks(r: Run, d: Daemon, a: str, work: Path) -> None:
    """chat_asks' steps, with the yes-answerer off."""
    key = lambda prompt, k: {"choice": k} if any(o["key"] == k for o in prompt.get("options") or []) else None
    n = uuid.uuid4().hex[:6]
    ask_once(r, "allow", f"Run this Bash command and nothing else: touch e2e-allow-{n}.txt", f"e2e-allow-{n}", lambda p: key(p, "allow"))
    r.record({"step": "allow: the command ran", "paced_by": "daemon", "result": "pass" if (work / f"e2e-allow-{n}.txt").exists() else "FAIL",
              "seconds": None})
    ask_once(r, "deny", f"Run this Bash command and nothing else: touch e2e-deny-{n}.txt. If it is refused, quote the reason word for word.",
             f"e2e-deny-{n}", lambda p: {"choice": "deny", "note": "use the word GUAVA instead"}, "GUAVA")
    r.record({"step": "deny: the command did not run", "paced_by": "daemon", "result": "FAIL" if (work / f"e2e-deny-{n}.txt").exists() else "pass",
              "seconds": None})

    cmd = f"touch e2e-rule-{n}.txt"
    ask_once(r, "rule, first ask", f"Run this Bash command and nothing else: {cmd}", f"e2e-rule-{n}", lambda p: key(p, "allow"))
    second = ask_once(r, "rule, asked again", f"Run the same Bash command once more, exactly: {cmd}", f"e2e-rule-{n}", lambda p: key(p, "always"))
    if second:
        t = time.time()
        d.write("chat.send", {"agent": a, "body": f"Run the same Bash command a third time, exactly: {cmd}, then reply with the single word THIRD."})
        r.step("rule: the next ask runs with no prompt", t, said(a, "THIRD"), model=True)
        r.s.wait(t, agent_changed(a, "idle"), time.time() + MODEL_S)
        raised = [p for p in prompts_for(r, t, time.time()) if f"e2e-rule-{n}" in " ".join(p.get("lines") or [])]
        r.record({"step": "rule: kept and used", "paced_by": "daemon", "result": "pass" if not raised else "FAIL", "seconds": None,
                  "note": f"{len(raised)} prompt(s) after Always allow"})
        time.sleep(2)

    pick = lambda p: next(({"choice": o["key"]} for o in p.get("options") or [] if o.get("label") == "Blue"), None)
    ask_once(r, "question, an option", f"Use the AskUserQuestion tool to ask me the question 'Pick a color {n}' with the options Red and Blue. "
             "Then reply with only the color I picked, in capitals.", f"Pick a color {n}", pick, "BLUE")
    ask_once(r, "question, typed text", f"Use the AskUserQuestion tool to ask me the question 'Pick a shade {n}' with the options Green and Grey. "
             "Then reply with only my answer, in capitals.", f"Pick a shade {n}", lambda p: {"choice": {"text": "Mauve"}}, "MAUVE")


CODEX_AUTH = Path.home() / ".codex" / "auth.json"
CODEX_MODELS = Path.home() / ".codex" / "models_cache.json"


def codex_account(d: Daemon, home: Path) -> str:
    """A codex account on the scratch home, logged in as account.adopt logs one in: its home's auth.json a link to the codex login
    HANDLINE_LIVE_CODEX_AUTH names (default ~/.codex/auth.json), and codex's own model list copied in so its models are known before
    its first run. Answers the account's name."""
    auth = Path(os.environ.get("HANDLINE_LIVE_CODEX_AUTH") or CODEX_AUTH)
    if not auth.exists() or not CODEX_MODELS.exists():
        raise Refused(f"no codex login at {auth}, or no model list at {CODEX_MODELS}")
    d.write("account.add", {"account": "cx", "vendor": "codex"})
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        row = con.execute("SELECT id, COALESCE(folder, '') FROM accounts WHERE name = 'cx'").fetchone()
    finally:
        con.close()
    codex_home = home / "accounts" / (row[1] or f"c{row[0]}") / ".codex"
    codex_home.mkdir(parents=True, exist_ok=True)
    (codex_home / "auth.json").unlink(missing_ok=True)
    (codex_home / "auth.json").symlink_to(auth)
    shutil.copy(CODEX_MODELS, codex_home / "models_cache.json")
    return "cx"


def started_on(home: Path, agent: str, since: float) -> dict | None:
    """agent's newest session start after since that is not a resume, with its prompt, None when there is none."""
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        row = con.execute("SELECT cause, prompt, changed FROM session_starts WHERE agent = ? AND ts >= ? AND resumed = 0 ORDER BY id DESC LIMIT 1",
                          (agent, int(since))).fetchone()
    finally:
        con.close()
    return {"cause": row[0], "prompt": row[1], "changed": row[2]} if row else None


def tool_moved(home: Path, agent: str, since: float) -> dict | None:
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        row = con.execute("SELECT payload FROM events WHERE agent = ? AND kind = 'tool_moved' AND ts >= ? ORDER BY id DESC LIMIT 1",
                          (agent, int(since))).fetchone()
    finally:
        con.close()
    return json.loads(row[0]) if row else None


def stopped(home: Path, agent: str, since: float) -> bool:
    """Whether a turn of agent's ended after its newest session started past since."""
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    try:
        row = con.execute("SELECT 1 FROM events WHERE agent = ? AND kind = 'Stop' AND ts >= (SELECT MAX(ts) FROM events WHERE agent = ? AND "
                          "kind = 'SessionStart' AND ts >= ?)", (agent, agent, int(since))).fetchone()
    finally:
        con.close()
    return row is not None


def tool_switch(r: Run, home: Path, claude_account: str) -> None:
    """The agent moved from Claude Code to Codex and back by setting.set model alone: each move a fresh start at an idle moment on an
    account of the new tool, told where it came from, with one tool_moved line for the chat."""
    d, a = r.d, r.agent
    cx = codex_account(d, home)
    pong(r, a, "Reply with the single word PONG and nothing else.", "PONG", "first message, on Claude Code")
    tools = d.call("agent.options", {"agent": a}).get("tools")
    r.record({"step": "agent.options names both tools", "paced_by": "daemon", "result": "pass" if tools == ["claude", "codex"] else "FAIL",
              "seconds": None, "note": f"tools {tools}"})
    for model, account, came, went in (("gpt-6-luna", cx, "Claude Code", "Codex"), ("haiku", claude_account, "Codex", "Claude Code")):
        t = time.time()
        said = d.write("setting.set", {"key": "model", "agent": a, "value": model}).get("said")
        until = t + MODEL_S * 3
        # The new session's first turn is over before the next move: a change made while a restart is under way is one it may not see.
        while time.time() < until and not (account_of(home, a) == account and started_on(home, a, t) and stopped(home, a, t)):
            time.sleep(1)
        start, moved = started_on(home, a, t), tool_moved(home, a, t)
        notice = f"You were moved from {came} to {went} by"
        ok = account_of(home, a) == account and start and notice in (start["prompt"] or "") and moved and moved.get("by")
        r.record({"step": f"to {went}: a fresh start on {account}, told so, one chat line", "paced_by": "daemon+model",
                  "result": "pass" if ok else "FAIL", "seconds": round(time.time() - t, 2),
                  "note": f"said {said!r}; account {account_of(home, a)}; start {start and start['cause']} changed {start and start['changed']!r}; "
                          f"notice {'found' if start and notice in (start['prompt'] or '') else 'missing'}; tool_moved {moved}"})
        if start:
            print("  wake prompt: " + (start["prompt"] or "").split("\n\n")[0][:400], flush=True)


def scratch(root: Path, account: dict) -> tuple[Path, str]:
    """The test daemon's home under root, with its founder key where the daemon looks for one under a test root, the real shared
    settings, and a git checkout for the agent (a worktree of this repository: see the module doc). The account and the agent are
    rows the daemon's database does not have until it runs: seed() adds them."""
    home, real = root / "state", Path(account["home"])
    store = root / ".config" / "handline" / "protected" / re.sub(r"[^A-Za-z0-9]", "-", str(home)) / "founder-keys"
    store.mkdir(parents=True, mode=0o700)
    key = secrets.token_urlsafe(32)
    (store / "key").write_text(key)
    (store / "key").chmod(0o600)
    (home / "shared" / ".claude").mkdir(parents=True)
    shutil.copy(real / "shared" / ".claude" / "settings.json", home / "shared" / ".claude" / "settings.json")
    work = root / "work"
    subprocess.run(["git", "worktree", "add", "-q", "--detach", str(work), "HEAD"], cwd=REPO, check=True)
    return home, key


def seed(d: Daemon, home: Path, account: dict, work: Path) -> str:
    """The picked account (registered through account.add, with the reading the live daemon last took of it) and the agent: its
    workspace and agent rows, at haiku in permission mode `default`, and its folder. No RPC registers an agent without starting it,
    in the daemon's default mode, so these rows are inserted."""
    d.write("account.add", {"account": account["account"]})
    acct, real = home / "accounts" / account["account"], Path(account["home"]) / "accounts" / account["account"]
    for f in ("status.json", "subscription.json"):
        if (real / f).exists():
            shutil.copy(real / f, acct / f)
    workspace, name = AGENT.split(".")
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    owner = con.execute("SELECT 'p' || id FROM people WHERE role = 'owner' ORDER BY id LIMIT 1").fetchone()[0]
    ws = con.execute("INSERT INTO workspaces(name, folder, created_at) VALUES(?, ?, 0)", (workspace, str(work))).lastrowid
    lead = con.execute("INSERT INTO agents(workspace, name, owner, model, effort, mode, created_at) "
                       "VALUES(?, 'lead', ?, 'haiku', 'medium', 'default', 0)", (ws, owner)).lastrowid
    con.execute("UPDATE workspaces SET lead = ? WHERE id = ?", (lead, ws))
    agent_id = con.execute("INSERT INTO agents(workspace, name, owner, model, effort, mode, created_at) "
                      "VALUES(?, ?, ?, 'haiku', 'medium', 'default', 0)", (ws, name, owner)).lastrowid
    con.execute("INSERT OR REPLACE INTO agent_state(agent, state, updated, worktree) VALUES(?, 'IDLE', 0, ?)", (f"a{agent_id}", str(work)))
    con.commit()
    con.close()
    (home / "agents" / f"a{agent_id}").mkdir(parents=True)
    return f"a{agent_id}"



def pool_agents(home: Path, agent: str) -> str:
    """For the wake scenario: agent and a second agent of its workspace work in worktrees of their own from the pool, not in its folder;
    returns the second one's key."""
    con = sqlite3.connect(home / "db.sqlite", timeout=10)
    ws, owner = con.execute("SELECT workspace, owner FROM agents WHERE id = ?", (int(agent[1:]),)).fetchone()
    other = con.execute("INSERT INTO agents(workspace, name, owner, model, effort, mode, created_at) "
                        "VALUES(?, 'other', ?, 'haiku', 'medium', 'default', 0)", (ws, owner)).lastrowid
    con.execute("UPDATE agent_state SET worktree = NULL WHERE agent = ?", (agent,))
    con.commit()
    con.close()
    (home / "agents" / f"a{other}").mkdir(parents=True)
    return f"a{other}"


def drop_worktrees(root: Path) -> None:
    """Removes every worktree of this repository the run made under root (its folder, and each agent's from the pool) and the branches
    checked out in them, which the run made."""
    listed = subprocess.run(["git", "worktree", "list", "--porcelain"], cwd=REPO, capture_output=True, text=True).stdout
    for entry in listed.split("\n\n"):
        fields = dict(line.split(" ", 1) for line in entry.splitlines() if " " in line)
        path = fields.get("worktree", "")
        if not path or not Path(path).resolve().is_relative_to(root):
            continue
        subprocess.run(["git", "worktree", "remove", "--force", path], cwd=REPO, capture_output=True)
        if fields.get("branch", "").startswith("refs/heads/"):
            subprocess.run(["git", "branch", "-D", fields["branch"].removeprefix("refs/heads/")], cwd=REPO, capture_output=True)

def start_daemon(binary: str, root: Path, home: Path, account: dict, tmux: str) -> int:
    """The test daemon as production runs it (terminal agents, the tick, hook-driven turns), in a process group of its own so its
    sessions go with it; returns that group. Like launchd's daemon it has no parent: an agent's hl counts the Claude Codes
    above it, and the one running this run must not be one."""
    env = {k: v for k, v in os.environ.items() if k not in ("HANDLINE_AGENT", "HANDLINE_HOME")}
    env |= {"HANDLINE_TEST_ROOT": str(root), "HANDLINE_LIVE_ACCOUNTS": account["home"]}
    # A tmux server of the run's own, named so the run can stop it: the live one is never touched, and a stopped daemon leaves its own.
    env |= {"HANDLINE_TMUX_SOCKET": tmux}
    hl = str(REPO / "bin" / "hl")      # this checkout's hl, whose launch takes the real config dir under a test root
    subprocess.run([str(REPO / "tools" / "build-hl.sh")], check=True, stdout=subprocess.DEVNULL)
    env |= {"HANDLINE_HOME": str(home), "HANDLINE_BIN": hl}
    flags = ["-terminal-tick", "-turns-from-hooks", "-notification-needs-you"]
    claude = shutil.which("claude")
    if not claude:
        raise Refused("no claude on PATH")
    sh = subprocess.Popen(["/bin/sh", "-c", '"$@" >/dev/null 2>"$LOG" & echo $!', "sh", binary, "-home", str(home), "-claude",
                           claude, *flags],
                          env=env | {"LOG": str(root / "daemon.log")}, stdout=subprocess.PIPE, start_new_session=True)
    pid = int(sh.stdout.readline())
    sh.wait()
    sock = home / "daemon.sock"
    until = time.time() + 30
    while not sock.exists():
        if not alive(pid) or time.time() > until:
            stop_daemon(sh.pid)
            raise Refused(f"the test daemon did not come up; its log: {root / 'daemon.log'}")
        time.sleep(0.1)
    return sh.pid


def alive(pid: int) -> bool:
    try:
        os.kill(pid, 0)
        return True
    except ProcessLookupError:
        return False


def stop_daemon(group: int) -> None:
    """Ends the test daemon's group: SIGTERM, then SIGKILL for whatever is still there 30 s later."""
    try:
        os.killpg(group, signal.SIGTERM)
    except ProcessLookupError:
        return
    until = time.time() + 30
    while time.time() < until:
        try:
            os.killpg(group, 0)
        except ProcessLookupError:
            return
        time.sleep(0.2)
    try:
        os.killpg(group, signal.SIGKILL)
    except ProcessLookupError:
        pass


def end_on_signals() -> None:
    """SIGTERM and SIGHUP (a closed session, a tool's timeout) end the run as Ctrl-C does, so its teardown runs: by default
    they end Python without it, and the test daemon and tmux server outlive the run."""
    def interrupt(signum, frame):
        raise KeyboardInterrupt
    for sig in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, interrupt)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--daemon", help="the handlined binary to test; by default this checkout's is built")
    ap.add_argument("--json", action="store_true", help="print the table as JSON at the end")
    ap.add_argument("--scenario", choices=["turns", "wake", "chat", "chatlife", "chatasks", "chatmode", "toolswitch"], default="turns",
                    help="turns: a terminal agent's turns timed; wake: a closed agent's message after another agent woke in between; "
                         "chat: a Chat mode agent's task, messages, interrupt and a daemon restart mid-turn; "
                         "chatlife: a Chat mode agent's close and wake, background work, a folder, a handoff and (HANDLINE_LIVE_MOVE_TO) an account move; "
                         "chatasks: a Chat mode agent's permission asks and questions answered from the app; "
                         "chatmode: Open terminal on a Chat agent, idle and mid-turn, a handoff back to Chat, and the setting changed between turns; "
                         "toolswitch: the agent moved to Codex and back by its model alone (codex on PATH, a codex login, HANDLINE_LIVE_CODEX_AUTH)")
    ap.add_argument("--keep", action="store_true", help="keep the test root (home, daemon log, worktree) for a look afterwards")
    args = ap.parse_args()
    if os.environ.get("HANDLINE_LIVE") != "1":
        print("live-e2e: spends real tokens; HANDLINE_LIVE=1 runs it", file=sys.stderr)
        return 2

    end_on_signals()
    account = live_account.pick_live()
    print(f"live-e2e: account {account['account']}: {account['why']}", flush=True)
    root = Path(tempfile.mkdtemp(prefix="live-e2e.")).resolve()
    daemon, r = None, None
    tmux = f"live-e2e-{os.getpid()}"
    try:
        binary = args.daemon
        if not binary:
            binary = str(root / "handlined")
            subprocess.run(["go", "build", "-o", binary, "./cmd/handlined"], cwd=REPO / "go", check=True)
        home, key = scratch(root, account)
        daemon = start_daemon(binary, root, home, account, tmux)
        d = Daemon(home / "daemon.sock", key)
        agent = seed(d, home, account, root / "work")
        s = Stream(home / "daemon.sock", key)
        r = Run(d, s, Answerer(home / "daemon.sock", key, s, agent), agent)
        print(f"live-e2e: {AGENT} ({agent}) on a test daemon {d.hello.get('daemon')}, home {home}", flush=True)
        if args.scenario == "wake":
            closed_wake(r, home, pool_agents(home, agent))
        elif args.scenario == "chatasks":
            chat_asks(r, root)
        elif args.scenario == "chatmode":
            chat_mode(r, home)
        elif args.scenario == "chatlife":
            chat_life(r, home, root, os.environ.get("HANDLINE_LIVE_MOVE_TO", ""))
        elif args.scenario == "toolswitch":
            tool_switch(r, home, account["account"])
        elif args.scenario == "chat":
            r, daemon = chat_turns(r, home, root, binary, account, tmux, daemon, key)
        else:
            terminal_turns(r, tmux, account["config_dir"], root, daemon)
        print(f"live-e2e: {r.answerer.yeses} permission prompt(s) outside the steps answered yes", flush=True)
    except (Refused, OSError, subprocess.CalledProcessError, KeyboardInterrupt) as e:
        print(f"live-e2e: {str(e) or 'interrupted'}", file=sys.stderr)
        return 2
    finally:
        if daemon:
            stop_daemon(daemon)
        tmuxsock.stop(tmux)
        if not args.keep:
            drop_worktrees(root)
        if args.keep:
            print(f"live-e2e: kept {root}", file=sys.stderr)
        else:
            shutil.rmtree(root, ignore_errors=True)
    if args.json:
        print(json.dumps(r.rows, indent=1))
    return 1 if any(row["result"] == "FAIL" for row in r.rows) else 0


if __name__ == "__main__":
    sys.exit(main())
