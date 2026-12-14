<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# devices methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `devices.list` | member |  | none | `{devices, push_platforms}` |  |  | `devices`, fed by devices |
| `device.pair` | member | yes | `name?`, `ttl_s?`, `host?`, `request_id` | `Accepted & {code, pairing, expires_at, expires_in_s, fingerprint, web_link, relay}` | `refused` | network | decided: pair |
| `device.redeem` | anonymous | yes | `code`, `name`, `kind?`, `node?`, `machine?`, `replaces?`, `enc_pub?`, `request_id` | `Accepted & {token, device, node, relay}` | `refused` | pairing_code, attempt_limit, already_joined | not from the app |
| `signin.status` | owner |  | `wait_s?` | `{signed_in, email, owner, pending, error}` |  |  | `signin`, snapshot |
| `signin.start` | owner | yes | `code?`, `request_id` | `{signed_in, email, owner, pending, error}` | `refused` | signin | decided: sign in |
| `signin.out` | owner | yes | `request_id` | `Accepted` |  |  | decided: sign out |
| `device.relay` | member | yes | `enc_pub`, `renew?`, `request_id` | `{relay}` | `refused`, `not_found` | device | not from the app |
| `device.revoke` | member | yes | `device`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: revoke |
| `device.update` | agent | yes | `device`, `request_id` | `Accepted` | `refused`, `not_found` | person, kind, build, app | decided: update |
| `devices.update_all` | agent | yes | `request_id` | `{updated, refused}` | `refused` | build | decided: update all |
| `app.state` | owner |  | `version`, `ready?`, `channel?`, `own?`, `progress?` | `object` | `refused`, `bad_request` | app | not cached |
| `device.make_master` | owner | yes | `device`, `request_id` | `Accepted` | `refused`, `not_found` | network, person, kind, node, copy, device, door, state, board | decided: make master |
| `device.set_aside` | owner |  | `device` | `{board, split, items}` | `refused` | kind, node, board | not cached |
| `device.put_back` | owner | yes | `device`, `items`, `request_id` | `{put, refused}` | `refused`, `bad_request` | kind, node, board | decided: put back |
| `device.rename` | owner | yes | `device`, `name`, `request_id` | `Accepted` | `bad_request`, `refused`, `not_found` | network, name | authored: rename |
| `device.push_token` | member | yes | `platform`, `token`, `sandbox?`, `request_id` | `Accepted` | `refused`, `not_found` | device | not from the app |
| `node.status` | agent |  | none | `{master, nodes, cluster, newest, update}` |  |  | `nodes`, fed by nodes |
| `node.forward` | member |  | `agent`, `method`, `params?`, `client?`, `cwd?` | `object` | `refused` | node, not_on_node, method | not cached |
| `node.turn` | member |  | `agent`, `view` | `object` | `refused`, `bad_request` | node, not_on_node | not cached |
| `node.transcript` | member |  | `agent`, `session`, `at`, `rows` | `object` | `refused`, `bad_request` | node, not_on_node | not cached |
| `node.heartbeat` | member |  | `version`, `platform?`, `boot?`, `load?`, `sessions?`, `accounts?`, `has?`, `battery?`, `door?`, `set_aside?`, `build_refused?`, `origins?`, `app?` | `{stop, doors, build, folders, app_update}` | `refused`, `bad_request` | node | not cached |
| `node.tokens` | member |  | `account`, `calls` | `object` | `refused`, `bad_request` | node | not cached |
| `node.copy.pull` | member |  | `snapshot?`, `upto?`, `parts?` | `{send, more}` | `refused` | node, owner, copy | not cached |
| `node.build.read` | member |  | `name`, `offset` | `{data}` | `refused`, `bad_request` | node, build | not cached |
| `node.promote` | owner |  | none | `{number, handed_over}` | `refused` | board, door, copy | not cached |
| `node.handover` | member |  | none | `{number}` | `refused` | node, copy, door, device | not cached |
| `node.outranked` | member |  | none | `object` | `refused` | node, door | not cached |
| `node.launch` | owner |  | `agent`, `params?` | `{argv, env, warnings, files, shipped, agent_dir, memory_dir}` | `refused` | node, not_on_node, prompt_file, launch, state | not cached |
| `node.agent_files` | owner |  | `agent`, `files?`, `deleted?` | `Accepted` | `refused`, `bad_request` | node, not_on_node, path | not cached |
| `traffic.get` | agent |  | `days?` | `{days, since, rows}` | `bad_request` |  | not cached |

