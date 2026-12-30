# Configuration

All state is under `~/.handline` (or `$HANDLINE_HOME`).

```
~/.handline/
  config.yaml  db.sqlite  locks/
  logs/                       daemon logs
  shared/.claude/             settings, CLAUDE.md, skills, agents, commands, plugins
  shared/mcp.json             optional MCP servers for every launch
  accounts/<folder>/.claude/  one Claude config directory per account; credentials stay here
  accounts/<folder>/status.json
  agents/<key>/               inbox/  memory/  memory-use.json
```

## Workspaces and agents

Workspaces and agents are rows in `db.sqlite`, written when you create them in the app. A workspace
has a default folder and may have more (Add folder in its settings); a folder is one workspace's. Each agent works in one
of them, the default unless it names another, in its own worktree of it (`<name>-<hex>` beside the folder, made at its first
start and never lent, so its conversation resumes there), on its own branch, and reaches the workspace's other folders too: each git one through its own worktree there, made on a branch of the same name, and a plain one as it is. Change an agent's settings in the
app: `vendor`, `model`, `effort`, `chrome`, `mcp_config`, and the
founder-only `mode` (`default`, `auto`, `acceptEdits` or `plan`; bypass is not supported) and sandbox.
Which account an agent is on is recorded by the daemon and changed in the app's agent settings.

An agent is named `workspace.agent` and a workspace's lead by the workspace alone. An agent may ask you, anyone in its own workspace and the lead of another. To add, retire or rename an
agent, or add a workspace with its agents, an agent uses `hl propose`:

```bash
hl propose workspace shop --member sea --member shore=~/code/shop-api --repo ~/code/shop --why "split the storefront work"
```

`--repo` is the workspace's default folder; a member written `name=<folder>` works in that folder, which an approve adds to
the workspace. An agent added with `hl propose add` works in the folder its `--repo` names, the workspace's default when it
names none, and an approve adds that folder to the workspace when it is not one of its folders yet.

`hl propose` files a proposal for you to decide in the app's Requests tab: an approve applies it at
once and tells the agent that asked. `hl propose list` shows proposals and what became of them.

## Role, standing context and team rules

An agent's role and standing context, and its workspace's rules, live in the daemon's
database, one version per change with who wrote it, who OK'd it and when. Nothing edits them on disk: an
agent proposes a whole new text with `hl propose context <agent> --role-file F`, `--base-file F` or
`--rules-file F` (its workspace's rules), and the founder decides it. A running agent gets a new role or standing
context at its next fresh start, and is told changed team rules at once; the chat's Restarted line says
what changed and by whom.

Keep each small, because it is sent with every session:

| Part              | Aim   | What goes in it                                                     |
| ----------------- | ----- | ------------------------------------------------------------------- |
| role              | 1 KB  | What this agent owns and what it does not. Start with one sentence. |
| standing context  | 2 KB  | Facts every session needs: paths, commands, conventions.            |
| workspace rules   | 2 KB  | How the team works together.                                        |

Anything longer belongs in the repo's own docs, where the agent can read it when it
needs it.

## Accounts

The app's AI accounts page shows each account's usage windows, its agents and whether it takes work. There
you wake an account a refused turn stalled (a login there ends the stall too).

An agent's account is a preference. A session goes there unless the account is at its wall, near
it, filling too fast, or stalled: a turn on it ended on an error that says the account itself cannot
be used (a refused login, an org that disallows it, a hold or billing problem). See
[how it works](how-it-works.md) for the rules.

## Agent memory

Each agent's Claude sessions keep their auto-memory in `agents/<key>/memory/` (set per launch with
`autoMemoryDirectory`), not in a folder shared by every agent of the repo. Other agents' memory is
hidden from it unless the founder grants a read. A hook notes each memory file the agent reads or
edits in `agents/<key>/memory-use.json`.

## config.yaml settings

Set these in the app's Settings page, or with `hl settings set <key> <value>`; every key it takes, with its kind, is
`settingKinds` in `go/data/team/roster.go`. A time is in seconds. The ones marked "per
agent" can also be set on one agent's row (the app's agent settings), which then wins over
`config.yaml` for that agent. Each of them:

<!-- settings:begin, generated from go/internal/settingsreg (Defs); do not edit -->

