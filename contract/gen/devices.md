<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# devices methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `device.ask` | anonymous | yes | `name`, `node`, `machine?`, `commitment`, `request_id` | `{ask, challenge, expires_at, approvers}` | `refused` | device_ask, ask_open, attempt_limit | not from the app |
| `device.ask_reveal` | anonymous | yes | `ask`, `challenge`, `nonce`, `request_id` | `Accepted` | `refused` | device_ask | not from the app |
| `device.ask_wait` | anonymous |  | `ask` | `{state, grant} \| {state}` | `refused` | device_ask | not cached |
| `device.asks` | member |  | none | `{asks}` |  |  | `device_asks`, fed by device_asks |
| `device.ask_decide` | member | yes | `ask`, `approve`, `request_id` | `Accepted` | `refused` | device_ask, settled | decided: answer device approval |
| `devices.list` | member |  | none | `{devices, last_pairing, push_platforms}` |  |  | `devices`, fed by devices |
| `device.pair` | member | yes | `name?`, `ttl_s?`, `host?`, `request_id` | `Accepted & {code, pairing, expires_at, expires_in_s, fingerprint, web_link, relay, candidates}` | `refused` | network | decided: pair |
| `device.redeem` | anonymous | yes | `code`, `name`, `kind?`, `node?`, `machine?`, `replaces?`, `enc_pub?`, `request_id` | `Accepted & {token, device, node, login_owner, relay}` | `refused` | pairing_code, attempt_limit, already_joined | not from the app |
| `device.redeem_failed` | anonymous | yes | `code`, `reason`, `request_id` | `Accepted` | `refused` | pairing_code, attempt_limit | not from the app |
| `signin.status` | owner |  | `wait_s?` | `{signed_in, state, reason, email, provider, owner, pending, error}` |  |  | `signin`, snapshot |
| `signin.start` | owner | yes | `code?`, `code_verifier?`, `request_id` | `{signed_in, state, reason, email, provider, owner, pending, error}` | `refused` | signin | decided: sign in |
| `signin.cancel` | owner | yes | `request_id` | `{accepted, replayed}` |  |  | decided: cancel sign-in |
| `signin.out` | owner | yes | `request_id` | `Accepted` |  |  | decided: sign out |
| `device.relay` | member | yes | `enc_pub`, `renew?`, `request_id` | `{relay}` | `refused`, `not_found` | device | not from the app |
| `device.revoke` | member | yes | `device`, `request_id` | `Accepted` | `refused`, `not_found` | settled | decided: revoke |
| `device.update` | agent | yes | `device`, `request_id` | `Accepted` | `refused`, `not_found` | person, kind, build, app | decided: update |
| `device.update_cli` | agent | yes | `device`, `vendor`, `request_id` | `{accepted, action}` | `refused`, `not_found`, `bad_request` | person, state | decided: update tool |
| `device.install_cli` | agent | yes | `device`, `vendor`, `request_id` | `{accepted, action}` | `refused`, `not_found`, `bad_request` | person, state | decided: install tool |
| `device.cli_update` | agent |  | `device`, `vendor` | `{action, command, output}` | `refused`, `not_found`, `bad_request` | person | `device.cli_update`, fed by nodes |
| `app.state` | owner |  | `version`, `ready?`, `channel?`, `own?`, `update?` | `object` | `refused`, `bad_request` | app | not cached |
| `device.share_asks` | owner |  | none | `{asks}` |  |  | `share_asks`, fed by device_asks |
| `device.share_decide` | owner | yes | `device`, `approve`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: decide sharing |
| `device.make_master` | owner | yes | `device`, `stop_sharing?`, `request_id` | `Accepted` | `refused`, `not_found` | network, person, kind, node, copy, device, door, state, board | decided: make master |
| `device.rename` | owner | yes | `device`, `name`, `request_id` | `Accepted` | `bad_request`, `refused`, `not_found` | network, name | authored: rename |
| `device.push_token` | member | yes | `platform`, `token`, `sandbox?`, `seal_pub?`, `request_id` | `Accepted` | `refused`, `not_found` | device | not from the app |
| `device.notices` | member | yes | `level?`, `kinds?`, `every?`, `quiet_days?`, `quiet_hours?`, `tz?`, `replies?`, `request_id` | `{accepted, held}` | `bad_request`, `refused`, `not_found` | device, update | authored: save notifications |
| `node.status` | agent |  | none | `{master, nodes, cluster, newest}` |  |  | `nodes`, fed by nodes |
| `node.sessions.stop` | member | yes | `node`, `agents`, `request_id` | `{taken}` | `refused` | person | decided: take back |
| `node.unshared_preview` | member |  | `node`, `share` | `{sessions}` |  | person | not cached |
| `node.own_tasks_preview` | member |  | `node`, `value` | `{moves}` |  | person | not cached |
| `node.forward` | member |  | `agent`, `method`, `params?`, `client?`, `cwd?` | `object` | `refused` | node, not_on_node, method | not cached |
| `node.turn` | member |  | `agent`, `view` | `object` | `refused`, `bad_request` | node, not_on_node | not cached |
| `node.macos_ask` | member |  | `row` | `object` | `refused`, `bad_request` | node, not_on_node | not cached |
| `node.transcript` | member |  | `agent`, `session`, `at`, `rows` | `object` | `refused`, `bad_request` | node, not_on_node | not cached |
| `node.heartbeat` | member |  | `version`, `wire?`, `min_wire?`, `platform?`, `boot?`, `load?`, `sessions?`, `accounts?`, `has?`, `battery?`, `metered?`, `low_data?`, `door?`, `set_aside?`, `take_over_failed?`, `build_refused?`, `origins?`, `app?`, `running?`, `jobs?` | `{stop, doors, relay_keys, copy_holders, shown_ports, login_owner, promotion_logins, build, folders, forget_jobs, cellular_limit, cluster, app_update}` | `refused`, `bad_request` | node | not cached |
| `node.tokens` | member |  | `account`, `calls` | `object` | `refused`, `bad_request` | node | not cached |
| `node.copy.pull` | member |  | `store?`, `snapshot?`, `upto?`, `parts?` | `{send, more}` | `refused` | node, owner, copy | not cached |
| `node.copy.stores` | member |  | none | `{stores}` |  | node | not cached |
| `node.work.mirror` | member |  | `handoff_tasks?`, `ref?`, `have?`, `offset?` | `{closed, folders, refs, sha, size, data}` | `refused` | node, owner, off, relay, cellular | not cached |
| `node.build.read` | member |  | `name`, `offset` | `{data}` | `refused`, `bad_request` | node, build | not cached |
| `daemon.login_path` | owner |  | `path` | `{changed}` | `bad_request` |  | not cached |
| `node.promote` | owner |  | none | `{number, handed_over}` | `refused` | board, door, copy | not cached |
| `node.handover` | member |  | `confirms?` | `{number, share_approvals}` | `refused` | node, copy, door, device | not cached |
| `node.took_over` | member |  | none | `object` | `refused` | node | not cached |
| `node.handover_failed` | member |  | `reason`, `at` | `object` | `refused` | node | not cached |
| `node.launch` | member |  | `agent`, `params?` | `{binary_local, argv, env, warnings, files, shipped, agent_dir, memory_dir}` | `refused` | node, not_on_node, prompt_file, launch, state | not cached |
| `node.agent_files` | member |  | `agent`, `files?`, `deleted?` | `Accepted` | `refused`, `bad_request` | node, not_on_node, path | not cached |
| `node.agent_upload` | member |  | `agent`, `files?` | `Accepted` | `refused`, `bad_request` | node, not_on_node | not cached |
| `traffic.get` | agent |  | `days?` | `{days, since, rows}` | `bad_request` |  | not cached |
| `data.status` | member |  | none | `{chats, shareable, workspaces}` |  |  | `data`, fed by nodes |

