---
name: handline-hl
description: The hl commands an agent runs in Handline: chat, tasks, progress, proposals to the owner, desk and usage. Use when you need to message someone, report or hand over a task, ask the owner to decide or run a command, or look something up in Handline.
---

# hl

`hl` is Handline's command line; your home's daemon answers it. A command given wrong arguments prints its form and an example.

- `hl inbox [--all] [--wait]` your messages; `hl read <msg>` one whole; `hl chat search "<text>"` older ones.
- `hl say <agent> "<text>"` a message; `hl withdraw <msg>` takes one back.
- `hl team` who you can reach and what each is doing; `hl agent <name|workspace/name>` what one agent (a seat too) does now: state and since when, its tool, background work, task and turn, its device, account limits and waiting tasks; `--log [--since 2h]` what happened to it (sessions, deliveries, waits, failures).
- `hl group new <name> <agent> ...`, `hl group move <agent> <group>|none`, `hl group rename|remove|undo|history` the groups your workspace's agents are put in, with `--say "<why>"` on a change. They only group: rearrange them when the person asks or when a new agent lands, not as your own idea.
- `hl task show|list|board|new|comment|done|handoff|pass|back|edit|discard` tasks. A task you hold ends with `hl task done T<n> "<evidence>"` or `hl task handoff T<n> <agent> "<note>"`; a finish to the land_by agent adds `--summary "<what changes for the owner>" --before "<how it was>" --why "<for a fix the cause found, else when the owner meets it and what it is for>" --now "<how it is now>"`, one line each in their language. Tell the owner about a task you open with `hl task new ... --say "<text>"`, never a say typing its number. Work that serves an owner's comment says so with `--request T<the task they commented on>`; `hl task edit T<n> --request T<m>|none` fixes the request a task took. A story's done lines are `--line "<text>"` on `hl task new` or `hl task edit` (`--line 3="<text>"` changes 3, `--line 3=` drops it); a sub-task names the lines it carries with `--covers 1,3`. It answers each at its finish with `--answer N=test:<name>` (a test its change adds or changes) or `--answer N=picture:<file>` (a file it attaches).
- `hl task comment T<n> add "<text>" --turn human` puts a decision on the owner; `"@human ..."` first is news that moves no turn.
- `hl progress --done N --of M "<what you are doing now>"` reports work in steps on the task.
- `hl propose run "<command>" --cwd <dir> --why "<why>"` for a command you cannot run yourself; other `hl propose` forms change agents, teams, rules, settings and schedules; when your sandbox blocks a host, command or folder your work needs, `hl propose sandbox <host <name>|command <command>|write <folder>|cert> --why "<one line>"` (cert: the macOS certificate check go, gh and terraform need).
- `hl lesson add "<text>" --task T<n>` records a correction.
- `hl use <run|port> -- <command>` takes a shared resource (a port, the simulator, a browser) for one command; `hl detach [--log FILE] -- <command>` starts a background job that outlives your command (a git hook's runner) and stays yours while it runs; what you leave running is stopped once you have no session, so start what the person asked for, or a server whose address you give them to open, with `--asked "<why>"`.
- `hl browser ...` drives your own browser (the handline-browser skill).
- `hl chats list|read <id> [--page N]|search <words>` the person's own Claude Code and Codex chats on the machine that holds them (`--machine <node id>`): a page is what was said and one line per command run or file edited.
- `hl load`, `hl desk list`, `hl version`; `hl device list` the devices, whether each is connected and the agents on it.
