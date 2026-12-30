<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# core methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `hello` | anonymous |  | `client`, `protocol`, `token?`, `key?`, `client_build?`, `cwd?`, `note?` | `{protocol, min_client, daemon, version, exe, schema, role, caller, capabilities, transport, methods}` | `refused`, `bad_request` |  | not cached |
| `whoami` | agent |  | none | `{caller, role, methods}` |  |  | not cached |
| `subscribe` | agent |  | `topics`, `since?`, `resume?`, `agent?` | `{cursor}` | `bad_request`, `refused` | role | not cached |
| `unsubscribe` | agent |  | `topics` | `object` | `bad_request` |  | not cached |
| `daemon.slow` | agent |  | none | `{spells}` |  |  | not cached |
| `daemon.status` | agent |  | none | `DaemonStatus & ReadCursor` |  |  | `status`, fed by status |
| `daemon.pause` | owner | yes | `until?`, `request_id` | `Accepted` | `refused`, `bad_request` |  | authored: pause new work |
| `daemon.resume` | owner | yes | `request_id` | `Accepted` | `refused` |  | authored: resume new work |
| `lease.take` | agent |  | `agent`, `kind`, `hold?` | `{lease, waited_s, port}` | `refused`, `bad_request` | lease_wait, lease_order, lease_ceiling | not cached |
| `lease.call` | agent |  | `agent`, `use`, `command?`, `ended?` | `object` | `refused`, `bad_request` | not_self | not cached |
| `lease.run` | agent |  | `agent`, `on?`, `dir`, `argv` | `{machine, minutes, exit, files, changes, home, here}` | `not_found`, `bad_request`, `refused` | not_self | not cached |
| `lease.release` | agent |  | `agent`, `lease?`, `kind?` | `{released}` | `refused`, `bad_request` |  | not cached |
| `lease.extend` | agent |  | `agent`, `kind?` | `{extended}` | `refused`, `bad_request` |  | not cached |
| `lease.get` | agent |  | none | `{kinds}` |  |  | `leases`, snapshot |
| `run.list` | agent |  | `agent?` | `{runs, presets, share_heavy, heavy_commands}` |  |  | `runs`, snapshot |
| `run.set` | agent | yes | `name`, `scope`, `workspace?`, `cmds`, `at_once?`, `why?`, `request_id` | `Accepted` | `bad_request`, `refused` |  | decided: keep a shared run |
| `run.remove` | agent | yes | `name`, `scope`, `workspace?`, `request_id` | `Accepted` | `not_found`, `bad_request`, `refused` | settled | decided: remove a shared run |
| `load.get` | agent |  | `minutes?`, `agent?` | `{at, every_s, machine, total, agents, handline, other, processes, sampling, series} \| null` | `bad_request` |  | `load`, snapshot |
| `search` | member |  | `query`, `limit?` | `{hits, more}` | `bad_request` |  | `search`, snapshot |
| `operation.get` | member |  | `operation` | `Operation & ReadCursor` | `not_found` |  | `operation` by operation, fed by operations |
| `prefs.get` | member (only member, owner) |  | none | `Prefs & ReadCursor` | `refused` |  | `prefs`, fed by prefs |
| `prefs.set` | member (only member, owner) | yes | `changes`, `request_id` | `Accepted` | `bad_request`, `refused` |  | authored: save view preferences |
| `hook.record` | agent (only agent) | yes | `agent`, `kind`, `at`, `data`, `request_id` | `Accepted & {nudge}` | `refused` | not_self | not from the app |
| `work.committed` | agent (only agent) |  | `folder` | `Accepted` | `refused` |  | not cached |
| `subagent.start` | agent (only agent) | yes | `agent`, `session_id?`, `description?`, `subagent_type?`, `run_in_background?`, `defined?`, `tool_use_id?`, `pictures?`, `request_id` | `{deny}` | `refused`, `bad_request` | not_self | not from the app |
| `connection.addresses` | owner |  | none | `ConnectionAddresses` |  |  | `addresses`, snapshot |
| `settings.get` | owner |  | `agent?` | `Settings` | `bad_request`, `not_found` |  | `settings`, snapshot |
| `settings.list` | agent (only agent, member, owner) |  | `agent?`, `workspace?`, `device?`, `account?`, `person?` | `SettingsList` | `bad_request`, `not_found` |  | `settings_list`, snapshot |
| `setting.set` | agent (only agent, member, owner) | yes | `key`, `agent?`, `workspace?`, `device?`, `account?`, `person?`, `value?`, `reset?`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | founder, app, role, person | authored: save setting |
| `secrets.list` | agent (only agent, member, owner) |  | `agent?`, `workspace?` | `{secrets}` | `bad_request`, `not_found` |  | `secrets_list`, snapshot |
| `secret.set` | owner (only owner) | yes | `name`, `value`, `agent?`, `workspace?`, `runs_only?`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role | decided: save secret |
| `secret.remove` | owner (only owner) | yes | `name`, `agent?`, `workspace?`, `runs_only?`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role | decided: remove secret |
| `secret.mode` | owner (only owner) | yes | `name`, `agent?`, `workspace?`, `runs_only`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role, state | authored: change secret mode |
| `warning.dismiss` | owner | yes | `id`, `request_id` | `Accepted` | `not_found`, `bad_request` |  | authored: dismiss a warning |
| `screen.list` | agent (only agent) |  | `agent` | `{windows}` | `refused`, `bad_request` | not_self | not cached |
| `screen.shot` | agent (only agent) |  | `agent`, `app?`, `window?`, `why`, `ask`, `full?` | `{path, app, title, window}` | `refused`, `bad_request` | not_self | not cached |
| `screen.see` | agent (only agent) |  | `agent`, `app?`, `window?`, `why`, `ask`, `full?` | `{path, app, title, window, scale, tree, elements}` | `refused`, `bad_request` | not_self | not cached |
| `screen.control` | agent (only agent) |  | `agent`, `app?`, `window?`, `why`, `ask`, `action`, `element?`, `x?`, `y?`, `text?`, `key?`, `direction?`, `pages?`, `mouseButton?`, `clickCount?` | `{action, window, element, point, diff, suspected_noop, verification, delivery, path, scale}` | `refused`, `bad_request` | not_self | not cached |
| `screen.history` | member |  | `limit?` | `{captures}` | `bad_request` |  | `screen-history`, snapshot |
| `screen.picture` | member |  | `id` | `{mime, data}` | `not_found`, `refused`, `bad_request` |  | not cached |
| `screen.icon` | member |  | `bundle` | `{mime, data}` | `not_found`, `bad_request` |  | not cached |
| `screen.always` | member |  | none | `{apps}` | `bad_request` |  | `screen-always`, fed by agents |
| `screen.always_remove` | owner | yes | `bundle`, `request_id` | `Accepted & {removed}` | `refused`, `bad_request` | role | authored: remove always-allowed app |
| `land.check` | agent (only agent) |  | `agent`, `tip` | `{ok, why}` | `refused`, `bad_request` | not_self | not cached |