### `device.ask`

Start the approval of this new Mac. Only on an unpaired relay connection proving the key of a desktop device registered to this team at the account server. The account's owner can ask, as can a member with a paired device already. One open ask per person. At most five starts in ten minutes per person. The ask ends after ten minutes, when this connection closes, or when the daemon stops. Use this same connection for device.ask_reveal and device.ask_wait. If the approval reply was lost before the new Mac said hello, the Mac can request approval again using the same node and key. A device that already said hello uses its paired token.

### `device.ask_reveal`

Reveal the new Mac's nonce for its approval. On the same unpaired relay connection as device.ask. A different challenge or a nonce that does not match the commitment ends the ask. Once revealed, the person's paired devices can read the ask and compare the code. Interpret SHA-256 of the concatenation of the ASCII text handline approve v1, the main computer's proved relay public key, the new Mac's proved relay public key, the new Mac's nonce and the main computer's nonce as a big-endian unsigned integer modulo 1000000, left-padded to six decimal digits. Keys and nonces enter the hash as their decoded 32 bytes.

### `device.ask_wait`

Wait for the person to decide this Mac's approval. On the same unpaired relay connection, after a successful device.ask_reveal. The approved reply gives the same pairing fields as device.redeem and can be read once. An owner Mac receives an owner relay grant here. Its provisional account-server registration is retired when the connection closes. If this reply was lost, the Mac calls POST /v1/clusters/<id>/devices again with the same public key before asking again. The connection closing without a reply ends the request, including when the daemon stops.

