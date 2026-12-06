# Several machines: one master and its machines

The **master** is the one daemon that keeps the board and decides. A **runner** is a machine lent to the master: it runs
the agents the master sends it and keeps nothing of the board. The master's own machine runs agents too. A **person**
connects with the app and may lend their machine or only connect. Every Mac, server, phone and browser is a **device**,
added the same way and listed in Settings > Devices. A master and its runners are a **cluster**, with a name
(`cluster_name`, two random words at the first start, renamed by the owner).

## The shape

The board (tasks, comments, blockers, turns, chat, requests, the team, agents' memory and handoffs, usage) lives in one
SQLite database on the master. Every runner and app reads and writes it through the master's API, over the network the
daemon serves (Tailscale).

A runner is the daemon in runner mode: no board, a local socket for its own agents, and an API the master drives
(`go/internal/runner`; the master's side is `go/internal/nodes`). The master decides everything that needs the board
(which task, agent, account and machine) and sends the runner one concrete step at a time: open this terminal with this
command in this folder, press these keys, show this pane, stop that session. The runner does it and reports back (hooks,
transcript usage, the terminal's screen, its load). An agent's `hl` calls on a runner go to the runner's local socket;
the runner proves which agent is calling (the caller descends from a session it launched) and forwards the call to the
master.

| Duty | Who |
|---|---|
| Keep the board; pick the task, agent, account and device; triggers, timeouts, deliveries, the reclaim timer; build the launch | master |
| Open and stop terminals, press keys, capture the screen | the runner the session is on |
| Make the agent's worktree from the project's remote; push its branch after each commit | that runner |
| Bring the agent's memory and the shared skills down at launch, send memory changes up; record hooks and usage | that runner |
| Its leases (ports and shared runs), from its own pools | that runner, shown in its heartbeat |
| Keep a copy of the board, a second or two behind | each of the owner's runners |

## 1. Machines of the cluster

1. A machine joins with the link from Connect a device: the Mac app's Join with a link, or `hl device join <link>` on a
   machine without the app. It belongs to the person whose code it redeemed and comes in **On**, with no choice to make.
   In the Mac app a joined cluster runs in an engine of its own (a daemon in runner mode, in a home of its own) beside
   this Mac's daemon, which keeps its board. A machine joined with `hl device join` sets its own board aside, unchanged
   and not merged. A phone or a browser joins too, and has no switch.
2. **On · Off**, one switch per Mac or server, the master's own machine included, set by that device's person, or
   switched Off by an agent (the `on` setting, `hl settings set on false --device <node>`; turning it On takes the founder's OK). On takes new work. Off starts nothing new there: a turn in progress finishes, and the agent's next
   turn starts on another machine that is On, as a new session from its handoff. With the master's own machine Off its
   agents start on the other machines, and it keeps the board. Its work is taken back only when its device is revoked, its
   person leaves the cluster, or it stays offline past the reclaim time (section 3).
3. **Starts held:** every machine may be Off. The daemon alone decides whether work can start anywhere and says why
   not in one place, `daemon.status` `starts_held`: `hold` while new work is paused (`daemon.pause`, the owner's), or
   `no_device_on` while every machine is Off. A waiting agent's status gives the same reason, and with no machine On
   even a person's message waits, since nothing could run it. An agent no machine that is On can take (this machine Off,
   the others lacking what it needs) waits with placement's reason. The hold keeps each machine's switch;
   `daemon.resume` while no machine is On also switches one On: the caller's, or the master's own from a phone or a
   browser.
4. **What stops a machine:** `node.status` lists every machine, On or Off, and under each what stops it taking work
   (`blockers`, from its newest heartbeat): no Claude login there, a workspace's repo that failed to clone, an agent CLI
   the team runs that is not installed, another Handline version than the master's.
5. **Accounts:** a runner uses the Claude accounts logged in on it; the master's logins are never copied. An account
   logged in on two devices is one account, and its sessions on both count.
6. **Heartbeat:** a runner sends one when its link comes up, then 15 s after each answer, so one is in flight at a time:
   its load, its accounts with their newest usage readings and sessions, the sessions it runs, what it has (agent CLIs,
   the programs it is asked about, Xcode and simulators) and its Handline version. A runner on another version takes no
   work. One of the master's OS and architecture takes the master's own build (`node.build.read`, sha256 checked) and
   starts again on it: at once on Auto (`node_build_auto`), else at its row's Update (`device.update`).
7. **Projects:** the runner clones each workspace's repo from its remote. A workspace with no remote runs only on the
   machine that holds its folder.
8. **How much it gives:** a CPU limit per device, the master's own included: 25, 50 or 75 % of the whole machine, or no
   limit (the default), set by its person (the `cpu_limit_pct` setting; an agent lowers it, raising it takes the founder's OK). See section 7.
9. **Battery:** with `node_battery_switch` on, a Mac taken off power is switched Off, and back On when plugged in, unless
   its person switched it meanwhile.

## 2. Agents and sessions

An agent (name, role, memory, handoff, place in the team) lives on the master. Where its next session opens is
placement's (section 7). A session placed on another runner starts from the branch's last pushed commit there, from the
handoff, since a transcript does not cross machines. Attachments are fetched from the master when an agent opens one. The
app attaches to a runner's terminal through the master, which relays the bytes.

## 3. A runner goes offline

- **Offline:** 60 s without a heartbeat. Nothing new starts there.
- **Reclaim:** after `node_reclaim_s` offline (30 minutes by default), the master takes back every task in progress on
  that runner. Each goes back to its queue with a comment naming the branch's last pushed commit, and starts elsewhere.
  A revoked device, and a machine whose person leaves the cluster, are reclaimed at once.
- **Return:** sessions the runner still holds for reclaimed tasks are stopped, and any uncommitted or unpushed work in
  their worktrees is committed to a `rescue/<agent>-<date>` branch and pushed, so nothing is lost and nothing runs twice.

## 4. The master moves

- **The copy** (`go/internal/boardcopy`): Litestream, as a library inside the master, writes each committed change of the
  board to `<home>/board-copy`; each of the owner's runners pulls what it lacks every second (`node.copy.files`).
  `node.status` shows per runner how far behind its copy is. Other people's runners get no copy. The copy is only ever
  restored, never read from.
- **Taking over, by hand:** Make master on a device's page, or `hl node promote` on one of the owner's machines. With the
  master reachable, it stops its writes, waits until the copy has them all and hands over, losing nothing. Without it,
  the runner restores its copy and starts as master; the last second or two of writes is lost. Either way the
  **master number** goes up by one.
- **One master:** runners and apps obey only the highest master number they have seen. A runner whose link drops asks
  each of the owner's machines in its node table and joins the master with the highest number. An old master that comes
  back learns the higher number, becomes a runner with its own device, and sets its board aside unchanged.
- **Apps** keep the list of the owner's machines and their device token; when the master is unreachable they redial
  that list, pinning each certificate, and connect to the master with the highest number.
- **Where the master lives:** on a device that stays on. A laptop master that sleeps stops new work everywhere until it
  wakes or the owner moves the master.

## 5. People

The owner decides (trust, settings, people, gates); a member gives work, comments, chats and may lend machines. Each
person has their own devices. A turn that waits on a person names that person.

## 6. What the app reads

`node.status` and the `nodes` topic (the master, each runner with its person, online or offline, load, accounts,
sessions, its copy's lag); each machine's On · Off, what stops it taking work, its CPU limit (`cpu_limit_pct`) and the
battery switch; each machine's CPU busy (`load.cpu_pct`: every process's CPU over its cores, the figure the status
bar's load list shows for This Mac and the one its limit is checked against); why starts are held (`daemon.status`
`starts_held`); each agent's device and why it is there; `node.promote`; the master number on every reply. A session
that starts on another machine than its last one puts a New session line in the agent's chat whose hover says why
("Mac mini CPU at 92%").

## 7. Placement by load (`go/internal/placement`)

- **Room:** a machine has room for a new session while it is On, under its CPU limit, its free memory is above
  `ram_free_min_pct` (every machine's floor, off by default) and it is under `host_active_cap` sessions. CPU busy is
  every process's CPU over the machine's cores (`procload`), from the master's own sampler and each runner's heartbeat.
  Sessions picked for a machine whose terminal is not open yet count as using what its open sessions use on average.
- **Auto** (`agent_placement`, the default): at a session's start, in order: the machine of the agent's last session
  if it has room (a resume keeps its conversation there); the master's own if it has room; the other machine with the
  most room among those that hold the project and run its agent CLI, one that has the programs its heavy commands ran
  first (`go/scheduler/agentload`), then the most CPU under its limit. With none, it starts on the master as it would
  anyway (its own hold, `load_per_core_pct`, may make it wait); with the master Off, on the machine that is On and
  least over its limits; with no machine On, nowhere. Load spreads at starts, never mid-turn, and running work is
  never stopped.
- **The limit:** on the master its CPU limit is where new sessions start to go elsewhere; on any other machine it is a
  hard line: nothing new starts there at or over it. With no limit set anywhere, every session starts on the master.
- **Manual:** an agent pinned to a device (`agents.device`) starts there; the others are placed as on Auto.
- An agent's own tools (MCP servers, build tools) are never checked per device: a session gets the shared MCP config as
  it is, and a server whose program is missing there does not start. `hl browser` and `hl sim` ship with Handline, and
  Handline installs its own skills into the shared skills folder every account sees, which runners receive.