### `devices.list`

Paired devices with last seen and whether each is connected, and each machine's agents, load and version. The owner sees every person's devices, a member only their own. The master's own machine is listed too, marked master.

### `device.pair`

Make a one-time pairing code. Founder only. The code is single use and expires: `ttl_s` seconds (default 300, at most 600). The reply's `web_link` is the one link a device is given; on a self-made certificate it carries the fingerprint, which a client pins, refusing any other certificate. The link names Handline's pick: the Tailscale name while Tailscale is up, else the first LAN (Wi-Fi) address (not while -advertise names the address); with neither, -advertise or the listener. Its door is opened when none is open, and the code redeems only through it. With no door that can open it is refused, gate `network`. It is not replayed by request_id: a retry with the same request_id runs again and makes another code.

### `device.redeem`

Trade a pairing code for a device token. With person.join, the only method an unpaired network caller may call. A code that is wrong, expired, already used or brought through another door than the one it was made for (a Tailscale code on the Wi-Fi address) is refused, gate `pairing_code`, without saying which, with words a person reads ("This link is no longer valid: make a new one on the other Mac (Connect a device)"), which the app shows as they are; too many wrong tries are refused, gate `attempt_limit`. A code redeems once: the token is in this one reply and never again, and the daemon keeps only its hash. `name` is how the device is listed. It is not replayed by request_id either: a retry runs again, and a code that was redeemed stays used, so the retry is refused. The wrong-code count for a redeem over the local socket is kept under the host '' (the empty string), since it has no address. A mac or a server of the code's person that joined before (the same node id, or the same machine) joins again: it keeps its device id and node, its device takes the new token, name and address, its old token's connections close, and it is On. A node id this master has as another person's machine, or as its own, is refused, gate `already_joined`. The device is the person's who made the code (device.pair). device.paired names the pairing the code was made by (Device.pairing).

### `signin.status`

Whether this master is signed in at the account server, which a device on another network needs, and a sign-in in progress. Read only. With wait_s the answer comes when the state moves (signed in, refused, expired, signed out) or the wait ends, so the app follows a sign-in without polling.

### `signin.start`

Sign this master in at the account server: Connect a device, the first time a device elsewhere is connected. With code it finishes at once. Without, it answers pending (a device code the person approves on any screen) and the daemon polls the account server until it is approved, refused or expired; a device code in progress is answered again. Once signed in as an owner machine the master keeps a link to its cluster's relay and pairing links carry it (device.pair relay). The grant is kept where no agent reads it. A refusal from the account server is gate `signin`.

### `signin.out`

Sign this master out of the account server: it leaves the relay and is removed from the account's devices. The devices joined over the relay reach this master only on the same network until it signs in again.

### `device.relay`

A paired device's own call for its place on the relay. A device paired before its master signed in is registered at the account server on its first call; every call answers the owner machines' public keys as they are now, so a device keeps reaching a master that moved. relay is null while the master is not signed in. Only a paired device calls it, gate `device`.

### `device.revoke`

Cancel a device and close its connections at once. Cancels the device's token. Its open connections and terminal attaches are closed at once, its next call is refused (gate `unpaired`), and a device.revoked event is sent on the devices topic. Revoking a device that is not paired is not_found. A member revokes only their own devices (gate `person`).

### `device.update`

