<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# Handline daemon protocol (protocol 1)

OpenRPC-shaped. Source of contract/protocol.md and contract/protocol.ts: regenerate with `python3 contract/generate.py`. Extensions are x-* keys.

## Framing

- **Transport:** Unix socket (0600, owned by the local user; the role is proven by hello, not by the socket), one JSON-RPC 2.0 object per line; WebSocket (network listener, off by default), one object per text frame.
- **Reach:** The daemon is reached from this machine, the LAN or Tailscale only: the network listener binds the address the config names (default loopback; a LAN or Tailscale address is opt-in), always speaks an encrypted WebSocket whose certificate fingerprint is in the pairing QR, and has no relay or public endpoint.
- **Lines:** UTF-8 JSON, terminated by \n, at most 1 MiB. No batches (bad_request). A connection may carry many calls; a one-shot call works.
- **Ids:** Request id is the client's integer or string; replies may arrive in any order. Notifications (no id) flow from the daemon after subscribe or terminal.attach, interleaved with replies.
- **Concurrency:** Calls on one connection are served concurrently: a call that waits (inbox.list or request.read with wait_s, up to 600 s) does not hold up the calls after it, and replies come in the order they finish, matched by id. Calls on one connection that touch the same thing are not ordered by the connection: a client that needs the order waits for the first reply. Stream notifications are never held behind a waiting call.
- **Network:** The network listener is the only way in for a phone, a browser or another machine, and only a paired device may use it. A connection on it is unpaired until its hello carries a valid device `token`. An unpaired connection may call device.redeem and nothing else: every other call, hello and an unknown method name included, is refused before any handler runs with the one reply `{code: -32002, message: "refused", data: {code: "refused", gate: "unpaired", reason: "not paired"}}`, with no method list, state, version or hint. During the 30 days after another person removed the device or its person, a hello presenting the removed device token also receives removed=true, by (the remover’s display name at removal) and at (Unix seconds) in data. Pairing the machine again drops these details. A daemon that cannot read its devices does not give this refusal, which a client takes as final: it closes the connection, with no reply or after an internal error to the hello, and the client dials again. The Unix socket is not the network: its roles are proven as below. Conformance: the network transport is the WebSocket over TLS the listener speaks, and a client pins the certificate fingerprint from the pairing uri; fixtures with `as: unpaired` or `as: member` over the network are run against it with `--as unpaired=...` and `--as member=...` sockets that are already past TLS and the pinned check (a socket the harness is given, or a connector function); contract/README.md says what that does and does not show.
- **Params:** By name only.
- **Request id:** Every write takes request_id. The daemon keeps each successful reply for 24 hours; a retry with the same id and the same params returns it with replayed:true and repeats nothing. The same id with other params is bad_request. Refusals and errors are not stored: a retry is judged again. Exceptions: chat.send to a structured agent returns the receipt as it is now (see x-delivery); doc.push, account.remove, account.login_code, team.seal, attachment.remove, device.pair and device.redeem keep no reply, so a retry is judged again; account.login keeps its reply without device_code.

## Handshake and versions

The first call is hello. Compatibility: adding a method or field never changes protocol. A method or field read only by clients built from the daemon's own checkout (the desktop app, hl) changes together with them in one commit and keeps protocol; a runner on another build takes no work until it moves to the master's build. Removing or changing one a separately shipped client reads (the phone app) changes protocol, and the daemon then serves old and new side by side for one release. Clients ignore unknown fields and unknown enum-like strings (state words, kinds, event types). A client that does not know the daemon's protocol refuses to run and says what fixes it: Open the Handline app.

## Roles

Order: anonymous < agent < member < owner. x-role on a method is the lowest role that may call it. Roles are proven, not assumed. owner: the connection said hello with the founder key and it matches (a Unix-socket peer being the same user proves nothing, because agents run as that user). agent: the peer pid verifies against a recorded session. member: a paired device of a person with role member (person.invite, person.join, person.set_role). A paired device acts with its person's role, so the owner's local callers and devices are owner. Anything else is anonymous: on the Unix socket it may call only hello and device.redeem; on the network listener it is unpaired and may call only device.redeem, and person.join through the relay (see Framing, network). A call below its role is refused, gate `role`. terminal.input acts at a shell prompt as it does anywhere in the pane: only a paired device can connect to the network listener and an unpaired caller gets no data, so a shell is within what a paired device may reach. x-asks on a write is the label (a template over its params; `[...]` is kept only when its params are given) of a call an agent may make though its role is below the method's: the daemon checks the params as it would for the owner, keeps the call as a proposal of kind call for the owner and answers `{accepted: false, proposal, said}`; the owner's Approve makes the call as the owner and the agent is told how it went. An agent may add `why` (text, at most 500 characters, no param of the method) to such a call: it is kept as the card's reason. A retry of the same call while its proposal is open names that one.

## Errors

Every error is a JSON-RPC error whose `data.code` is the stable string. A refusal carries the reason; fail-closed is `refused`, never a silent default.

| Code | RPC code | data |
|---|---|---|
| `not_found` | -32001 | Names what was not found. |
| `refused` | -32002 | RefusalData |
| `daemon_busy` | -32004 | {code, retry_after_ms} |
| `bad_request` | -32600 | {code, field?, method?, unknown?}; also JSON-RPC parse errors (-32700), invalid params (-32602) and an unknown method (-32601, data.method). |
| `internal` | -32603 | {code} |
| `daemon_down` | none (client side) | {code, log_path}; raised by the client library, never sent on the wire. |

## Gates