### `hello`

First call on every connection: versions and who the caller is. A client whose protocol is below min_client gets `refused` (gate `protocol`) with hint `Open the Handline app.`. A newer client gets a normal reply and decides itself whether to run. Any other call before hello is bad_request. Role by proof: a matching `key` gives founder; with no key, a peer pid that verifies against a recorded session gives agent; a device token (network listener) gives member; anything else is anonymous and every method but hello is refused until a later hello proves more. On the network listener a hello without a valid `token` is refused, gate `unpaired` (see Framing, network); with one it is member.

### `whoami`

The viewer, the device, the role and the methods allowed.

### `subscribe`

Turn the connection into a stream of `event` notices; replays after `since` first, unless `resume` is latest. topics is a non-empty list of known topics, else -32602 bad_request naming `topics`. Notices start only after this reply is sent. devices is for the founder and may be named with any other topics. It is live only: `since` does not replay it, its events carry cursor 0, a subscribe naming devices alone answers cursor 0, and a client that reconnects reads devices.list again. A subscribe replaces this connection's earlier subscriptions whose topics it all names again, so a client that sends every topic it follows each time gets each event once.

### `unsubscribe`

Stop some topics; a subscription with no topics left ends. Result {}. Naming devices follows the same rule as subscribe: on its own.