### `device.asks`

Read this person's waiting and recently decided Mac approvals. Only the person's own paired devices can read it, including the main computer for its signed-in owner. Returns the waiting ask, if any, then up to five asks settled in the last 24 hours, newest first. Settled asks are held in memory and are lost when the daemon restarts. Subscribe to device_asks and read again after device.ask_changed or a reconnect. The event fires when an ask starts waiting and on every change of state, including expiry.

### `device.ask_decide`

Approve or refuse the Mac after comparing the number. Only the same person's paired device can decide its ask. The main computer counts for its signed-in owner. Approval requires the applicant to remain connected, eligible and unchanged. An ask already decided, ended or expired is refused, gate settled, saying how it ended and, when a person decided it, who and on which device; the same is true when that is what this call asked for.

### `devices.list`

Paired devices with last seen and whether each is connected. What a machine runs, its load and its version are node.status's. The owner sees every person's devices, a member only their own. The master's own machine is listed too, marked master.

### `device.pair`

Make a one-time pairing code. Founder only. The code is single use and expires: `ttl_s` seconds (default 300, at most 600). The reply's `web_link` is the one link a device is given; on a self-made certificate it carries the fingerprint, which a client pins, refusing any other certificate. The link names Handline's pick: the Tailscale name while Tailscale is up, else the first LAN (Wi-Fi) address (not while -advertise names the address); with neither, -advertise or the listener. Its door is opened when none is open, and the code redeems only through it. With no door that can open it is refused, gate `network`. It is not replayed by request_id: a retry with the same request_id runs again and makes another code.

### `device.redeem`

Trade a pairing code for a device token. An unpaired network caller may redeem a pairing code. A code that is wrong, expired, already used or brought through another door than the one it was made for (a Tailscale code on the Wi-Fi address) is refused, gate `pairing_code`, without saying which, with words a person reads ("This link is no longer valid: make a new one on the other Mac (Connect a device)"), which the app shows as they are; too many wrong tries are refused, gate `attempt_limit`. A code redeems once: the token is in this one reply and never again, and the daemon keeps only its hash. `name` is how the device is listed. It is not replayed by request_id either: a retry runs again, and a code that was redeemed stays used, so the retry is refused. The wrong-code count for a redeem over the local socket is kept under the host '' (the empty string), since it has no address. A mac or a server of the code's person that joined before (the same node id, or the same machine) joins again: it keeps its device id and node, its device takes the new token, name and address, its old token's connections close, and it is On. A node id this master has as another person's machine, or as its own, is refused, gate `already_joined`. The device is the person's who made the code (device.pair). device.paired names the pairing the code was made by (Device.pairing).

### `device.redeem_failed`

Tell the main computer that a device could not use its pairing code, and why. An unpaired network caller that holds a live pairing code and could not use it (the app is too old, the link was for another network): the pairing ends failed with the reason, last_pairing says so, and the code is dropped, so a new one is made. A code that is not live is refused as device.redeem refuses it, and counts as a wrong try.

