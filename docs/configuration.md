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
has one folder; each of its agents works in its own worktree of it (`<name>-<hex>` beside the folder, made at its first
start and never lent, so its conversation resumes there), on its own branch. Change an agent's settings in the
app: `vendor`, `model`, `effort`, `weight` (`light` or `heavy`), `chrome`, `mcp_config`, and the
founder-only `mode` (`default`, `auto`, `acceptEdits` or `plan`; bypass is not supported) and sandbox.
Which account an agent is on is recorded by the daemon and changed in the app's agent settings.

An agent is named `workspace.agent` and a workspace's lead by the workspace alone. An agent may ask you, anyone in its own workspace and the lead of another. To add, retire or rename an
agent, or add a workspace with its agents, an agent uses `hl propose`:

```bash
hl propose team shop --member sea --member shore --repo ~/code/shop --why "split the storefront work"
```

`hl propose` files a proposal for you to decide in the app's Proposals tab: an approve applies it at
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

The app's Accounts page shows each account's usage windows, its agents and whether it takes work. There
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
`settingKinds` in `go/internal/adminwrites/settings.go`. A time is in seconds. The ones marked "per
agent" can also be set on one agent's row (the app's agent settings), which then wins over
`config.yaml` for that agent. The most used:

| Key | Default | What it does |
| --- | --- | --- |
| `park_timeout_s` | 600 | Per agent. Seconds an agent may sit idle before its session is closed (parked). 0 never closes it. |
| `handoff_note` | on | Whether closing an agent first asks it to write a handoff note. |
| `handoff_prompt` | built in | Per agent. The text of that ask; blank or under 20 characters falls back to the built-in. |
| `ignore_cache_expiry` | off | Per agent. Resume the old session even after the prompt cache has expired, instead of starting fresh. |
| `bg_notice_s` | the park timeout | Per agent. How long an agent with background work may show nothing before it is told to finish or stop it. |
| `bg_grace_s` | 300 | Per agent. After that notice, how long before the work is stopped if the agent shows nothing more. |
| `bg_check_s` | 600 | Per agent. How often an agent with background work is asked which of it to stop. |
| `move_background_wait_s` | 0 | Per agent. How long a usage move waits on the agent's background work before it goes past it, which ends the work; the agent's note says what ran. 0 waits as long as the work runs. |
| `notice_digest_s` | 300 | Per agent. Notices to an agent are held this long after the first, then typed once as a digest; an agent idle since they landed gets them with its next delivery instead, unless one asks it to act. |
| `input_hold_idle_s` | 600 | A person who holds an agent's terminal loses the hold after this long without typing. |
| `blocker_alarm` | off | A queued task other open tasks wait on tells its holder after `blocker_alarm_s` (3600) and its opener after `blocker_alarm_opener_s` (14400), once each. |
| `cost_ask_times` | 0 | Per agent. When a doing task's spend first passes this many times its assignee's usual task cost (the median of the tasks it finished in the last 7 days), its holder is asked once for one line on why (`hl task reason`), shown beside the cost. Nothing is held. 0 asks nothing. |
| `usage_move_before_pct` | 90 | Share of the five-hour window at which an idle agent with work waiting moves to an account with room. 0 moves only at the wall. |
| `account_split` | auto | `manual`: the daemon never places or moves an agent; it waits at its account's wall. |
| `block_screen_capture` | off | On: `hl screen` refuses every agent. Per agent too, on over a global off. |
| `compact_at_task_end` | off | Once the context passes the compact line, nothing more is typed into a running turn (it goes to the fresh session), and a task in progress closes before the compact runs. Per agent too. |
| `compact_now_stops_turn` | off | Compact now stops the turn under way instead of waiting for it to end. Per agent too. |
| `lean_prompt` | off | On: a Claude agent's session leaves out of its fixed prompt the tools and skills no agent uses (Workflow, ListAgents, Claude Code's bundled skills, the claude.ai skills synced to the account); a running session takes it at its next start, a resume included. Per agent too. |
| `no_silence_reminder` | off | On: a Claude agent's CLI does not remind it, after turns with no text, to say what it is doing; a running session takes it at its next start. Per agent too. |
| `screencapture_via_handline` | off | On: an agent's shell `screencapture` is refused and the way through Handline named: `hl screen` for a window, the browser commands for a web page, the simulator commands for a phone app. |
| `pace_target_pct` | 98 | Where an account's weekly pace line ends: the share of the week (50 to 100) it may have spent when its week resets. |
| `pace_burst_pct` | 10 | How many points ahead of that line still counts as on it (0 to 50). The pace line is shown; it holds no start. |
| `host_active_cap`, `load_per_core_pct`, `ram_free_min_pct` | 0 (off) | Machine limits on a new session: agents mid-turn, 1-minute load per core, free memory. |
| `disk_free_min_gb` | 0 | Free disk under which the founder is warned; 0 warns at 10 GB. |
| `review_flow` | off | A finished task that serves the founder is Ready for their look (see Review below). |
| `screen_fix_lines` | 150 | Per agent. How many lines a screen change may change and still be a fix that goes on without the founder (see Review below). 0 sends every screen change to the founder. |
| `landed_deadline_s` | 604800 | How long a gate that waits for a pull request to land (`hl task wait --until landed`) watches when no time box is given, before it times out and its task goes back to its holder. A week, where any other gate's is a day: a review can take days. Not in the Settings page: set it in `config.yaml` or with `hl settings set landed_deadline_s <seconds>`. |
| `agents_memory_max_gb` | 0 (off) | Over this much agent memory the longest-idle sessions close. |
| `worktree_remove_on_sleep` | off | A closed agent's worktree is deleted after its tracked changes are committed on its branch; untracked files keep it. Its next wake makes it again at the same path and resumes. |
| `port_range` | unset | Ports `hl use port` picks from, as `4000-4999` (1024 to 65535), given to the command as `$HL_PORT`; asks wait when all are held. Unset, any free port and none waits. |
| `<kind>_max_hold_min` | 30 for a shared run, 0 otherwise | Minutes a lease of the kind may be held while the kind has a limit. At 80% the holder is told; past it, the lease is taken back once someone asks. `hl use --extend` adds a period. Set in `config.yaml` only. |
| `keep_awake` | off | `on` keeps the Mac awake while the daemon runs, `working` only while an agent is mid-turn. |
| `reap_orphans` | dry | Processes of ours left behind by a dead session: `dry` only logs what it would stop, `on` stops them, `off` does nothing. |
| `dev_mode` | off | Developer switches in the app. |
| `push_allow`, `push_decide`, `push_review`, `push_done`, `push_by_hand` | on | Whether the founder gets a notification of each kind (see Notifications below). |
| `push_sound` | on | Whether a notification plays a sound; off, every one is silent. |