### `daemon.slow`

The spells of slow requests the watch recorded while the setting slow_watch was on, the newest 20 (hl daemon slow).

### `daemon.status`

Status bar: alive, versions, terminal host, agent counts, inbox count.

### `daemon.pause`

Pause new work: from now no new turn of an agent starts and the daemon starts none of its own work, until daemon.resume or until. A running turn goes to its end, and a turn a person starts still goes. A pause while paused replaces its until; since stays. The pause is kept across a daemon restart.

### `daemon.resume`

End a pause (daemon.pause): held work starts at the next tick. While no machine is On it also switches one On: the caller's, or the master's own for a phone or a browser. Accepted, and changes nothing, when not paused and a machine is On.

### `lease.take`

hl use asks for a turn at a shared run or a port lease. A free one with no ask ahead in line (per kind, the workspace that held the kind least in the last hour first, then first come first served), or one reserved for the agent's current task, is answered at once. Otherwise an agent with a current task is refused with gate lease_wait: its task waits in line on a gate task and comes back when a lease is reserved for it. A call with no current task is held until one is free, refused after 30 minutes naming who holds them. With the kind's limit 0 (a shared run's at_once; a port) it is granted at once. A port is free when granted, not reserved against other programs: a command that gets 'address in use' asks again. A command needing several kinds asks for them in the order port, then the shared runs by name; one that would wait while its agent holds a hold, or while the calling process runs under a later kind, is refused (lease_order). A task that waits for a kind gives up the leases reserved for it of later kinds. A command's lease (hold false) belongs to the calling process, the hl use the command runs under: it is freed by lease.release, by the agent's session end, or within 5 s once that process and every process last seen under it are gone. A hold is freed by lease.release or the agent's turn or session end; the PreToolUse guard lets the agent's own starters of its kind through while it is held. An ask whose caller hangs up leaves the queue. Leases are stored: after a restart a hold is kept until its holder's turn ends, and a command's lease while the hl use process it was granted to runs. A lease reserved for a task waits 10 minutes (lease_claim) for its agent's hl use, then goes to the next ask; its task is not blocked again until its next hl use asks again; an ask or reservation whose task ends or leaves its agent is dropped and its gate closed. Reserved leases count toward the limit; turn and session ends leave them.

### `lease.call`

The PreToolUse hook tells the daemon a Bash call it lets through whose command names hl use: the tool call's id and its command, before the command starts, so the run it starts on another machine names that call; its PostToolUse tells that the call ended. Kept in memory per agent until a run takes it, its call ends (ended; a call run in the background ends as it starts, so it is kept), or 16 newer ones push it out. A hook the daemon does not answer in time lets the call through untold, and its run names no call.

### `lease.run`

hl use runs its command on another machine of the cluster for a session on the main computer: the session's worktree as it is now (uncommitted and untracked files that git does not ignore as one commit on HEAD) goes to that machine's scratch clone of the repo, which receives what it lacks as an incremental git bundle and checks out exactly that commit, its branches named as the caller's repo names its default branch (local, origin's and origin/HEAD), installing the repo's packages with its own lockfile's frozen install when the lockfile changed since its last run. The command's output comes back as lease.run.output notices ({fd, data base64}) while it runs; once it ends, what it changed, added or removed in files git does not ignore is applied to the worktree, and ignored files stay there. When it cannot run there (the machine is not linked now or goes away mid-run, lacks the command or the installer on its login PATH, the command exits 127, the caller's session is not on the main computer, or dir is outside the session's own worktree) the answer is home, one line saying why, and hl use runs the command here once. An agent runs only as itself (gate not_self). Each run is kept as a lent_run event: the machine, wall minutes, exit and any home. A caller that hangs up stops the run there. The caller's environment is not sent, since it holds the session's keys: a variable the command needs goes in argv (env NAME=value command). The one fact of the caller sent is the email its worktree commits as, which the command sees as HANDLINE_PUSH_IDENTITY. The caller hears lease.run.alive each minute while it runs, and keeps the call open with an empty line every 10 minutes. Each lent_run also names use, the tool call that ran this hl use: the oldest call lease.call told for the agent, not yet ended, whose command holds argv's words in order as whole words, taken so no other run names it.