| Key | Default | What it does |
| --- | --- | --- |
| `default_model_claude` (per agent) | sonnet | The model a new claude agent gets when it is made without one: an agent.options model alias or a full model id, passed to the CLI as is. One word, not starting with -. Existing agents keep theirs. |
| `default_effort_claude` (per agent) | medium | The effort a new claude agent gets when it is made without one. Existing agents keep theirs. |
| `default_model_codex` | unset | The model a new codex agent (one hired by proposal; agent.create makes claude agents) gets when it is made without one, passed to codex as is. One word, not starting with -. Default "": codex's own default. Existing agents keep theirs. |
| `default_effort_codex` | medium | The effort a new codex agent gets when it is made without one; codex runs xhigh and max as high. Existing agents keep theirs. |
| `compact_at_task_end` (per agent) | off | Once the context passes the compact line, nothing more is typed into a running turn: what arrives goes to the fresh session. A task in progress closes (done or handed on) before the compact runs; between turns of that task what arrives is typed as usual. Off: the compact waits for the turn to end and holds what arrives for 10 minutes at most. Per agent with `agent`: that agent's own switch, over the global one. |
| `usage_policy` | pace | The cluster's usage policy: whether extra hands (a subagent, a seat that takes a task while its agent is busy) start while an account is over its pace for the week. pace, the default: a subagent starts only while its agent's account is behind or ahead of its pace line, and a seat only while some account it may run on is; else the agent does the work itself. fast: they start until an account's limit. Neither holds an agent's own work, a person's message, or a subagent of a defined type (one with a definition file), and neither decides which account anything runs on. An unknown pace holds nothing. |
| `pace_ahead_pts` | 10 | Under the pace usage policy, how many points of the week an account may run ahead of its pace line and still count as ahead, not over (a person may lose a day of work, and what is spent early is drawn from later). Beyond it the account is over its pace. Fast has no weekly line, so it is not read there. |
| `network_addresses` | unset | Hosts the network listener serves, from connection.addresses, each on the -listen port: a door on each of their addresses, made again within seconds when the setting or the interfaces change (no restart). The web page is served on each. null (the default) serves each host a live pairing code or a paired device names (device.pair opens a door for the host it names), and loopback alone while there is neither; [] serves none. For tests and servers: a person never sets it. A host the machine has no address for now is served when it has one again. A write answers unreachable_devices: the paired devices whose host is no longer served. A host the machine cannot be reached on is refused, gate address. A client connected through a host it drops is cut off before the answer; its retry with the same request_id reads it. |
| `keep_awake` | off | Keep the machine from idle sleep: off; on (held while the daemon runs); working (held while an agent is mid-turn, released when the last one stops). The daemon holds macOS caffeinate -i; closing the lid still sleeps. Applied at the next tick, without a restart. |
| `dev_mode` | off | The daemon restarts itself when its own code changed (hl dev-mode). |
| `slow_watch` | off | Watch for slowness: tells the owner when Handline is slow for several minutes, and records why (hl daemon slow). |
| `read_deadline` | off | Cancel a read of the daemon's board that runs past this long, and log it with its statement: off, the default, or 10s, 30s, 1m, 5m. A read that runs for minutes keeps the board's log from being checkpointed and slows every read. A read already returning rows is ended at its next row. Re-read every 10 seconds, without a restart. |
| `push_sound` | on | Whether a notice plays the system sound; off, every Notice is silent. The shell that raises notices reads this. |
| `projects_folder` | unset | The folder a new workspace's folder, or a clone, is made in when none is given; ~/Handline unless set. Workspaces made before keep their folders. A write takes an absolute folder path; anything else is bad_request naming projects_folder. |
| `recent_asks` | on | Whether the lead's first task may read the first line of each recent ask the person typed to their own Claude Code and Codex (how they already work); asked on the Bring your setup card (setup.scan). On unless set off. |

<!-- settings:end -->

## Notifications

The daemon writes every notification, the same for the desktop and the phone, in English, and only for what only the
founder can act on. Its title is what to do and where; its body is `<agent>: <task title>`. There are five kinds:

| Kind | When | Title |
| --- | --- | --- |
| `allow` | an open proposal, or an agent's permission prompt | `Allow a command · <workspace>`; a proposal by its kind (`Allow a rules change`, `Allow a team change`, ...), a bundle `Allow N changes` |
| `decide` | the founder's turn that is not a Ready, or a prompt that is not a permission | `Decide · <workspace>` |
| `review` | a Ready waiting for the founder's OK | `Review · <workspace>` |
| `done` | a task the founder asked for, or a story, finished; never a sub-task. Silent | `Done · <workspace>` |
| `by_hand` | something the machine needs: an account to log in, low disk | `Do by hand · <machine>`, with the daemon's own line as the body |

A body is one line of plain words, cut near 180 characters, with names written out and no command, path, key, sha or
task number. The daemon sends every kind; each device decides which it shows. A proposal with no task says why it asks. One notification stands per task: a newer one takes the older
one's place, and once the item is answered, closed or deferred the notification is withdrawn. Nothing else notifies: not
a stall, a settled proposal, a sub-task's done, or a finish that lands on its own approval.

A phone gets these while the main computer is signed in at the account server, sealed so that only the phone reads them
([account-server.md](account-server.md), Notices). Each phone has two switches of its own, on until it turns one off:

- What waits for its person: the kinds above. A kind turned off in the settings goes to no phone either. With the switch
  off the icon's number still follows what waits.
