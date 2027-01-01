<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# team methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `proposal.propose` | agent | yes | `kind`, `args`, `why?`, `request_id` | `Accepted & {proposal}` | `refused`, `bad_request` |  | not from the app |
| `proposal.withdraw` | agent | yes | `proposal`, `request_id` | `Accepted` | `refused`, `not_found` | settled | decided: withdraw |
| `proposal.secret_save` | owner (only owner) | yes | `proposal`, `subject`, `values`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, state, proposal_changed, settled | decided: save secrets |
| `people.list` | agent |  | none | `{people}` | `bad_request` |  | `people`, fed by people |
| `presence.office` | member | yes | `workspace`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role | not from the app |
| `person.invite` | owner | yes | `role?`, `request_id` | `{accepted, person, link, expires_at}` | `refused`, `not_found`, `bad_request` | own_name, signin | decided: invite |
| `person.new_link` | owner | yes | `person`, `request_id` | `{accepted, person, link, expires_at}` | `refused`, `not_found`, `bad_request` | own_name, signin | decided: new link |
| `person.rename` | member | yes | `name`, `request_id` | `{accepted, handle}` | `refused`, `not_found`, `bad_request` |  | decided: rename |
| `person.set_look` | member | yes | `look`, `request_id` | `{accepted}` | `refused`, `not_found`, `bad_request` |  | decided: set look |
| `person.join` | anonymous | yes | `name?`, `email?`, `look?`, `device_name`, `kind?`, `node?`, `machine?`, `request_id` | `{accepted, person, handle, token, device, node, relay}` | `refused`, `bad_request` | invite, approval | not from the app |
| `person.set_role` | owner | yes | `person`, `role`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | decided: change role |
| `person.remove` | owner | yes | `person`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | settled | decided: remove the person |
| `person.leave` | member | yes | `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | decided: leave |
| `github.list` | member |  | none | `{connections, last_action, login}` | `bad_request` |  | `github`, fed by people |
| `github.connect` | member | yes | `machine?`, `request_id` | `Accepted & {action, login_id, state, url, device_code}` | `refused` | role, state | decided: connect GitHub |
| `github.disconnect` | member | yes | `login`, `machine`, `request_id` | `Accepted` | `refused`, `not_found` | role, state | decided: disconnect GitHub |
| `workspaces.list` | agent |  | none | `{workspaces}` | `bad_request` |  | `workspaces`, fed by workspaces |
| `workspace.create` | member | yes | `name?`, `folder?`, `folders?`, `setups?`, `machine?`, `account?`, `role?`, `base?`, `carry?`, `request_id` | `OperationStarted` | `refused`, `not_found`, `bad_request` | role, state | decided: create workspace |
| `workspace.set` | owner | yes | `workspace`, `name?`, `add_folder?`, `remove_folder?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state | authored: rename workspace |
| `workspace.delete` | owner | yes | `workspace`, `worktree?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state, dirty, worktree, settled | decided: delete workspace |
| `workspace.move` | owner | yes | `workspace`, `machine`, `wait?`, `request_id` | `{accepted, said, action}` | `refused`, `not_found`, `bad_request` | state | decided: move workspace |
| `workspace.move.now` | owner | yes | `workspace`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state, settled | decided: move workspace now |
| `action.dismiss` | owner | yes | `action`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state | decided: dismiss action |
| `action.cancel` | member | yes | `id`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state, role, settled | decided: cancel |
| `workspace.rules` | agent |  | `workspace?`, `agent?` | `{rules, text_bytes, limit_bytes}` | `not_found`, `bad_request` |  | not cached |
| `team.get` | agent |  | none | `{agents, people, workspaces}` |  |  | `team`, snapshot |
| `proposal.list` | agent |  | `state?` | `{proposals} & ReadCursor` | `bad_request` |  | `proposals`, fed by proposals |
| `proposal.decide` | owner | yes | `proposal`, `decision`, `note?`, `images?`, `subject?`, `worktrees?`, `grant?`, `hang_place?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | proposal_changed, settled | decided: answer |
| `proposal.apply_now` | owner | yes | `proposal`, `request_id` | `Accepted` | `refused`, `not_found` | settled | decided: apply now |
| `proposal.stop` | owner | yes | `proposal`, `request_id` | `Accepted` | `refused`, `not_found` | settled | decided: stop |
| `groups.change` | agent | yes | `workspace`, `op`, `said?`, `request_id` | `{change, said, group}` | `bad_request`, `not_found`, `refused` |  | authored: change the groups |
| `groups.undo` | agent | yes | `workspace`, `change`, `said?`, `request_id` | `{change, said}` | `bad_request`, `not_found`, `refused` |  | decided: undo a group change |
| `groups.changes` | agent |  | `workspace`, `limit?` | `{changes}` | `not_found`, `refused` |  | `group-changes` by workspace, fed by workspaces |
| `team.templates` | agent |  | none | `{tags, teams, jobs}` |  |  | `team-templates`, snapshot |
| `team.suggest` | agent |  | `workspace` | `{template, why, facts}` | `not_found` |  | not cached |

