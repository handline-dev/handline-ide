<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# agents methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `agents.list` | agent |  | `status?` | `{agents} & ReadCursor` | `bad_request` |  | `agents`, fed by agents |
| `agent.get` | agent |  | `agent` | `AgentDetail & ReadCursor` | `not_found` |  | `agent` by agent, fed by agents |
| `agent.log` | agent |  | `agent`, `since?` | `{lines, more}` | `not_found`, `bad_request` |  | not cached |
| `agent.options` | member |  | `agent?` | `AgentOptions` |  |  | `agent-options`, snapshot |
| `agent.places` | member |  | `agent` | `AgentDevicePlaces` | `not_found`, `refused` |  | `agent-places` by agent, fed by agents |
| `agent.device.move` | member (only member, owner) | yes | `agent`, `from`, `to`, `now?`, `request_id` | `{accepted, action}` | `refused`, `not_found`, `bad_request` | role, state, device | decided: move agent device |
| `agent.device.move_now` | member (only member, owner) | yes | `agent`, `request_id` | `{accepted}` | `refused`, `bad_request` | role, state | decided: move agent device now |
| `agent.device.move_cancel` | member (only member, owner) | yes | `agent`, `request_id` | `{accepted}` | `refused`, `bad_request` | role, state | decided: cancel agent device move |
| `agent.move` | member | yes | `agent`, `account`, `model?`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: move |
| `agent.move_cancel` | owner | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: cancel move |
| `agent.move_now` | owner | yes | `agent`, `account?`, `model?`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: move now |
| `agent.switch_now` | owner | yes | `agent`, `account?`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: switch |
| `agent.unstall` | owner | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found` | terminal_lock, state | decided: clear stall |
| `agent.force_start` | owner | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found` | state | decided: force start |
| `agent.retire` | owner | yes | `agent`, `worktree?`, `request_id` | `Accepted` | `refused`, `not_found` | state, dirty, worktree, settled | decided: retire |
| `agent.rename` | owner | yes | `agent`, `to`, `request_id` | `Accepted` | `not_found`, `refused`, `bad_request` | state | decided: rename an agent |
| `agent.create` | member | yes | `name?`, `role?`, `workspace`, `folder?`, `base?`, `model?`, `effort?`, `template?`, `job?`, `account?`, `request_id` | `OperationStarted` | `refused`, `not_found`, `bad_request` | role, state | decided: create |
| `session.start` | agent | yes | `agent`, `account?`, `repo?`, `base?`, `request_id` | `Accepted` | `refused`, `not_found` | terminal_lock, state | decided: start |
| `session.stop` | agent | yes | `agent`, `mode`, `fresh?`, `request_id` | `Accepted` | `refused`, `not_found` | role, terminal_lock, state | decided: stop |
| `session.restart` | agent | yes | `agent`, `fresh?`, `force?`, `request_id` | `Accepted` | `refused`, `not_found` | terminal_lock, state | decided: restart |
| `session.compact` | agent | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found` | state | decided: compact |
| `agent.jobs` | member |  | `agent` | `{jobs, stop_all}` | `not_found` |  | `agent_jobs`, fed by agents |
| `agent.job.stop` | member | yes | `agent`, `job`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, type, state, terminal_lock, input_holder | uncached: stop job |
| `agent.jobs.stop` | member | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, state, screen_blocker, wall, terminal_lock, input_holder | uncached: stop all jobs |
| `agent.server.stop` | member | yes | `agent`, `port`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, state | uncached: stop server |
| `session.interrupt` | member | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found` | role, terminal_lock, input_holder | decided: interrupt |
| `session.launch_prepare` | anonymous |  | `agent`, `cwd`, `extra?`, `force?`, `prompt_file?`, `account?`, `why?`, `by?`, `env?`, `binary?`, `hl_exe?`, `handle?`, `worktree_id?` | `{argv, env, warnings, hold}` | `refused`, `not_found` | role, state | not cached |
| `session.adopt` | agent |  | `pid` | `{pid, agent}` | `refused`, `bad_request` | role, state | not cached |
| `prompt.list` | member |  | `agent` | `{prompts} & ReadCursor` | `not_found`, `refused` |  | `prompts` by agent, fed by for_you |
| `prompt.answer` | member | yes | `agent`, `prompt`, `choice`, `note?`, `request_id` | `Accepted` | `refused`, `not_found` | role, terminal_lock, input_holder, settled | decided: answer |
| `permission.ask` | agent |  | `tool`, `input`, `ask` | `{behavior, message, rule}` | `bad_request`, `refused` |  | not cached |
| `input.take` | member | yes | `agent`, `force?`, `request_id` | `Accepted & {holder}` | `refused`, `not_found` | role, input_holder, unsupported | decided: take control |
| `input.release` | member | yes | `agent`, `request_id` | `Accepted` | `refused`, `not_found` | role, unsupported | decided: release |
| `agent.strip` | member |  | `agent` | `{agent, model, account, ctx_pct, ctx_used, ctx_limit, cache_left_s} & ReadCursor` | `not_found`, `bad_request` |  | `strip` by agent, fed by agents |
| `progress.get` | agent (only agent) |  | none | `{note}` |  |  | not cached |
| `say` | agent | yes | `target`, `body`, `parent?`, `files?`, `request_id` | `Accepted` | `refused`, `bad_request` |  | not from the app |
| `access.list` | owner |  | `agent` | `{rules}` | `refused`, `not_found` | role | `access` by agent, fed by agents |
| `access.rule_remove` | owner | yes | `agent`, `rule`, `request_id` | `Accepted & {removed, applies_from}` | `refused`, `not_found`, `bad_request` | role | authored: remove always-allowed rule |
| `sandbox.always` | member |  | `workspace` | `{entries}` | `not_found`, `bad_request` |  | `sandbox-always` by workspace, fed by agents |
| `sandbox.always_remove` | owner | yes | `workspace`, `kind`, `value`, `request_id` | `Accepted & {removed}` | `refused`, `not_found`, `bad_request` | role | authored: remove always-allowed sandbox entry |
| `agent.context` | member |  | `agent` | `{agent, role, base}` | `not_found` |  | not cached |
| `agent.context.set` | owner | yes | `agent`, `role?`, `base?`, `request_id` | `Accepted` | `not_found`, `bad_request` |  | decided: change an agent's role or standing context |
| `agent.memory` | owner |  | `agent` | `{agent, notes}` | `not_found` |  | not cached |
| `agent.memory.remove` | owner | yes | `agent`, `name`, `request_id` | `Accepted` | `not_found`, `bad_request` |  | authored: remove a memory note |
| `schedules.list` | member |  | `agent?` | `{schedules, unreadable, zone}` | `not_found`, `bad_request` |  | `schedules`, snapshot |
| `schedule.adopt` | owner | yes | `agent`, `suggestion`, `request_id` | `{agent, suggestion}` | `not_found`, `refused` |  | decided: turn on schedule |

