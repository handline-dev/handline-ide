# Several machines: one main computer and its machines

The **main computer** is the one daemon that keeps the board and decides. A **runner** is a machine lent to the main computer: it runs
the agents the main computer sends it and keeps nothing of the board. The main computer's own machine runs agents too. A **person**
connects with the app and may lend their machine or only connect. Every Mac, server, phone and browser is a **device**,
added the same way and listed in Settings > Devices. A main computer and its runners are a **cluster**, with a name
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
| Keep a copy of each open task's commits under a local ref of its claim in the project's repository, never pushed: an agent on this machine commits to it at once; one on a runner reports its commit in each heartbeat and the main computer pulls only what it lacks as a git bundle, over a direct link only (not the relay, nor held on cellular data, below), again when the link is replaced. The ref goes when the task closes | main computer |
| Mirror those refs from the main computer into a bare repository, so a machine that becomes the main computer still holds them | each shared runner |

## 1. Machines of the cluster

1. A machine joins with the link from Connect a device: the Mac app's Join with a link, or `hl device join <link>` on a
   machine without the app. It belongs to the person whose code it redeemed and comes in **On**, with no choice to make.
   A joined machine has one board, the cluster's: its daemon starts again in runner mode and sets its own board aside,
   unchanged and not merged. The Mac app's first join with a link does this to this Mac's own home, as `hl device join`
   does, and adds each of its workspaces to the cluster as a project on this Mac (same folder and name, one at a time until
   all are in, also across a quit). A Mac that is already in a cluster, or is the main computer of others' machines, runs
   each further cluster in an engine of its own (a daemon in runner mode, in a home of its own). A person invite (section
   5) always runs the invited cluster in an engine of its own and leaves the person's own board as it was. Leaving the
   cluster the own home joined removes only its credential, and the daemon starts again on the board it set aside. A phone
   or a browser joins too, and has no switch.