### `proposal.propose`

Propose a roster change; the founder decides (hl propose add, retire, rename, workspace (kind team), settings, context, schedule, sandbox (one entry the founder's approve allows once for the agent's next session, or always for its whole workspace (proposal.decide grant); never in a bundle), rules (kept rules of a workspace or the machine default; never in a bundle); sandbox and rules draft kind settings, applied as any settings proposal is, run (a shell command the founder's approve runs in a terminal window; at most 5 open per agent, the sixth refused), secret (names of secrets the asking agent lacks, for itself or its workspace; the owner answers with the values through proposal.secret_save, never in the proposal; never in a bundle), and bundle (kind bundle): args.changes lists several changes decided once and applied together or not at all).

### `proposal.withdraw`

Take back an undecided proposal, or one still applying (held for a running turn: the call waiting on it is refused and nothing is changed): its author's own, or any for the founder; another agent is refused (gate role).

### `proposal.secret_save`

Answer a secret proposal: each added name is kept at the asked scope and mode as secret.set keeps it, each removed name is deleted as secret.remove does, and each moved name changes mode as secret.mode does, all or none, and the proposal is approved; the agent is told only what was done to which names. values carries the added names only: one not kept there yet needs a value (bad_request names it); an empty value leaves one kept as it is; a name not added is bad_request. A moved name no longer kept is refused, gate state. Deny is proposal.decide's reject. Refused with gate proposal_changed or settled, carrying the proposal as it is. The write keeps no reply for a retry: a retry is judged again, and finds the proposal settled.

### `people.list`

Every person, so a client writes out a person key by name.

### `presence.office`

A person's app tells the daemon the workspace whose office it has open, or none. Sent on each connect and each time the app moves to another office or to none. Kept per connection in memory only and gone with the connection: the write keeps no reply and leaves no event. A person's office in people.list is the one their most recently reporting connection names. From a connection that is no person's app (an agent, hl in a terminal) it is refused, gate role. A change moves people.list (people.changed).

### `person.invite`

Invite a person: a link that joins them from anywhere, with a sign-in and their own name. Adds the person with their role (member when left out) and makes their invite at the account server. After acceptance the team can show the account profile name as a starting value. The first iPhone joining through the invite uses the name chosen on that device. Another first device supplies a name when no profile name has been set. Refused, gate `own_name`, while the inviting person has not named themself (person.rename), as the first person has not before their first invite; gate `signin` while this master is not signed in at the account server. A retry with the same request_id gives a new link for the same person while the invite is pending. A person whose earlier link could not be made (join_state failed) is taken over instead of adding a row: the same key, with the role given now.

### `person.new_link`

Give an invite that ran out, or got no link, a new link for the same person. The person keeps their row, key and role: they become invited with a new link, which works for 7 days. Refused, gate `invite`, for a person in any other join_state; gates `own_name` and `signin` as person.invite. When no link can be made the row stays as it was and the refusal says why. A retry with the same request_id gives another new link while the invite is pending.

### `person.rename`

Give yourself a name: your display name and the handle made from it. Names the person calling, and nobody else: a person changes their own name.

### `person.set_look`

Pick your own look: what you are drawn as in the Town. Sets the look of the person calling, and nobody else's: people.list carries it, and the people topic tells every device.

### `person.join`

Join the team as the invited person this device signed in as. An unpaired caller may call this through the relay: the account server says which invited person the device that dials is, and the key it proved in the relay's handshake must be the one the account server keeps for it, else it is refused, gate `invite`. A device may join directly while the person has no paired devices. The first successful join completes the invite. A device that joins again with the same account-server device registration replaces the device it joined as before only while that device has never said hello (its token was lost on the way); once it has, the join is refused, gate `approval`, with the reason: This device has joined already. Add it again with a pairing code from a paired device, or remove it there and join again. A new registration of any device kind is refused while the person has a paired device, gate `approval`, with the reason: This account already has a device here. Approve this one from it, or add it with a pairing code from it. Not replayed by request_id: a retry runs again.

### `person.set_role`

Make a person an owner or a member. The owner decides (trust, settings, people, gates); a member gives work, comments, chats and lends machines. The founder (p1) stays an owner, and so does the last owner (gate `last_owner`). The person's open connections close, and their devices act with the new role from their next login.

### `person.remove`

Remove a person: their devices are revoked, their machines leave and they leave the team at the account server. A person already removed, or never there, is refused, gate settled (removed, the end asked for). Every device of theirs is revoked as device.revoke does (connections closed at once, a lent machine leaves, its agents' sessions there taken back), the codes made for them stop working, and they can no longer log in; the account server ends their membership, devices and open invites. Each AI account kept for them is logged out of every machine with the vendor's own logout and removed, in the background; one a machine may still hold (offline, not heard from since the daemon started, or it did not log it out) stays, kept for them, so no one else's agent uses it, and is tried again while the daemon runs and at its next start. A machine of theirs leaves with them, and keeps its own login. Each turn they held on an open task goes to the owner who removed them, to decide; the task keeps its person. The person stays in people.list as removed, so their past words, tasks and comments still name them. The founder (p1) and the last owner cannot be removed (gate `last_owner`).

### `person.leave`

Leave the team yourself: as person.remove does to you, from a device that joined by your invite. The person calling is removed as person.remove removes them: their devices revoked, this one too, their membership at the account server ended (asked again until it is done, and at the daemon's next start), their AI accounts logged out, and they stay in people.list as removed. Each turn they held on an open task goes to the first owner. The first owner and the last owner cannot leave (gate `last_owner`).

### `github.list`

Each person's GitHub connection on each machine of the team, and the caller's own latest login.

### `github.connect`

Connect your own GitHub account on this machine or another of the team: answers the device page and the one-time code to type there. Runs gh's device login with no terminal in a GitHub folder of the caller's own on this machine; gh keeps the token in that folder, never in the Mac's keychain, and the daemon never reads it. Once the person authorizes at url the connection is theirs, replacing one they had: their agents' sessions on this machine then commit as the account (its name and GitHub noreply address) and push and run gh as it. A person who has not connected one has their agents use the machine's own git and gh; their commits carry the author they set in Handline, else the default of their sign-in. On another machine (`machine`), gh's login runs there and keeps the token in that machine's folder of the person, and their agents' sessions there run as it. The login's end is told by github.list: state waiting, then done, failed with a `reason`, or cancelled; each move of a login, and a connection that comes or goes on any machine, sends people.changed. Refused (gate `role`) for a caller who is no person, and (gate `state`) while a login of theirs waits or when gh is not installed.

### `github.disconnect`

Forget your own GitHub connection on one machine of the team. The machine forgets the token; nothing is revoked at GitHub, and the person's connections on other machines stay. A session of their agents already running there with it is refused by GitHub from then on. A new session there runs as for a person who has not connected one (github.connect). A login of theirs waiting on that machine is cancelled. people.changed is sent once it is gone. Refused (gate `role`) for another person's connection, and (gate `state`) while the machine is offline or when it did not answer, which leaves open whether it is gone. A login not connected there is not_found.

### `workspaces.list`

Every workspace, so a client writes out a workspace key by name and groups agents by it.

### `workspace.create`

Make a workspace on folder (the top of the git checkout it is in, or the plain folder itself, made one with a first commit), with its lead (reporting to the owner, its rules seeded), and start the lead: one operation, answered as agent.create's. Refused before any operation starts: a missing one (not_found, what folder), a name a workspace on the same folder (or with no folder given) has, a plain folder git cannot make a checkout or the home folder (gate state, with the reason). Owner only; an agent proposes one instead. Its lead is kept for the person who calls and runs only on accounts they added; a member makes one only on a machine of their own, once they added an account of their own (gate role, state). The operation has kind workspace.create and its agent is the workspace's name (its lead); its steps and result are agent.create's. A folder another workspace's shares, or a name the rules refuse, fails it with the reason. A start that fails leaves the workspace and its lead registered, so its name is in use: start the lead with session.start, or remove it with workspace.delete.

### `workspace.set`

Rename a workspace, add a folder to it or take one away. Its icon, tint and session mode are settings (setting.set). Keys never change; each agent's workspace/name follows a new name, and the old one no longer resolves. A rename goes through while its agents' sessions run (each is still its agent, and sees the new name at its next fresh start); it is refused (gate state) while an open proposal names one as workspace/name, or for a name the rules refuse or a workspace or person's handle has; the same name is no change. A folder is added after the others (one it has is no change) and refused (gate state) when it is not there or another workspace's folder holds it or is in it; taking one is refused (gate state) while an agent works in it, and taking the default makes the next folder the default. Owner only. At least one of name, add_folder and remove_folder; none is bad_request, field name.

### `workspace.delete`

Delete a workspace: each of its agents is retired as agent.retire retires one, its lead last, and the workspace goes with its last agent. The project folder is never touched. An agent with a session running is handled as agent.retire handles one: a session at its prompt is closed at once, and a turn running is waited for to end (a turn is never cut), up to 10 minutes; one still in a turn then refuses the call (gate state) and nothing is deleted. Nothing is done when any agent has an agent of another workspace under it (gate state), a worktree holds work with no worktree answer (gate dirty, every agent's in worktrees), or a worktree cannot go (gate worktree). While it runs, agent.create and the session methods in the workspace are refused (gate state), all but session.stop and session.interrupt, which only end a session or a turn, and it is refused while one of them is under way. Git or the disk failing part way puts back every retire before it, but not a worktree already removed; the call is refused (gate state) naming the step. Owner only. A workspace already gone is refused, gate settled (removed, the end asked for).

### `workspace.move`

Begin moving a workspace's project to another machine of the team, and answer at once with the move's action (the same row as workspaces.list last_action, state running; a resend of the same request_id answers that row and begins nothing). The move runs on in the daemon: its agents' new turns are held, it waits until none of them has a turn running (a turn is never cut), up to 10 minutes, closes each session at its prompt and lets it go from that machine, copies the project's folders with their worktrees and the worktrees' uncommitted changes to the same paths on the target, and sets the workspace's machine (workspaces.list machine). Its agents' next sessions start there, fresh from their handoffs; its old folders are removed once the workspace is no longer on the old machine. How it went is the action: its state ends done, failed (with said, the reason as the person reads it) or cancelled. A refusal before the first stage (the project's machine or the target offline, the target on another Handline version than the master's, the target already its machine, no folder to move) is stored on an action that has already failed and is answered like any other; an unknown workspace or machine, or a workspace that moves already, is the error alone. With wait true the call is answered only once the move ended, as it was before: with the move's sentence, or the refusal as the error. Git-ignored files of the worktrees (build output, installed packages) are not carried; the folders themselves are, whole. A folder's worktree setup (RepoSetup) does not move with it: a setup is kept for the machine it was set on. Owner only.

### `workspace.move.now`

Tell a workspace's move that is waiting for its agents' turns to end to go on now: each agent still in a turn is stopped as session.interrupt stops it, asked for its handoff note (the ask is never waited on for more than 5 minutes), then its session is closed at the prompt and let go, and the move goes on to copy the project. While this runs the move's stage is stop (done of total agents let go) and it is still cancellable: an action.cancel then ends the move cancelled, the workspace stays on its machine, and the agents it had stopped are started again there, their next session reading the note they wrote. Refused (gate state) when the workspace is not moving. Settled when the move is already stopping its agents (same true) or went on past waiting for them. Owner only.

### `action.dismiss`

Hide a finished action (done, failed or cancelled) from the screen that shows it: it no longer comes as last_action, and the one before it, if any, does. Refused while the action still runs. Owner only.

### `action.cancel`

Cancel a long action that is running and cancellable, whatever its kind: the LastAction `id` that workspaces.list, accounts.list, github.list or agents.list gives. A move ends before its commit with the workspace left where it was, and only the owner may cancel it. A login (account login, or an account added with its login still to come, which is then removed if it was never logged in) is stopped by whoever may use it, and a GitHub connection only by the person whose it is. The action ends cancelled with `said`. Refused (gate `state`) with a plain reason when the action is running but not cancellable (`cancellable` false: a move after it commits, a kind with no cancel). An action that already ended answers settled (outcome its end: cancelled with same true, else done or failed), and nothing is done. An id that is none is not_found, what action.

### `workspace.rules`

The kept rules in force for a workspace, its own beating the machine default's, or with no workspace the machine default's alone. A rule set to 0, empty or false is listed (it still beats the level below) with on false. A rule never set on either is not listed: it is off.

### `team.get`

The caller's team: the agents of its workspace (all of them for a person outside every workspace folder, as the app is), the people, and the other workspaces. Each name is the word the caller uses for that key.

### `proposal.list`

proposals with their diff: what waits for the founder, and what settled recently. Without `state`: every proposal that waits (open and applying) and every settled one (approved, rejected, withdrawn) from the last 7 days, at most 50 of those. Order: the waiting ones first, oldest `created` first; then the settled ones, newest `settled` first. A client counts the dot from `open`, never from `applying`. With `state`, only that state, in the same order, and no 7-day or 50 bound. A proposal whose requested_by is human (the founder's own change) is listed as any other, so a held one shows while it waits. A preferences proposal appears only to the person whose key is in agent, in both the waiting and settled states. The proposal file's states map as: proposed = open; approved = open (an approval whose apply never finished, e.g. a crash between the two: allowing it again applies it); applied = approved; rejected = rejected; withdrawn = withdrawn; enacting and failed are never listed.

### `proposal.decide`

Approve or reject a proposal. An approve whose apply is refused leaves the proposal open with `error`, nothing changed, and the call is refused with the same sentence; approving it again applies it again. The call answers only with the outcome. Approving a change to an agent with a session running holds it (the proposal turns applying) and the call waits until those turns end and the change is applied, then answers what was done, or the refusal; other calls on the connection are answered meanwhile. Past 10 minutes the held change is dropped (withdrawn), nothing is changed and the call is refused (gate state). Refused with gate proposal_changed or settled, carrying the proposal as it is; an applying proposal is refused settled. A secret proposal is approved only by proposal.secret_save: an approve here is refused (gate state); a reject denies it. Only the recipient can approve or reject a preferences proposal. Other owners receive not_found.

### `proposal.apply_now`

Apply a waiting proposal now: for an applying proposal, interrupt the turn of each agent in `waiting_on` (as session.interrupt does), then close the session, apply the change and restart the renamed agent at the next tick, without waiting for the turn to end. The call answers once the change is applied, with what was done, or the refusal; past 10 minutes the held change is dropped (withdrawn) and the call is refused (gate state). Refused with gate settled, carrying the proposal as it is, unless the proposal is applying. Works for every kind a running session can hold: rename, retire, context, link, settings.

### `proposal.stop`

The founder stops the running command of an approved run proposal: its window is closed and the run ends stopped; the proposing agent is told. Refused (gate role) for anyone else, and (gate state) when the proposal is not kind run, its command is not running, or its window is no longer the command's.

### `groups.change`

Change a workspace's groups by one op: make, move, rename, remove or reorder. It applies at once. The owner's, or any agent's of that workspace: an agent of another is refused, gate not_self, and another person, gate role. Refused, gate state, for a name another group has, an agent of another workspace, a seat, a group that is gone, and an order that does not name each group once. No agent is restarted or told.

### `groups.undo`

Take back one change to a workspace's groups, if what it changed still stands as it left it. The undo is a change of its own. Refused, gate state, for a change already undone or one a later change built on (an agent it moved has moved since). Callers as groups.change.

### `groups.changes`

The changes to a workspace's groups, newest first. An agent reads only its own workspace's (refused, gate not_self).

### `team.templates`

The team templates shipped with Handline: whole teams to start from, each with its agents, their suggested schedules and the smallest plan that runs it, and the job templates they are built from. The same for every user: shipped as data, never written by a person or an agent. Small enough to arrive whole, so a client searches it itself.

### `team.suggest`

The shipped team template closest to what a workspace's folders make, by rule and no model: marker files in each folder and its subfolders (those with a session in the last 30 days, else all) give what they make, and the template making most of it wins, a tie going to the one with fewest extra tags, then one with a reviewer when the person uses a review subagent, skill or command, then the fewest agents. Nothing found gives the smallest team. Worked out on each call, stored nowhere.