### `signin.status`

Whether this master is signed in at the account server, which a device on another network needs, and a sign-in in progress. Read only. With wait_s the answer comes when the state moves (signed in, refused, expired, cancelled, signing out, signed out) or the wait ends, so the app follows a sign-in without polling.

### `signin.start`

Sign this master in at the account server: Connect a device, the first time a device elsewhere is connected. With code it finishes at once. Without, it answers pending (a device code the person approves on any screen) and the daemon polls the account server until it is approved, refused or expired; a device code in progress is answered again. Once signed in as an owner machine the master keeps a link to its team's relay and pairing links carry it (device.pair relay). The grant is kept where no agent reads it. A master signed in already starts no device code. A refusal from the account server is gate `signin`, as is starting one while the account is suspended (the message begins `suspended`) or while a sign-out the server does not take is still owed (`signing_out`).

### `signin.cancel`

Cancel this master's pending account device-code sign-in. Clears the pending device-code sign-in started by signin.start without code and wakes signin.status waiters. A poll still in flight cannot keep its grant after cancellation. If the attempt already finished or there was no pending attempt, accepted is false. Any signed-in session is preserved.

### `signin.out`

Sign this master out of the account server: it leaves the relay and is removed from the account's devices. Owners only (gate `role` for a member). The sign-in is not used again from this answer on; signin.status reads signing_out until the account server has taken this machine off, which is asked again until it has. The devices joined over the relay reach this master only on the same network until it signs in again. Nothing here is deleted: agents, tasks and AI accounts keep running, and the owner's People row carries no account until the next sign-in. A member leaves with person.leave instead.

### `device.relay`

A paired device's own call for its place on the relay. A device paired before its master signed in is registered at the account server on its first call; every call answers the owner machines' public keys as they are now, so a device keeps reaching a master that moved. relay is null while the master is not signed in. Only a paired device calls it, gate `device`.

### `device.revoke`

Cancel a device and close its connections at once. A device that is not there is refused, gate settled (removed, the end asked for): nothing to remove. Cancels the device's token. Its open connections and terminal attaches are closed at once, its next call is refused (gate `unpaired`), and a device.revoked event is sent on the devices topic. Revoking a device that is not paired is not_found. A member revokes only their own devices (gate `person`).

### `device.update`

Update a machine of the team, the master's own included: a lent machine takes the master's build, a Mac app installs the version it has ready. The row's Update: it updates that machine, and the presser's other machines are asked as at their own press (the main computer's own excepted): each at its next heartbeat, one offline once it is back, and after a press on the main computer once that one runs another version. A lent machine: its next heartbeat answer names the master's build (node.heartbeat's build), which it takes and starts again on, as the owner's machines do by themselves where no app installs the release, and a Mac app that runs another version than the master's release installs that release (node.heartbeat's app_update); the answer comes once a heartbeat answer handed it over, refused (gate `build`) when none did in 45 s, the ask then dropped. The master's own machine: the daemon asks its Mac app (app.state's connection) to install the version it has ready and answers with the app's answer, which the app gives before it starts again; gate `app` when no Mac app is open on it or it does not install, gate `build` when it has none ready. Only a device's own person and the agents that work for them update it, the main computer included, gate `person`; a device that is no Mac or server that joined is refused, gate `kind`; gate `build` when a lent machine is offline, already runs the master's build and release, is another OS or architecture than the master (install Handline there), or the master serves no build of its own (also when this daemon hands none). It runs beside the connection's other calls.

### `device.update_cli`

Update a vendor's CLI (Claude Code or Codex) on a machine of the team, the way it was installed there, for the person who may update that machine. New sessions of the vendor wait on it, the turns under way end first, and success is a newer version read back, never the tool's exit code. The action's stages are waiting (its progress counts the agents still working) and updating; a failure says why in one line (said) and keeps the command to run by hand and the cleaned last lines of output for device.cli_update. A success leaves nothing to show. A resend with the same request_id answers the same action; one for the same machine and vendor under way is refused (gate state); a way of installing Handline does not update ends failed.