Update a machine of the cluster, the master's own included: a lent machine takes the master's build, a Mac app installs the version it has ready. The row's Update. While the master's own machine has an update (its row's update_to), any device's Update updates the master instead, when the caller may update it: every other Mac follows the master's version. A lent machine: its next heartbeat answer names the master's build (node.heartbeat's build), which it takes and starts again on, as node_build_auto on does by itself, and a Mac app that runs another version than the master's release installs that release (node.heartbeat's app_update); the answer comes once a heartbeat answer handed it over, refused (gate `build`) when none did in 45 s, the ask then dropped. The master's own machine: the daemon asks its Mac app (app.state's connection) to install the version it has ready and answers with the app's answer, which the app gives before it starts again; gate `app` when no Mac app is open on it or it does not install, gate `build` when it has none ready. A person updates their own devices, the owner and an agent the owner's, gate `person`; a device that is no Mac or server that joined is refused, gate `kind`; gate `build` when a lent machine is offline, already runs the master's build and release, is another OS or architecture than the master (install Handline there), or the master serves no build of its own (also when this daemon hands none). It runs beside the connection's other calls.

### `devices.update_all`

Update every machine of the cluster that has an update: the page's Update all, and a person's Update on a Mac lent to a master. While the master's own machine has an update, it alone is updated and the others follow its version. device.update for each machine the caller may update (as device.update's gate `person`) whose row has an update_to: the lent ones at once, the master's own last, since its Mac app starts again on the new version. One answer, once each was handed over or refused; none to update is an empty answer. Gate `build` when this daemon hands no build to its machines.

### `app.state`

The Mac app tells its own daemon the version it runs, the one it has ready, and the update channel it uses. Only the founder's Mac app (hello client electron) on this machine's socket, gate `app`; sent at each connect and each change of its update. The daemon keeps the newest in memory, with that connection, until it ends: ready is the newer version its channel has, found whether or not a window is open, and is the cluster's newest (node.status newest) and what every lent Mac is told (node.heartbeat's app_update newer); the master's own row's device.update calls app.update {version: ready} on that connection, which the app answers once it starts installing exactly that release (a failed install is its own update notice). It refuses when that release cannot be read or it reads no updates. The channel and own are this machine's update_channel in settings.list device (value and default); setting.set of it calls app.set_channel {channel} on that connection (null for the build's own), which the app answers with {channel} once it saved it, and then tells app.state again.

### `device.make_master`

Have one of the owner's Macs or servers take the master's place: "Make master" on its page. A device's page's Make master, on the master. Only the owner, for a machine of theirs that joined, gate `person`; a device that is no Mac or server that joined is refused, gate `kind`; one not linked to this master now, gate `node`. This master checks it can hand over to it as node.handover does (gates `copy`, `device`, `door`), and that machine checks it can take over as node.promote does (gates `state`, `board`, `door`, `copy`) and answers; then it does what node.promote does there: this master hands over (node.handover) and joins it as a runner. The answer comes before the move, which the page sees as the master going and the new one answering.

### `device.set_aside`

What the board a machine set aside as master, when a newer master outranked it, holds that this board lacks. On the master, for one of the owner's machines that was master and set its board aside unchanged when a newer master outranked it (Node.set_aside). That machine reads the board and this master compares it with its own: both are one board up to the point this board was restored from its copy, and from it each wrote its own rows from the same next ids, so nothing is merged by itself. Gate `kind`: the device is no Mac or server that joined; `node`: it is not linked to this master now; `board`: it keeps no board set aside, or that board shares no row with this one in its newest 20000 of a table.

### `device.put_back`

Enter the items the owner picked from a set-aside board on this board, as new rows. Each picked item of device.set_aside's list goes in as written there by its writer at its time, with a new id: a task as a draft for its owner (nobody is asked until it is queued), with its brief; a comment under its task; a done as a comment on its task that leads `Done on the set-aside board: ` and its evidence, the task's own state left as this board has it; a person's message as a message delivered and read. Tasks go first, so a comment picked with its task goes under the task it became. Each is kept as put back, and device.set_aside lists it no more.

### `device.rename`

Give one of the cluster's devices a new name: the one name the device list, node.status and every other read show for it. The cluster owner only. A name another device of the cluster has, letters compared regardless of case, is refused, gate `name` ("Another device is called <name>"); a daemon with no network listener has no devices, gate `network`. A machine takes the computer's own name when it first joins; a rejoin and a restart keep the name it has. Sends device.changed.

### `device.push_token`

A paired device gives the push token its OS gave it. Called by the paired device itself, after pairing and whenever its OS gives it a new token; the token is kept on that device's row in place of the one before. A connection that is no paired device (the local socket) is refused, gate `device`. The token is dropped when the device is revoked. devices.list shows whether a device has one (`push`).

### `node.status`

The machines of this master, its own first. Read only. Every machine of the cluster, On or Off (the on setting), the master's own first.

### `node.forward`

A runner's call for one of its agents, run on the master as that agent. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`); never hello, a node.* or runner.* call, subscribe or unsubscribe (gate `method`). The answer comes back with its paths under the master's home made the runner's. A runner lent by a member calls it with that member's device token.

### `node.turn`

A runner's tracker tells the master one of its agents' turns. Only on a runner's link (gate `node`), for an agent whose session is on that runner (gate `not_on_node`). Sent on each change of the turn and for every session when the link starts. The master's readers (the agent's view, an idle wait) see that agent as one of its own; when its session there stops or the link ends, its turn goes back to unknown.

### `node.transcript`

A runner sends the chat rows one line of an agent's session transcript holds. Only on a runner's link (gate `node`), for an agent whose session is on that runner (gate `not_on_node`). The master keeps the rows when chat_transcript_rows is on and drops them otherwise. Lines read while the master is away are not sent again.

### `node.heartbeat`

A runner says it is there: its version, load, sessions, accounts and what it has. Only on a runner's link (gate `node`). The runner sends one when its link comes up, then 15 s after each answer, so one is in flight at a time. The master keeps the newest in memory and the time as the node row's last_seen; a runner unheard for 60 s, or whose link ended 60 s ago, is offline; its sessions stay its own however long it is away. With the battery switch on (node_battery_switch), one that says it went on battery is set to Off from Run, and back to Run when it is plugged in.

### `node.tokens`

A runner sends the calls one of its accounts' transcripts gained. Only on a runner's link (gate `node`). The master counts the calls in its usage under that account, each charged to the agent whose session made it; a call sent again counts once (by account, session and request). The runner moves its read positions only once the master has answered. Any linked runner may send for any account name: the runner is the person's own lent machine, so this is not checked against the node.

### `node.copy.pull`

A runner pulls what its copy of the board lacks. Only on a runner's link (gate `node`). The board's copy is the folder Litestream writes on the master (board-copy in its home): each committed change within a second, a snapshot every hour, two hours kept. Only the owner's runners keep it: another person's is refused, gate `owner`, and drops any copy it holds; gate `copy` when the master keeps none now (the runner keeps what it holds). A pull that finds the runner already holding all of it sets the runner's copy in node.status.

### `node.build.read`

A runner reads a piece of a file of the master's own build. Only on a runner's link (gate `node`). The files are the handlined this master runs and the hl beside it, as opened at its start; gate `build` when it serves none (one was not found beside it).

### `node.promote`

Make this machine the master: "Make this Mac the master". On one of the owner's machines that joined, at its own socket (the founder at its terminal, `hl node promote`). No machine takes over by itself. With the master reached, it hands over (node.handover). Without it, this machine restores its copy of the board. Either way the copy becomes this machine's board, the master number goes up by one, and once the answer is sent the daemon starts again as master: the other runners find it by asking the owner's machines (node.heartbeat's doors) and join it with their own device tokens, and the old master, when it is back, sets its board aside and joins it as a runner. Gate `door`: it has no network door (handlined -listen); gate `copy`: it keeps no copy of the board yet.

### `node.handover`

The master hands over to the runner that is made the master. Only on a runner's link (gate `node`), from node.promote. The master refuses every write from then (gate `master`), stops its tick, writes its last changes into the copy and waits up to a minute until that runner's copy holds them all; then it answers, and once the answer is sent it joins that runner as a runner with its own device's token, its board set aside. A move that does not finish starts this master again.

### `node.outranked`

A machine of the owner says it is master with a higher number. From the master made so while this one was gone, each 15 s until it answers. Its word moves nothing: this master asks that machine at the door its own board has for it, pinned to its fingerprint, and joins it as a runner, its board set aside, only when the number there is the higher. A master also asks the owner's machines so at its start, before it fires a timer.

### `node.launch`

hl launch on a runner: the launch built on the master for that machine's home, and the files it starts with. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`). Paths under the master's home are answered as the runner's. The only prompt file taken is the one the master wrote for the agent (gate `prompt_file`).

### `node.agent_files`

A runner's agent's memory and handoff note, as its session there wrote them. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`); only memory/** and handoff.md inside the agent's folder (gate `path`).

### `traffic.get`

What this daemon's network doors carried over the last days, per kind of device and kind of traffic: messages and bytes each way and the peak bytes per second. Counted per message without reading it, kept per hour, written each minute. Read only.

