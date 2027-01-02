// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, AccountRef, AgentRef, InputHolder, LastAction, MacAsk, NodeRef, PersonRef, Prompt, ReadCursor, Repo, RequestId, RequestName, RequestRef, Role, Status, Timestamp, Topic, Who, WorkspaceRef, WriteKind } from './core.ts';
import type { ScreenHolder, ScreenSource } from './screen.ts';

/** The devices the caller can offer an agent, and its current device choice. */
export type AgentDevicePlaces = {
  /** The node where its session runs, or would start; null when no device can be named. */
  current: string | null;
  /** The node a person picked for this agent; null for Automatic. A task's kept device takes precedence. */
  picked: string | null;
  /** A person chose the device current names: the agent's pick is it, or its task's own menu kept it there. False reads as Automatic. */
  chosen: boolean;
  /** The node Automatic means now. Started work whose device is online: that same device, as Automatic moves nothing. Work not started, or whose device is offline or gone: the device it would start on without a pick, null when none can take it. */
  automatic: string | null;
  /** Whether the caller can change this agent's device now, apart from a target's own availability. */
  can_move: boolean;
  /** Uncommitted edits may remain on the source if the move cannot carry them. */
  edits_may_stay: boolean;
  places: DevicePlace[];
  /** The newest move of this agent's device that is not dismissed, its own (kind agent_device_move) or its current task's (kind task_move); absent before one. */
  last_action?: LastAction;
};

/** A device the caller owns or that is shared with them, including one that cannot start this work. A task's current device is included even when it is another person's unshared device. */
export type DevicePlace = {
  /** The machine's node id. */
  node: string;
  /** The machine shares work with the caller; false for the caller's own unshared machine. */
  shared: boolean;
  /** An account of the caller's for the agent's tool is logged in there. */
  logged_in: boolean;
  /** A short reason this move cannot use the device, or null. CPU load and an owner's unshared device do not block a person picking it. A running task may move to a device with no login and wait there for one. */
  unavailable_reason: string | null;
};

export type LoginNeed = {
  /** The target machine's node id. */
  machine: NodeRef;
  /** The tool the agent runs, as account.add takes it. */
  vendor: string;
  /** The reader's accounts whose login would help, best first. Empty when the reader has no account of this tool to log in. */
  accounts: AccountRef[];
  /** True when the tool itself is not installed on the machine: install it first, then log in. Absent otherwise. */
  tool_missing?: boolean;
};