### `agents.list`

The rail: the stored view of every agent.

### `agent.get`

One agent: the view plus session and terminal facts.

### `agent.log`

What happened to one agent (`hl agent <name> --log`), oldest first: its sessions starting and ending, the work delivered to it, why it waited and what failed. Each line is built by the daemon from named fields of an event, never an event's payload, a prompt or a comment's text. Lines that say the same thing one after another are one line. Without `since` the last 40 lines; with it the lines of that many seconds, at most 500. Who may read whom is agent.get's rule.

### `agent.options`

What the new-agent form and a model menu offer. tool_models is each tool's models, as each tool's own CLI lists them in the config dir of an account of it (Claude Code's model catalog, Codex's models_cache.json, its hidden models left out); Claude Code with no account holding its list is its model families. With `agent`, tools is the tools that agent may move to: each with an account it may run on (logged in, added by its owner, allowed by its workspace, not paused), its own first. A menu offers another tool's models only when the tool is in tools; picking one is setting.set model, which moves the agent to that tool.

### `agent.places`

The caller's and shared devices for an agent, its current and picked device, and the device Automatic would select. A device that cannot start the agent remains listed with a short reason.

### `agent.device.move`

The person an agent works for picks a device for it, or returns it to Automatic. A pick waits for the current turn, carries the conversation and, when it holds a task, uses that task's move as one task_move action. Otherwise it uses an agent_device_move action. The pick remains for later work unless a task names its own device. to equal to the current device records the pick and moves nothing. automatic clears the pick, and the choice on the task it holds, and moves nothing while the current device is online. While that device is offline or gone it moves only work that is there, to the first device that can take it: a task that has begun, or edits that may stay (agent.places edits_may_stay). With neither it moves nothing, even when no device can take it, and the next start is placed by the start order. A resend with the same request_id returns the same action; a retry after failure uses a new request_id, and action.dismiss hides the ended action.