### `device.install_cli`

Install Claude Code or Codex on the selected machine for the person who may update it. The action uses the same per-device and vendor slot and nodes.changed notifications as device.update_cli; its stages are waiting and installing. Success means the device can resolve the installed CLI. A failure gives its reason, command and cleaned output through device.cli_update. An older or unsupported device has no true entry for the vendor in node.status cli_installs and is refused.

### `device.cli_update`

What a vendor's CLI update or install on a machine last came to, for the person who may update that machine: its action (stage, how many agents it waits for, why it failed in one line) and, for a failure, the command to run by hand on that machine and the last lines of its output (at most 20 lines and 2 KB, colour codes removed, tokens, keys and emails replaced; empty when cleaning failed). It ends with the action: a new try, a success, or the machine reporting a newer version or installed CLI removes it. Null when there is nothing to show.

### `app.state`

The Mac app tells its own daemon the version it runs, the one it has ready, and the update channel it uses. Only the founder's Mac app (hello client electron) on this machine's socket, gate `app`; sent at each connect and each change of its update. The daemon keeps the newest in memory, with that connection, until it ends: ready is the newer version its channel has, found whether or not a window is open, and is the team's newest (node.status newest) and what every lent Mac is told (node.heartbeat's app_update newer); the master's own row's device.update calls app.update {version: ready} on that connection, which the app answers once it starts installing exactly that release (a failed install is its own update notice). It refuses when that release cannot be read or it reads no updates. The channel is the one the app reads and own its build's own. The team's update_channel (settings.list) is the master app's to follow: the first app that tells a channel gives it, and the daemon calls app.set_channel {channel} on that connection when the setting is set and when an app connects reading another, which the app answers with {channel} once it saved it.

### `device.share_asks`

The asks to share a device that wait for an owner. The oldest first, one for each device a person turned Share on that no owner has answered. It does not expire: turning Share off withdraws it. Each owner is pushed a notice (data kind share_ask, id the device) when one opens, taken down once it is answered or withdrawn. Subscribe to device_asks and read again after device.ask_changed or a reconnect.

### `device.share_decide`

An owner approves or refuses sharing a device that waits for it. Only an owner in the app: an agent is refused, gate `role`, as is a member. One owner's answer closes the ask for all; a second is refused, gate `settled`. A refusal puts the device's Share back to off, and turning it on again asks again. An owner's own press on their own device is its own approval. A device with nothing asked is refused, gate `share`.

### `device.make_master`

Have one of the owner's Macs or servers take the master's place: "Make master" on its page. A device's page's Make master, on the master. Only an owner (gate `role`), for a machine of their own that joined, gate `person`; a device that is no Mac or server that joined is refused, gate `kind`; one not linked to this master now, gate `node`. This master checks it can hand over to it as node.handover does (gates `copy`, `device`, `door`), and that machine checks it can take over as node.promote does (gates `state`, `board`, `door`, `copy`) and answers; then it does what node.promote does there: this master hands over (node.handover) and joins it as a runner. The answer comes before the move, which the page sees as the master going and the new one answering.

### `device.rename`

Give one of the team's devices a new name: the one name the device list, node.status and every other read show for it. Only an owner (gate `role`), for a device of their own (one paired before people had keys is the first owner's), gate `person`. A name another device of the team has, letters compared regardless of case, is refused, gate `name` ("Another device is called <name>"); a daemon with no network listener has no devices, gate `network`. A machine takes the computer's own name when it first joins; a rejoin and a restart keep the name it has. Sends device.changed.

### `device.push_token`

A paired device gives the push token its OS gave it. Called by the paired device itself, after pairing and whenever its OS gives it a new token; the token is kept on that device's row in place of the one before. A connection that is no paired device (the local socket) is refused, gate `device`. The token is dropped when the device is revoked. devices.list shows whether a device has one (`push`).

### `device.notices`