### `lease.release`

Gives back the caller's lease, or with no lease every one it holds of kind (of every kind when kind is absent); the first ask waiting gets it.

### `lease.extend`

hl use --extend: adds one max_hold period to each of the caller's leases of kind (of every kind when kind is absent). Refused, changing nothing, when a lease of the named kind has no max_hold (with no kind, those are passed over), one was extended twice already, would still be past its max_hold, or has an ask of its kind waiting. A lease's max_hold (a shared run 30 minutes, port none) counts from its grant (time reserved for a task included) and only while its kind has a limit. At 80 % its agent is told; once past it, the lease is taken back as soon as an ask of its kind waits: a command's hl use gets TERM, which it passes on, and the command's processes are killed 10 s later; a hold's agent is told to stop.

### `lease.get`

The leases: per kind and per shared run its limit, who holds each lease (since when, its processes) and who waits, in order.

### `run.list`

The shared runs: each a name, the commands it covers, how many may run at once, its scope (This Mac or a workspace), who set it and why, who holds a turn and who waits. A Bash call with a command a run covers, made outside hl use while the agent holds no turn at it, is refused by the agent's hook, naming the hl use line. With no runs, nothing waits.

### `run.set`

Keeps a shared run, in place of the one of its name in its scope, applied at once with no approval: any agent for This Mac or its own workspace, the founder for any. An agent's change of a run the founder set is refused: set by the founder.

### `run.remove`

Drops a shared run; the turns held now run to their end, and nothing waits for it again. An agent's remove of a run the founder set is refused: set by the founder.

### `load.get`

What every process on this machine uses and whose it is: per agent, then Handline's own and the rest of the machine (CPU, memory, process count, heaviest processes), per process, and the machine's totals; with `minutes`, each agent's per-minute series. Read only; no limit is applied from it.

### `search`

Find tasks, comments and chat messages by text: each hit carries one line around the match and what opens it. A person's read: it finds what the person may open, which is every task, every comment and every message a chat draws (as chat.search with no agent). A task is found by its title, its brief (the body it was opened with) or what its end kept (done evidence, report), and is one hit whichever of them hold the text. A message that is a task's brief is that task's hit and not a message hit; a message no chat draws (taken back, never reached its target, a comment's notice, the daemon's own notices) is not found. An empty query, one over 200 characters, or a limit outside 1 to 50 is bad_request naming the field.

### `operation.get`

A long-running operation's current state.

### `prefs.get`

The person's view preferences: the agent list's pins, filter, layout and folds.

### `prefs.set`

Change the person's view preferences: each key given in changes.nav replaces the stored one, but `later` merges by item. A pin or an order entry naming an agent the daemon does not know, or a name given twice, is bad_request naming the field. Once stored, a prefs.changed event on the prefs topic carries the whole Prefs. agent.retire drops the agent from pins and order (and sends prefs.changed); a rename keeps the agent's key, so its pins and order stay as they are.

### `hook.record`

A hook records an event; the spool replays it with the same request_id. A PostToolUse that started a background command is noted for the agent; a Stop answers with the founder's nudge when one is due.

### `work.committed`

The post-commit hook of an agent's worktree on the main computer: the commit is kept under the local ref of its task's claim. Sent by the hook git runs after each commit in a linked worktree. The daemon points a local ref of the agent's task and claim at the worktree's HEAD in the repository the worktree belongs to, so the commits outlive the worktree, and keeps the sha on the claim. The ref is never pushed. A folder that is not a worktree of one of the workspaces' folders is refused.

### `subagent.start`

The PreToolUse guard asks before an Agent call: refused under the pace usage policy while the agent's account is over its pace for the week, else the start is recorded. A subagent of a defined type (defined) always starts, and so does any under the fast policy or while the account's pace is unknown. A start runs until a SubagentStop of the same session or until that session ends. A hook the daemon does not answer in time lets the call through, unrecorded.