### `agent.device.move_now`

Tell the device move of an agent that is waiting for a turn to stop that turn and continue with its handoff. It finds the agent's move whether it is a task move or an agent device move. A move already past waiting is refused. Concurrent Move now and Cancel requests settle in the order they are recorded; only one can win. Only the person who began the move, or an owner, may say either. action.cancel cancels a move too, while it waits. An agent has one device move at a time, of either kind: another is refused (state) with 'The agent is moving already.' The account move methods agent.move_now and agent.move_cancel are separate.

### `agent.device.move_cancel`

Cancel the device move of an agent while it waits for the turn. It finds the agent's move whether it is a task move or an agent device move. Once stopping starts it is refused. Concurrent Move now and Cancel requests settle in the order they are recorded; only one can win. Only the person who began the move, or an owner, may say either. action.cancel cancels a move too, while it waits. An agent has one device move at a time, of either kind: another is refused (state) with 'The agent is moving already.'

### `agent.move`

Move an agent to another account. An idle or closed agent moves now (a closed one on its next wake). One mid-turn keeps the move (AgentView.pending_move, phase scheduled) and moves when the turn ends; a second call replaces the account. A move to another tool's account names the model it runs there (`model`); the model is written only when the move runs, so a kept move cancelled or failed writes none. A pin, another tool's account with no model named, a model that account's tool does not run, an account that is not logged in or has no room, or one that cannot run the model it will run (AgentView.model_refused_on: its plan cannot run it without usage credits) refuse at the call, and the room test is made again when the turn ends: a move that cannot run then clears itself and leaves a move_failed line in the agent's chat. Refused while another switch of the agent is under way, with its phase named.

### `agent.move_cancel`

Drop the move an agent keeps for its turn's end (pending_move phase scheduled). Refused when it keeps none, and once agent.move_now has stopped its turn (phase stopping). With no move kept, drop the settings switch that waits (setting_switch step waiting) and put the earlier settings back; past that step it is refused as too late.

### `agent.move_now`