A paired phone sets its own notices: level, batching, quiet days and hours. Called by the paired phone itself, with any of its settings; devices.list shows them (`notices`). They are this phone's alone: the Mac's notices stay as they are, and a kind the daemon's push_* settings have off goes to no phone either. A phone holds what its schedule says: the batch is what is still open for its person and opened since it was last told, plus tasks done since, sent as one notice with the id batch (title `<n> waiting`, body each kind's count) and taken down when nothing waits. The schedule is one rule, checked against contract/notice-schedule.json. A connection that is no paired device is refused, gate `device`. A call with the removed `waiting` switch is refused, gate `update`, with a plain reason telling the person to update the app to set notices; the app shows it as it is. Sends device.changed.

### `node.status`

The machines of this master, its own first: each one's link, version, load, agents and what stops work there. Read only. Every machine of the team, the master's own first.

### `node.sessions.stop`

Take back sessions a machine no longer shares with their person. Only the person whose machine it is, or the owner, calls it, for the master's own machine too. A session there is closed where it runs, and its task is given the same comment. Each agent in agents whose session on node runs for a person the machine's Share no longer allows is taken back: its terminal is let go, writes it forwarded from the machine are refused from then on, and its task is given a comment saying its work continues when a person moves it; the task then waits with the not-shared hold and Move, and nothing moves it by itself. An agent with no session on node counts as taken. An agent whose session runs for a person the machine still shares with is refused (still_shared). Narrowing the Share stops nothing: the app calls this when it chooses to.

### `node.unshared_preview`

The sessions on a machine that a Share not yet written would leave running for people it no longer allows. What Narrowing the Share of node to share would leave running: the sessions on it, the master's own machine too, whose person that Share does not allow, read by the rule node.status unshared_sessions uses. It changes nothing: the app shows it before writing the setting, and calls node.sessions.stop with the agents when the person chooses to stop them. Only the person whose machine it is, or the owner, calls it.

### `node.own_tasks_preview`

Sessions whose devices differ from their person's placement after an own_tasks change. Reads the person's sessions against the proposed placement choice without writing it. A picked agent is omitted; to is null when no device can start its work. Only the machine's person or an owner may call it.

### `node.forward`

A runner's call for one of its agents, run on the master as that agent. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`); never hello, a node.* or runner.* call, subscribe or unsubscribe (gate `method`). The answer comes back with its paths under the master's home made the runner's. A runner lent by a member calls it with that member's device token.

### `node.turn`

A runner's tracker tells the master one of its agents' turns. Only on a runner's link (gate `node`), for an agent whose session is on that runner (gate `not_on_node`). Sent on each change of the turn and for every session when the link starts. The master's readers (the agent's view, an idle wait) see that agent as one of its own; when its session there stops or the link ends, its turn goes back to unknown.

### `node.macos_ask`

A runner tells the master the macOS permission windows one command raised there, as they stand now. Only on a runner's link (gate `node`); a row of an agent only for one whose session is on that runner (gate `not_on_node`). Sent on each change of a row until none of its windows is up; one the master did not take is sent again. The master keeps it as it keeps its own machine's (MacAsk).

### `node.transcript`

A runner sends the chat rows one line of an agent's session transcript holds. Only on a runner's link (gate `node`), for an agent whose session is on that runner (gate `not_on_node`). The master keeps a Chat agent's rows and drops any other's. Lines read while the master is away are not sent again.

### `node.heartbeat`

A runner says it is there: its version, load, sessions, accounts and what it has. Only on a runner's link (gate `node`). The runner sends one when its link comes up, then 15 s after each answer, so one is in flight at a time. The master keeps the newest in memory and the time as the node row's last_seen; a runner unheard for 60 s, or whose link ended 60 s ago, is offline; its sessions stay its own however long it is away.

### `node.tokens`

A runner sends the calls one of its accounts' transcripts gained. Only on a runner's link (gate `node`). The master counts the calls in its usage under that account, each charged to the agent whose session made it; a call sent again counts once (by account, session and request). The runner moves its read positions only once the master has answered. Any linked runner may send for any account name: the runner is the person's own lent machine, so this is not checked against the node.

### `node.copy.pull`

A runner pulls what its copy of the board lacks. Only on a runner's link (gate `node`). The board's copy is the folder Litestream writes on the master (board-copy in its home): each committed change within a second, a snapshot every hour, two hours kept. Only the owner's runners keep it: another person's is refused, gate `owner`, and drops any copy it holds; gate `copy` when the master keeps none now (the runner keeps what it holds). A pull that finds the runner already holding all of it sets the runner's copy in node.status.

### `node.copy.stores`

A runner asks whose store it may keep a copy of. Only on a runner's link (gate `node`). A shared machine (or an owner's) is told every person's store the master copies; a personal machine only its own person's. node.copy.pull with `store` refuses the rest, gate `owner`.

