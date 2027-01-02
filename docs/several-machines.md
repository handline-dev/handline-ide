# Several machines: one main computer and its machines

The **main computer** is the one daemon that keeps the board and decides. A **runner** is a machine lent to the main computer: it runs
the agents the main computer sends it and keeps nothing of the board. The main computer's own machine runs agents too. A **person**
connects with the app and may lend their machine or only connect. Every Mac, server, phone and browser is a **device**,
added the same way and listed in Settings > Devices. A main computer and its runners are a **team**, with a name
(`cluster_name`, two random words at the first start, renamed by the owner).

## The shape

The board (tasks, comments, blockers, turns, chat, requests, the team, agents' memory and handoffs, usage) lives in one
SQLite database on the main computer. Every runner and app reads and writes it through the main computer's API, over the network the
daemon serves (Tailscale).

A runner is the daemon in runner mode: no board, a local socket for its own agents, and an API the main computer drives
(`go/internal/runner`; the main computer's side is `go/internal/nodes`). The main computer decides everything that needs the board
(which task, agent and account) and sends the runner one concrete step at a time: open this terminal with this
command in this folder, press these keys, show this pane, stop that session. The runner does it and reports back (hooks,
transcript usage, the terminal's screen, its load). An agent's `hl` calls on a runner go to the runner's local socket;
the runner proves which agent is calling (the caller descends from a session it launched) and forwards the call to the
main computer.

| Duty | Who |
|---|---|
| Keep the board; pick the task, agent and account; triggers, timeouts, deliveries; build the launch | main computer |
| Open and stop terminals, press keys, capture the screen | the runner the session is on |
| Keep a project's folder, the repo itself; make, reuse and prune its agents' worktrees there as the main computer asks | the machine the project is on |
| Bring the agent's memory and the shared skills down at launch, send memory changes up; record hooks and usage | that runner |
| A command's lease (`hl use`) on a runner: the main computer grants it, the runner holds it for the command and gives it back when the command's process is gone (after a runner restart, the main computer's ceiling ends it) | that runner |
| Keep a copy of the board, up to a minute behind | each shared runner |
| Keep a copy of each open task's commits under a local ref of its claim in the project's repository, never pushed; when the workspace lives on another machine, keep it in the main computer's work mirror instead. An agent on this machine commits to it at once; one on a runner reports its commit in each heartbeat and the main computer pulls only what it lacks as a git bundle, over a direct link only (not the relay, nor held on cellular data, below), again when the link is replaced. The ref goes when the task closes | main computer |
| Mirror those refs from the main computer into a bare repository, so a machine that becomes the main computer still holds them | each shared runner |

When a running task moves from an online device, Handline tries to carry its uncommitted edits along with the copied commit. It keeps an
optional snapshot under a private ref on the main computer until the task closes; this ref is neither pushed nor included in the shared
mirror. The destination restores those files as uncommitted edits only on a clean worktree. Ignored files, secret paths, new files over
10 MiB and nested repositories stay on the source. A merge or rebase in progress, an unavailable device or a failed capture or transfer
leaves the edits there and does not stop the task moving. The task note and the agent's first prompt say what happened.

## 1. Machines of the team

1. A machine joins with the link from Connect a device: the Mac app's Join with a link, or `hl device join <link>` on a
   machine without the app. It belongs to the person whose code it redeemed and comes in unshared, with no choice to make.
   A joined machine has one board, the team's: its daemon starts again in runner mode and sets its own board aside,
   unchanged and not merged. The Mac app's first join with a link does this to this Mac's own home, as `hl device join`
   does, and adds each of its workspaces to the team as a project on this Mac (same folder and name, one at a time until
   all are in, also across a quit). A Mac that is already in a team, or is the main computer of others' machines, runs
   each further team in an engine of its own (a daemon in runner mode, in a home of its own). A person invite (section
   5) always runs the invited team in an engine of its own and leaves the person's own board as it was. Leaving the
   team the own home joined removes only its credential, and the daemon starts again on the board it set aside. A phone
   or a browser joins too.
2. **Shared or not** is the one thing a device's person sets about whose work it takes (Shared, below). A machine has no
   On or Off: what stops a start on it is that it is offline, on a Handline too old or too new, without the login or CLI,
   out of usage, or busy. The main computer's own sessions are taken back only when its device is revoked, its
   person leaves the team, or a person moves its workspace off it while it is offline (section 3).
3. **Starts held:** the daemon alone decides whether work can start anywhere and says why not in one place,
   `daemon.status` `starts_held`: `hold` while new work is paused (`daemon.pause`, the owner's). A waiting agent's status
   gives the same reason. An agent whose workspace's machine cannot take its session waits, its status naming that machine
   ("MacBook Air is offline", "Mac mini is at its CPU limit"), and a person's message to it waits too (section 7).
4. **What stops a machine:** `node.status` lists every machine, with its load, agents and version from its
   newest heartbeat, the main computer's own as any other's; `devices.list` keeps only what was paired. `blockers` is the answer
   placement gives each agent whose workspace is there, one row a reason with the agents it stops: no login of their
   vendor, their CLI not installed, a Handline too old (or too new) for the main computer's, none of their accounts able to start, the
   CPU limit or memory pressure, a move under way; and commits not copied to the main computer yet. A row that stops every agent of the team says so (`all`).
5. **Accounts:** a runner uses the accounts logged in on it; the main computer's logins are never copied. An account
   logged in on two devices is one account, and its sessions on both count. A Claude login is known by its email; a Codex
   login's is not read, so the app logs each account in to a folder of its own there, and one made on the machine by hand
   is no account. An account removed is logged out of every machine the app logged it in on, one that is offline once it is
   back, and an account added later under its name never has the login it left.
   On a Mac joined to several teams, engines for different Handline accounts keep their AI logins in their own homes.
   Engines for the same Handline account use the Mac's account folders. If either account is unknown, they still use those folders.
   A new ownership key takes effect when the runner starts again. A session already open keeps its login path.
   An engine made the main computer keeps the paths it used for its existing logins. Leaving a team logs out the engine's
   own AI accounts before deleting its home.
   One machine asks a Claude account's usage; a Codex account's is read on every machine it is logged in
   on, whose files hold only the turns taken there, and the figures the vendor gave last stand.
6. **Heartbeat:** a runner sends one when its link comes up, then 15 s after each answer, so one is in flight at a time:
   its load, its accounts with their newest usage readings and sessions, the sessions it runs with the servers each agent's
   processes listen on (an agent's view lists them from it), what it has (agent CLIs,
   MCP servers, Xcode and simulators), its Handline version and its wire (`go/internal/runner/wire.go`: `Wire`, what it speaks on
   the link to the main computer, and `MinWire`, the oldest it still serves; the answer carries the main computer's). A runner on
   another version takes work like any machine while the two are compatible, each one's `Wire` at least the other's `MinWire`;
   below that floor it takes no new session, and what runs there finishes. A call a newer main computer needs of a runner checks
   that runner's `Wire` and is refused plainly ("update it first") while the runner takes all other work. One of the main
   computer's OS and architecture takes the main computer's own build (`node.build.read`, sha256 checked) and starts again on it:
   a machine of the owner's whose app installs no release (a server) by itself once no agent turn runs there, within the window or
   below the floor alike; any machine at its Update (`device.update`), which it takes at once.
   **Only a device's own person updates it,** and the agents that work for them; no owner updates another person's, the main
   computer included. **Each machine follows the main computer, never ahead and never back.** By itself, a joined machine updates
   only once no agent turn runs there and its app says it may (`may_install`: its switch is on and no window is open; a machine
   with no app counts as yes). A Mac app installs the main computer's release (`node.heartbeat`'s `app_update`), never its own
   channel's newest, and takes no build besides. A Mac below the floor takes no new task and waits like any other. The main
   computer goes up to the team's newest release (its build, what its channel has, what each Mac's app runs) by itself once its
   app allows it, turns or not. One press reaches all of the presser's machines: the main computer first when it is theirs, the
   others once it runs another version, one offline once it is back. The update channel is the team's one setting
   (`update_channel`), set by an owner; the main computer's Mac app follows it.
7. **Projects:** a workspace runs on one machine, its `machine` (a node id, in `workspaces.list`): a new workspace is
   made on the main computer's own unless the person picks another (`workspace.create` and `folder.clone` take `machine`; the folder
   check, the new folder, git init and the clone run there, over `runner.project`). Its folder is on that machine and is its repo: the worktrees of its agents are made, reused and
   pruned there from that folder, and nothing of it is cloned to another machine, so a project needs no remote. The main computer
   reads its git there too (a task's commits and change, the handoff's change line, the land check, the Requests diff,
   prune decisions): `gitrun.Place` sends each git run to the machine whose workspace folder, or worktrees folder, holds
   the path, and with that machine offline the read says so ("MacBook Air is offline"). Its files are read and written
   there the same way (`fileon`, over `runner.file`): the file view and editor, the shared docs and their watch, the @ menu's
   file list, and the untracked files of the Desk diff.
   **Move to** (`workspace.move`, both machines online, the target's wire compatible with the main computer's) moves a project: its agents' new turns are held, the move waits
   until none has a turn running (up to 10 minutes), closes each session at its prompt and lets it go from that machine, copies
   the folders whole and each worktree as git keeps it plus its uncommitted changes (git-ignored files of a worktree stay behind)
   to the same paths on the target, and sets `machine`; the agents' next sessions start there from their handoffs. A path already
   there, or a copy that fails, leaves the project where it was. The old folders are removed once the first session there started.
8. **How much it gives:** a CPU limit per device, the main computer's own included: 25, 50, 75 or 90 % of the whole machine, 90 for
   a device with none set, set by its person (the `cpu_limit_pct` setting; an agent's change takes the founder's OK). Nothing
   new starts on a machine at or over it (section 7). A device that is not shared also says where it comes for its own
   person's tasks (the `own_tasks` setting, section 7).
   A Mac also takes nothing new while macOS says its memory is under pressure (the warning or critical level of
   `kern.memorystatus_vm_pressure_level`, the yellow or red graph in Activity Monitor). There is no setting for it.

## 2. Agents and sessions

An agent (name, role, memory, handoff, place in the team) lives on the main computer. Its sessions open on its workspace's
machine and nowhere else (section 7); an agent on no workspace's roster runs on the main computer. Attachments are sent with the message that names them. The simulators and emulators an
agent booted on a machine shut down 10 minutes after its last session there, unless a person watches one. The
app attaches to a runner's terminal through the main computer, which relays the bytes.

## 3. A runner goes offline

- **Offline:** 60 s without a heartbeat, or 60 s after its link ended. Nothing new starts there. Its sessions stay its
  own however long it is away: a Mac that slept wakes with its agents in their conversations.
- **Reclaim:** only when a person moves the runner's workspace off it while it is offline, its sessions of that
  workspace are taken back; each task in progress gets a comment naming the remote branch that holds its newest commit,
  read from the remote at that moment. A revoked device, and a machine whose person leaves the team, are reclaimed at
  once.
- **Return:** sessions the runner still holds that were taken back are stopped, and any uncommitted or unpushed work in
  their worktrees is committed to a `rescue/<agent>-<date>` branch kept in the project's repository on that machine, never pushed.
  The runner lists it in its heartbeats (`rescued`, kept in `rescued.json`) until the main computer has copied it to the ref of the
  claim the agent's work was last reported for (`refs/handline/work/<task>-<claim>`, over a direct link only) and says so
  (`rescue_held`), so nothing is lost and nothing runs twice.
- **Removed:** a runner whose device token the main computer refuses (revoked, or replaced by a second join of that machine)
  dials no more: it rescues and stops its sessions the same way and marks its home removed, naming the team and the
  worktrees whose work is held only there. A home whose join set its own board aside then leaves: the main computer's
  credential, its place on the relay, the copy of the team's board and the runner's files go, and the daemon starts
  again as the main computer of the board it set aside. Any other home (the Mac app's engine for a team) only stops; the app
  drops that engine, keeping its home on disk only while it holds work the main computer has not copied.

## 4. The main computer moves

- **The copy** (`go/internal/boardcopy`): Litestream, as a library inside the main computer, writes each committed change of the
  board to `<home>/board-copy`; each shared runner pulls what it lacks every second (`node.copy.pull`),
  saying only where its copy is (its snapshot and the last change it holds), so a pull stays small however much it holds.
  A runner pulls a snapshot only when it has none or was away longer than the main computer keeps changes (12 to 24 hours);
  otherwise it pulls only the changes after the ones it holds, compacted per minute (so its copy is up to a minute behind,
  for about a quarter of the bytes of each change), and folds them into its own snapshot once they grow as large.
  Over the relay it pulls nothing and its copy falls behind until the link is direct again.
  `node.status` shows per runner when its copy last held the main computer's last minute. An unshared runner, an owner's
  included, keeps none: its pulls are refused and it deletes what it kept. `data.status` lists the main computer and each
  shared machine with its copy (live, behind, paused over the relay or held on cellular data, or stopped past what the main computer keeps), and says
  whether another machine could be shared and keep one. The copy is only ever restored, never read from.
- **The limit on cellular data:** a runner's heartbeat says when its Mac's network is marked by the system as cellular data
  (a phone's hotspot or tether) or in Low Data Mode (`metered`, `low_data`). While the machine's `cellular_limit` setting is on
  (the default, set by its own person), the main computer then sends it no board copy, store copy or task commits, decided in one place (`Registry.Held`; the runner learns the setting from its heartbeat's answer and does not
  ask). Off, those use cellular data too. It lifts nothing the relay limits. The main computer's own link is not limited.
  `node.status` says for each machine whether it is on the relay (`relayed`), which mark it has (`metered`) and the setting.
- **Shared** (`docs/design/data-policy.md`): a machine is shared once its own person turned Share on and an owner approved it
  (an owner's own press is the approval; `device.share_asks` and `device.share_decide` are the others'). What was asked and
  answered is kept in the protected store and told to the shared runners in each heartbeat. Whose work a machine takes is read
  from that Share, the main computer's too. The main computer keeps the data whatever its Share says, and its Share is turned
  off unless its person may make another shared machine the main one (their own, as an owner): then with the move to
  it, in one call (`device.make_master` `stop_sharing`), written off by the new main computer as it starts.
- **Taking over, by hand:** Make main on a device's page, or `hl node promote` on a shared machine. With the
  main computer reachable, it stops its writes, waits until the copy has them all and hands over, losing nothing. Without it,
  the runner restores its copy and starts as the main computer; up to the last minute of writes is lost. Either way the
  **main computer number** goes up by one.
- **Taking over by itself:** a machine takes over with no one asking when all of these hold: the main computer has not been seen for
  two minutes; the relay, reached from this machine, shows no main computer answering (a laptop that lost its own network cannot reach
  the relay either, so it never makes itself the main computer); and this machine keeps a copy, is on the relay, and holds the freshest copy
  among the machines on it that keep one, the highest machine id on a tie. A machine that waits to take over is on the relay only while it dials, so for each holder with a fresher copy a machine also waits three minutes more, even when it does not see that holder. A machine whose Handline is too old to open the board is
  not on the list, and Make main on it is refused until it is updated; one that is behind but can open the board takes over like any. Each machine reads the list of copy holders the main computer's
  last heartbeat gave it, so all name the same one (two lists a heartbeat apart may name two; the higher machine id then stays master and the other sets its board aside, losing at most that minute); it reads the relay again just before it takes over. A main computer that was only cut
  off asks the shared machines each heartbeat (and at once after a long pause), finds the higher number and joins it as a runner.
- **Where a computer stands** is one record in its protected store (`go/kit/joined`), written whole at each step and read at every
  start; each step is one of these, by its event, and any other is refused. A move that does not finish says why on the make main
  action of the computer that was to take over.

  ```mermaid
  stateDiagram-v2
    Main --> Stopping: handover_asked
    Stopping --> LastCopy: stopped
    LastCopy --> HandingOver: copied
    HandingOver --> Joined: took_over
    Stopping --> Main: failed
    LastCopy --> Main: failed
    HandingOver --> Main: failed
    HandingOver --> Checking: no_word, restarted
    Stopping --> Checking: no_word, restarted
    LastCopy --> Checking: no_word, restarted
    Checking --> Checking: restarted
    Checking --> Joined: newer_found
    Checking --> Main: none_found
    Main --> Joined: newer_found
    Joined --> TakingOver: take_over
    TakingOver --> TakingOver: restored
    TakingOver --> Main: started
    TakingOver --> Joined: failed
  ```

  A computer in `checking` takes no write. It asks the shared devices for a main computer above it for a minute from its start or wake,
  and is the main one again only when a last ask after that minute finds none.
- **One main computer:** runners and apps obey only the highest main computer number they have seen. A runner whose link drops asks
  each shared machine it was told of and joins the main computer with the highest number. An old main computer that comes
  back learns the higher number, becomes a runner with its own device, and sets its board aside unchanged.
- **Apps** keep the list of the owner's machines and their device token; when the main computer is unreachable they redial
  that list, pinning each certificate, and connect to the main computer with the highest number.
- **Where the main computer lives:** on a device that stays on. A laptop main computer that sleeps stops new work everywhere until it
  wakes or the owner moves the main computer.

## 5. People

The owner decides (trust, settings, people, gates); a member gives work, comments, chats and may lend machines. Each
person has their own devices. A turn that waits on a person names that person.

- **Invite:** an owner picks a role and gets one link (`person.invite`), made at the account server and good for 7 days;
  they type no name. Their own name is asked first, the first time (`person.rename`). The main computer must be signed in.
- **Join:** the invited device signs in at the account server with the link's ticket, which binds it to that person, and
  calls `person.join` over the relay. The main computer asks the account server which person that device is, checks the key it
  proved on the relay, names the person on their first device (`name`) and pairs the device as theirs. The handle is made
  from the name (its ASCII letters, else the sign-in email's local part), unique among people, agents, workspaces and the
  reserved words, with a number on a clash. A person renames only themself.
- **Remove:** `person.remove` revokes the person's devices (their machines leave as a revoked device's do), ends their
  membership at the account server, and gives each turn they held on an open task to the owner who removed them; their
  tasks keep their name.
- **Leave:** a person who joined by an invite leaves from their Mac's Leave: `person.leave` takes them out as a removal
  does, their turns going to the first owner, and the Mac ends their membership at the account server itself too
  (`hl device leave`), for a main computer that is not on.

## 6. What the app reads

`node.status` and the `nodes` topic (the main computer, each runner with its person, online or offline, load, accounts,
sessions, its copy's lag); what stops each machine taking work, its CPU limit (`cpu_limit_pct`) and where it comes for its person's tasks (`own_tasks`);
each machine's CPU busy (`load.cpu_pct`: every process's CPU over its cores, the figure the status
bar's load list shows for This Mac and the one its limit is checked against); why starts are held (`daemon.status`
`starts_held`); under a runner, each agent of its workspaces that cannot start there now and why (`lacks`); each
workspace's machine (`workspaces.list` `machine`); `node.promote`; the main computer number on every reply.

## 7. Placement (`go/internal/placement`)

- **One machine:** a session starts on the machine of the task it is for (`tasks.device`), kept once. A task opened on This
  device (`task.new` `this_device`) names the machine it was given from; else the device a person picked for the agent
  (below), and else it is placed when its session is first
  asked for, for the person the session runs for (who took the task over, else the agent's owner), on the first device
  of one list that can start it:
  1. their own devices that are not shared and that they put first (`own_tasks` `first`);
  2. the devices shared with them (`Share.Allows`);
  3. their other devices that are not shared (`when_full`, the default), the workspace's own first.

  Another person's device that is not shared is never on the list, the workspace's machine included, and neither is a
  device that is not shared and set to `picked`. A shared device's `own_tasks` counts for nothing. Within a step, one
  holding the workspace goes first, then the least busy; a device can start it while it is online, has the CLI and their
  account's login, holds the workspace or can get a copy, and is not busy. When none can, the task waits and
  keeps no device, and the first that can takes it: `devices_busy` when one is stopped only by being busy (a person's
  message or force start passes it), `devices_picked` when their devices take tasks only when picked,
  `devices_closed` when no device is open to them, else the reason of the first on the list, naming it (a login there
  clears "no login there": the start gate reads the reported logins each time). The workspace's own machine, taken at the
  third step when the list holds no other, is not kept on the task, so the task goes where the workspace goes. An agent with no
  task and no pick starts where its last conversation ran, while that device can take it and is open to its person; else on the
  first of the same list that can take it now and holds the workspace; else on the workspace's own machine, busy or not, when it
  is open to them. It never waits for a shared device to have room. A workspace that names no machine is on the main
  computer's own.
- An idle session moves before its next unplaced task when the chosen device is shared, put first, or the workspace's own device with room.
- **Where an agent is:** while its session is open, the device that session runs on, whatever device its task keeps
  (`tasks.device` says only where a start would go); the menus, a move's source and the task's Runs on read it. A task
  handed to another agent lets go of its device unless a person chose it: the new agent's session, else its pick, else the
  placement says where it runs.
- **The device a person picks** (`agent.device.move`, read with `agent.places`; `agents.device_pick`): only the person the
  agent works for picks, any device of their own or shared with them, at its CPU limit or not. It stays until they pick
  another or Automatic. The turn under way ends first, however long; then the conversation closes and opens there from the
  handoff, and for an agent holding a task it is that task's move, which the task keeps. The agent's later tasks start there
  too unless they keep a device of their own. A pick that is offline or cannot start holds the agent there with the reason;
  nothing moves it by itself. A device that leaves the team clears it, and a helper does not inherit it.
- **Automatic** takes the choice away and moves nothing while the device is online; off a device that is offline or gone it
  moves the work to the first device that can take it. Chosen on a task (`task.move` `automatic`), it is that task's own
  choice: the task no longer goes by its agent's pick (`tasks.device_auto`), until a person chooses a device for it.
- **A copy of the workspace on each machine its tasks run on:** a task placed on a machine other than its workspace's has the workspace's
  folders cloned there from their remotes (`go/internal/wscopy`, rows in `workspace_copies`), each into a folder of its own name
  per machine, so desks of two machines never share a path. It is a level trigger: every pass clones what an open task's machine
  lacks, a failed clone is shown as the task's wait and tried again when the machine reconnects or the workspace's remotes change, and a copy is never removed. A workspace with a
  folder that has no remote cannot be copied, so such a machine is not picked. An agent's project (`DiskOf`, the worktree pool's repo)
  is the machine and folder of its open task, else its workspace's.
- **When it waits:** while that machine is Off, offline (no link), or lacks what the agent needs (none of its accounts
  logged in there, its vendor's CLI not installed), the start waits and the agent's status names the machine. While it is
  busy (at or over its CPU limit, or a Mac under memory pressure) it waits too, but only while an agent on that machine is mid-turn or a start was just picked for it, and a
  person's force start or message passes that hold. A turn for a session already open is never held. CPU busy is every process's CPU over the machine's cores (`procload`), from
  the main computer's own sampler and each runner's heartbeat; a session picked for a machine whose terminal is not open yet
  counts as using what its open sessions use on average. The memory
  pressure level (`sysres`) comes the same way; a runner too old to send it, and a Linux machine, hold nothing by it. Running work is never stopped.
- An agent's own tools (MCP servers, build tools) are never checked per device: a session gets the shared MCP config as
  it is, and a server whose program is missing there does not start. `hl browser` and `hl sim` ship with Handline, and
  Handline installs its own skills into the shared skills folder every account sees, which runners receive.

## 8. An agent's servers (`/port`)

- **What it carries:** every door of the main computer, loopback included, serves `/port?node=<id>&port=<n>`: one WebSocket of
  binary frames carrying one TCP connection to a server an agent listens on, so a page an agent serves on `localhost`
  opens on any device of the team. Bytes are copied both ways as they come, with no buffer past each write, and either
  end closing closes both.
- **Who may open what:** a live paired device of the team, its token in `Authorization: Bearer <token>` (the main computer's
  own Mac uses the device token its app paired for itself); a browser page of another origin is refused, as on `/rpc`,
  except one an owner's machine served at its door (the main computer it opened, before the main computer moved here), and so is
  any page that reached the door under a host that is not this machine's (an IP, `localhost`, a host or Tailscale name it serves,
  `-advertise`, a name of its certificate): another name's DNS led it here.
  An owner's device opens any agent's server; another person's only one of an agent whose session is theirs (their own agent,
  or their seat of another person's), as its terminal is, and on a runner only one its heartbeat lists for such an agent.
  Only a port an agent's process of the main computer's home listens on opens: one under its terminal, one whose `HANDLINE_HOME`
  is that home, or one that descends from a session it recorded. An agent's name alone proves nothing, so a machine lent
  to a team opens only that team's agents' servers, never another team's, its own person's or any other port. A
  server started since the last read of the sockets (every 15 s) opens: a miss reads them again first. Another program
  listening on the same port at the address the dial takes (127.0.0.1 or ::1) or at the agent's own is refused, since it
  would answer instead. Not covered: an agent that stops listening while its process lives, and another program that
  takes the port before the next read.
- **A runner's server** opens through the main computer: the main computer calls `runner.port.open {id, port, machine}` on the runner's link,
  the runner checks the port against its own tracker (read again on a miss), dials the server, then dials the main computer's
  door back at `/port?back=<id>` with its own device token, and the main computer joins the viewer's WebSocket to that one,
  frame by frame. Only the runner the id was asked of takes it, once; a back-dial that does not come within 10 s refuses
  the viewer. The link itself carries no bytes of it, since its terminal stream may drop bytes for a lagging client.
- **Refusals** are an HTTP status and a one-line reason before the upgrade: 401 no live device token, 403 another
  origin than this door's or an owner's machine's, a host that is not this machine's, a server of an agent whose session is another person's (or, on a
  back-dial, a token not that runner's), 404 no agent's server on that port, a machine not in the
  team, or a back-dial id nobody waits for, 409 another program on that port and address, 502 nothing answers at the
  port, 503 the runner is offline, 504 no back-dial in time.

- **Recorded running servers:** an owner's paired device opens `/running?id=<node>/<thing>&address=<address>&port=<n>`
  as one binary WebSocket. The id, address and port come from the same `running.list` row. The node holding that tree
  verifies the listener, connects using a local source address, then reads sockets and process identities again before
  the WebSocket opens. A runner uses `runner.running.open` and the same one-use `/port?back=` connection. An older runner
  refuses the new method rather than opening a port by itself.
- **Recorded-server refusals:** 400 invalid id, address or port; 401 no live device; 403 not an owner, wrong origin or
  same-network-only; 410 the recorded tree or listener is gone; 409 it changed or another process may answer; 501 the
  runner needs an update; 502 no server answered; 503 the device or process check is unavailable; 504 the runner did
  not answer or connect back in time. The client treats a missing door as a main-computer update. Link-local IPv6 has no
  interface in the recorded row and is refused. Only TCP is carried; the server need not speak HTTP.
- **Limits:** checks bracket the TCP connection but cannot prove which process accepted it. A hostile local process could
  temporarily take and return the address between reads. Socket listings may omit other users' processes, and a process id
  reused within its recorded start second cannot be distinguished.