2. **On · Off**, one switch per Mac or server, the main computer's own machine included, set by that device's person, or
   switched Off (the `on` setting, `hl settings set on false --device <node>`; an agent's change takes the founder's OK, as every setting's does). On takes new work. Off starts nothing new there: a turn in progress finishes, and the next
   session of an agent of a workspace on that machine waits until it is On again. The main computer's own machine Off keeps the
   board. Its sessions are taken back only when its device is revoked, its person leaves the cluster, or a person moves
   its workspace off it while it is offline (section 3).
3. **Starts held:** every machine may be Off. The daemon alone decides whether work can start anywhere and says why
   not in one place, `daemon.status` `starts_held`: `hold` while new work is paused (`daemon.pause`, the owner's), or
   `no_device_on` while every machine is Off. A waiting agent's status gives the same reason, and with no machine On
   even a person's message waits, since nothing could run it. An agent whose workspace's machine cannot take its session
   waits, its status naming that machine ("MacBook Air is set to Off", "Mac mini is at its CPU limit"), and a person's
   message to it waits too (section 7). The hold keeps each machine's switch;
   `daemon.resume` while no machine is On also switches one On: the caller's, or the main computer's own from a phone or a
   browser.
4. **What stops a machine:** `node.status` lists every machine, On or Off, with its load, agents and version from its
   newest heartbeat, the main computer's own as any other's; `devices.list` keeps only what was paired. `blockers` is the answer
   placement gives each agent whose workspace is there, one row a reason with the agents it stops: no login of their
   vendor, their CLI not installed, a Handline too old (or too new) for the main computer's, none of their accounts able to start, the
   CPU limit, a move under way; and commits not copied to the main computer yet. A machine is refused On only by a row that stops every
   agent of the team (`all`).
5. **Accounts:** a runner uses the accounts logged in on it; the main computer's logins are never copied. An account
   logged in on two devices is one account, and its sessions on both count. A Claude login is known by its email; a Codex
   login's is not read, so the app logs each account in to a folder of its own there, and one made on the machine by hand
   is no account. An account removed is logged out of every machine the app logged it in on, one that is offline once it is
   back, and an account added later under its name never has the login it left.
   On a Mac joined to several clusters, engines for different Handline accounts keep their AI logins in their own homes.
   Engines for the same Handline account use the Mac's account folders. If either account is unknown, they still use those folders.
   A new ownership key takes effect when the runner starts again. A session already open keeps its login path.
   An engine made the main computer keeps the paths it used for its existing logins. Leaving a cluster logs out the engine's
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
   computer goes up to the cluster's newest release (its build, what its channel has, what each Mac's app runs) by itself once its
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
   **Move to** (`workspace.move`, both machines On and online, the target's wire compatible with the main computer's) moves a project: its agents' new turns are held, the move waits
   until none has a turn running (up to 10 minutes), closes each session at its prompt and lets it go from that machine, copies
   the folders whole and each worktree as git keeps it plus its uncommitted changes (git-ignored files of a worktree stay behind)
   to the same paths on the target, and sets `machine`; the agents' next sessions start there from their handoffs. A path already
   there, or a copy that fails, leaves the project where it was. The old folders are removed once the first session there started.
8. **How much it gives:** a CPU limit per device, the main computer's own included: 25, 50, 75 or 90 % of the whole machine, or no
   limit (the default), set by its person (the `cpu_limit_pct` setting; an agent's change takes the founder's OK). Nothing
   new starts on a machine at or over it (section 7).

## 2. Agents and sessions

An agent (name, role, memory, handoff, place in the team) lives on the main computer. Its sessions open on its workspace's
machine and nowhere else (section 7); an agent on no workspace's roster runs on the main computer. Attachments are fetched from the main computer when an agent opens one. The simulators and emulators an
agent booted on a machine shut down 10 minutes after its last session there, unless a person watches one. The
app attaches to a runner's terminal through the main computer, which relays the bytes.

## 3. A runner goes offline

- **Offline:** 60 s without a heartbeat, or 60 s after its link ended. Nothing new starts there. Its sessions stay its
  own however long it is away: a Mac that slept wakes with its agents in their conversations.
- **Reclaim:** only when a person moves the runner's workspace off it while it is offline, its sessions of that
  workspace are taken back; each task in progress gets a comment naming the remote branch that holds its newest commit,
  read from the remote at that moment. A revoked device, and a machine whose person leaves the cluster, are reclaimed at
  once.
- **Return:** sessions the runner still holds that were taken back are stopped, and any uncommitted or unpushed work in
  their worktrees is committed to a `rescue/<agent>-<date>` branch kept in the project's repository on that machine, never pushed.
  The runner lists it in its heartbeats (`rescued`, kept in `rescued.json`) until the main computer has copied it to the ref of the
  claim the agent's work was last reported for (`refs/handline/work/<task>-<claim>`, over a direct link only) and says so
  (`rescue_held`), so nothing is lost and nothing runs twice.
- **Removed:** a runner whose device token the main computer refuses (revoked, or replaced by a second join of that machine)
  dials no more: it rescues and stops its sessions the same way and marks its home removed, naming the cluster and the
  worktrees whose work is held only there. A home whose join set its own board aside then leaves: the main computer's
  credential, its place on the relay, the copy of the cluster's board and the runner's files go, and the daemon starts
  again as the main computer of the board it set aside. Any other home (the Mac app's engine for a cluster) only stops; the app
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
  (the default, set by its own person), the main computer then sends it no board copy, store copy or task commits and places no
  heavy run there, decided in one place (`Registry.Held`; the runner learns the setting from its heartbeat's answer and does not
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
  among the machines on it that keep one, the highest machine id on a tie. A machine whose Handline is too old to open the board is
  not on the list, and Make main on it is refused until it is updated; one that is behind but can open the board takes over like any. Each machine reads the list of copy holders the main computer's
  last heartbeat gave it, so all name the same one (two lists a heartbeat apart may name two; the higher machine id then stays master and the other sets its board aside, losing at most that minute); it reads the relay again just before it takes over. A main computer that was only cut
  off asks the shared machines each heartbeat (and at once after a long pause), finds the higher number and joins it as a runner.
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
sessions, its copy's lag); each machine's On · Off, what stops it taking work and its CPU limit (`cpu_limit_pct`);
each machine's CPU busy (`load.cpu_pct`: every process's CPU over its cores, the figure the status
bar's load list shows for This Mac and the one its limit is checked against); why starts are held (`daemon.status`
`starts_held`); under a runner, each agent of its workspaces that cannot start there now and why (`lacks`); each
workspace's machine (`workspaces.list` `machine`); `node.promote`; the main computer number on every reply.

## 7. Placement (`go/internal/placement`)

- **One machine:** a session starts on the machine of the task it is for (`tasks.device`), kept once. A task opened on This
  device (`task.new` `this_device`) names the machine it was given from; any other is placed when its session is first
  asked for, on a machine shared with the person who gave it (Share this Mac, `Share.Allows`), one where their account is
  logged in before one where it is not, then the least busy. It waits on a machine with no login of theirs with the one
  reason "no login there", which every agent waiting on that machine shares and a login there clears: the start gate reads
  the machine's reported logins each time, so a login made while the daemon was down releases them. With no machine shared
  with the assigner, or no task, a session starts on its workspace's machine, and a workspace that names none is on the
  main computer's own. Heavy runs (`hl use heavy`) still count any machine that does not share with nobody, whoever it
  is shared with.
- **A copy of the workspace on each machine its tasks run on:** a task placed on a machine other than its workspace's has the workspace's
  folders cloned there from their remotes (`go/internal/wscopy`, rows in `workspace_copies`), each into a folder of its own name
  per machine, so desks of two machines never share a path. It is a level trigger: every pass clones what an open task's machine
  lacks, a failed clone is shown as the task's wait and tried again when the machine reconnects or the workspace's remotes change, and a copy is never removed. A workspace with a
  folder that has no remote cannot be copied, so such a machine is not picked. An agent's project (`DiskOf`, the worktree pool's repo)
  is the machine and folder of its open task, else its workspace's.
- **When it waits:** while that machine is Off, offline (no link), or lacks what the agent needs (none of its accounts
  logged in there, its vendor's CLI not installed), the start waits and the agent's status names the machine. At or over
  its CPU limit it waits too, but only while an agent on that machine is mid-turn or a start was just picked for it, and a
  person's force start or message passes that hold. A turn for a session already open is never held. CPU busy is every process's CPU over the machine's cores (`procload`), from
  the main computer's own sampler and each runner's heartbeat; a session picked for a machine whose terminal is not open yet
  counts as using what its open sessions use on average. Running work is never stopped.
- An agent's own tools (MCP servers, build tools) are never checked per device: a session gets the shared MCP config as
  it is, and a server whose program is missing there does not start. `hl browser` and `hl sim` ship with Handline, and
  Handline installs its own skills into the shared skills folder every account sees, which runners receive.

## 8. An agent's servers (`/port`)

- **What it carries:** every door of the main computer, loopback included, serves `/port?node=<id>&port=<n>`: one WebSocket of
  binary frames carrying one TCP connection to a server an agent listens on, so a page an agent serves on `localhost`
  opens on any device of the cluster. Bytes are copied both ways as they come, with no buffer past each write, and either
  end closing closes both.
- **Who may open what:** a live paired device of the cluster, its token in `Authorization: Bearer <token>` (the main computer's
  own Mac uses the device token its app paired for itself); a browser page of another origin is refused, as on `/rpc`,
  except one an owner's machine served at its door (the main computer it opened, before the main computer moved here), and so is
  any page that reached the door under a host that is not this machine's (an IP, `localhost`, a host or Tailscale name it serves,
  `-advertise`, a name of its certificate): another name's DNS led it here.
  An owner's device opens any agent's server; another person's only one of an agent whose session is theirs (their own agent,
  or their seat of another person's), as its terminal is, and on a runner only one its heartbeat lists for such an agent.
  Only a port an agent's process of the main computer's home listens on opens: one under its terminal, one whose `HANDLINE_HOME`
  is that home, or one that descends from a session it recorded. An agent's name alone proves nothing, so a machine lent
  to a cluster opens only that cluster's agents' servers, never another cluster's, its own person's or any other port. A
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
  cluster, or a back-dial id nobody waits for, 409 another program on that port and address, 502 nothing answers at the
  port, 503 the runner is offline, 504 no back-dial in time.

## 9. A command run on another machine (`lease.run`, `go/internal/lentrun`)

- **What goes:** a session on the main computer runs `hl use <run> -- <command>`, and the command runs on another machine of the
  cluster at the session's worktree as it is now: HEAD, or one commit on HEAD holding tracked changes and untracked files git does
  not ignore. Untracked files with private names, such as `.env`, `auth.json`, `.credentials.json`, or private key extensions, stay
  on the main computer. `hl use` lists their paths without their contents. A private file already tracked by Git goes with its
  other tracked files. The snapshot uses its own index. That machine keeps one scratch clone per repo
  (`<home>/lent/<key>`, one key for every worktree of a repo), which the main computer sends what it lacks as an incremental git
  bundle over the link (no GitHub login there). The clone checks out exactly that commit and drops untracked files git does not
  ignore; ignored ones (installed packages, build caches) stay for the next run. One run at a time uses a clone. As old snapshot
  refs fall out of the 16 kept, the clone reclaims unreachable objects under the same lock.
- **Prepare:** by what the repo holds. A lockfile at its top that changed since the clone's last install gets its own installer's
  frozen install (`pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`, `bun.lock`); Go needs nothing. Tools are found on the login
  shell's PATH of that Mac's user. The caller's environment stays on the main computer, since it holds the session's keys: a
  variable the command needs goes in its argv, as `env NAME=value <command>`.
- **What comes back:** the output, as it comes, and the exit code, in the caller's `hl use`; once the command ends, what it changed,
  added or removed in files git does not ignore is applied to the caller's worktree. What the install changed does not come back.
- **Home:** the machine not linked or going away mid-run, lacking the command or the installer, or the command exiting 127: the
  caller's `hl use` says why in one line and runs the command here, once. It also runs here when the snapshot would send more than
  50 MB or 5,000 untracked files, or contains an untracked nested Git repository. A caller that stops stops the run there.
- **Kept:** each run is a `lent_run` event: the machine, wall minutes, exit, why it went home, and the caller's tool call that ran
  `hl use`.
- **Placement:** `hl use heavy -- <command>` lets the main computer place the run by the cluster's `sharing` setting. Under
  `always` it goes to a qualifying lent Mac whenever one is free; under `busy` (the default) only while the main computer is busy
  (an ask waits for a lease, or its CPU is past 80%); under `never`, or with none qualifying, it runs here without a word. A Mac
  qualifies when it is online, On, on the main computer's version, plugged in, not on the relay or held on cellular data, under 80% CPU with 2 GB free and running no other
  such run, and its `share` (Share this Mac) is not `off`; a desktop goes before a laptop, then the least busy. `share` is `off`,
  `team` or `people` (then `share_with` names the person keys), set by the machine's own person; a Mac shares with nobody
  until its person turns Share on, the owner's included.
  `HANDLINE_RUN_ON=<machine name or node id>` names the machine instead, for a test.
- **Steering:** while `sharing` is not `never` and a linked Mac that is On and on the main computer's version is lent, the
  PreToolUse guard refuses a test run (`go test`, `pnpm test`, `pytest` and the like; not a build, whose output would stay on the
  lent Mac) made outside `hl use` and names the `hl use heavy -- <command>` line to run instead, for Claude Code and Codex alike. An
  agent holding a turn at a shared run that covers the command runs it under that turn.
- **Learned heavy:** a command an agent typed in a Bash call, or ran here through `hl use` (the script an interpreter runs, else the
  program: `gen.py`, `ffmpeg`), whose run took over two core-minutes at half a core or more on average is learned heavy in its
  workspace, and the guard steers it the same way from then on. Three cheap runs in a row forget it, and so do 30 days with no heavy
  run here. A command a script runs, a tool of many subcommands (`go`, `pnpm`, `git`), a wrapper (`timeout`, `env`) and a call to an
  outside API, which costs this Mac nothing, are never learned. The list is kept per workspace and shown nowhere.