### `node.work.mirror`

A shared machine reads the commits of open tasks the main computer keeps, to mirror them. Only on a runner's link (gate `node`). A handoff_tasks query is answered on any link without sending commits. For commits, a shared machine mirrors the open claim refs (gates `owner` and `off`); bundles are not sent over the relay or on held cellular data (gates `relay`, `cellular`).

### `node.build.read`

A runner reads a piece of a file of the master's own build. Only on a runner's link (gate `node`). The files are the handlined this master runs and the hl beside it, as opened at its start; gate `build` when it serves none (one was not found beside it).

### `daemon.login_path`

Apply the local login shell PATH. Updates executable discovery on this device through its local socket.

### `node.promote`

Make this machine the master: "Make this Mac the master". On one of the owner's machines that joined, at its own socket (the founder at its terminal, `hl node promote`), and by itself on the machine that holds the freshest copy when the master has not been seen for two minutes and the relay shows none answering. With the master reached, it hands over (node.handover). Without it, this machine restores its copy of the board. Either way the copy becomes this machine's board, the master number goes up by one, and once the answer is sent the daemon starts again as master: the other runners find it by asking the owner's machines (node.heartbeat's doors) and join it with their own device tokens, and the old master, when it is back, sets its board aside and joins it as a runner. Gate `door`: it has no network door (handlined -listen); gate `copy`: it keeps no copy of the board yet.

### `node.handover`

The master hands over to the runner that is made the master. Only on a runner's link (gate `node`), from node.promote. The master refuses every write from then (gate `master`), stops its tick, writes its last changes into the copy and waits up to a minute until that runner's copy holds them all; then it answers. With `confirms` it steps down only on node.took_over: the link ending first, or no word within a minute, starts it again as master, and its start check joins the runner if that leads after all; without it, it steps down once the answer is sent. To step down it joins that runner as a runner with its own device's token, its board set aside. A move that does not finish starts this master again.

### `node.took_over`

The runner a master handed over to says it is the main computer. Only on the link of the runner whose node.handover this master answered with `confirms` (gate `node`), once that runner's board is restored and it will start as master. The master then joins it as a runner.

### `node.handover_failed`

The runner a master handed over to says it did not take over. Only on the link of the runner whose node.handover this master answered with `confirms` (gate `node`). The master stays the main computer, ends the make main action as failed with the reason and starts again.

### `node.launch`

hl launch on a runner: the launch built on the master for that machine's home, and the files it starts with. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`). Paths under the master's home are answered as the runner's. The only prompt file taken is the one the master wrote for the agent (gate `prompt_file`).

### `node.agent_files`

A runner's agent's memory and handoff note, as its session there wrote them. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`); only memory/** and handoff-note-<ask>.md inside the agent's folder (gate `path`). Legacy handoff.md is accepted and ignored. Note deletions are ignored.

### `node.agent_upload`

Files an agent on a runner names with --attach, sent up so the master reads them from its own disk. Only on a runner's link (gate `node`), for an agent whose session the master opened there (gate `not_on_node`). The files land in the agent's upload folder under the scratch root, where the call they belong to reads them.

### `traffic.get`

What this daemon's network doors carried over the last days, per kind of device and kind of traffic: messages and bytes each way and the peak bytes per second. Counted per message without reading it, kept per hour, written each minute. Read only.

### `data.status`

Where the team's data is held: the tasks and chats copy on each machine that keeps one, and per workspace the machine and, for each folder, the GitHub repo of its code. Read only.