Move an agent now: to `account`, or without it to the account its kept move names. The turn under way is stopped as session.interrupt stops it, the agent is asked for its handoff note, and the move runs once the note is in (or after the daemon's own note wait, on its own record; account_moved says which). A closed agent's next wake starts on the account. An account move waiting on the agent's background work goes at once, with no note asked: its close ends the work, and the result says whether it moved. With no `account` or `model` and no move kept, it is the settings switch that goes now (setting_switch): the turn under way is stopped the same way, the note is written and the new session starts; a change owed to the next start switches now too.

### `agent.switch_now`

Start an agent waiting at its usage limit on the account a person chose, or the one with the most room, now: a switch from its limit_wait. Only the room test is skipped: an account at a limit, one with no free slot and a pin still refuse.

### `agent.unstall`

Clear a STALLED agent: it goes to queued with its failure counters reset, as hl unstall does. When a start is then owed, the call answers once it has begun, or is refused (gate state) with why it failed or is held back, the stall still cleared; other calls on the connection are answered meanwhile. Refused (gate state) when the agent is not stalled.

### `agent.force_start`

Let work that its busy machine or an account's pace holds for an agent (status reason load or pace) go past them once, and an event of the agent records it (load_limit_passed, or pace_passed). The call answers once the start has begun at the next tick (a launch or a wake), or is refused with why it failed; other calls on the connection are answered meanwhile. Past 10 minutes what let it past is taken back, nothing is started and the call is refused (gate state). Refused (gate state) when neither holds anything of the agent's.

### `agent.retire`

Retire an agent, as an approved retire does: its row and its scheduling row are deleted, its folder (memory, settings) moves to agents/archive/<date>-<workspace>-<name>, and its build caches are removed. Its past messages, requests and events stay. Its git worktrees go first, and an agent whose worktree cannot go is not retired, so no worktree is left with nobody's name on it: one that is merged into main, clean and no other agent's is removed with its branch (`git branch -d`); one that holds work (commits not on main, files not committed) goes as `worktree` says. Without `worktree`, such a worktree refuses the call (gate `dirty`, with `worktrees` [{path, files_changed, commits_ahead}] in the error data) and nothing is retired: the app asks the founder and calls again with the answer. `keep` keeps the worktree, and so the agent: refused, gate `worktree`. A locked worktree always refuses it the same way, and one on no branch or on main does unless `worktree` is `force`. When git then fails to remove one, nothing is retired either (gate `state`, with git's reason); a worktree removed before the one that failed stays removed. The plain-words reason names the worktree and why. One another agent also works in, the repository's own checkout and one that is gone already are left as they are. An approved retire proposal takes the founder's answer per step from proposal.decide's `worktrees`; with none, a worktree that holds work is saved, as it is for a running agent's retire that finds one at its turn's end. Work goes with the worktree only when the founder answers force. `said` says what was done. Founder only. The call answers only once the retire has run, with its outcome: `said` for what was done, or the refusal. For an agent with a session running it waits for the turn running now to end (a session at its prompt is closed at once; a turn is never cut), up to 10 minutes; still running then, it is refused (gate state) and nothing is deleted. Other calls on the connection are answered meanwhile. A workspace's lead goes like any agent: when others are still in its workspace, the oldest of them that is not a seat (the workspace's next_lead) leads it from then on, in the same step; the workspace goes only with its last agent. The agent's own seats (temps lent from it) go with it; while one is at work on a task the retire is refused (gate state). An agent the daemon does not have is not_found. Its turns on open tasks come off: the top one is sent back to the agent below it with the note `retired` (not counted as bounced), and one lower down just goes.

### `agent.rename`

Rename an agent, as an approved rename does: its key, folder, rows and history stay; only the name it goes by changes. Founder only. The call answers only once the rename has run, with `said`, or the refusal. For an agent with a session running it is applied now, as proposal.apply_now does: the turn running now is interrupted, the session closes, the rename runs and the agent starts under its new name at the next tick; the call waits for that up to 10 minutes, and is refused (gate state) if it has not happened by then, and nothing is renamed. `to` is one word, the name within its workspace; a lead is renamed like any agent, and its workspace keeps its name. Its own name answers at once and touches no session. Refused (gate state), before any session is touched, for a word that is not a free name (the same rules as a new agent's), or a seat lent from another agent (a temp: renaming it would rename nothing of its own). An agent the daemon does not have is not_found.

### `agent.create`

Register a new agent in a workspace, give it a worktree on a branch of one of its folders (or the plain folder itself), and start it there, as hl spawn does. The call answers only once the operation ended: done, with the operation id and the start's words in said, or refused (gate state) with the reason, the operation id and whether the agent was registered. The operations topic sends operation.progress along the way, and other calls on the connection are answered meanwhile. A create still running after 10 minutes cannot be undone half way: the call is refused naming the step it reached and the operation id, and the operation goes on to done or failed. Founder only. Parameters are checked before anything is looked up, in this order: request_id, name, role, effort, account, workspace; then the workspace is looked up, the folder, and whether the name is used. The agent is kept for the person who calls (agents.owner) and runs only on accounts they added; a member hires only into a workspace on a machine of their own, once they added an account of their own (gate role, state). The operation has kind agent.create and its agent is the new name from the first event. steps_total may be null while it is unknown; a client shows step as the daemon sent it and invents none. When it is done, result is {agent, registered: true}. When it failed, result is {agent, registered}: registered says whether the agent was added to the team before the failure, so a failed operation can leave a registered agent that is not started; nothing is cleaned up. A name already used by an agent is refused (gate state) and no operation starts. base omitted means the daemon's default branch name, which is main today; a client that knows the repo's default_branch sends it.

### `session.start`

Launch a session for the agent, optionally on a named account: in its terminal, or for a structured agent as a structured session with no terminal. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts.

### `session.stop`

exit asks Claude to quit; close ends the session and keeps the terminal; kill ends the process. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. An agent may call it for mode exit and close; mode kill is refused to the agent role (`refused`, gate `role`) before the agent is looked up, because it ends another session mid-turn with no handoff record. Kill is for a person. For a structured agent exit and close are the same: the daemon ends the CLI's input and waits for it to exit, and kill ends its process group. Close mid-turn is refused (gate state): interrupt first.

### `session.restart`

Restart a session. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts.

### `session.compact`

Hand the session off and start a fresh one, as a full context does. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. The handoff a full context runs (the agent's note, the record, a fresh session), once the turn under way has ended; the call answers at once and AgentView.handoff shows the rest. A closed agent restarts fresh from its record, as session.restart with fresh does; one mid-handoff is refused (gate state).

### `agent.jobs`

The work behind the agent's prompt that its view lists, with a shell's last output lines. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. Read on demand (it reads each shell's output file and the session's transcript): the same work AgentView.background lists, during a turn too, less a shell whose output nothing writes any more (stopped, or ended since). A job that runs a server has server set; the server's row shows it.

### `agent.job.stop`

Stop one piece of the agent's background work, during a turn too. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. Ends one job agent.jobs lists. A shell: SIGTERM to its process group (the group of its own, under the agent's CLI, whose processes write its output file, fd 1 or 2). A monitor, whose output no file holds: SIGTERM to the one group of its own under the CLI whose process has the monitor's command in its command line. Never the CLI's group, one shared with what is above it, or the daemon's. A subagent of a Chat session: asked on its stream by its id. Refused, gate state, for a shell whose output file is not recorded, a monitor whose command is not in the transcript or whose process is not found (it may have ended) or is not the only one, a subagent with no id, a subagent of a terminal session (no key stops one; agent.jobs.stop stops all), and when its terminal's processes cannot be read on this machine. terminal_lock and input_holder as session.interrupt.

### `agent.jobs.stop`

Stop all of the agent's background work. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. Presses Ctrl+X Ctrl+K twice in the agent's terminal: Claude Code stops its background work on the second, its confirm. A Chat agent is asked on its stream to stop each piece of work its session lists, and nothing is typed. Refused, gate state, while nothing runs (unclaimed, Ctrl+K would cut the person's draft) or the pane is a plain shell; gate screen_blocker with a dialog open; gate wall at the usage wall; terminal_lock and input_holder as session.interrupt.

### `agent.server.stop`

Stop a server of the agent's: the process listening on a port that AgentView.servers lists, on the machine the agent's session is on. On another person's agent it acts on the caller's own seat of it. Sends SIGTERM to the process (or processes) the machine's last read of its sockets lists as the agent's server on that port, if it is still the very process that listened (same pid and start), and to its whole process group when it leads one, so its workers go with it. Never another program's on the port, and never the agent's session. not_found when the agent lists no server on the port (it may have ended), and when its machine is offline gate state. The agent's view drops the server once the machine reads its sockets again: at once on this machine, within a heartbeat on another.

### `session.interrupt`

Stop the turn in progress (Esc for a terminal agent; a control request to the CLI for a structured one). On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. For a structured agent no terminal lock or input hold applies, and it is refused (gate state) when no turn is running, so a stale button learns why.

### `session.launch_prepare`

Build and record the launch `hl launch` becomes; the caller locks its worktree and execs the answer. For the process that runs hl launch, before it is any agent's session: no agent identity is needed, but only the local socket serves it (gate role elsewhere), the agent must be one the daemon knows (not_found otherwise), and the pid recorded for the session's proof is the peer's own, never the request's. A caller without the founder key is served only in the terminal the daemon opened for that agent: handle names a pane the daemon stamped for exactly that agent, and the peer process is that pane's process or descends from it (gate role otherwise). A launch that must not go ahead (no room, an account not logged in, at its usage limit, a pane opened for another agent, nothing to resume) is refused with gate state and the reason in words for the person at the terminal. On success the daemon has recorded how the session starts (its start row, the terminal, the account, the launch fingerprint) and taken the handoff, so the caller must exec. Refused (gate role) from inside an agent's session: the env it answers carries the named agent's secrets.

### `session.adopt`

Make a job the caller started detached (hl detach) one of the caller's agent's jobs, so it and what it starts prove to be that agent while it runs. Only on the local socket, and only for an agent's own process (gate role otherwise: a person's job needs nothing kept, and nothing is kept for anyone the daemon cannot name). The pid must be a running child of the calling process (gate state otherwise). The daemon keeps the pid and its start time in the protected store apart from the agent's sessions, so nothing reads a job as the agent running; the record stops matching when the process exits (a reused pid has another start time) and is dropped when the agent is retired.

### `prompt.list`

The open permission prompts and dialogs. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts.

### `prompt.answer`

Answer the prompt the caller saw; if it changed nothing is sent. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. No terminal lock or input hold applies. A permission prompt whose source is hook or stream takes one of its option keys, allow or deny (yes, no or esc is bad_request, field choice), and is answered through the call that is waiting on it: permission.ask for hook, the Chat session's stream for stream, where a deny's note is the message the model reads. A question whose source is stream takes an option key, an array of keys when multi, {text} for the person's own words, or esc to cancel it; the session gets the picked label (labels joined by ", "), or the text, as the answer to that question. A stream prompt waits for a person with no time limit; it goes when the session ends, when the CLI takes the ask back, or when the session asks again or ends its turn (it asks one at a time, so an older ask is stale). A permission prompt that also offers always, from either source, takes always too. A person is offered it only as an owner, and only an owner may take it (gate role). For a rule (the option carries `rule`): allowed, the running session applies the rule from now, and it is kept as the agent's always-allowed rule (access.list), which each fresh session of the agent and of its temps starts with; access.changed is emitted. The answer reaches the prompt its id names and no other. A prompt already answered or gone is refused, gate settled, data.prompt {id, answer_label, answer_by} saying how it ended (answer_by null when no person answered); nothing is sent and the row is not written. A prompt still open that no call waits on yet (the daemon just restarted) is waited for up to 10 s while the call asks again; if none does, it ends Withdrawn and the answer is refused as settled. An id never raised is not_found. A delivery that fails writes nothing on the row. A capture prompt (source capture) takes allow, deny, or always where offered (an owner only, as above): always keeps the app's bundle id on the always list for every agent (screen.always) and emits screen.always_changed. A deny's note reaches the agent with its refusal. A person's chat.send to the agent answers its open question as {text} would, the row's answer_by being that person (see chat.send).

### `permission.ask`

An agent's session asks the founder whether it may run a tool call, and waits for the answer. Called by `hl hook PermissionRequest`. For a Chat agent it answers null at once and raises nothing: its session asks on its stream at the same moment, and that ask is its one prompt (Prompt source stream). Otherwise it raises a Prompt of kind permission, source hook, with options allow and deny (and always between them, for a Read, Grep or Glob of another agent's memory or a transcript, or, labeled "Always allow <agent> <rule>" with allow labeled "Allow once", for a Bash command this agent was asked in the same exact text before: the rule is Bash(<that command>). Only a plain command is offered: none with a shell character (* \ ( ) $ ` ' " ~ ; & | < > { } [ ] ! # or a tab or newline), with words not single-spaced, over 300 characters, or naming tmux, send-keys, osascript, security, a credential, keychain, token, secret, password, .ssh, handline, push, sqlite3, the handline home or the protected store. The rule pressed is the one the daemon worked out from the call's own input, never one read back from the prompt row), and holds the call until prompt.answer answers it, the caller hangs up, or an hour passes. One such prompt per agent is open at a time; a second call waits for the first to close. Nothing is typed into the agent's terminal. Refused for a caller that is not an agent's session.

### `input.take`

Become the one who types at this terminal. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. A daemon that runs structured agents need not serve this method (the Go daemon does not: it is absent from hello, so a client never calls it for one). One that serves it refuses an agent run as a structured session, gate unsupported: it has no terminal to type at, so a client sends chat.send and watches the transcript.

### `input.release`

Hand the terminal back to the daemon. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. A daemon that runs structured agents need not serve this method (the Go daemon does not: it is absent from hello, so a client never calls it for one). One that serves it refuses an agent run as a structured session, gate unsupported: it has no terminal to type at, so a client sends chat.send and watches the transcript.

### `agent.strip`

The line under an agent's chat header: model, account, context and prompt-cache life. Context figures come from the usage snapshot of the agent's own session, so they are null for an agent with no account or no snapshot.

### `progress.get`

The caller's progress note: the one on its request in progress, else on the task it holds, else on the agent (what hl progress shows with no note).

### `say`

A message typed at once; needs no answer, starts no work, and carries no task: what is written on a task is a comment (task.comment.add). An agent's say that names a task (T<n>) that does not exist is refused, the refusal giving the newest task number.

### `access.list`

The tool rules the founder always allows an agent, newest first. See x-access. Only the founder's always-allowed rules: the roots every session reads are not listed. A temp's sessions start with the rules of the agent it was hired from. An unknown agent is not_found, what agent; an agent or member caller is refused, gate role.

### `access.rule_remove`

The founder takes back a tool rule they always allow an agent. See x-access. A rule never kept is accepted with removed false, so a retried tap is no error. An empty rule is bad_request, field rule; an unknown agent is not_found, what agent. An agent or member caller is refused, gate role. Emits access.changed.

### `sandbox.always`

What a person answered Always allow for in a sandbox ask (hl propose sandbox), newest first: every agent of the workspace may do it, as its sessions start. Kept in the protected store, which no agent can write. An unknown workspace is not_found, what workspace. A session that started with an entry keeps it until the agent's next fresh session after the entry is removed.

### `sandbox.always_remove`

A person takes an entry off a workspace's always list: the next sandbox ask for it is asked again. An entry not on the list is accepted with removed false, so a retried tap is no error. An unknown workspace is not_found, what workspace. An agent or member caller is refused, gate role. Emits sandbox.always_changed on the agents topic when the list changed.

### `agent.context`

An agent's role and standing context as its launch carries them: the version of each in force, with who wrote it and when. A temp's are the agent's it was hired from. Not found (`not_found`, data.what `agent`): no such agent.

### `agent.context.set`

The founder replaces an agent's role, standing context or both, as a new version written by them. It applies when the agent next starts fresh: a running session is never restarted for it. Bad request (`bad_request`): neither role nor base, an empty text, or a control character other than tab and newline. A text the same as the version in force writes nothing and says so. A temp has no texts of its own: this replaces those of the agent it was hired from, and said names that agent. No such agent is not_found, data.what `agent`.

### `agent.memory`

An agent's memory notes: one per Markdown file in its memory folder, in the order its MEMORY.md index lists them, then the rest by file name. A temp's are the agent's it was hired from. Not found (`not_found`, data.what `agent`): no such agent.

### `agent.memory.remove`

The founder removes one of an agent's memory notes: its file, and its line in MEMORY.md; nothing else changes. Not found (`not_found`, data.what `memory`): no note of that name; data.what `agent`: no such agent. Bad request (`bad_request`, field name): a name two notes share. The file goes first, then its MEMORY.md line, which is rewritten whole and renamed into place; a line linking outside the folder is never taken.

### `schedules.list`

The recurring messages the daemon types at agents on a cron schedule: each with its agent, its cron in words, when it is sent next and the messages it was last sent as. With agent, that agent's only. Read-only: a schedule is added, changed or removed only by a schedule proposal the founder approves (proposal.propose), or added by the founder's schedule.adopt of a suggestion its agent's team template makes. Not found (`not_found`, data.what `agent`): `agent` names no agent. No topic carries a schedule's change or its message being sent: a client reads again while it shows the list.

### `schedule.adopt`

Turn on one schedule that the agent's team template suggests for its job (AgentView.template.suggestions): it is added to the agent's schedules as it is written there. The founder's click is the approval, so it is no proposal. An agent that already has the schedule is answered the same and left as it is.