/** The stored per-agent view; the daemon decided every field. */
export type AgentView = {
  /** a<n>. */
  key: AgentRef;
  /** Its name within its workspace (designer). A rename changes it and nothing else. */
  name: string;
  /** The key of its workspace (w2); workspaces.list gives the workspace's name. */
  workspace: WorkspaceRef;
  /** The key of the person who owns it (p1); people.list gives the person's name. */
  owner: PersonRef;
  /** For a seat, the key of the agent it is of (a<n>): it does a task that came to that agent mid-turn, and stays, idle, once the task is over, for the agent's next. Name it as that agent: the founder sees no seat, only the agent's concurrent work. A word sent to an idle seat reaches the agent; a message to the agent's name reaches the agent, never its seats. Absent for an agent of its own. */
  hired_from?: AgentRef;
  /** For a seat at work, the task it was hired for; absent for an idle seat and an agent of its own. */
  hired_for?: number;
  /** What the agent is drawn as in the Town and on its face marks. The daemon gives each agent one once and never moves it: a seat takes its agent's and follows it, any other agent one of x-looks.people whole, the first in its own order whose head no teammate has (an agent of the same name in another workspace is avoided while a head is free). The founder, or the agent itself, changes it with setting.set key look, whose value is `<head>/<top>/<bottom>`, then `/<kind>` for a top other than the sweater, then `/<skin>` for a skin other than the head's own; a look another agent has is allowed. Absent until the daemon has given one. */
  look?: AgentLook;
  /** The first line of the agent's role that is not blank and not a heading, as one line, at most 160 characters; empty when there is none. */
  role: string;
  model: string | null;
  effort: string | null;
  /** The session's lifecycle word for the state column only: one of x-state-words, lower case; an open set, clients treat an unknown word as idle. It is not whether the agent is working: an agent idle at its prompt with background work running is state idle and status.state running. Whether an agent is working is status.state, and nothing else. */
  state: string;
  state_since: Timestamp;
  wall_reason?: string | null;
  background_since?: Timestamp | null;
  /** Since when a context compact that is due has waited: for the turn under way to end, or with compact_at_task_end for the task in progress to close. null when none is waiting. Absent from a daemon that does not serve it. */
  compact_waiting_since?: Timestamp | null;
  /** What runs behind the agent's prompt now, oldest first: its background shells and monitors, and its subagents, a foreground one while the turn waits on it. Empty when nothing runs. Absent from a daemon that does not send it. */
  background?: BackgroundJob[];
  /** The TCP ports the agent's processes (those load.get attributes to it) listen on, lowest port first; empty when none. The session's own are left out: its claude or codex process and that process's direct children that are not a shell (MCP and LSP servers), so a server started through its Bash tool stays; so are the daemon's and the panes'. Read every 15 s; a change is an agent.changed. Absent from a daemon that does not send it. */
  servers?: AgentServer[];
  would_wake?: boolean;
  /** The account the agent is on: the one its session runs on, or, at rest, the one whose prompt cache still holds its conversation, until cache_until. null at rest once cache_until has passed or is null: the agent is on no account and counts on none. Its next wake goes to the account with the most weekly headroom (furthest behind its pace line, Account.pace; with pacing off, the most left of its weekly window), carrying the conversation there; it starts fresh from its handoff only when the conversation cannot be carried. While the cache lives a wake stays on its account, unless that account cannot run it now (its wall, its pace, no free slot), when the usual moves apply. */
  account: AccountRef | null;
  /** The task the agent holds in doing; null when it holds none, or only a queued, blocked or ended one. */
  task: {
    id: number;
    title: string;
  } | null;
  cache_until: Timestamp | null;
  /** The agent's prompt cache has lapsed and its next send would start a new conversation because of it: the start the chat draws as `Conversation summarized: cache expired` (cause `cache_expired`), dated just before the message that makes it. A level from the clock, true from the moment the cache lapses, not from the send. False while it holds, with nothing to resume, or when the next start is new for another reason (context full, a handoff, a restart). Absent from a daemon that does not serve it. */
  cache_expired?: boolean;
  /** Whole percent of the context window the agent's own session has used; null when it has no account, no session of its own, or a usage snapshot too old to trust. A view without the field is the same as null. */
  ctx_pct?: number | null;
  has_dialog: boolean;
  /** Who holds the input; one in v1, a list so more can later. A structured agent has no input to hold: []. */
  input_holders?: InputHolder[];
  /** The text drawn beside the state word (a clock, what a wait is for), at most 40 characters; empty when there is none. The state column is drawn from state and state_detail alone. */
  state_detail: string;
  /** What a running agent is doing now, for the line under its name: while state is running and handoff is null, a client draws it in place of status.text. null when no turn runs or the turn has called no tool yet. Absent from a daemon that does not send it. A change of doing alone is pushed (agent.changed) at most once every 5 s, with the newest value. */
  doing?: {
    /** From the running turn's newest tool call: its `tool`, a space and the first line of the call's description (Bash says what the command does there), else of its chat.page tool item's `text`, or the tool alone when both are empty; cut to 60 characters (Unicode code points, no ellipsis). */
    text: string;
    /** When that call began. */
    at: Timestamp;
  } | null;
  /** Only with agents.list `status: true` (what `hl team` draws): whether the agent has ever run (a state row exists). */
  started?: boolean;
  /** Only with agents.list `status: true` (what `hl team` draws): whether its config names a repo. */
  has_repo?: boolean;
  /** Only with agents.list `status: true` (what `hl team` draws): whether a terminal is recorded for it. */
  has_terminal?: boolean;
  /** The agent's runtime has no terminal at all (opencode): it only runs as a chat session, so every way to its terminal is hidden. The daemon decides it from the runtime, never the app from its name. False for an agent whose configuration cannot be read. agents.list, agent.changed and agent.get carry it. */
  chat_only?: boolean;
  /** How the running session runs now, in session_mode's words: chat while it runs under a Chat holder (no screen or key reaches it), else terminal; null exactly when no session is open (agent.get's session_open false). It is not settings.session_mode_in_force: a changed mode waits for the turn to end. agents.list, agent.changed and agent.get carry it: a switch shows in the next agent.changed, which the restart's own writes send. */
  session_mode_now?: ("terminal" | "chat") | null;
  /** Only with agents.list `status: true` (what `hl team` draws): requests, messages and answers owed to it that have not reached it. */
  unreached?: number;
  /** Only with agents.list `status: true` (what `hl team` draws): its tasks that wait on a hold, oldest first. */
  task_waits?: {
    task: number;
    /** The daemon's reason the task waits. */
    words: string;
  }[];
  /** Only with agents.list `status: true` (what `hl team` draws): what holds back a wake that is due (set only while would_wake is true). */
  wake_wait_reason?: string | null;
  /** Only with agents.list `status: true` (what `hl agent` and `hl device list` draw): the machine its open session's terminal is on; null with no session open. */
  session_on?: NodeRef | null;
  /** Only with agents.list `status: true`: the machine the daemon records its session on, when that is not session_on; null when the two agree. */
  recorded_on?: NodeRef | null;
  /** The agent is set up to run as a structured session, whether its session is live or closed: chat.send returns a receipt for it, and it has no terminal to watch. Absent means false (a terminal agent). Sent in agent.changed too. */
  structured?: boolean;
  /** What the agent is, for a column (agents.kind): the model and its effort as `<model> <effort>`, effort one of low, mid, high, xhi, max (any other effort is shown whole), with the vendor in front as `<vendor> <model> <effort>` only when it is not claude. Absent from a daemon that does not serve it yet. */
  kind?: string;
  /** The role of the tasks it owns (Task.role): check when its row says role: check, else work. Absent from a daemon that does not send it. */
  task_role?: "work" | "check";
  /** The tasks the agent owns that are not done: the current one and those waiting (queued or doing). A draft that is not the current task is not counted, as it is not approved yet; one the agent picked up and made current is. Absent from a daemon that does not serve it yet. */
  task_count?: number;
  /** The agent is idle (the screen word IDLE), has a current task, that task is queued, and no open blocker holds it: it can be given work now. Absent means false. */
  ready?: boolean;
  /** What the agent waits on when it is not working and every task it holds waits: its open tasks that are not drafts, its current task, and those it acts on as a turn. A blocker the agent holds itself is not named: what that one waits on is. null when it is working, holds nothing, or holds a task that does not wait. agent.changed sends it again when a blocker ends, a new one starts, one of tasks changes its state or who acts on it, or the agent starts working. Absent from a daemon that does not serve it. */
  waits_on?: {
    /** The first task the agent's held tasks wait on: a task one of them is blocked by or is the parent of, or a held task on another's turn. */
    task: number;
    /** The key of the agent or person acting on that task now (p1 for the founder's turn); null when none does, as for a draft with no turn on it, which nothing asks to run. */
    holder: (AgentRef | PersonRef) | null;
    /** How many other tasks they wait on. */
    more: number;
    /** Every task they wait on, each once; the first is task. Absent from a daemon that does not send it. */
    tasks?: {
      task: number;
      /** The state a task's row draws: draft; waiting when any person's turn is on top, or an ask to the team's owner is open on it and no open blocker holds it; blocked when it was begun and something else holds it; else queued (behind its own blockers too) or doing. */
      state: "draft" | "queued" | "doing" | "waiting" | "blocked";
      /** Who acts on it now, as holder says it. */
      acting: (AgentRef | PersonRef) | null;
      /** The agent's held task it holds up, the first when it holds up several; a held task on another's turn holds up itself. */
      for: number;
    }[];
    /** Whether any of tasks waits on a person: its state is waiting, or a person is its acting (a person's turn, a person's own task). Absent from a daemon that does not send it. */
    founder?: boolean;
  } | null;
  /** The steps done and in all of `task`, as its holder last gave them with a progress note (Task.todo); null without a task or a count. agent.changed sends it again when the count moves. Absent from a daemon that does not serve it. */
  steps?: {
    done: number;
    total: number;
  } | null;
  /** What holds back a wake that is due (the screens' wall cell): the account that would wake it. Null when would_wake is false or nothing holds it back. Absent from a daemon that does not serve it yet. */
  wall?: {
    /** The account whose window the wake waits on. */
    account: AccountRef;
    /** When that window rolls over, as unix seconds: the shortest walled window, the longest when only that stands. Null when the reset is not known or the wait is not for a window (status reason full). */
    clock: number | null;
    /** The account is a guess (nothing has confirmed the one the resume is tied to), not the account itself. */
    assumed: boolean;
  } | null;
  /** A trigger about to fire (the home row's warning cell): the daemon would hand this agent off at its next tick. `usage` is the shortest window at the wall, `usage_7d` the longest, `context` the context at its limit. Null when none, and for an agent whose triggers do not apply (closed, no terminal, parked or degraded). Needs a live evaluate over the agent's current usage and context readings, not a stored value. Absent from a daemon that does not serve it yet. */
  fire?: ("usage" | "usage_7d" | "context") | null;
  /** Why the agent's configuration cannot be read, as one line; null when it can. When set, `kind` is absent (and the model, effort and the other fields that come from the configuration are null or absent). Absent from a daemon that does not serve it yet. */
  config_error?: string | null;
  /** Set while the agent waits on a decision only a person at its terminal can make. Fed by hooks (PermissionRequest and the permission and question Notification kinds) and by the session file saying status `waiting` with `waitingFor` (`permission prompt` is the one measured; the file has no needs or tempo key), never by reading the screen; for a Chat agent, by its open stream prompt alone (source stream), which goes when it is answered or the session ends, its text the tool and its target or the question asked; for any other agent the tool and its target come from the PermissionRequest hook event; cleared by the hook that follows (PostToolUse, UserPromptSubmit, Stop, SessionEnd) or when the session file stops saying it. While set, `state` is `waiting`, `has_dialog` is true and `attention` is `alert`. null when none. */
  needs_you?: NeedsYou | null;
  /** Set while a session hands off or restarts, so a chat that sits still can say why. Cleared when the new session's start item appears. Every change is an agent.changed. A handoff that waits for a usage window to reset shows `writing` only; it is not `starting` until a launch is due. null when none. Absent from a daemon that does not serve it. */
  handoff?: {
    /** Why the conversation is ending: the words of session.cause (`context_full`, `compact_asked` for a compaction a person or an agent asked for, `move`, `settings_applied` for changed settings, `restart` for a person's Restart, `chat_continued` for an agent taking over a chat of the person's, and the trigger's own word for the rest, such as `usage` or `login`). An open set. */
    cause: string;
    /** `waiting`: a restart for changed settings waits for the turn under way to end. `writing`: the agent writes its handoff note and the daemon takes the record. `starting`: the old session is closed and the new one is launching. */
    phase: "waiting" | "writing" | "starting";
    /** The settings a restart for changed settings applies, in launch order (`model`, `effort`, ...). Absent for any other cause. */
    settings?: string[];
    since: Timestamp;
  } | null;
  /** The account switch under way, from the limit being reached until the new session has started (a wait at a limit is `limit_wait`), written as each step begins; every step is an agent.changed. null when none. Absent from a daemon that does not serve it. */
  account_switch?: {
    /** Why it is switching, in the words of handoff.cause: `usage`, `usage_7d`, `usage_early`, `move` for a person's order, `login`, `ended`, `pinned`. An open set. */
    cause: string;
    /** `saving`: the limit was reached and its progress is being saved; `to` is not decided. `switching`: the old session is closing for `to`. `starting`: the session on `to` is launching. */
    phase: "saving" | "switching" | "starting";
    /** The account it is leaving. */
    from: AccountRef;
    /** The account it goes to, null while saving. */
    to: AccountRef | null;
    /** When this phase began. */
    since: Timestamp;
    /** While `saving`, what the move waits for before it begins, in words; null when nothing is known, and for any other phase. */
    waits?: string | null;
  } | null;
  /** The agent waits at a usage limit and what can be done about it; set exactly when status.reason is `wall`. A slot or a paused account (reason `full`) is not this wait. null when none. Absent from a daemon that does not serve it. */
  limit_wait?: {
    /** The account it waits on. */
    account: AccountRef;
    /** Since when it waits. */
    since: Timestamp;
    /** When `account` has no full window left, the latest of its full ones; null when not known. status.until is the same moment. The agent may start sooner on another account, so this is the account's reset, not the wake. */
    until: Timestamp | null;
    /** The accounts agent.switch_now takes now, best first; never one with nothing left. Empty when the agent is pinned or no switch can be made. */
    accounts: AccountRef[];
    /** The accounts with room of other tools, for agent.move with a model: grouped by tool, the most room first in each group, the tool with the best account first. Filled whether or not `accounts` is empty. Empty when the agent is pinned. */
    other_tools: AccountRef[];
    /** The first account to be free, set only when every account of its tool that it may use is at its limit; a paused or logged-out one is not. */
    first_reset: {
      account: AccountRef;
      /** When it is free, null when not known. */
      until: Timestamp | null;
    } | null;
  } | null;
  /** A person's move (agent.move on an agent mid-turn, or agent.move_now) that has not begun; once it begins it is `account_switch`. It is stored, so it outlives a daemon restart. null when none. Absent from a daemon that does not serve it. */
  pending_move?: {
    /** The account it moves to. */
    to: AccountRef;
    /** When this phase began. */
    since: Timestamp;
    /** `scheduled`: it waits for the turn under way to end (agent.move_cancel drops it). `stopping`: agent.move_now stopped the turn and the move waits for the handoff note; too late to cancel. A client draws a phase it does not know as `scheduled`. */
    phase: "scheduled" | "stopping";
    /** The model the move names, written when it runs; absent when it names none. */
    model?: string;
  } | null;
  /** The switch of an open session to a changed model, effort or tool that waits or runs, or the one that failed. It is stored, so it outlives a daemon restart. null when none. Absent from a daemon that does not serve it. */
  setting_switch?: {
    /** `waiting`: it waits for the turn under way and what runs in it to end (agent.move_now goes now, agent.move_cancel drops it). `stopping`: agent.move_now stopped the turn. `handoff`: the session writes its handoff note. `starting`: the new session is starting. `failed`: it did not happen and the earlier settings are back, until action.dismiss or a new setting.set. Too late to cancel past `waiting`. A client draws a step it does not know as `waiting`. */
    step: "waiting" | "stopping" | "handoff" | "starting" | "failed";
    /** When the switch was asked for, or for `failed` when it failed. */
    since: Timestamp;
    /** The model it switches to, `default` for none; absent when the model stays. */
    model?: string;
    /** The effort it switches to, `default` for none; absent when the effort stays. */
    effort?: string;
    /** The tool it switches to, only when the model is another tool's than the session's. */
    tool?: string;
    /** `failed` only: what action.dismiss takes. */
    action?: number;
    /** `failed` only: the reason, one line. */
    why?: string;
  } | null;
  /** The agent's newest request to the founder; null when it never wrote to them. Absent from a daemon that does not serve it yet. */
  last_to_founder?: {
    /** The whole body of its newest request to the founder (a say, ask or decision), whether or not it was read. */
    text: string;
    at: Timestamp;
  } | null;
  /** How many of the agent's open requests to the founder they have not seen yet (past the for_you_seen cursor, as `hl inbox` counts them; founder_seen is that cursor), less the asks its task comments raised, which have cards of their own. Absent from a daemon that does not serve it yet. */
  founder_unread?: number;
  /** The highest message number of this agent the founder has had in view (the for_you_seen cursor chat.seen moves); 0 when none. A chat opens at the first of the agent's messages above it, under an unread divider. Absent from a daemon that does not serve it yet: no divider. */
  founder_seen?: number;
  /** What it is doing and why (x-status). Absent from a daemon that does not send it. */
  status?: Status;
  /** The screen sources the agent has open (screen.attach watches one), each with whether it is in use: an agent action on it in the last 20 s. A change is an agent.changed. Absent from a daemon that does not send it. */
  screens?: AgentScreen[];
  /** The other machine (a runner) the agent's session is held on, null when it is on this one. Absent from a daemon that does not send it. */
  held_on?: {
    /** The node id of the machine its session is on. */
    node: NodeRef;
    /** That machine's name. */
    machine: string;
    /** Epoch seconds since that machine is silent (offline, or no link to it): its last heartbeat, or the master's start when it has heard none since. null while it is online and linked. */
    silent_since: number | null;
    /** The machine's Share no longer allows the person this session runs for (node.status unshared_sessions has it): the session goes on until node.sessions.stop. Absent from a daemon that does not send it. */
    unshared?: boolean;
  } | null;
  /** What the running session was launched with, beside model and effort, which are the configured ones. Null when the agent has no open session or none recorded. Absent from a daemon that does not send it. */
  running?: {
    /** The model the running session was launched with, `default` when the launch named none. */
    model: string;
    /** The effort the running session was launched with, `default` when the launch named none. */
    effort: string;
    /** When that session was launched, a timestamp. Absent when the record does not say. */
    since?: string;
    /** For each of model and effort that the settings now name otherwise, when the new one reaches the session: turn_end is a restart when its turn ends, after its handoff note; next_start is its next fresh start. A key that is not there runs as configured. */
    switches: {
      model?: "turn_end" | "next_start";
      effort?: "turn_end" | "next_start";
    };
  } | null;
  /** The accounts the agent's model cannot run on without usage credits, by account name: no pick starts it there and agent.move there is refused. Empty when none. Read when the view is sent, so a refusal kept since shows on the agent's next agent.changed. Absent from a daemon that does not send it. */
  model_refused_on?: {
    /** The account. */
    account: string;
    /** Why, as a short label: `Pro plan: no Fable` when its plan cannot run the model (it, or another account of the same plan with usage credits off, had a turn of it refused), `No Fable without usage credits` when only its own refused turn says so. */
    why: string;
  }[];
  /** The old tool that prevents this agent starting, null when none. A command and output are only in device.cli_update. */
  tool_update?: {
    reason: "cli_old";
    /** The machine whose CLI is too old. */
    node: string;
    /** The paired device id, or empty when the machine has no device. */
    device: string;
    device_name: string;
    vendor: string;
    /** Whether Handline can update it there; absent when not yet reported. */
    can_update?: boolean;
    /** The latest visible CLI update action, absent when none. */
    action?: LastAction;
  } | null;
  /** Why the reader's own seat of this agent (another person's agent, which serves them on their accounts) cannot start; their message or task waits and never runs on another person's account. machine_off: the workspace's machine is not held; no_account: they have no account of the agent's vendor logged in on that machine, one added but not logged in counting as none (needs_login is the login that ends it); not_allowed: the workspace's accounts rule leaves out every account of theirs. null when it can start, or the row is no seat. Absent from a daemon that does not send it. */
  seat_wait?: ("machine_off" | "no_account" | "not_allowed") | null;
  /** The login that would let the agent start on its workspace's machine. Null when a login alone would not help or the reader does not own the agent or seat. May be absent on older daemons. */
  needs_login?: LoginNeed | null;
  /** Set when a git push of the agent's was refused by GitHub for credentials or permission, read from the push's own result: the machine and repository. Cleared when a later push of that repository there is accepted, or its person connects GitHub on that machine. Null for none and when the reader does not own the agent. May be absent on older daemons. */
  needs_github?: GitHubNeed | null;
  /** The newest move of the agent that could not run (the chat's move_failed line), for the bar over its message box. Cleared when a move lands or a new session starts. Null for none. May be absent on older daemons. */
  move_failed?: {
    /** The account it did not move to. */
    to: AccountRef;
    /** Why, in the daemon's words. */
    reason: string;
    at: Timestamp;
  } | null;
  /** The id of its group in its workspace (Workspace.groups); a seat's is its agent's. Absent when it is in none. */
  group?: number;
  /** What the agent was hired for, read from the shipped catalogue now. Null for an agent made by hand and for one whose template or job is no longer shipped. */
  template?: {
    /** The team template's key (team.templates). */
    team: string;
    /** The job's key. */
    job: string;
    /** The job's name. */
    title: string;
    /** One line on what the job does. */
    does: string;
    /** Who hands it work: write the sentence from it in the app's words. */
    work_from: "lead" | "schedule" | "person";
    /** The schedules its template suggests for it, off at hire. */
    suggestions: {
      /** The suggestion's id: the Schedule id formula over its cron and message. schedule.adopt takes it. */
      id: string;
      cron: string;
      /** The cron in words, as Schedule.sentence. */
      sentence: string;
      message: string;
      /** The agent has a schedule with this id now. */
      on: boolean;
    }[];
  } | null;
};