### `connection.addresses`

Every host this machine can be reached on, and whether a door serves it. Read only. Read again on every call: addresses come and go with Wi-Fi. device.pair with one of them as host opens its door.

### `settings.get`

Timings, terminal host, trust folders, hooks installed.

### `settings.list`

Every setting at one scope (the cluster with no scope named, or one agent, workspace or device): the registry the screens, hl and search read. The environment variables in force there follow, group Environment, key env.<NAME>, by name: each session of an agent is given them at launch, the narrowest of the cluster, its workspace and the agent (for a helper, the agent it is a seat of) winning, unless Handline sets that variable itself. Name at most one of agent, workspace and device; two is bad_request.

### `setting.set`

Change one setting at one scope, or reset it to its default there, as settings.list lists it; the change is recorded with who made it. A setting changes only with the founder's consent: an agent's call is not made, it opens a settings proposal for the founder and is answered {accepted: false, proposal, said} (refused, gate proposal, when it changes nothing or the value is bad); the founder's Allow sets it through this call, as the founder. `hl propose settings` asks for the same, and its --comment names the founder's comment on the agent's task that orders it, which applies at once a change of the few settings a comment may approve (proposal.propose comment). The founder changes any. Each value is checked by its setting's one check, which a settings proposal and a bundle's settings step call too; settings.list publishes its kind, choices and bounds, and the refusal says why. A workspace's icon, tint and session_mode are kept on its row (workspaces.list shows them). A machine's on, cpu_limit_pct, cellular_limit, share and share_with are kept on its node row, set only by the person whose machine it is and the agents that work for them, refused with gate person otherwise; on false starts nothing new there while what runs finishes, and a device.changed event is sent. share (Share this Mac: off, team or people; whether the machine takes other people's work) defaults to off; under people, share_with (a list of person keys) names who may use it; its changed_by in settings.list names who set it. cellular_limit (Limit on cellular data, on by default): while the machine's network is cellular data or in Low Data Mode, the board's copy, the commits of tasks and heavy runs wait; off, they use it too. It lifts nothing the relay limits. The cluster's sharing (always, busy or never, default busy) is when the main machine's heavy runs go to a shared machine. A member calls it only for on, cpu_limit_pct, cellular_limit, share and share_with, and their own account_split, refused with gate role otherwise. A person's account_split (`person`: their key; auto or manual, default manual) is how the agents that run on their accounts are placed: auto places each start on the account with room and moves an agent off an account near its wall; manual keeps each on the account it is on, where it waits at its wall for the reset (a person's own move still goes). It is set only by that person, refused with gate person otherwise; an agent's call opens a settings proposal that only that person's Allow answers (another person's or owner's answer is refused), and their Allow records the change as theirs; setting it sends account.changed for each of their accounts, whose placement_ask it ends. update_channel is the team's one release channel, kept on the board and set by an owner; the main computer's Mac app follows it (app.set_channel), and it has no default to go back to. A key no setting has is bad_request with data unknown "setting" (field key), so a client tells an older daemon from a bad value. An agent's model names its tool (agent.options tool_models): a model of another tool moves the agent to that tool in the same write, with its effort kept when the model takes it, else the tool's default effort; the restart that applies it is a fresh start on the new tool. A model of no known tool, or of a tool the agent has no account it may run on (agent.options tools), is refused with the reason. On a helper (a seat of an agent, its temp) a model, an effort or a tool is the helper's own: it takes its agent's three as they are and changes only itself, and its agent is untouched; a helper reused for a new task runs its agent's again. Every other setting of a helper but its look is its agent's.

### `secrets.list`

The founder's secrets by name, never a value: with agent, those its sessions are given (the narrowest of the cluster, its workspace and the agent for each name; a helper's are its agent's), then those its run proposals may name (runs_only); with workspace, the workspace's and the cluster's; with neither, every one kept. A secret is put in only through the app (secret.set): an agent lists the names, and asks the founder for one it lacks.