| Gate | Refuses when |
|---|---|
| `role` | Caller's role is agent: a person-at-the-terminal method. Or the method's x-callers does not list the caller's role. |
| `terminal_lock` | The agent's terminal lock, the one the tick holds. |
| `input_holder` | Someone else holds the input. A daemon holder is a short hold, not a refusal. terminal.resize: under 80 by 24, whoever asks; with no holder, from a caller that has not attached the terminal. |
| `wall` | The usage limit (wall_reason): typing would only spend quota. |
| `screen_blocker` | A dialog is open, so the keys sent would answer it. Use prompt.answer. |
| `state` | The thing the call acts on is not in a state that allows it, for example interrupt when no turn runs. |
| `unsupported` | The host or the format cannot do it: a resize on a host that cannot, bytes on a terminal whose host serves only text. The typing and terminal methods for an agent it runs as a structured session. |
| `not_self` | The agent named is not the caller's own session. |
| `owner` | A person acted in or watched the session of another person's seat (the seat that serves that person on another person's agent): its terminal, its transcript in a located message, or a copy of the board on a runner. A person works with another person's agent through a seat of their own; anyone else reaches it by a task or a comment. node.copy.pull: the runner is another person's machine; only the owner's machines keep a copy of the board, and with `store` a machine keeps a copy of a person's store only if it is shared or that person's own. chats.list, chats.read, chats.search, chats.continue: the chats are kept on another person's machine, and the caller is no owner. |
| `attempt_limit` | Too many wrong pairing codes: five wrong tries kill a code, and five wrong codes in ten minutes from one address refuse device.redeem from it for fifteen minutes. |
| `unpaired` | A network connection with no valid device token called anything but device.redeem or person.join. The reply has message "refused" and reason "not paired", with no method list, version or hint. A revoked token’s connections are closed. A hello presenting the exact token for a recent removal by another person receives removed, by and at in data while the removal record is kept. |
| `device` | device.push_token: the connection is no paired device (the local socket, an agent), so it has no row to keep a push token on. |
| `pairing_code` | device.redeem: the code is wrong, expired or already used. The reply does not say which. |
| `proposal_changed` | proposal.decide: the proposal changed after the caller read it (its `subject` is no longer the one handed in). Checked after the settled check. Nothing was done; the refusal's `proposal` is the proposal as it is now, to be read and decided again. |
| `settled` | A write whose end already holds, or that a later write made moot, so there is nothing to do and the call is no failure: proposal.decide, proposal.withdraw and proposal.apply_now of a proposal already decided, applied or taken back; prompt.answer of a prompt already answered or gone; device.ask_decide of an approval already decided, ended or expired; action.cancel of an action that ended; device.revoke, person.remove, workspace.delete and account.remove of what is not there (settled removed, the end asked for); action.cancel of a login that ended and account.login_code of one that ended. Nothing was done. data.settled is {outcome, same, by, device, at}: outcome is the end as it holds now (approved, rejected, withdrawn, removed, ended, expired, allowed, denied...), same is true when it is the end this call asked for, by, device and at say who settled it, on which device and when, null where the daemon does not know. The reason is the whole sentence to show as it is ("Already approved on iPhone by Alex"). A proposal's refusal also carries `proposal` and a prompt's `prompt`, as they are now. |
| `confirm` | chat.cancel: the message was delivered, so cancelling needs confirm true. data.plan says what it would do. |
| `limit` | attachment.put: the file or the unsent total is over its limit, or too many uploads are open (x-attachments). |
| `listing` | inbox.queue: the caller may not list that agent's messages. Only the agent itself and the founder may. |
| `duplicate_title` | task.new: an open task under the same parent, or the parent itself, has nearly the title (same first word, 80% of the shorter title's words, Story prefix, case, punctuation and commit shas ignored). data.task names it; duplicate_ok opens the task anyway. |
| `open_children` | task.done: the task has open child tasks. The reason names each (number, state, assignee, title), the hint the commands that close one, and the refusal's `children` lists them, so a client can offer to discard them from the same prompt. |
| `denied` | file.read, file.write, file.get, doc.open: the path is outside the workspace folders, or the file holds a login, key or env values (see file.read's path param). file.read, file.get, doc.open: the file has another hard link, or changed as it was opened. file.write, doc.open: the path is one the daemon never writes: under .git, .claude, .github, .husky, .codex, .cursor, .vscode, .devcontainer or a hooks folder (at any depth); a settings.json, settings.local.json, .mcp.json, mcp.json, hooks.json, package.json, .claude.json, tsconfig.json, turbo.json, deno.json, composer.json or lefthook.json; or anything but a .md or .json file. |
| `stale` | file.write: the file is not what the etag says (it changed, is gone, or exists when the etag is empty). Read it again; nothing was written. |
| `too_big` | file.write: the file on disk is over 1 MiB, so file.read gave only its start; it is not written (a text read from it would cut it). |
| `dirty` | agent.retire: a worktree of the agent holds work and the call gave no worktree answer; the data carries worktrees [{path, files_changed, commits_ahead}], and nothing is retired. |
| `worktree` | agent.retire: a worktree of the agent cannot be removed, so the agent is not retired: the founder answered keep for one that holds work, or it is locked, on no branch or on main (force removes the last two). The reason names the worktree and why; nothing was changed. |
| `behind` | doc.push: the version is not the doc's current one. Nothing was taken; data.version is the current one. |
| `reopen` | doc.push, doc.pull: the doc id is not the loaded copy, or the version is older than the kept updates. Open the doc again. |
| `lease_ceiling` | lease.take: no lease came free in 30 minutes for a call held open (a shell with no current task); nothing ran. |
| `lease_order` | lease.take: no lease is free, and the agent holds a hold, or the calling process runs under a lease of a kind after the asked one in the order port, then the shared runs by name; nothing waits and nothing ran. |
| `lease_wait` | lease.take: no lease is free, so the agent's current task now waits on a gate task for one and comes back by itself when a lease is reserved for it; hl use exits 75 and nothing ran. |
| `not_git` | The folder is in no git checkout: a workspace's folder is one. The owner makes it one (git init) or chooses another folder. |
| `founder` | A setting change asked by an agent with no comment of the founder's that orders it: proposal.propose settings with that comment, from the task it is on. |
| `web_tab_away` | webtab.open, webtab.use, webtab.mine: the app the agent's web tab is on is gone and may come back, or (webtab.open) did not ready the tab for the address in time. The reason names its machine. |
| `web_tab_closed` | webtab.open, webtab.mine: the person closed the agent's web tab. webtab.open opens a new one. |
| `stopped` | screen.act, screen.need, webtab.mine, webtab.use: the owner stopped the agent's use of this source (screen.stop). Until its next task, an undo, or (a browser) a page it opens itself, hl says so and does not use its own browser instead. |

## App cache and writes

Every read has x-app-cache and every write x-app-write; false: the app does not cache that read or make that write. contract/generate.py fails a method with neither.

- **x-app-cache:** {resource, id?, feed}. resource: the cache entry's name, the part of its key after the daemon. id: the required param that names the entry (agent.get by agent); without it the whole params object is part of the key. feed: the topic whose events keep the entry current, or null for a snapshot, refetched when stale. false: not a cache entry (the handshake, a stream, a call no screen reads).
- **x-app-write:** {kind, label}. kind: one of kinds. label: what the error line calls the action ("send", "answer"). false: an agent command or a pairing write, never made through the app's write door.
- **authored:** The person's own data: the cache is edited at once and put back if the daemon refuses.
- **decided:** State only the daemon decides: the cache is not touched and the view shows a pending mark.
- **uncached:** A stream write (terminal input): the stream is the answer.

## Methods

One file per group, generated from `spec/<group>.json`; field types are in `protocol.ts`.

- [core](gen/core.md): 45 methods
- [accounts](gen/accounts.md): 16 methods
- [agents](gen/agents.md): 46 methods
- [chat](gen/chat.md): 21 methods
- [chats](gen/chats.md): 4 methods
- [devices](gen/devices.md): 50 methods
- [office](gen/office.md): 7 methods
- [repos](gen/repos.md): 17 methods
- [screen](gen/screen.md): 10 methods
- [tasks](gen/tasks.md): 43 methods
- [team](gen/team.md): 35 methods
- [terminal](gen/terminal.md): 9 methods
- [webtab](gen/webtab.md): 15 methods

## Who the caller is

x-callers on a method, when present, lists the only roles that may call it, whatever the chain says: any other role is refused before the method runs (gate role), and hello lists the method as not allowed. The agent-identity methods (hook.record, task.progress) act as the caller's OWN session, found by peer pid or session token as say already finds its sender: an `agent` argument that is not the caller's own name is refused (gate not_self),, and a member device cannot call them.

- **Sender:** say and task.new carry no sender parameter: the daemon sets it. An agent's calls carry its key; the founder's and a device's carry their person's key.
- **Ownership:** Methods that act on a task by id (edit, merge, discard, reopen, queue, draft) are anyone's: the task's opener and assignee are told, and its history keeps who did it. release, comment.edit and comment.delete keep their checks on who may; a refusal is `refused` with the reason. task.edit blocked_by and parent can make anyone's open task wait; once workspaces have real boundaries they are to be limited to the owner of the waiting task.

## Agent commands

Every `hl` command an agent runs today and the method that serves it.

| Command | Method |
|---|---|
| `hl task new` | `task.new` |
| `hl task begin` | `task.begin` |
| `hl task start` | `task.start` |
| `hl task handoff` | `task.handoff` |
| `hl task done` | `task.done` |
| `hl task reopen` | `task.reopen` |
| `hl task edit` | `task.edit` |
| `hl task merge` | `task.merge` |
| `hl task release` | `task.release` |
| `hl task discard` | `task.discard` |
| `hl task queue` | `task.queue` |
| `hl task draft` | `task.draft` |
| `hl task board` | `task.board` |
| `hl task show` | `task.get` |
| `hl task list` | `tasks.list` |
| `hl task comment add` | `task.comment.add` |
| `hl task comment edit` | `task.comment.edit` |
| `hl task comment delete` | `task.comment.delete` |
| `hl progress` | `task.progress` |
| `hl inbox` | `inbox.queue` |
| `hl read` | `request.read` |
| `hl say` | `say` |
| `hl hook` | `hook.record` |
| `hl settings` | `settings.list` |
| `hl settings set` | `setting.set` |
| `hl settings reset` | `setting.set` |
| `hl secrets` | `secrets.list` |
| `hl agent move` | `agent.move` |
| `hl detach` | `session.adopt` |
| `hl close` | `session.stop` |
| `hl restart` | `session.restart` |
| `hl propose add|retire|rename|workspace|context` | `proposal.propose` |
| `hl propose bundle` | `proposal.propose` |
| `hl propose run` | `proposal.propose` |
| `hl propose settings` | `proposal.propose` |
| `hl propose rules` | `proposal.propose` |
| `hl propose sandbox` | `proposal.propose` |
| `hl propose secret` | `proposal.propose` |
| `hl propose withdraw` | `proposal.withdraw` |
| `hl propose list` | `proposal.list` |
| `hl team` | `team.get` |
| `hl group new` | `groups.change` |
| `hl group move` | `groups.change` |
| `hl group rename` | `groups.change` |
| `hl group remove` | `groups.change` |
| `hl group undo` | `groups.undo` |
| `hl group history` | `groups.changes` |
| `hl team templates` | `team.templates` |
| `hl ps` | `agents.list` |
| `hl account list` | `accounts.list` |
| `hl task request` | `task.request` |
| `hl screen` | `screen.shot` |

## Dropped from agents on purpose

Agent commands the spec does not keep at agent role, for the founder to decide. Each is founder-only or a person's act today, or is not a daemon call.

- **Founder only today:** `hl cancel`; `hl unstall`; `hl propose approve|reject|apply|relabel|rehome|links`; `hl account add|remove|register|cycle|recover|wake (set; the cycle read is Account.cycle in accounts.list)`; `hl dev-mode`; `hl device pair|list|revoke|rename (device.pair, devices.list, device.revoke, device.rename: the daemon's socket, from the founder's terminal)`; `hl workspace new|rename|delete (workspace.create, workspace.set, workspace.delete; an agent proposes one)`
- **Needs a decision:** `hl spawn (a founder's act; it calls session.start, and agent.create serves it to the founder's apps)`; `hl agent register (a roster change, founder)`
- **Not daemon methods:** `hl init`; `hl login`; `hl launch`; `hl doctor`; `hl hooks`; `hl go`; `hl install-hooks`; `hl backup`; `hl venv`; `hl bridge`; `hl top`; `hl watch`; `hl guide`; `hl withdraw`; `hl memory migrate`; `hl task note (suppressed)`

The `accounts` topic's account.changed: the daemon looks at the accounts every 5 s while the topic has a subscriber, and for each whose row moved (usage, plan, windows, assignable and why, roster or anything else; not age_s, factors or the pace's line and rate) sends the Account as accounts.list {usage: true, roster: true} shows it, without email. A login's move, an added account and a setting send the Account without the usage and roster fields; a client keeps the ones it has. The `proposals` topic: proposal.raised: a proposal was raised (state open); one event per proposal, once. proposal.settled: a proposal left open or applying, or its apply was refused: it was decided, withdrawn, turned applying, or it is open again with a new `error`; sent for every outcome but a second refusal with the same sentence, which the caller hears in its refusal; the Proposal carries the new state, `settled` and `error`. The event's `agent` is the proposal's agent (null for a bundle, the recipient's person key for preferences), `title` its title, `target` {screen: proposals, id: the proposal's id as text}, and `data` {proposal: the Proposal without its changes}, so a client updates its list and its count at once, and reads proposal.list again for the changes of one it did not hold; a client that missed events refetches proposal.list. A preferences proposal's live and replayed events on proposals and for_you, and its waiting and decided rows in requests.view, are visible only to its recipient. What proposal.list serves, and in which order: see its description. An edit of a draft in place (the file is writable by its author) sends no event: a card learns of it from the refusal proposal_changed. The `notifications` topic's stall: `title` is `<agent>: <needs_you title>` when the agent's view has needs_you, else `<agent> stalled`; `data.title` and `data.text` are that needs_you's title and text, each absent when there is none. A `notifications` event about an agent carries `data.agent_name`, the agent's name as anyone reads it (absent when it has no name but its key), and each `<@key>` in its title and text is written out as @ and that key's name, so a client with no directory reads words; `<agent>` in a title is that name. A name is as anyone reads it (an agent whose name another workspace also uses as `workspace/name`, the owner as human) and as of when the event was sent. A `proposals` event's `title` is written out the same way; its `data.proposal` keeps the refs.

## Topics

| Topic | Event types (data) | Snapshot method |
|---|---|---|
| `status` | `status.changed` (DaemonStatus) | `daemon.status` |
| `accounts` | `account.changed` (Account) | `accounts.list` |
| `agents` | `agent.changed` (AgentView), `agent.detail` (AgentDetailChanged), `agent.removed` ({key}), `access.changed` (AccessChanged), `screen.always_changed` ({}), `sandbox.always_changed` ({}) | `agents.list` |
| `people` | `people.changed` ({}) | `people.list` |
| `workspaces` | `workspaces.changed` ({}) | `workspaces.list` |
| `nodes` | `nodes.changed` ({}) | `node.status` |
| `inbox` | `inbox.added` (InboxItem), `inbox.changed` (InboxItem) | `inbox.list` |
| `tasks` | `task.changed` (Task), `attachment.removed` (AttachmentRemoved) | `tasks.list` |
| `chat` | `chat.line` (ChatLine), `chat.line_removed` (ChatLineRemoved), `chat.working` (Working), `attachment.removed` (AttachmentRemoved) | `chat.page` |
| `operations` | `operation.progress` (Operation) | `operation.get` |
| `devices` | `device.paired` (Device), `device.changed` (Device), `device.revoked` ({device}), `device.pairing_changed` ({}) | `devices.list` |
| `device_asks` | `device.ask_changed` ({}) | `device.asks` |
| `proposals` | `proposal.raised` ({proposal}), `proposal.settled` ({proposal}) | `proposal.list` |
| `prefs` | `prefs.changed` (Prefs) | `prefs.get` |
| `for_you` | `for_you.opened` (ForYouOpened), `for_you.closed` (ForYouClosed), `for_you.changed` (ForYouChanged), `for_you.notice` (ForYouNotice), `for_you.settled` (ForYouSettled) | `requests.view` |
| `office` | `office.changed` (OfficeChanged) | `office.get` |

## State words

AgentView.state is one of these lower-case words. The set is open: a client treats a word it does not know as idle and keeps working. Upper case is never sent: the daemon's internal states (IDLE, QUEUED, RUNNING, HANDOFF, DEGRADED, PARKED, STALLED) and the view words its screens use (PENDING, MOVING, DIALOG, FATAL) are mapped to these before they leave it. The mapping is made from the source facts (the state row, its wake time, the screen), never by reading state_detail text.

| Word | Meaning |
|---|---|
| `running` | A turn is running (a hand-off in progress counts: moving is working). |
| `idle` | At its prompt with nothing to do, or nothing pending for it (a park with no work behind it, a finished one). state_detail may say what it waits on (a child task, background work). |
| `queued` | Has work and will start at the daemon's next tick, with no time to wait for: a restart between two sessions (`handoff.phase` starting) reads queued, not parked. state_detail may say why it is not running yet (a restart retry). |
| `starting` | A terminal agent's launch in progress: hl launch kept the session start, no hook of that session, no session end and no failed wake has come since, and its pane runs something other than its shell. A launch that died is back at the shell, so it never reads as starting. Never hides a running turn, a dialog or a stall. |
| `parked` | Waits for a time: the usage window rolling over, a park a person asked for, a throttle or degraded retry, or an account move settling. state_detail is the clock (`due` once it has passed; `moving` for an account move, which has no clock). |
| `waiting` | A person must answer: a dialog or a prompt is open (has_dialog is true). |
| `stalled` | Stopped until a person unstalls it (the daemon will not wake it). |
| `no_terminal` | Registered but with no terminal to show: never started or its terminal closed, and nothing waits for it. Checked before idle; a closed agent with work waiting is queued or parked. |

What the daemon sends for each of its own states:

| Daemon state | Word |
|---|---|
| RUNNING, HANDOFF, background work while the agent owes something | `running` |
| IDLE, DONE, PARKED with no work behind it, background work while it owes nothing | `idle` |
| QUEUED, a restart retry (PENDING with no clock) | `queued` |
| a terminal launch in progress, before its session's first hook, with claude and not the shell in its pane (checked over idle, queued and no_terminal) | `starting` |
| PARKED, DEGRADED with a wake time (PENDING with a clock); MOVING | `parked` |
| DIALOG (an open prompt or modal) | `waiting` |
| STALLED (FATAL) | `stalled` |
| no state row or no terminal, and nothing waiting for it (checked before IDLE) | `no_terminal` |

PENDING is two words, by what it waits for: `queued` when nothing but the next tick stands between it and a start, `parked` when it waits for a time. A client draws both as waiting its turn, and the clock in state_detail tells them apart. MOVING is `parked` with state_detail `moving`.

## Status

Every agent (AgentView.status) and every task (Task.status) carries one status: a state, the reason for it, and the line a client shows as it is. Both lists are closed for the daemon and open for a client: a word it does not know is drawn from `text`. The daemon fills it from the facts it acts on (the state row, the wake gate, the account it would wake on, the board), never from free text, and never sends a bare queued or an unknown where it knows the cause. state, state_detail, hold_reason, block_reason and waiting are the fallback for a client that does not read status, and they leave once no app falls back to them.

| State | Meaning |
|---|---|
| `preparing` | Has work and the daemon starts or sends it at its next tick; nothing stands in the way. Reasons: work, restart, retry. |
| `starting` | A launch is in progress (agents). Reason: launch. |
| `running` | Working: a turn runs, a hand-off is moving, background work runs while the agent owes something, or a task is with an owner that has it. Reasons: turn, watch, handoff, background. |
| `waiting` | Held by something the daemon names: a person, another task, the owner, a clock, an account move, the machine's load, the founder's pause. Reasons: you, later, opener, task, owner, clock, move, load, paused. |
| `stopped` | Will not go on by itself: no account has room (until the reset when it is known), nothing may start where it would run, or a person must unstall it. Reasons: wall, full, stalled. |
| `idle` | At its prompt and takes work (agents). Reasons: none, background. |
| `off` | Registered with no terminal and nothing waiting for it (agents). Reason: none. |
| `done` | Closed (tasks). Reasons: done (its owner finished it), discarded. |

| Reason | Meaning |
|---|---|
| `work` | Work waits for it and nothing is in the way: the next tick types or starts it. |
| `restart` | Between two sessions of a restart; the next one begins at the next tick. |
| `retry` | A failed start is retried; text says which attempt. |
| `launch` | Its terminal is starting. |
| `turn` | A turn is running (agents); the owner has the task (tasks). |
| `watch` | A gate watches outside state; text names it ("watching PR #412 CI"). |
| `handoff` | A hand-off to a new session is moving. |
| `background` | Background work runs while the agent sits at its prompt. Running when the agent owes something (a queued request, an open ask, or a task it is doing): it may wait on the work to carry on, and text is 'waiting for' and the labels of AgentView.background joined by ' · ' ('waiting for check.sh · review subagent'). Idle when it owes nothing: it takes work, and text is the labels ('check.sh · dev server'). Never a count. |
| `you` | A person must answer: a dialog or prompt on the agent, an open request to the founder on the task, or a task the founder owns. |
| `later` | A person's answer the reader has put off (Later): every For you item of the task is, or, for a draft, its story's item that asks for its Run. until is the time it comes back; tasks names the task it waits for to end instead. |
| `opener` | A draft: waits on its opener to queue it. |
| `task` | Waits on other tasks; tasks lists them. |
| `owner` | Waits on its owner, busy with something text names. |
| `clock` | Waits for a time: until says when. |
| `move` | An account move is settling. |
| `load` | The agent's machine is busy, at its CPU limit (the machine's cpu_limit_pct) or, on a Mac, under memory pressure as macOS reports it, while an agent on it is mid-turn: the daemon opens no new session for the agent until that passes, by itself; text names the machine and which of the two. A turn delivered to a session already open is not held. agent.force_start lets it past for its next start. A message the person sends (the founder's or a paired device's) is never held by it: its agent wakes at once, and load_limit_passed is recorded as an event of the agent within 10 s of the send. A message held by the load is not a stuck delivery: no heal step or stuck card is made for it. |
| `devices_busy` | A task with no device of its own yet, and every device that would take it is busy, as load says it. It starts by itself on the first with room; a person's force start or message passes the limit, as for load. The tasks field names its waiting tasks, oldest first. |
| `devices_standby` | A task with no device of its own waits because its person's devices are on standby and no other device is available. The tasks field names its waiting tasks, oldest first. |
| `devices_closed` | A task with no device of its own yet, and no device is open to the person it runs for: none is theirs and none is shared with them. The tasks field names its waiting tasks, oldest first. |
| `paused` | Paused (daemon.pause): the daemon starts none of an agent's work and none of its own; a turn already running goes to its end. A turn a person starts (a message a person sends, a person's own start or wake) and a restart are never held. A message an agent or the daemon sends waits too, unless its agent is mid-turn. Clocks keep running: a task's timeout and a gate's watch go on while paused, and only the turns they would start wait. It goes on at daemon.resume, or by itself at the pause's until; until is that time, null when there is none. agent.force_start does not pass it. A task is held the same way, mid-turn too, unless the founder sent it. When the pause is what keeps queued tasks from their agent, the agent's status is waiting, reason paused, with those tasks in tasks, oldest first, whether its session is up or not: task.send_now lets one of them go while the pause stays, daemon.resume lets everything go. |
| `wall` | The account it would run on is at a usage limit; until is when the window rolls over, null when not known. |
| `full` | Nothing may start where it would run: its workspace has its agent_cap mid-turn, or its account is paused; it starts when a turn there ends or the account is resumed. |
| `stalled` | Stopped until a person unstalls it; text says why it stopped. |
| `none` | Nothing to say beyond the state. |
| `done` | Its owner finished it. |
| `discarded` | Thrown away; text says why. |