- Chat replies: an agent's chat message its person has not read 30 seconds after it came, one for each agent, the newest in place of
  the older, withdrawn once the chat is read. They are not in the icon's number, and the desktop shows none of them.

## Review

A finished task that serves the founder is Ready for their look.

A screen finish that draws nothing may give `--no-screen` with one line explaining why in place of pictures. When the judged files contain no drawing file it takes an automatic approval; otherwise the screen checker must confirm the claim with its own `--no-screen` to approve it automatically. Without a separate checker it is Ready for the founder. Text, colour or motion changes are screen changes, even in plain `.ts` files, and may not use `--no-screen`.

A finish handed to the land_by agent whose change has screen work waits for an OK,
whoever asked for it. The daemon reads the change from the task's newest branch in the repo, against its merge base, and
keeps its patch-id. A fix, which only edits existing non-test files of the screen work in at most 150
lines, goes on with an automatic approval when the finish carries its fresh-eyes record: the before and after pictures as
files (`hl task handoff ... --attach before.png --attach after.png`) and a run of the fresh-eyes subagent by the same agent, after the task
was delivered, over exactly those pictures, which the daemon keeps from the agent's own session hooks.
A fix goes on so only when every folder its change touches is
known to the agent: a folder of a file changed by the commits of a task the agent (or a temp of it) finished that a person approved,
the task being judged left out, the folders of its own approved change counted. A subfolder of a known folder is new, and an automatic
approval never adds to what is known. Anything else is Ready for the founder, a new folder named. Over a change with an OK, only the
screen lines that differ from the OK'd change count: tests, tools, generated files and every other file outside the screens never ask
again. When no screen line differs (a clean rebase among them) the finish goes on as already approved, with no record needed and no new
approval recorded; when the difference is edits of existing screen files within the 150 lines of a fix over the founder's own OK, in
known folders, it goes on with an automatic approval over it, again with no record. A later version is judged over the founder's own OK
again, the automatic approvals over it skipped, so the 150 lines bound every fix since the founder looked; over an automatic approval
with no OK of the founder's under it a fix needs its record;
a new or deleted screen file, a binary or more lines is Ready for the founder. The push check (`hl land check`) passes a push whose
screen lines are as approved, or a fix by the automatic approval recorded for it. A task with the founder's turn open is not handed to the land_by
agent at all.

A finish handed to the land_by agent that comes before the founder (a Ready) may say what changes for the founder, one line each in their language:
`hl task handoff ... --summary "<what changes>" --before "<how it was>" --why "<for a fix the cause found, else when the founder meets it and what it is for>" --now "<how it is now>"`. The Ready keeps it and
leads with it where the daemon words the Ready for the founder. A workspace's kept rule `summary_required` (Summary needed)
refuses such a finish without it; it is off unless set. A handoff that makes no Ready keeps a summary it is given on its record.

In a workspace with several folders, a task's change, the commit its done names and the merge that closes it are looked for in
each git folder of the workspace, the acting agent's own first. A handoff to the land_by agent names its branch, and the land_by
agent lands it from its own worktree in that branch's folder. A done whose commit is in none of them is refused, naming the folders looked in.

The kept rule `land_by` may name several agents, comma-separated: each lands the repository of its own folder. A finish handed to any of
them goes, once its change is read, to the one whose folder is in the change's repository, and a push to a repository's default branch is
refused to every other agent, naming that lander. A repository none of them holds is open to each of them.

A workspace's kept rule `screen_check_by` (Screen checked by), one agent and off unless set, puts a design check before the founder's Ready: a
finish with screen work that would be Ready for the founder (not one that takes an automatic approval) is handed to that agent, with its
files and the change's branch and tip, and no Ready is made while the check is open. The check agent passes it with its own handoff to the
land_by agent (its note, and the finish's summary when it gives none, lead the Ready), or hands the task back to the agent that made it with a
note and pictures; a newer finish asks the check again. A task the check agent finishes itself is not checked.

A workspace's kept rule `fold_required` (Fold redone commits), off unless set, refuses a handoff to the land_by agent, and `hl land check`
refuses a push, when a later commit of a task removes or rewrites lines an earlier commit of the same task added in the same range:
the maker folds them (one commit per separate change) and hands off again, and the land_by agent hands such a task back. A commit is a
task's when the change the daemon recorded at the task's finish holds it.

## Shared settings

Whatever you put in `shared/.claude/` (`settings.json`, `CLAUDE.md`, `skills`, `agents`,
`commands`, `plugins`) is linked into every account's `.claude/`. The daemon links a new item on
its next tick and before a launch. To keep one account different, put a real file at that path in the
account's own directory; the daemon leaves it alone.

`shared/mcp.json` is optional. If it exists, every launch passes it to Claude with
`--mcp-config`. It is not generated from `~/.claude.json`.