### `secret.set`

Keep a secret the founder put in: the cluster's with no scope named, a workspace's or an agent's (one set on a helper is its agent's). One of the same name and scope is replaced. Each session launched after it gets it in its environment, unless Handline sets that variable itself; one running gets it at its next start. With runs_only, no session gets it: only the command of a run proposal that names it, once the founder approves. The write keeps no reply for a retry: a retry sets it again.

### `secret.remove`

Delete a secret at its scope (on a helper, its agent's); none there is no error. A session launched after it no longer gets it (or gets a wider scope's of the same name).

### `secret.mode`

Move a kept secret between the agents' sessions and runs only at its scope (on a helper, its agent's), without its value: one write, so the name stays one secret there. Already in that mode alone is no change, and a name kept in both modes keeps the one asked for; none of the name kept there is refused, gate state. A session launched after it gets it as the new mode; a run proposal names it once it is runs only.

### `warning.dismiss`

Dismiss one of the daemon's warnings to the founder (a requests.view alert, a row whose source is machine) for as long as its cause lasts. requests.view leaves it out until its cause ends and begins again, or a login warning grows worse (cannot be used); daemon.status needs_you is unaffected. A warning the founder does not have now is not_found, data.what `warning`.

### `screen.list`

The on-screen windows of the running apps, the front app's first: id, app and bundle id, read from each window's process by Handline Computer Use, and the title only for an app always allowed (a title can be a page's or a mail's), else "". Refused when macOS denies Handline Computer Use its Accessibility or Screen Recording access, saying where to turn it on.

### `screen.shot`

Capture one window to a PNG under the home's shots folder for the agent, by Handline Computer Use, the helper the daemon starts, so macOS asks for screen recording only for it. The app's front window, or the window given. An app not on the always list (screen.always) is asked of a person first, as a prompt with source capture that names the app and why, and the call waits for the answer, up to an hour; a daemon restart in between keeps the prompt for the call that asks again with the same ask. Each call leaves one screen.capture event (agent, task held, app, bundle, title, path, ok, status); an ask that was refused or not answered is status refused, with the reason. A refusal says the person's note when there is one; when macOS denies the capture it says where to turn Handline Computer Use on.

### `screen.see`

Read one window by Handline Computer Use: its picture saved under the home's shots folder, and the tree of its elements, each with the number an act names. An app not on the always list is asked of a person first, as screen.shot does. Leaves a screen.control event with action see.

### `screen.control`

One act in an app's window: click, type, key or scroll, by Handline Computer Use. Control of an app is a grant of its own (an always entry of kind control, or a person's Allow until Stop that ends with the agent's turn); password managers, the system's security apps and the keys that quit, log out, lock or force quit are always refused. An element number from screen.see is used first, a point in picture pixels only as the fallback. Leaves a screen.control event (typed text is never kept, only its length). Answers the act, the window's frame, the tree lines that changed, whether the act is suspected to have done nothing, and a fresh picture.

### `screen.history`

The window captures agents made with hl screen, newest first: who, which task, the app and window, and how it ended. Read from the screen.capture events.

### `screen.picture`

The PNG of one capture, by the id screen.history gave, as base64. Only a file under the home's shots folder; larger than 8 MiB is refused.

### `screen.icon`

An app's icon as this Mac has it, by bundle id, as a 64-point PNG in base64, so a person at another Mac or a phone sees it. An app this Mac does not have is not_found.

### `screen.always`

The apps a person answered Always allow for, newest first: any agent captures their windows with no ask. Kept in the protected store, which no agent can write; only a person's answer to a capture prompt adds one.

### `screen.always_remove`

A person takes an app off the always list: its next capture is asked again. An app not on the list is accepted with removed false, so a retried tap is no error. An agent or member caller is refused, gate role. Emits screen.always_changed on the agents topic when the list changed.

### `land.check`

Whether what the agent would push to the default branch (its commit tip) lands only screen work an OK was given for; the workspace's land_check runs it as hl land check before a push. why is the refusal, or on a pass in a workspace with no land gate, that it has none.