## Notifications

- `event`: Sent after subscribe, for the subscribed topics, in cursor order. Params: `Event`
- `master_door`: Sent on a phone's connection soon after its hello, and again when they change: the doors (host:port) this machine serves now and the certificate fingerprint they present, empty for a plain door. The phone keeps them in place of its list. A runner is told the same in its heartbeat's answer (master_door). Params: `{   addrs: string[];   fp: string; }`
- `gap`: retention: the resume cannot be served (the cursor is older than the daemon keeps, or more than 500 of the subscribed events behind); refetch the topic's snapshot; the connection stays open and the cursor is the newest. slow_client: more than 1000 live events were waiting to be written to this client; the daemon sends this and then closes the connection. A resume up to 500 behind is replayed in full and does not count toward the 1000. The daemon sets no `topic` in v1. Params: `{   reason: "retention" | "slow_client";   cursor: number;   topic?: Topic; }`
- `frame`: Text and styled attaches only. full:true carries every line and is what a slow client gets instead of a backlog. A frame may carry `changed: []` for a cursor move alone. Params: `{   terminal: string;   seq: number;   full: boolean;   lines?: Row[];   changed?: {     y: number;     row: Row;   }[];   cursor: Cursor;   /** Present on a `styled` attach's frames and absent on a text one's, so a connection that watches one terminal in both formats can tell which attach a frame belongs to. */   format?: "styled"; }`
- `resize`: Text attaches only; a bytes attach gets a snapshot notice instead. Params: `{   terminal: string;   seq: number;   cols: number;   rows: number; }`
- `marker`: The daemon typed, or a control call happened, at this point in the stream. Params: `{   terminal: string;   seq: number;   at: Timestamp;   kind: "daemon_typed" | "control";   actor: Actor | null;   text?: string;   /** The attach this notice belongs to, whose counter `seq` is: a terminal watched in both formats is sent each of these twice. Additive: a client that does not know it ignores it. */   format: "text" | "bytes" | "styled"; }`
- `holder`: Sent to attached clients whenever the holders change (take, release, the idle hold timeout, the daemon taking over for a send). agent.changed carries the same in AgentView.input_holders. Params: `{   terminal: string;   seq: number;   holders: InputHolder[];   /** The attach this notice belongs to, whose counter `seq` is: a terminal watched in both formats is sent each of these twice. Additive: a client that does not know it ignores it. */   format: "text" | "bytes" | "styled"; }`
- `output`: Bytes attaches only: the pane's output in order, at most one notice per 50 ms and 64 KiB decoded each. A notice may end inside a multi-byte character or an escape sequence. Params: `{   terminal: string;   seq: number;   /** Base64 of what the program wrote. */   data: string; }`
- `snapshot`: Bytes attaches only: the screen again, to be repainted as after an attach (reset, resize to cols by rows, write data), because the terminal changed size or the client fell behind. Everything the stream would have said before it is dropped; output follows with the next seq. Params: `{   terminal: string;   seq: number;   reason: "resize" | "slow_client";   cols: number;   rows: number;   /** Base64, as in the attach snapshot. */   data: string;   alt_screen: boolean;   cursor: {     x: number;     y: number;   };   cursor_visible: boolean; }`
- `run`: Bytes attaches only: the command run of the attached window started or ended (state, exit and times), in the attach's counter. A client that does not know it misses a number and attaches again. Params: `{   terminal: string;   seq: number;   run: TerminalRun;   format: "bytes"; }`
- `closed`: Bytes attaches only: the attached window is gone (its shell or command exited, or it was closed); no output follows it, and the attach stays until the client detaches. A run window kept after its command ended is not gone: its end comes as a run notice. A client that does not know it misses a number and attaches again, which the gone window refuses. Params: `{   terminal: string;   seq: number;   format: "bytes"; }`
- `doc_changed`: To each connection that has the doc open, after doc.push and after a change made to the file outside the doc, in version order. A reply (doc.pull, or behind) may come before a doc_changed it already covers: a client drops a doc_changed whose version it already has. Params: `{   agent: string;   path: string;   doc: string;   /** The doc's version after these updates. */   version: number;   updates: DocUpdate[]; }`
- `doc_closed`: The doc was let go for every connection, when the daemon found it so before a write or while watching the file: gone, the file was deleted or moved away; unreadable, it is no longer UTF-8 text of at most 1 MiB. Open it again to see what is there. Params: `{   agent: string;   path: string;   doc: string;   reason: "gone" | "unreadable"; }`
- `screen_frame`: A screen.attach's new frame, as ScreenFrame, numbered one past the last. Params: `{   agent: string;   source: ScreenSource;   seq: number;   data: string;   width: number;   height: number; }`
- `screen_action`: What the agent does on a watched source (act: screen.act's kind, the acting ones), with its target's box when it has one, so a watcher can show it. Never what it types. Params: `{   agent: string;   source: ScreenSource;   act: string;   box: ScreenBox | null;   at: Timestamp; }`
- `screen_holder`: Who drives a watched source changed (screen.take, or its holder stopped watching). Params: `{   agent: string;   source: ScreenSource;   holder: ScreenHolder; }`
- `screen_ended`: The source went away (the agent closed its browser): the attach is over. Params: `{   agent: string;   source: ScreenSource; }`
- `webtab_open`: To the connection that serves web tabs (webtab.serve): open a web tab for agent beside its chat, its page blank and in the session url loads in (a loopback one in that of the agent's machine), and tell it with webtab.set carrying open. The agent goes to url itself. Params: `{   open: string;   agent: string;   url: string;   /** The node of the runner the agent runs on, whose localhost the page loads; absent for an agent on the master. */   node?: string;   /** Absent unless the phone the person used last asked to see agent's pages: lay the new page out at this size, as a touch device when touch, and keep it so until the agent's page is held and given back (webtab_holder) or the person picks another size. */   view?: {     width: number;     height: number;     touch: boolean;   }; }`
- `webtab_go`: To the app that told the tab: the agent using it goes to url next. Where url loads in another session than the page's (a loopback one in that of the agent's machine, any other in the app's own), make the tab's page anew there, blank; else leave it. Either way tell the tab with webtab.set carrying open, and no webtab.drop between. The agent goes to url itself. Params: `{   open: string;   tab: string;   url: string;   /** The node of the runner the agent runs on, whose localhost the page loads; absent for an agent on the master. */   node?: string; }`
- `webtab_close`: To the app that told the tab: close this tab, which an agent opened and let go of. Params: `{   tab: string; }`
- `webtab_user`: To the app that told the tab: the agent that uses the tab now, null for none. The app serves the page under a new token when it changes, so an endpoint goes with the agent it was given to. Params: `{   tab: string;   agent: string | null;   /** The node of the runner the agent runs on; absent for an agent on the master, and for none. */   node?: string; }`
- `webtab_look`: To the app that told the tab: where the agent using the tab acts or looks (act: screen.act's kind, the reading ones too), with the target's box or null for the whole page. Never page text or typed text. Params: `{   tab: string;   act: string;   box: ScreenBox | null; }`
- `webtab_watch`: To the app that told the tab: a person watches the agent's browser, which is this tab (on), or no longer does. While on, the app sends the page's picture with webtab.frame whenever it changes. Params: `{   tab: string;   on: boolean; }`
- `webtab_input`: To the app that told the tab: a person's input on the tab's page from a watch (screen.input), sent only while they hold it. The app gives it to the page as the person's own, the password field a key lands in marked as typed. Params: `{   tab: string;   event: ScreenInput; }`
- `webtab_holder`: To the app that told the tab: who holds the page of the agent using the tab now (the person pressing or typing there, or a Take over in a watch), null once it is given back (the person goes back to anything else in the app, the page loads another address after they typed into a password field, or Give back in a watch). The agent is paused while it is held. A holder from a phone's watch carries its view. Params: `{   tab: string;   name: string | null;   /** Present only when a device took the page with a view (screen.take width, height, touch): lay the tab out at this size, as a touch device when touch, while it is held; when name is null go back to the size the tab had before. A holder that took it without a view sets none. */   view?: {     width: number;     height: number;     touch: boolean;   }; }`
- `webtab_dial`: To the app on another machine that told the tab: an agent opened its page's socket on this machine. Open a WebSocket to this daemon's door at /webtab?back=<dial> with the device's token in Authorization: Bearer, within 10 s, and join it to the page's own socket, one text frame each way per message. Params: `{   tab: string;   dial: string; }`
- `webtab_page`: To a device that said its view (webtab.view) and was used last: a page was opened for agent at its view's size on the owner's app, which serves it. The device shows the page's row and takes it with screen.take as any other. Not sent for a page the agent already had. Params: `{   agent: string;   tab: string; }`
- `screen_stopped`: The owner stopped an agent's use of a watched source, or took the stop back (screen.stop, within its undo, or the agent's next task). AgentView.screens carries the same time as stopped. Params: `{   agent: string;   source: ScreenSource;   /** When the owner stopped the agent's use of the source (UTC, ISO 8601), null once it has it back. */   stopped: string | null; }`
- `screen_needs`: A watched source's agent waits for a person's login (screen.need), or no longer does: the person gave the page back, or it was stopped or closed. AgentView.screens carries it as needs and needs_for. Params: `{   agent: string;   source: ScreenSource;   needs: "login" | null;   /** What the login is for, in the agent's words; absent with needs null. */   for?: string; }`

## Terminal channel

Format `text` sends plain text rows (frame notices). Format `styled` sends the same rows and frames with each row's style runs (Row.spans), for a host that has no byte stream or a client that cannot run a terminal emulator (below). Format `bytes` (below) sends the pane's own escape-coded output, which carries the colour. One poller per terminal, at most ~5 reads a second however many clients; it stops when the last client leaves. The input holders are a list (TerminalSnapshot.holders, AgentView.input_holders) with a `holder` notice on change; a holder that has not typed for 10 minutes loses the hold.

### Format bytes

- **Format.** `terminal.attach` and `terminal.history` take `format`: `text` (the default; what they send is unchanged) or `bytes`. The format belongs to the attach, so two clients may watch one terminal in different formats. `hello.capabilities.terminal_format` lists the formats the daemon serves at all and `terminal_hosts` maps each host it has to its formats, e.g. `{tmux: [text, bytes]}`. A bytes request for a terminal whose host cannot serve it is refused, gate `unsupported`, and nothing is attached; a client then asks for text. A `format` that is neither word is bad_request naming `format`. A connection has at most one attach per terminal and format (see terminal.attach); detach takes an optional `format`.
- **Encoding.** Bytes travel as base64 (standard alphabet, padded) in JSON strings on the same transport as every other message: no binary frames. They need not be valid UTF-8, and a notice may end inside a character or an escape sequence, so a client writes each as bytes to a terminal that keeps its own parser state.
- **Snapshot.** `data` is written unchanged to a freshly reset terminal of `cols` by `rows` (the client resizes, resets, writes, in one step). It begins with `ESC [ ? 1049 h` when `alt_screen` is true, then paints the visible rows with their SGR codes, each row ending in a reset and rows separated by CR LF, never a bare LF; then sets the modes the pane has on that change what a client sends (application cursor keys, bracketed paste, mouse reporting and its SGR encoding) as far as the host reports them; it ends by placing the cursor at `cursor` and showing or hiding it as `cursor_visible` says. It is at most 1 MiB decoded: a screen whose coded form is larger is sent with its styling left out, never refused. Later transitions of the alternate screen are in the stream; the flag is for the snapshot alone. The line tmux draws at the foot of a run window once its command ended ("Done.", "Failed (exit N).", an older tmux's "Pane is dead") is left out of a snapshot: the client draws the end from `run`.
- **Sequence.** One counter per attach, shared by all its notices (`output`, `snapshot`, `marker`, `holder`, `run`, `closed`), and it goes up by exactly 1 with each. The snapshot's `seq` is the last notice its screen includes: the daemon takes the screen and starts the stream together, so the first notice after the reply has `seq` + 1 and no byte is lost or repeated between them. A client ignores a notice whose seq is not above the last it applied and re-attaches on a hole. The counters of different attaches, text ones included, are unrelated: a connection that watches one terminal in both formats has two counters, and attaching the same terminal and format again replaces that attach and starts a new one at its snapshot's seq. There is no resume: after a reconnect the client attaches again and repaints from the new snapshot, and what it missed is not replayed.
- **Slow client.** Output is never dropped from the middle. When one attach's unsent output reaches 1 MiB decoded, the daemon discards all of it and sends one `snapshot` notice, reason `slow_client`, with a seq above everything discarded; output follows it. Counting bytes, not seconds, is the whole rule. A connection that falls behind on events past the gap rule is closed with gap `slow_client` as before and attaches again.
- **History.** Lines come as strings with their SGR codes, as the host keeps them: one physical row each (the row as the pane wrapped it, never joined), starting at default attributes and ending in a reset, with no line break inside. `history` on attach and `limit` on `terminal.history` count lines as in text (default 100, at most 2000); a page is trimmed to 1 MiB and says `more`. Only the normal screen has scrollback: while `alt_screen` is true the snapshot's history is empty.
- **Input.** `terminal.input` carries keystrokes and pasted bytes as base64; its gates and recording are on the method.
- **Resize.** See `terminal.resize` for who may resize. A bytes attach is told of any size change, whoever caused it and the restore included, by a `snapshot` notice, reason `resize`, with the new cols and rows, and gets no `resize` notice: the client repaints rather than reflow, as tmux's reflow is not xterm's.
- **Markers.** `marker` and `holder` notices come to a bytes attach as to a text one, in the one counter: a `marker` stands where the daemon typed, before the output that echoes it. Each carries `format`, the attach it was sent to, since a terminal watched in both formats gets each notice once per attach with that attach's counter.

### Format styled

- **Format.** `terminal.attach` and `terminal.history` take `format: styled`. It is the text format with colour: the snapshot has `format` `styled`, every Row in `lines`, `history` and `terminal.history` pages may carry `spans`, and every `frame` notice of the attach carries `format` `styled`. Frames, seq, `full`, `changed`, `cursor` and `resize` are as for text; the `holder` and `marker` notices are as for text too, and carry `format` `styled` on this attach so a client can tell its counter from a text attach's of the same terminal, and `text` is exactly what a text attach would send. Offered the way `bytes` is: `hello.capabilities.terminal_format` lists it and `terminal_hosts` maps each host to its formats, e.g. `{tmux: [text, bytes, styled]}`; a styled request for a terminal whose host cannot serve it is refused, gate `unsupported`, and nothing is attached; a client then asks for text. The format belongs to the attach, so a text and a styled attach of one terminal on one connection have unrelated counters. `terminal.detach` takes `styled` as it takes `bytes`.
- **When.** A host serves `styled` when its rendered-screen read gives the attributes of each cell, not only the characters. It is meant for a host that has no byte stream but does render the screen it reads. The phone app has no terminal emulator and uses the format on any host that serves it. A host whose read has no attributes stays `text`: the daemon never invents styles, and never sends `spans` on a terminal that has none to give.
- **Spans.** A run is `[from, to)` over the row's characters counted in Unicode code points of `text` (not UTF-16 units, not bytes; a client in JavaScript converts with `Array.from`), and may extend past the end of `text` for blank cells that have a background: past the end, each blank cell counts as one, so `to` is at most len(`text`) + (`cols` minus the display width of `text`), where a wide character (CJK) is one code point and two cells. A run boundary never falls inside a cell: a base character stays with its combining code points, and a wide character is one unit. Runs are sorted, never overlap, are never empty and are sent only for cells whose style is not the default; a cell no run covers is drawn default. Two neighbouring cells with the same style are one run. Style is `SpanStyle`: `fg`, `bg` (a palette index 0-255 or `#rrggbb`) and the flags `bold`, `dim`, `italic`, `underline`, `inverse`, `strike`, each left out when off. Palette indexes 0-15 are the client's theme colours, so a dark and a light client each draw them in their own tokens; the daemon does not resolve a colour it was given as an index.
- **Cursor.** A frame's `cursor` (text and styled attaches; a bytes attach's is in cells) is `{x, y}` or null: null when the cursor is hidden or above the frame. `x` counts code points of the row's `text`, as spans do (a host that reads cells converts; a wide character is one), and may run past the end of `text` when the cursor sits in blank cells, each counting one. `y` is a row of the frame's `lines`, from 0, and may be len(lines) or more when the cursor is on a blank row the frame drops. A frame may carry `changed: []` for a cursor move alone.
- **Size.** A row's spans are what its colours need and no more; `terminal.history` pages and the 1 MiB trim of a text page apply to the JSON as sent, spans included, and `more` says when it was trimmed. A frame for a screen of a few hundred runs is a few KiB; the slow-client rule of text is unchanged (`full: true`).
- **Input.** `styled` is read-only like text: keys go by `terminal.input` where the host supports bytes in.
- **Not in it.** No hyperlink, image, blink or font-weight beyond bold, no wide-character marker beyond what `text` has, no mouse or screen-mode state: a client that needs the real terminal asks for `bytes`.

## Delivery to a structured agent

- **What.** How a message reaches a structured agent, and what the composer shows. One path serves a person, an agent, the daemon's own notices and a task; the apps use it through chat.send.
- **Operation.** The caller's request_id is the operation id. The daemon records the message before writing it, and answers a repeat with where the recorded message is, without writing again. The message uuid is that of its last write. A client makes a new request_id for each message it means to send and keeps it across retries of that one message.
- **Receipt.** Receipt.state: queued (with the daemon, not written), sent (written to the CLI, not yet seen in the session), confirmed (the session has it), unknown (see crash rule). The order is queued, sent, confirmed; unknown follows sent, and a message that did not arrive goes from sent back to queued. `accepted` is never `delivered`: a caller that needs delivery waits for confirmed, with its own deadline. There is no `published` state: a message that joins a running turn has no turn_start, so `seq` on the receipt is optional and best effort.
- **Repeat.** The same request_id and params returns {accepted, replayed: true, request, receipt} with the receipt as it is now, so a retry after a lost reply learns whether the message was echoed. The same request_id with other params is bad_request. This is the one write whose replay is not the first reply frozen.
- **Delivery.** chat.send `delivery`: queue (default) or now. Queue while a turn runs is held by the daemon, which persists it, and is written when the CLI reports the turn over. Now is written at once and joins the running turn. With nothing running both are written at once and the receipt is sent.
- **Crash.** Where a message is survives a restart of the daemon. When the session ends, or time runs out, with a message sent and not seen, the daemon looks for it in the session's own record: there, it is confirmed; not there, it is queued again and written to the session that is up or comes next. When the record cannot be read it is written again under the line "(You may have this already: it was sent before, and whether it arrived could not be seen.)". A message written twice to one session that is still up, and a ! command, is not written again: it is unknown until it is seen. A person who sees unknown may chat.send the text again under a NEW request_id (their call: the CLI may have run it).
- **Queued.** chat.send_now writes a queued operation now, with priority now (receipt sent). chat.cancel withdraws it without confirm. Both are refused (gate state) for any other receipt; there is no chat.withdraw.
- **View.** ChatMessage.receipt carries the receipt, and landing follows it: queued is queued, sent and unknown are typed (sending_reason says unknown), confirmed is delivered. Each change sends the usual chat.line. A terminal agent's message carries its receipt the same way.
- **Restart.** From the moment a handoff, move or restart of an agent is decided (a trigger deferred behind a running turn included) until its session is closed (a clear owed included), no message is typed at the old session, a person's included: it is held (queued, sending_reason "held while it restarts; the new session gets it") and told to the new session first, headed by the line "(This arrived while you were restarting for a handoff.)". A handoff left open holds for 10 minutes at most. interrupt and the start verbs are not messages and act at once.
- **Terminal.** An agent whose AgentView.structured is not true accepts `delivery` and ignores it, and its result has no receipt.

## Driving a structured agent

- **What.** How the apps drive and watch an agent that AgentView.structured marks. It has no terminal: everything below is a chat, session or prompt call.
- **Watch.** chat.page draws the conversation and each message's receipt, and stays readable while its session is closed.
- **Detail.** agent.get: terminal null, session_open true while its session is live, input_holders [].
- **Controls.** session.start, restart,stop (exit and close are the same; kill is for a person) and interrupt (refused, gate state, when no turn runs); prompt.answer takes allow or deny (or always, where offered); chat.send, chat.send_now and chat.cancel as in Delivery.
- **Never.** A client does not send input.take, input.release or terminal.attach for a structured agent, and shows no terminal tab, holder, key strip or Take control. terminal.attach with agent is not_found (terminal): it has no terminal.