/** An agent's look: a head on the body all agents share, the kind of top that body wears, the colours it wears, and its skin. An app that does not know a head or a colour draws another, a kind it does not know as the sweater, and a skin it does not know as the head's own. */
export type AgentLook = {
  /** Whose head it has: the head of one of x-looks.people. */
  head: string;
  /** The colour of its top: the top of one of x-looks.people, or one of x-looks.tops. */
  top: string;
  /** The colour of its trousers: the bottom of one of x-looks.people. */
  bottom: string;
  /** The kind of top it wears, one of x-looks.kinds, with what that kind carries and wears on the head; absent for the sweater every person wears by default. */
  kind?: string;
  /** The skin of its face and hands, one of x-looks.skins; absent for the one its head is drawn in. */
  skin?: string;
};

export type AgentDetail = AgentView & AgentDetailExtra;

export type AgentOptions = {
  repos: Repo[];
  roles: {
    name: string;
    description: string;
  }[];
  models: string[];
  /** By model family: the version its newest recorded call ran, such as 5.5; a family never run is left out. */
  model_versions: { [key: string]: string };
  efforts: string[];
  accounts: {
    name: string;
    login_state: string;
  }[];
  /** By workspace key: the name agent.create gives an agent there when none is typed. */
  default_names: { [key: string]: string };
  /** Every tool's models, Claude Code's first, each tool's in its CLI's own order. */
  tool_models: ToolModel[];
  /** With `agent` only: the tools (vendors) it may move to, its own first; empty when it has no account it may run on. */
  tools?: string[];
  /** With `agent` only: for each tool in `tools` but its own, the model and effort a move there starts on, for a screen to choose first. The model is the one of the same tier: the agent's model's place among its own tool's short-listed families, most capable first (Claude Code's by family, another tool's in its own list order), taken in that tool's (the last when it has fewer). The effort is the one the move writes: the agent's when the model takes it or lists none, else the tool's default for a new agent (default_effort_claude, default_effort_codex) when the model takes that, else the model's default. */
  move_models?: {
    /** The tool (vendor). */
    tool: string;
    /** A model id of that tool, as tool_models lists it. */
    model: string;
    /** An effort that model takes. */
    effort: string;
  }[];
};