The push keys for sending (`push_apns_*`, `push_fcm_credentials`) hold the credentials for
notifications; they are not in the Settings page.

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
task number. A proposal with no task says why it asks. One notification stands per task: a newer one takes the older
one's place, and once the item is answered, closed or deferred the notification is withdrawn. Nothing else notifies: not
a stall, a settled proposal, a sub-task's done, or a finish that lands on its own approval.

## Review

With `review_flow` on, a finished task that serves the founder is Ready for their look. How often an agent's finished
tasks come to the founder is set per agent and kind of work (`review.<work>`, an agent's setting: `hl settings set review.screen one_in_two --agent <name>`): every (the default), 1 in 2, 1 in 3,
1 in 5, or never. The kind is read from the files a task's commits change: contract (the contract, migrations, a store's
schema), screen (a view, style, image, shader or 3D file, or script in a UI package: one whose `package.json` lists a UI framework such as React, Vue or Electron, or that a UI package lists among its dependencies; never under `docs/`), docs (`docs/`, `*.md`, or only deletions) and daemon (the rest). Contract work
always stays at every. After 10 first-look OKs in a row at a level the founder is offered the next level down; only the
founder lowers a level, and a Send back puts every kind of that task back to every.

Screen work is not judged by levels. A finish handed to the land_by agent whose change has screen work waits for an OK,
whoever asked for it. The daemon reads the change from the task's newest branch in the repo, against its merge base, and
keeps its patch-id. A fix, which only edits existing non-test files of the screen work in at most `screen_fix_lines`
lines, goes on with an automatic approval when the finish carries its fresh-eyes record: the before and after pictures as
files and the fresh-eyes answer verbatim (`hl task handoff ... --attach before.png --attach after.png --fresh-eyes FILE`).
Anything else is Ready for the founder. An OK holds only for the change it was given for: a rebase that leaves the change's own + and - lines as they were,
but for lines main added or removed that a conflict fix brought in or kept its own line over, keeps it (the handoff records an automatic approval for the rebased change, with no record needed), and a
later change is judged as a fix over the change OK'd. A task with the founder's turn open is not handed to the land_by
agent at all.

A finish handed to the land_by agent that comes before the founder (a Ready) may say what changes for the founder, one line each in their language:
`hl task handoff ... --summary "<what changes>" --before "<how it was>" --now "<how it is now>"`. The Ready keeps it and
leads with it where the daemon words the Ready for the founder. A workspace's kept rule `summary_required` (Summary needed)
refuses such a finish without it; it is off unless set.

A workspace's kept rule `fold_required` (Fold redone commits), off unless set, refuses a handoff to the land_by agent, and `hl land check`
refuses a push, when a later commit naming a task removes or rewrites lines an earlier commit naming the same task added in the
same range: the maker folds them (one commit per separate change) and hands off again, and the land_by agent hands such a task back.

## Shared settings

Whatever you put in `shared/.claude/` (`settings.json`, `CLAUDE.md`, `skills`, `agents`,
`commands`, `plugins`) is linked into every account's `.claude/`. The daemon links a new item on
its next tick and before a launch. To keep one account different, put a real file at that path in the
account's own directory; the daemon leaves it alone.

`shared/mcp.json` is optional. If it exists, every launch passes it to Claude with
`--mcp-config`. It is not generated from `~/.claude.json`.