/** One model a tool offers. setting.set model takes its id. */
export type ToolModel = {
  /** The vendor whose CLI runs it: claude, codex. */
  tool: string;
  /** The tool as a person knows it: Claude Code, Codex. */
  tool_title: string;
  id: string;
  /** The name the tool's own picker shows, such as Opus 5.5; empty when its list gives none. */
  name: string;
  family: string;
  /** Such as 5.5; empty when the id names none. */
  version: string;
  /** The effort levels it takes; empty when it takes none. */
  efforts: string[];
  default_effort: string;
  /** On the short list: the newest version of its family among the models the tool's own picker shows at its top level. The rest go under More models. */
  short: boolean;
};

/** The result of a write that starts a long-running operation. */
export type OperationStarted = Accepted & {
  /** The id of the operation; operation.get and the operations topic follow it. */
  operation: string;
};

/** An agent's own fields as text, as its detail shows them; mode and effort are the ones a session starts with: the mode held down to its workspace's mode_max, the effort one its model takes. setting.set writes each (by its registry key), the founder's own change or one the founder ordered: an agent's own call opens a settings proposal for the founder (the same card as `hl propose settings <key>=<value> --agent <name>`, proposal.propose kind settings). */
export type AgentSettingValues = {
  model?: string;
  effort?: "low" | "medium" | "high" | "xhigh" | "max";
  repo?: string;
  /** custom is read-only: set in a terminal. */
  browser?: "off" | "chrome" | "custom";
  /** Handoff threshold in thousands of tokens, a whole number. */
  context_k?: string;
  /** Why a key, not an is_off/back_on pair: it is already an agent setting (agents.sandbox_on, setting.set sandbox=on), read in AgentDetail.settings and written the same way as every other key. `on` takes effect at once (the key and the grant go now; a running session restarts on the next idle sweep). `off` needs the founder's grant. */
  sandbox?: "on" | "off";
  /** Permission mode. */
  mode?: "default" | "auto" | "acceptEdits" | "plan";
  /** What the agent's sandboxed sessions may do beyond the sandbox and the package registries every sandboxed session reaches, the founder's: one entry per line, `<day> <kind> <value>`, the day it was allowed (YYYY-MM-DD) and one of the kinds host (a host it may reach, `pypi.org` or `*.example.com`), command (a command that runs outside the sandbox, `pnpm install`, in Bash permission-rule syntax), write (a folder it may write, from / or ~/, `~/.cargo`) and cert (the macOS certificate check Go-built tools need, no value); "" allows nothing more. A line that is not an entry is bad_request; an entry given twice is kept once. Read only while its sandbox is on; a session takes it at its next launch. An agent asks for one entry with `hl propose sandbox <kind> [<value>] --why "..."`, which adds it and keeps the rest. */
  sandbox_allow?: string;
  /** How the agent says its sessions run: terminal (Claude Code's screen in a terminal) or chat (headless, its work shown in the chat); "" follows its workspace's session_mode. A change moves a running session between turns: it is closed at its prompt and resumed in the same conversation the other way. */
  session_mode?: "" | "terminal" | "chat";
  /** Read only: how its sessions run, its own session_mode or else its workspace's. */
  session_mode_in_force?: "terminal" | "chat";
};

export type NeedsYou = {
  /** permission: a tool or a folder waits for a yes. question: the agent asked the person something. usage: the session limit's choice, only while the daemon is not handling that limit itself (x-dialogs usage_limit_choice). dialog: any other (a start-up dialog the daemon will not answer included), and any the daemon does not know: unknown is a person. stuck: the daemon retried, restarted and relaunched the agent and it is still stuck: one card, gone when the trouble is. trust: the vendor waits at its folder-trust screen. start_failed: the last starts failed, or its model is not available on its device, and the agent is stalled. no_session: wakes were made and no session started. credits: no account can run the agent's model, its own having no usage credits for it. The same event is never two cards, and a load hold is never stuck. */
  kind: "permission" | "question" | "usage" | "dialog" | "stuck" | "trust" | "start_failed" | "no_session" | "credits";
  since: Timestamp;
  /** The card's title: plain, one line, at most 40 characters, chosen from the kind and where it came from. daemon: 'Waiting for folder trust' (trust), 'Stuck at a start-up dialog' (a start-up dialog it will not answer), 'Stuck after restarts' (stuck), 'Won't start' (start_failed), 'Woke but didn't start' (no_session), 'Its model can't run on any account' (credits). hook, session, stream: 'Waiting for your OK' (permission), 'Asked you a question' (question), 'Usage limit: choose what to do' (usage), 'Waiting at a dialog' (dialog). */
  title: string;
  /** The card's description, a full sentence under the title, from the hook, the session file or the daemon's record; never read from the screen. It does not name the agent: the card is in that agent's chat. */
  text: string | null;
  /** hook: the PermissionRequest hook. notification: Claude Code's Notification hook, a prompt nobody answered. session: the session's own file (sessions/<pid>.json status waiting and waitingFor). daemon: the daemon's own record (a start-up dialog it will not answer, a dialog it cannot get past, an agent it could not heal); never a task. stream: a Chat agent's ask on its session's stream, while its prompt is open; for a Chat agent its hooks and session file are not read. capture: an agent's hl screen waits on a person's answer to capture an app, while its prompt is open; it comes before the other sources. */
  source: "hook" | "notification" | "session" | "daemon" | "stream" | "capture";
  /** The daemon's own words behind text, for a Details fold: a failed start's reason as the launcher gave it (start_failed, no_session), or why no other account can take it (credits). Absent when there are none. */
  detail?: string;
};

/** access.changed: an agent's always-allowed rules after a change (x-access). */
export type AccessChanged = {
  agent: Who;
  rules: AllowRule[];
};

/** One piece of work running behind an agent's prompt. */
export type BackgroundJob = {
  /** shell: a command run in the background; monitor: a Monitor tool watch; subagent: an Agent tool call. */
  kind: "shell" | "monitor" | "subagent";
  /** The id the work is stopped by (agent.job.stop): a shell's job id, a monitor's task id, a subagent's agent id; absent for work whose id was not recorded or told apart. */
  id?: string;
  /** What it is, in at most 100 characters: the call's description, else a shell's command, else, for a subagent, its subagent_type. */
  label: string;
  /** When it started. */
  since: Timestamp;
  /** Subagents only: true while the agent's turn waits on it, false when it runs in the background. */
  foreground?: boolean;
  /** The port of the AgentServer this shell runs (its process is in the shell's process group). The server's row is where it shows and stops, so a view that counts running work leaves it out; absent when it runs none. */
  server?: number;
};

/** One TCP port a process of an agent listens on. */
export type AgentServer = {
  port: number;
  /** The address it listens on: 127.0.0.1 or ::1 (this machine only), 0.0.0.0 or :: (every interface), else the interface's. A process on several addresses of one port is one entry, the first of 127.0.0.1, 0.0.0.0, ::1, ::. */
  address: string;
  /** The command line of the process that listens, as ps shows it, cut to 120 characters. */
  command: string;
  /** The process that listens. */
  pid: number;
  /** When that process began. */
  since: Timestamp;
  /** The listener answered GET / over loopback with a 2xx or 3xx status and text/html when it appeared. */
  page: boolean;
  /** The id of the listed shell job whose process group holds this server's process (BackgroundJob.server is its port); absent when no job does. */
  job?: string;
};

/** One piece of work behind the agent's prompt, as its view lists it (AgentView.background). */
export type AgentJob = {
  /** BackgroundJob.id; "" for work whose id was not recorded or told apart. */
  id: string;
  /** BackgroundJob.kind. */
  type: "shell" | "monitor" | "subagent";
  /** BackgroundJob.label. */
  name: string;
  /** When it started, epoch seconds; null when that is not recorded. */
  started: number | null;
  /** A shell's last 5 output lines that are not blank, each at most 200 characters; [] when its output file cannot be read; null for a job that is no shell. */
  output: string[] | null;
  /** The full command, read on demand from the session's transcript and never stored (BackgroundJob.label is cut and stored): a shell's or monitor's command, a subagent's prompt's first line; null when the transcript does not name it. */
  command: string | null;
  /** Whether agent.job.stop can end it now: a shell whose output file is recorded, a monitor, a subagent of a Chat session that has an id. A subagent of a terminal session is not: Claude Code's terminal has no verified key that stops one. */
  stoppable: boolean;
  /** BackgroundJob.server. */
  server: number | null;
};

/** An exact Bash command the founder always allows an agent (x-access), kept where no agent can write it: each fresh session of the agent, and of its temps, starts with it allowed. */
export type AllowRule = {
  /** Claude Code's rule for the exact command, as the card's Always allow named it: Bash(npm test). */
  rule: string;
  at: Timestamp;
};

/** One recurring message of an agent: the daemon types `message` at it each time `cron` comes up. It exists only by a schedule proposal the founder approved (proposal.propose, kind schedule); nothing else adds, changes or removes one. */
export type Schedule = {
  /** Ten hex characters over its cron and message. An edit of either makes it another schedule, with a history of its own. */
  id: string;
  /** The agent's key. */
  agent: AgentRef;
  /** Five fields, minute hour day-of-month month day-of-week, in the daemon machine's local time (schedules.list's zone). Day-of-week is 0-6 with Sunday 0 (7 is Sunday too). When both day fields are written out, a day matches if either does; a day field that starts with * leaves the days to the other one. */
  cron: string;
  /** cron in words, in the same local time: `Every weekday at 09:30`; `On the 13th of every month, and also every Friday, at 09:00` for both day fields; `About every 7 minutes` for a step the hour does not divide by, the one inexact form. null when no short sentence says the expression (a stepped * beside the other day field): show its upcoming times then. */
  sentence: string | null;
  /** The text typed at the agent each time, its first 1000 characters. */
  message: string;
  /** The message is longer than `message` holds. */
  message_more: boolean;
  /** When it is sent next: the first time cron names after the minute the daemon last handled it, or after now for a schedule it has not swept yet. null when cron names no time within eight years (30 February). */
  next: Timestamp | null;
  /** The next three times to come that cron names, `next` the first unless `due`; empty when `next` is null, shorter when cron names fewer within eight years. */
  upcoming: Timestamp[];
  /** `next` has come and the message is not sent yet: it waits for the agent's turn to end, and is then sent once however many of its times passed. Times that pass while its last message is still unread are that message; no other is sent for them. */
  due: boolean;
  /** The messages it was last sent as, newest first, at most 5; the first is the last time it ran. Empty when it has not run. */
  fires: ScheduleFire[];
};

/** One time a schedule's message was typed at its agent: a message from `schedule` to the agent, which chat.locate finds by `request` in the agent's chat (scope all). */
export type ScheduleFire = {
  at: Timestamp;
  /** The message's request id (ChatMessage.id). */
  request: number;
  ref: RequestRef;
};

export type AgentScreen = {
  source: ScreenSource;
  in_use: boolean;
  /** For source browser: the app's web tab the agent drives (webtab.use), absent when it drives its own browser. */
  web_tab?: string;
  /** For source browser with web_tab: the name of the machine whose app holds that tab; absent when not known. */
  machine?: string;
  /** For source browser: the address of the page the agent works in, in its own browser or its web tab; absent when not known, as for an agent on another machine. */
  url?: string;
  /** For source browser: that page's title. For source window: the title of the window the agent captured last. */
  title?: string;
  /** For source browser: whether the page has history to go back to, as a browser's Back button reads; absent when not known, as for an agent on another machine. */
  can_back?: boolean;
  /** For source browser: whether it has history to go forward to; absent as can_back. */
  can_forward?: boolean;
  /** For source browser: true while the page loads, as a browser shows Stop for Reload; absent as can_back. */
  loading?: boolean;
  /** For source sim: ios or android. */
  platform?: string;
  /** For source sim: the device's name. */
  device?: string;
  /** For source sim: the device's id, the simulator's UDID, or the Android device's serial or AVD name. */
  udid?: string;
  /** For source sim: the app the agent launched last on it, absent before one. For source window: the app that owns the window the agent captured last. */
  app?: string;
  /** For source browser: true while a person watches the page and it waits on a passkey or security key request, which nobody can give it in a watch; absent otherwise. */
  passkey_pending?: boolean;
  /** The person or device that holds it (screen.take, or a press in the app's web tab the agent drives), while the agent waits; absent while the agent drives it. A change is an agent.changed. */
  holder?: ScreenHolder;
  /** For source browser: login while its agent waits for a person to log in on the page (hl browser login); absent otherwise. A change is an agent.changed. */
  needs?: "login";
  /** What the login is for, in the agent's words; present with needs. */
  needs_for?: string;
  /** When the owner stopped the agent's use of this source (UTC, ISO 8601); absent otherwise. The row stays while it is stopped, a web tab with no web_tab. An agent's browser that is the app's web tab is in_use as long as the agent has the tab, not only 20 s after its last action. */
  stopped?: string;
};

/** What agent.get adds to an agent's row (AgentView): its worktree, session, terminal, open prompt and settings. */
export type AgentDetailExtra = {
  worktree: {
    path: string;
    branch: string;
    /** owner/repo of the worktree's origin when it is on GitHub (https or ssh), else null. */
    repo: string | null;
  } | null;
  terminal: string | null;
  session_id: string | null;
  /** A session is running. For a structured agent, its session is live (terminal is null). */
  session_open: boolean;
  /** The open session began as a new conversation and has had no prompt yet: a changed model or effort starts it again at once, with no handoff note. Absent when false. */
  session_unprompted?: boolean;
  /** The account the daemon would place a session start on, before session.start; account null with a reason when none can take work. */
  account_pick: {
    account: AccountRef | null;
    reason: string;
  };
  /** The agent's open prompt, or null. */
  prompt: Prompt | null;
  settings?: AgentSettingValues;
  /** The directory a shell command for this agent runs in: its worktree when that is on disk, else the daemon's home directory. worktree.path is what the agent's record holds and may name a directory that is gone; cwd is always usable. */
  cwd: string;
  /** The agent's own MCP servers, from its row (mcp_config), in its order; empty for none or a value that is not a valid config. */
  mcp_servers?: {
    name: string;
    /** stdio, http, sse or what the row says; an open set. */
    transport: string;
    /** The command without its arguments, or the address's scheme and host. Arguments, env, headers and an address's path may hold a key and are never sent. */
    target: string;
  }[];
  /** The project rules files the agent's CLI reads from cwd, each with its line count; one that links to another is listed once. The role is agent.context's. */
  project_rules?: {
    /** AGENTS.md or CLAUDE.md. */
    name: string;
    /** Absolute, in cwd: file.read shows it. */
    path: string;
    lines: number;
  }[];
  /** The agent's newest row of macOS permission windows with one still up, or null. */
  macos_ask: MacAsk | null;
  /** The name the account the agent last ran on is shown by: its label, else its key; set while account is null at rest. null when it has run on none. A rename shows with the agent's next change. */
  account_label: string | null;
};

/** The data of an agent.detail event: what agent.get adds to the agent's row changed, and here it is whole, as agent.get reads now. A client puts it, with the rows agent.changed brings, in place of its cached agent.get and does not read that again. Fields read from disk (worktree.branch, project_rules) change with the agent's next event. */
export type AgentDetailChanged = {
  /** The agent's key. */
  key: AgentRef;
} & AgentDetailExtra;

export type GitHubNeed = {
  /** The node id of the machine the push was refused on: where github.connect connects. */
  machine: NodeRef;
  /** That machine's name. */
  machine_name: string;
  /** The repository the push was to, as owner/name. */
  repo: string;
};

export interface AgentsMethods {
  "agents.list": { params: {
  /** Add the status-line fields of each agent (started, has_repo, has_terminal, unreached, task_waits, wake_wait_reason), read at the call. Default false. */
  status?: boolean;
}; result: {
    agents: (AgentView & {
      /** The folder of its workspace it works in, a path workspaces.list gives in folders; null when its workspace has none. */
      folder: string | null;
      /** The machine its open session runs on, else its open task's device, workspace machine or last session's machine, in that order; null before its first session. A node id node.status lists. */
      node: NodeRef | null;
      /** The same action as agent.places last_action, so a change of it sends the row: read agent.places again. Absent when there is none. */
      device_move?: LastAction;
      /** The newer of the agent's start (kind agent_start: a start that failed after agent.create was accepted says why here) and its last takeover of a chat (kind continue_chat) that is not dismissed. */
      last_action?: LastAction;
    })[];
  } & ReadCursor };
  "agent.get": { params: {
  agent: Who;
}; result: AgentDetail & ReadCursor };
  "agent.log": { params: {
  agent: Who;
  since?: number;
}; result: {
    lines: {
      /** When it last happened. */
      at: Timestamp;
      text: string;
      /** How many times in a row it happened; absent for once. */
      times?: number;
      /** When it first happened, with `times`. */
      first?: Timestamp;
    }[];
    /** Older lines of the span asked for were left out by the line limit. */
    more: boolean;
  } };
  "agent.options": { params: {
  agent?: Who;
}; result: AgentOptions };
  "agent.places": { params: {
  agent: Who;
}; result: AgentDevicePlaces };
  "agent.device.move": { params: {
  agent: Who;
  /** The current node as shown by agent.places, or an empty string when none is known. */
  from: string;
  /** A listed device's node id, or automatic to clear the pick. */
  to: string;
  /** Stop a turn in progress and ask for its handoff before moving. The move is the agent's task move when it holds a task, else its agent_device_move. False or absent waits for the turn to end. A running move reports stages wait, stopping, handoff, copying and starting in order, skipping work that is not needed; starting lasts until the new session is up, or ends done after ten seconds when nothing is left that would start one (no work waits for the agent), and after ten minutes at most. A handoff has at most five minutes; if it does not arrive, the move proceeds and the new session is told. A daemon restart fails the action at any stage; before placement the task stays on its source, and after placement it stays on its target and can start there. */
  now?: boolean;
  request_id: RequestId;
}; result: {
    accepted: boolean;
    action: LastAction;
  } };
  "agent.device.move_now": { params: {
  agent: Who;
  request_id: RequestId;
}; result: {
    accepted: boolean;
  } };
  "agent.device.move_cancel": { params: {
  agent: Who;
  request_id: RequestId;
}; result: {
    accepted: boolean;
  } };
  "agent.move": { params: {
  agent: Who;
  account: string;
  model?: string;
  request_id: RequestId;
}; result: Accepted };
  "agent.move_cancel": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "agent.move_now": { params: {
  agent: Who;
  account?: string;
  model?: string;
  request_id: RequestId;
}; result: Accepted };
  "agent.switch_now": { params: {
  agent: Who;
  account?: string;
  request_id: RequestId;
}; result: Accepted };
  "agent.unstall": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "agent.force_start": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "agent.retire": { params: {
  agent: Who;
  /** The founder's answer for a worktree of the agent that holds work: save (what is left is committed to a new branch rescue/<agent>-<date>, then it is removed) or force (removed with whatever it holds; its branch stays; it also removes one that is on no branch or on main, never a locked one). Another word is bad_request, field worktree. */
  worktree?: "save" | "force";
  request_id: RequestId;
}; result: Accepted };
  "agent.rename": { params: {
  agent: Who;
  to: string;
  request_id: RequestId;
}; result: Accepted };
  "agent.create": { params: {
  /** Its plain name in the workspace; a dot is bad_request, field name. Left out or blank: the first plain name free in the workspace, as agent.options default_names gives it. */
  name?: string;
  /** A free string. Left out or blank: "Helps with anything in this workspace." */
  role?: string;
  /** The workspace's key (w3) or name. An unknown one is not_found, what workspace; one with no folder is refused (gate state). */
  workspace: string;
  /** The folder of the workspace the agent works in, as workspaces.list gives its path; absent, the default. One the workspace does not hold is bad_request, field folder. In a git folder the agent gets a worktree of it; in a plain folder it works in the folder itself, on no branch. It reads the workspace's other folders. */
  folder?: string;
  /** The branch to start from; absent, the repo's default branch. The worktree takes the side, local or origin/, that leads, and the operation fails when they have diverged. */
  base?: string;
  model?: string;
  effort?: "low" | "medium" | "high" | "xhigh" | "max";
  /** With job: the team template's key (team.templates). The agent keeps the template and job keys; no text is copied but the job's role prompt, used when role is absent. */
  template?: string;
  /** With template: the job's key in that team. An absent effort is the job's. */
  job?: string;
  /** Not served: bad_request, field account, never dropped. A new agent's account is chosen when it starts; a client offers no account picker until a daemon serves this. */
  account?: string;
  request_id: RequestId;
}; result: OperationStarted };
  "session.start": { params: {
  agent: Who;
  /** The Go daemon does not place sessions on a named account yet: it answers bad_request, field account, never drops it. A client offers no account picker until then. */
  account?: string;
  repo?: string;
  /** The branch a new worktree starts from; absent, the repo's default branch. */
  base?: string;
  request_id: RequestId;
}; result: Accepted };
  "session.stop": { params: {
  agent: Who;
  mode: "exit" | "close" | "kill";
  /** close only: the next start is a fresh session. */
  fresh?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "session.restart": { params: {
  agent: Who;
  fresh?: boolean;
  force?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "session.compact": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "agent.jobs": { params: {
  agent: Who;
}; result: {
    jobs: AgentJob[];
    /** Whether agent.jobs.stop can act now: true only while the agent waits at its prompt and its last Stop listed work. */
    stop_all: boolean;
  } };
  "agent.job.stop": { params: {
  agent: Who;
  job: string;
  request_id: RequestId;
}; result: Accepted };
  "agent.jobs.stop": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "agent.server.stop": { params: {
  agent: Who;
  port: number;
  request_id: RequestId;
}; result: Accepted };
  "session.interrupt": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "session.launch_prepare": { params: {
  agent: Who;
  /** The absolute folder the launch runs in; the session's working directory. */
  cwd: string;
  /** The caller's own arguments for the vendor (what follows -- in hl launch), e.g. --resume <id>. */
  extra?: string[];
  /** Override the usage wall. */
  force?: boolean;
  /** A file holding the session's opening prompt; taken (read, then removed) once the launch is built. */
  prompt_file?: string;
  /** A destination someone already chose; else the daemon picks the account with room. */
  account?: string;
  /** What the session's start is recorded as; launch when empty. */
  why?: string;
  /** Who asked for it. */
  by?: string;
  /** The caller's environment, which the session's starts from. */
  env?: { [key: string]: string };
  /** The vendor's binary found on the caller's PATH; the daemon looks it up itself when empty. */
  binary?: string;
  /** The hl the vendor's hooks call. */
  hl_exe?: string;
  /** The terminal pane the caller runs in; empty with none. */
  handle?: string;
  /** The folder that pane runs in. */
  worktree_id?: string;
}; result: {
    /** The command line to exec. */
    argv: string[];
    /** The session's whole environment, as KEY=VALUE. */
    env: string[];
    /** What the person at the terminal should read before it starts. */
    warnings: string[];
    /** Set for an agent whose sessions run in Chat mode: hl launch runs argv under a holder that owns its stdin and stdout, instead of becoming it. */
    hold?: {
      /** The unix socket the holder serves the session's frames on. */
      socket: string;
      /** The lines written to the CLI first, in order. */
      init: string[];
      /** Text naming the one output line the holder never keeps (the answer to the first line, which carries account details). */
      secret: string;
    };
  } };
  "session.adopt": { params: {
  /** The job's process id: a running child of the calling process. */
  pid: number;
}; result: {
    /** The job adopted. */
    pid: number;
    agent: Who;
  } };
  "prompt.list": { params: {
  agent: Who;
}; result: {
    prompts: Prompt[];
  } & ReadCursor };
  "prompt.answer": { params: {
  agent: Who;
  prompt: string;
  /** A PromptOption.key, or {text} for the free-text answer to a dialog that asks for one; a text answer passes the same gates and the prompt check. An array only answers a `multi` prompt. */
  choice: string | string[] | {
    text: string;
  };
  /** With choice deny on a prompt whose source is hook, stream or capture: a short reason, given to the agent with the deny. bad_request (field note) on any other answer. */
  note?: string;
  request_id: RequestId;
}; result: Accepted };
  "permission.ask": { params: {
  /** The tool's name, as the PermissionRequest hook gives it. */
  tool: string;
  /** The tool call's input as the hook gives it (tool_input): for Bash, command and description. */
  input: { [key: string]: unknown };
  /** A key the hook's run makes once and sends on each of its tries: a try after a daemon restart, with the same key, takes back the agent's open prompt of the one before (the same prompt id), its text from this call. */
  ask: string;
}; result: {
    /** The founder's answer; null when the call ended with none (an hour passed, or the agent runs in Chat mode), and the agent's own dialog shows in its terminal. */
    behavior: ("allow" | "deny") | null;
    /** With deny: what the agent is told, with the founder's note when one was given. */
    message?: string;
    /** With allow, after Always allow: the rule the running session applies from now (the hook's updatedPermissions, destination session). */
    rule?: {
      tool: string;
      content: string;
    };
  } };
  "input.take": { params: {
  agent: Who;
  /** Take the input from the person or device that holds it instead of being refused; the holder notice tells them. It never types into the agent's own turn: typing still waits for it. */
  force?: boolean;
  request_id: RequestId;
}; result: Accepted & {
    holder: InputHolder;
  } };
  "input.release": { params: {
  agent: Who;
  request_id: RequestId;
}; result: Accepted };
  "agent.strip": { params: {
  agent: Who;
}; result: {
    agent: Who;
    model: string | null;
    account: string | null;
    /** Percent of the context window used, as far as the session's own report is trusted. */
    ctx_pct: number | null;
    /** Tokens in use. */
    ctx_used: number | null;
    /** The window the model has, with the agent's own setting applied. */
    ctx_limit: number | null;
    /** Seconds until the prompt cache lapses; negative once it has; null with nothing to measure from. */
    cache_left_s: number | null;
  } & ReadCursor };
  "progress.get": { params: { [key: string]: unknown }; result: {
    /** The note, or null when none is kept. */
    note: string | null;
  } };
  "say": { params: {
  target: Who;
  /** Markdown. It may name images (x-attachments, texts). */
  body: string;
  parent?: RequestName;
  /** Absolute paths of images the message carries (ChatMessage.attachments): PNG, JPEG, GIF or WebP, at most 10 MiB each, at most 20. The daemon reads each and keeps a copy under its home. An agent may name only files under its worktree, its folder or the scratch folder; the founder any. A path outside those, a file that is not an image, or an image whose first bytes do not match its ending is bad_request (field files); the message is not written. */
  files?: string[];
  request_id: RequestId;
}; result: Accepted };
  "access.list": { params: {
  agent: Who;
}; result: {
    rules: AllowRule[];
  } };
  "access.rule_remove": { params: {
  agent: Who;
  /** The rule as access.list gives it. */
  rule: string;
  request_id: RequestId;
}; result: Accepted & {
    /** false when the agent had no such rule. */
    removed: boolean;
    /** A session that started with the rule keeps it until the agent's next fresh session. */
    applies_from: "next_session";
  } };
  "sandbox.always": { params: {
  /** The workspace's key (w3) or name. */
  workspace: string;
}; result: {
    entries: {
      /** host: a host it may reach; command: a command that runs outside the sandbox; write: a folder it may write; cert: the macOS certificate check Go-built tools need (no value). */
      kind: "host" | "command" | "write" | "cert";
      /** The host, command or folder; empty for cert. Text from an agent's ask; draw as text. */
      value: string;
      since: Timestamp;
    }[];
  } };
  "sandbox.always_remove": { params: {
  /** The workspace's key (w3) or name. */
  workspace: string;
  kind: "host" | "command" | "write" | "cert";
  /** The entry's value as sandbox.always gives it; empty for cert. */
  value: string;
  request_id: RequestId;
}; result: Accepted & {
    /** false when the list had no such entry. */
    removed: boolean;
  } };
  "agent.context": { params: {
  agent: Who;
}; result: {
    /** The agent's key. */
    agent: AgentRef;
    /** The version in force, null when it has none. */
    role: {
      text: string;
      /** Who wrote this version: a person's or agent's key, or import for text read from the old files. */
      by: string;
      at: Timestamp;
    } | null;
    /** The version in force, null when it has none. */
    base: {
      text: string;
      /** Who wrote this version: a person's or agent's key, or import for text read from the old files. */
      by: string;
      at: Timestamp;
    } | null;
  } };
  "agent.context.set": { params: {
  agent: Who;
  role?: string;
  base?: string;
  request_id: RequestId;
}; result: Accepted };
  "agent.memory": { params: {
  agent: Who;
}; result: {
    /** The agent's key. */
    agent: AgentRef;
    notes: {
      /** The frontmatter's name, else the file name without .md; agent.memory.remove takes it. */
      name: string;
      /** The file's name in the memory folder. */
      file: string;
      /** The frontmatter's description, empty when it has none. */
      description: string;
      /** The frontmatter's type (user, feedback, project, reference), empty when it has none. */
      type: string;
      /** The text after the frontmatter. */
      body: string;
    }[];
  } };
  "agent.memory.remove": { params: {
  agent: Who;
  name: string;
  request_id: RequestId;
}; result: Accepted };
  "schedules.list": { params: {
  agent?: Who;
}; result: {
    /** By agent in agents.list's order, each agent's in the order it keeps them. */
    schedules: Schedule[];
    /** The agents whose stored schedules cannot be read. The daemon sends none of such an agent's schedules until its value is put right, so they are not in `schedules`. */
    unreadable: {
      /** The agent's key. */
      agent: AgentRef;
      /** What is wrong with the value, as the daemon says it. */
      why: string;
    }[];
    /** The daemon machine's time zone at the call. Every cron and sentence is in that machine's local time, whatever zone the reader is in; next and a fire's at are UTC, as every Timestamp is. A schedule follows the machine's wall clock across a daylight-saving change. */
    zone: {
      /** Its short name as the machine gives it (KST, PDT); a bare offset (+09) for a zone with no name. */
      name: string;
      /** Minutes east of UTC at the call. */
      offset_min: number;
    };
  } };
  "schedule.adopt": { params: {
  agent: Who;
  /** A suggestion's id, as AgentView.template.suggestions gives it. */
  suggestion: string;
  request_id: RequestId;
}; result: {
    agent: AgentRef;
    suggestion: string;
  } };
}

export const AGENTS_METHODS: { [K in keyof AgentsMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "agents.list": { role: "agent", callers: null, write: false, since: 1 },
  "agent.get": { role: "agent", callers: null, write: false, since: 1 },
  "agent.log": { role: "agent", callers: null, write: false, since: 1 },
  "agent.options": { role: "member", callers: null, write: false, since: 1 },
  "agent.places": { role: "member", callers: null, write: false, since: 1 },
  "agent.device.move": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "agent.device.move_now": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "agent.device.move_cancel": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "agent.move": { role: "member", callers: null, write: true, since: 1 },
  "agent.move_cancel": { role: "owner", callers: null, write: true, since: 1 },
  "agent.move_now": { role: "owner", callers: null, write: true, since: 1 },
  "agent.switch_now": { role: "owner", callers: null, write: true, since: 1 },
  "agent.unstall": { role: "owner", callers: null, write: true, since: 1 },
  "agent.force_start": { role: "owner", callers: null, write: true, since: 1 },
  "agent.retire": { role: "owner", callers: null, write: true, since: 1 },
  "agent.rename": { role: "owner", callers: null, write: true, since: 1 },
  "agent.create": { role: "member", callers: null, write: true, since: 1 },
  "session.start": { role: "agent", callers: null, write: true, since: 1 },
  "session.stop": { role: "agent", callers: null, write: true, since: 1 },
  "session.restart": { role: "agent", callers: null, write: true, since: 1 },
  "session.compact": { role: "agent", callers: null, write: true, since: 1 },
  "agent.jobs": { role: "member", callers: null, write: false, since: 1 },
  "agent.job.stop": { role: "member", callers: null, write: true, since: 1 },
  "agent.jobs.stop": { role: "member", callers: null, write: true, since: 1 },
  "agent.server.stop": { role: "member", callers: null, write: true, since: 1 },
  "session.interrupt": { role: "member", callers: null, write: true, since: 1 },
  "session.launch_prepare": { role: "anonymous", callers: null, write: false, since: 1 },
  "session.adopt": { role: "agent", callers: null, write: false, since: 1 },
  "prompt.list": { role: "member", callers: null, write: false, since: 1 },
  "prompt.answer": { role: "member", callers: null, write: true, since: 1 },
  "permission.ask": { role: "agent", callers: null, write: false, since: 1 },
  "input.take": { role: "member", callers: null, write: true, since: 1 },
  "input.release": { role: "member", callers: null, write: true, since: 1 },
  "agent.strip": { role: "member", callers: null, write: false, since: 1 },
  "progress.get": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "say": { role: "agent", callers: null, write: true, since: 1 },
  "access.list": { role: "owner", callers: null, write: false, since: 1 },
  "access.rule_remove": { role: "owner", callers: null, write: true, since: 1 },
  "sandbox.always": { role: "member", callers: null, write: false, since: 1 },
  "sandbox.always_remove": { role: "owner", callers: null, write: true, since: 1 },
  "agent.context": { role: "member", callers: null, write: false, since: 1 },
  "agent.context.set": { role: "owner", callers: null, write: true, since: 1 },
  "agent.memory": { role: "owner", callers: null, write: false, since: 1 },
  "agent.memory.remove": { role: "owner", callers: null, write: true, since: 1 },
  "schedules.list": { role: "member", callers: null, write: false, since: 1 },
  "schedule.adopt": { role: "owner", callers: null, write: true, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const AGENTS_APP_CACHE: { [K in "agents.list" | "agent.get" | "agent.log" | "agent.options" | "agent.places" | "agent.jobs" | "session.launch_prepare" | "session.adopt" | "prompt.list" | "permission.ask" | "agent.strip" | "progress.get" | "access.list" | "sandbox.always" | "agent.context" | "agent.memory" | "schedules.list"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "agents.list": {"resource": "agents", "feed": "agents"},
  "agent.get": {"resource": "agent", "id": "agent", "feed": "agents"},
  "agent.log": false,
  "agent.options": {"resource": "agent-options", "feed": null},
  "agent.places": {"resource": "agent-places", "id": "agent", "feed": "agents"},
  "agent.jobs": {"resource": "agent_jobs", "feed": "agents"},
  "session.launch_prepare": false,
  "session.adopt": false,
  "prompt.list": {"resource": "prompts", "id": "agent", "feed": "for_you"},
  "permission.ask": false,
  "agent.strip": {"resource": "strip", "id": "agent", "feed": "agents"},
  "progress.get": false,
  "access.list": {"resource": "access", "id": "agent", "feed": "agents"},
  "sandbox.always": {"resource": "sandbox-always", "id": "workspace", "feed": "agents"},
  "agent.context": false,
  "agent.memory": false,
  "schedules.list": {"resource": "schedules", "feed": null},
};

/** x-app-write of each write (x-app in core.json). */
export const AGENTS_APP_WRITES: { [K in "agent.device.move" | "agent.device.move_now" | "agent.device.move_cancel" | "agent.move" | "agent.move_cancel" | "agent.move_now" | "agent.switch_now" | "agent.unstall" | "agent.force_start" | "agent.retire" | "agent.rename" | "agent.create" | "session.start" | "session.stop" | "session.restart" | "session.compact" | "agent.job.stop" | "agent.jobs.stop" | "agent.server.stop" | "session.interrupt" | "prompt.answer" | "input.take" | "input.release" | "say" | "access.rule_remove" | "sandbox.always_remove" | "agent.context.set" | "agent.memory.remove" | "schedule.adopt"]: { kind: WriteKind; label: string } | false } = {
  "agent.device.move": {"kind": "decided", "label": "move agent device"},
  "agent.device.move_now": {"kind": "decided", "label": "move agent device now"},
  "agent.device.move_cancel": {"kind": "decided", "label": "cancel agent device move"},
  "agent.move": {"kind": "decided", "label": "move"},
  "agent.move_cancel": {"kind": "decided", "label": "cancel move"},
  "agent.move_now": {"kind": "decided", "label": "move now"},
  "agent.switch_now": {"kind": "decided", "label": "switch"},
  "agent.unstall": {"kind": "decided", "label": "clear stall"},
  "agent.force_start": {"kind": "decided", "label": "force start"},
  "agent.retire": {"kind": "decided", "label": "retire"},
  "agent.rename": {"kind": "decided", "label": "rename an agent"},
  "agent.create": {"kind": "decided", "label": "create"},
  "session.start": {"kind": "decided", "label": "start"},
  "session.stop": {"kind": "decided", "label": "stop"},
  "session.restart": {"kind": "decided", "label": "restart"},
  "session.compact": {"kind": "decided", "label": "compact"},
  "agent.job.stop": {"kind": "uncached", "label": "stop job"},
  "agent.jobs.stop": {"kind": "uncached", "label": "stop all jobs"},
  "agent.server.stop": {"kind": "uncached", "label": "stop server"},
  "session.interrupt": {"kind": "decided", "label": "interrupt"},
  "prompt.answer": {"kind": "decided", "label": "answer"},
  "input.take": {"kind": "decided", "label": "take control"},
  "input.release": {"kind": "decided", "label": "release"},
  "say": false,
  "access.rule_remove": {"kind": "authored", "label": "remove always-allowed rule"},
  "sandbox.always_remove": {"kind": "authored", "label": "remove always-allowed sandbox entry"},
  "agent.context.set": {"kind": "decided", "label": "change an agent's role or standing context"},
  "agent.memory.remove": {"kind": "authored", "label": "remove a memory note"},
  "schedule.adopt": {"kind": "decided", "label": "turn on schedule"},
};

/** The people the agents are drawn as, in look order: each one's head and the colours of its sweater (top) and trousers (bottom). A look is any of these heads with any of these tops and bottoms, or one of the `tops` nobody wears by default, on the sweater or one of the kinds of top, in the head's own skin or one of the skins. No kind is named as a skin is. The pictures and colours are the app's (tools/sprites/people.py); the daemon and the app read the names from here. */
export const LOOKS = {
  people: [
    { head: 'beanie', top: 'green', bottom: 'charcoal' },
    { head: 'hood', top: 'teal', bottom: 'navy' },
    { head: 'afro', top: 'yellow', bottom: 'charcoal' },
    { head: 'bob', top: 'cream', bottom: 'steel' },
    { head: 'cap', top: 'orange', bottom: 'charcoal' },
    { head: 'pony', top: 'amber', bottom: 'denim' },
    { head: 'specs', top: 'wine', bottom: 'khaki' },
    { head: 'ginger', top: 'sky', bottom: 'charcoal' },
    { head: 'buzz', top: 'sage', bottom: 'tan' },
    { head: 'hijab', top: 'navy', bottom: 'grey' },
    { head: 'bun', top: 'blue', bottom: 'charcoal' },
    { head: 'silver', top: 'purple', bottom: 'charcoal' },
    { head: 'locs', top: 'graphite', bottom: 'olive' },
    { head: 'bucket', top: 'red', bottom: 'charcoal' },
    { head: 'flatcap', top: 'brown', bottom: 'brown' },
    { head: 'long', top: 'lilac', bottom: 'charcoal' },
    { head: 'braids', top: 'olive', bottom: 'charcoal' },
    { head: 'glasses', top: 'slate', bottom: 'charcoal' },
  ],
  kinds: ['hoodie', 'shirt', 'jacket', 'tee', 'headphones', 'blazer', 'tie', 'polo', 'waistcoat', 'trench', 'quill', 'satchel', 'camera', 'megaphone', 'apron', 'labcoat', 'vest', 'hivis'],
  tops: ['sun', 'charcoal', 'sand', 'forest'],
  skins: ['fair', 'light', 'tan', 'brown', 'deep', 'dark'],
} as const;
