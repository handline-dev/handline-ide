// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { DocUpdate } from './repos.ts';
import type { ScreenBox, ScreenHolder, ScreenInput, ScreenSource } from './screen.ts';
import type { EndedRequest, InProgressRequest, RequestsCounts, RequestsDecision, RequestsViewRow } from './tasks.ts';
import type { Proposal } from './team.ts';
import type { TerminalRun } from './terminal.ts';
import type { SettingKey } from '../settings.gen.ts';

/** UTC, RFC 3339. */
export type Timestamp = string;

/** Who: an agent's or person's key, or a word the daemon resolves to one (human, an agent's name as hl team lists it). */
export type Who = AgentRef | PersonRef;

/** Ordered lowest to highest. A method's role is the lowest that may call it; every higher role may too. */
export type Role = "anonymous" | "agent" | "member" | "owner";

/** chat is added for the chat view (the UI design update): messages, landing state, transcript items and working state of one agent; events carry `agent`. devices (founder, which includes a paired device; live only): pairing and revocation of devices. proposals: proposals, so a client's tab dot is live; any proven caller, as proposal.list. prefs (member, which includes the founder): the person's view preferences, so a pin made on one device shows on the others. nodes (agent, as people and workspaces): the machines of this master, one event with no data on any change, so a client reads node.status again. for_you (member, which includes the founder): the set of open items waiting on the founder; an event whenever the count's set changes, with the new count (an item that opens carries its Notice, one that closes withdraws it), one for_you.changed when anything else requests.view answers changes, and for_you.notice for a notice with no item (a done task). A client that misses events reads requests.view again. office (member, which includes the founder): an office's layout changed; office.changed carries `workspace`. An agent reads its own office with office.get. */
export type Topic = "status" | "accounts" | "agents" | "people" | "workspaces" | "nodes" | "inbox" | "tasks" | "operations" | "chat" | "devices" | "device_asks" | "proposals" | "prefs" | "for_you" | "office";

export type Caller = {
  kind: "person" | "device" | "agent" | "anonymous";
  /** The key the caller's writes are stored under: the agent's (a<n>), or the person's (p<n>) for a person or their device; empty for anonymous. */
  key: AgentRef | PersonRef;
  /** The agent's key (a<n>) for an agent; the user's name for a person, the device's name for a device. */
  name: AgentRef;
  /** Device id, when kind is device. */
  device?: string;
};

/** Who did a write; recorded on its event. */
export type Actor = {
  kind: "user" | "device" | "agent" | "daemon";
  name: AgentRef | PersonRef;
  device?: string;
};

/** Every write's result. A refusal is the `refused` error; accepted is false only for a call kept as a proposal (x-asks). */
export type Accepted = {
  /** True when the write was made. False only when an agent's call on a method with x-asks was kept as a proposal for the owner, which proposal names. */
  accepted: boolean;
  /** With accepted false, the proposal the owner decides: the write is made when they approve it. */
  proposal?: number;
  /** One sentence for a person. */
  said: string;
  /** True when this is the stored reply to a retried request_id; the action was not repeated. */
  replayed?: boolean;
  [key: string]: unknown;
};

export type RefusalData = {
  code: "refused";
  /** The gate's own sentence. */
  reason: string;
  /** Stable id of the gate that refused; see x-gates. */
  gate?: string;
  /** With gate unpaired, the presented token belongs to a device removed by another person. */
  removed?: true;
  /** With removed, the remover's display name when the removal was recorded. */
  by?: string;
  /** With removed, the removal time in Unix seconds. */
  at?: number;
  /** The command or step that fixes it, when there is one. */
  hint?: string;
  /** With gate settled or proposal_changed: the proposal as it is now. */
  proposal?: Proposal;
  /** With gate settled: the prompt, as it ended. */
  prompt?: {
    id: string;
    /** How it ended, as the chat's prompt item says it: Allowed, Allowed always, Denied, Answered, Cancelled or Withdrawn (open set); null when the daemon kept none. */
    answer_label: string | null;
    /** Who answered; null when no person did. */
    answer_by: string | null;
  };
  /** With gate settled: the end that already holds. */
  settled?: {
    /** The end as it holds now: approved, rejected, withdrawn, removed, ended, expired, allowed, denied... (open set). */
    outcome: string;
    /** True when it is the end this call asked for. */
    same: boolean;
    /** Who settled it; null when the daemon does not know. */
    by: string | null;
    /** The device it was settled on; null when not known. */
    device: string | null;
    /** When, in Unix seconds; null when not known. */
    at: number | null;
  };
  /** With gate confirm: what the call would do and who is told. */
  plan?: string;
  /** With gate duplicate_title: the open task the new one repeats. */
  task?: number;
  /** With gate open_children: the task's open child tasks. */
  children?: {
    task: number;
    state: string;
    assignee: AgentRef | PersonRef;
    title: string;
  }[];
  /** With gate behind: the doc's current version. */
  version?: number;
};

/** Like 2h, 30m, 1d. */
export type Duration = string;

/** Why pull requests could not be read. The daemon reads them with the gh CLI's own login on the machine it runs on (glab's for a GitLab host), never an agent's. */
export type PullUnavailable = {
  /** gh_missing: the gh CLI is not installed on the daemon's machine. gh_logged_out: it is not logged in there (gh auth login). no_repo: the task names a number with no repository, and its holder's folder on this machine has no origin. unread_host: the repository is on a host no reader here reads (not github.com, nor a GitLab host glab is logged in to), so it lands by push; text says so. gone: GitHub has no such pull request, or this login cannot see it. failed: the read failed for another reason, in text. */
  reason: "gh_missing" | "gh_logged_out" | "no_repo" | "unread_host" | "gone" | "failed";
  /** The reason in words a person can act on. */
  text: string;
};

export type InputHolder = {
  kind: "daemon" | "person" | "device";
  /** `daemon`, or the person or device. */
  name: string;
  since: Timestamp | null;
};

export type PromptOption = {
  /** What prompt.answer takes as `choice`. */
  key: string;
  label: string;
  answer?: "yes" | "no" | "other";
  highlighted?: boolean;
  /** On a hook permission prompt's always option that keeps a rule: the exact rule, Tool(content). */
  rule?: string;
};

export type Prompt = {
  /** Opaque; changes whenever the open prompt changes (the daemon uses the screen block's fingerprint). */
  id: string;
  agent: Who;
  /** permission, question, dialog or exit_confirm today; open set. */
  kind: string;
  tool?: string | null;
  command?: string | null;
  reason?: string | null;
  /** The dialog's panel as it is on screen, one string per line. */
  lines: string[];
  /** The choices, parsed from the dialog. Empty until the session-control task fills it; a client falls back to lines. */
  options: PromptOption[];
  /** When the daemon first saw this prompt open. */
  since: Timestamp;
  /** Several options may be picked, then submitted: prompt.answer takes `choice` as an array of PromptOption.key. Absent means false, as for every other prompt, where an array is bad_request. */
  multi?: boolean;
  /** hook: asked through permission.ask, answered allow or deny (or always, where offered) with no terminal typed into. stream: asked by a Chat agent's session on its stream (a permission or a question), answered the same way through prompt.answer. Absent for a prompt read from the agent's screen. capture: asked by hl screen for an app not always allowed (screen.shot), answered allow (Allow once), always (Always allow the app, for all agents, where offered) or deny (Don't allow) through prompt.answer. */
  source?: "hook" | "stream" | "capture";
  /** The app a capture asks for; only with source capture. */
  app?: {
    /** The app's bundle id, read from the window's process; screen.icon gives its icon by it. Always is offered only when that process is signed by Apple, for the Mac App Store, or by a developer team with Apple's certificate, and the entry keeps that signer: a process with the bundle id and another signer is not the app, so it is asked, and its titles stay hidden. Empty for an app with none, which is not offered always. */
    bundle: string;
    name: string;
  };
  /** What a capture prompt asks for: capture (see the app's window) or control (see it and click, type and press keys in it); Always allow keeps the same kind. Only with source capture. */
  grant?: "capture" | "control";
};

/** What an agent or task is doing and why (x-status). */
export type Status = {
  /** One of x-status states. */
  state: string;
  /** One of x-status reasons. */
  reason: string;
  /** The line every view shows for it, as it is. */
  text: string;
  /** When it ends by itself (a clock, a wall's reset); null when nothing says. */
  until: Timestamp | null;
  /** Since when it has been so; null when not known. */
  since: Timestamp | null;
  /** The tasks it waits on, for reason task; for reason paused or load on an agent, the queued tasks the hold keeps from it, oldest first; empty otherwise. */
  tasks: number[];
  /** A standby device that could start the waiting work if its setting changed. */
  standby?: {
    /** The standby node id. */
    device: string;
    others: "none" | "busy" | "offline";
    /** The other node id when there is exactly one, otherwise null. */
    other: string | null;
    /** The task being placed. */
    task: number;
  };
};

export type Event = {
  /** Opaque, increasing integer: the daemon's own stream position, not the id of any other table's row. A client keeps the newest one it saw and resumes from it. */
  cursor: number;
  topic: Topic;
  /** See x-topics for each topic's types. */
  type: string;
  at: Timestamp;
  actor: Actor | null;
  agent: Who | null;
  title: string | null;
  target: {
    screen: string;
    /** Agent key, task or item id. */
    id: string;
  } | null;
  data: { [key: string]: unknown };
};

export type MissingTool = {
  /** The tool. */
  tool: "claude" | "git" | "tmux" | "codex";
  /** A shell command that installs the tool, for a client to show and copy, for example "brew install tmux". */
  fix: string;
  /** The install window tools.install opened for it, while the terminal host keeps that window: running, or failed and not yet replaced by a new run or closed (one that ends 0 closes itself); absent otherwise and on a daemon that does not serve it. */
  install?: ToolInstall;
};

export type DaemonStatus = {
  alive: boolean;
  /** The loaded build's identity: its git sha, or <version>+<sha>[-dirty] for a release build. */
  version: string;
  /** The absolute path of the executable this process runs. */
  exe?: string;
  protocol: number;
  schema: number;
  started_at: Timestamp;
  terminal_host: {
    name: string;
    health: "ok" | "degraded" | "down";
    detail?: string;
  };
  agents: {
    total: number;
    by_state: { [key: string]: number };
  };
  inbox: {
    unread: number;
  };
  /** Null until the first measure, and on a daemon that does not measure. */
  resources?: Resources | null;
  /** The machine's own needs-you items, oldest first; absent when there are none, and on a daemon that does not serve it. A client draws each beside the agents' needs-you cards, in the text given. */
  needs_you?: MachineNeed[];
  /** The tools agents are run with (claude, git, tmux, and codex while an account or agent uses it) that this machine lacks, read at each call; absent when none is missing, when the daemon runs no agent side, and on a daemon that does not serve it. No agent can start while claude, git or tmux is missing, and no codex agent while codex is: a client shows each with its fix. */
  missing_tools?: MissingTool[];
  /** True while a folder of any workspace has a remote on github.com, whether or not gh is installed or signed in; absent when none has, when the daemon runs no agent side, and on a daemon that does not serve it. */
  github_remote?: boolean;
  /** Every vendor this daemon can run agents with, installed or not, for the first-run pick; a client offers only the vendors it supports; absent on a daemon that does not serve it. Unlike missing_tools it says nothing about need: codex is in missing_tools only while an account or agent uses it. */
  vendors?: VendorStatus[];
  /** Null when new work is not paused; absent on a daemon that does not serve it. */
  paused?: DaemonPause | null;
  /** Why no new work starts anywhere in the team, null when it can: hold, new work is paused (daemon.pause). A waiting agent's status names the same reason. Absent on a daemon that does not serve it. */
  starts_held?: "hold" | null;
  /** Absent on a daemon that does not serve it. */
  health?: DaemonHealth;
  /** The week of each vendor that has an account, by name, over its own accounts: only a person moves an agent to another vendor's. Absent on a daemon that does not serve it. */
  weeks?: {
    /** The tool, as Account.vendor has it. */
    vendor: string;
    /** As stats.outlook by_vendor[].budget.left_pct; null when no account counts. */
    left_pct: number | null;
    /** Whether its accounts together run out within the week ahead: whether its by_vendor[].future reaches 0. */
    short: boolean;
  }[];
  /** The master can currently carry agent pages and ports over the relay. Absent or false means they require a direct connection. */
  relay_pages?: boolean;
  /** Absent on a daemon that does not serve it. */
  keep_awake?: DaemonKeepAwake;
  /** The machine this daemon runs on. Absent on a daemon that does not serve it. */
  machine?: Machine;
};

/** A pause of new work on one machine (daemon.pause). */
export type DaemonPause = {
  since: Timestamp;
  /** When it goes on by itself; null when only daemon.resume ends it. */
  until: Timestamp | null;
  /** The machine that is paused: this daemon's (DaemonStatus.machine). Absent on a daemon that does not serve it. */
  machine?: Machine;
};

/** Keeping the machine from idle sleep: what is set and whether it holds now. status.changed is told within 10 s of a change. */
export type DaemonKeepAwake = {
  /** config.yaml keep_awake (settings.get): off; on, held while the daemon runs; working, held while an agent is mid-turn. */
  mode: "off" | "on" | "working";
  /** Whether the daemon holds macOS caffeinate -i now. False under on when caffeinate could not start (not macOS). */
  held: boolean;
  /** When the hold now in force began; absent while not held. */
  since?: Timestamp;
};

/** The machine's state in one line. held, the first that applies: the founder's pause (daemon.pause); a busy machine holding an agent's start now (status reason load), with the count of the agents it holds there in text; any needs_you item; any agent whose status reason is full or wall, with the count in text. ok when nothing holds. status.changed is told within 10 s of a change of level or text. */
export type DaemonHealth = {
  /** held: something holds new work back now. ok: nothing does. A client with no connection shows down itself; the daemon never says it. */
  level: "ok" | "held";
  /** One line for a person naming what set the level, for held; empty for ok. */
  text: string;
  /** When this level began; started_at when it has not changed since the start. */
  since: Timestamp;
  /** What holds, for held: pause, the founder's pause; machine, a busy machine holds a start (machine names it); need, a needs_you item; account, agents wait for an account. Absent for ok and on a daemon that does not serve it. */
  kind?: "pause" | "machine" | "need" | "account";
  /** For kind machine: the node id of the busy machine that holds the start. For kind need: the node id of the machine the need is on (a low disk, or slowness). */
  machine?: NodeRef;
  /** For kinds machine and account: how many agents that hold keeps back now. Absent otherwise. */
  count?: number;
};

export type Repo = {
  name: string;
  path: string;
  default_branch: string;
  setup: RepoSetup;
};

/** What every worktree the daemon makes for the repo gets, set by repo.set. When a spawn makes a worktree (an agent's first, an extra one, or one made again from its branch), the daemon copies `copy` from the repo's own folder, then runs `script` in the new worktree; the agent starts after it. A failed copy runs no script. A failure is told in the spawn's report, as the agent's worktree_setup event and in `last`, never fatal: the agent still starts there. The founder's alone: kept in the protected store, which no agent can write, since the script runs outside any sandbox. */
export type RepoSetup = {
  /** Shell text, run as `$SHELL -lc` in the new worktree with HANDLINE_REPO (the repo's folder) and HANDLINE_WORKTREE set and nothing on stdin, for at most 5 minutes; "" runs nothing. At most 4000 characters. */
  script: string;
  /** Paths relative to the repo's folder, a glob each (`*`, `?`, `[...]`, no `**`), copied into the new worktree: a folder with what it holds. A file already in the worktree is kept, not overwritten. At most 50, each at most 300 characters, none absolute, above the repo or in .git. */
  copy: string[];
  /** The newest run of this setup in a new worktree; null before any. */
  last: RepoSetupRun | null;
};

export type RepoSetupRun = {
  /** When it ran, RFC 3339. */
  at: string;
  worktree: string;
  /** Every copy made and the script exited 0. */
  ok: boolean;
  /** The paths copied, relative to the repo. */
  copied: string[];
  /** Copy entries the repo's folder had nothing for: told, not a failure. */
  missing: string[];
  /** Why it failed in one line (`copying .env: ...`, `script exited 1`, `script stopped after 5m0s`); "" when ok. */
  error: string;
  /** The script's output, its last 4000 bytes. */
  output: string;
};

export type Operation = {
  id: string;
  kind: string;
  state: "running" | "done" | "failed";
  step: string | null;
  steps_done: number;
  steps_total: number | null;
  message: string | null;
  result: { [key: string]: unknown } | null;
  agent: Who | null;
};

export type Settings = {
  terminal_host: {
    choice: string;
    available: string[];
    health: "ok" | "degraded" | "down";
  };
  listener: Listener;
  trust_folders: {
    account: AccountRef;
    agent: Who | null;
    path: string;
  }[];
  hooks: {
    installed: boolean;
    accounts: {
      account: AccountRef;
      installed: boolean;
    }[];
  };
  values: SettingsValues;
  /** With settings.get `agent`: only that agent's own values for the Per agent keys. */
  overrides?: { [key: string]: unknown };
};

/** One terminal row: plain text, no escapes; in format `styled` also its style runs. */
export type Row = {
  text: string;
  /** Set only in format `styled`, never in `text` (those rows have none). Sorted by `from`, not overlapping, none empty, only runs whose style is not the default; what no span covers is drawn in the default style. `text` is the same string `text` would send, so a client that ignores spans loses nothing. */
  spans?: {
    /** First character, counted in Unicode code points of `text`, 0-based. */
    from: number;
    /** One past the last, so the run is [from, to). May go past the end of `text` for blank cells with a background; see x-terminal-styled `spans` for how those count. */
    to: number;
    style: SpanStyle;
  }[];
};

/** Text and styled attaches; null when hidden or above the frame. `x` is in code points of the row's `text`, like `Row.spans`; `y` is in the frame's rows and may be len(lines) or more. Rules: `x-terminal-styled`, Cursor. */
export type Cursor = {
  x: number;
  y: number;
} | null;

export type Capabilities = {
  /** Formats the daemon serves on at least one host. */
  terminal_format: ("text" | "bytes" | "styled")[];
  /** Each terminal host the daemon has and the formats it serves there, e.g. {tmux: [text, bytes]}. Absent: text on the one host it has. */
  terminal_hosts?: { [key: string]: string[] };
  /** agent.detail comes on the agents topic and the last for_you event of a change carries requests, so a client patches an open agent detail and requests.view from the stream. Absent means false: a client reads agent.get again on agent.changed, and requests.view on each for_you event. */
  patches?: boolean;
  /** This daemon is master: its node id and master number, raised by one each time the master moves (node.promote). Runners and apps obey only the highest number they have seen. Absent on a runner. */
  master?: {
    node?: NodeRef;
    number?: number;
  };
  cluster?: Cluster;
};

/** The team this daemon is the master of: its name (cluster_name) and how many machines it has, the master's own and those lent on Run or Pause, as node.status lists them. */
export type Cluster = {
  name: string;
  machines: number;
};

export type Listener = {
  enabled: boolean;
  /** loopback, lan, tailscale or an address. */
  bind: string;
  /** Always an encrypted WebSocket with a certificate; `none` only on loopback. A Tailscale address is just a bind address. */
  encryption: "tls" | "none";
  fingerprint: string | null;
};

/** Chosen by the caller; unique per intended action. */
export type RequestId = string;

/** One method as a daemon lists it: its role and whether this caller may call it. */
export type MethodInfo = {
  name: string;
  since: number;
  role: Role;
  allowed: boolean;
};

/** An xterm palette index (0-15 are the client's theme ANSI colours, 16-255 the fixed cube and greys) or a true colour as lower-case `#rrggbb`. A colour the cell does not have (the default) is left out, never sent as a number. */
export type CellColor = number | string;

/** Only what differs from the default cell: a flag is sent as true or left out, a colour is left out for the default. `inverse` is sent as the flag, not applied: the client swaps the foreground and background it draws, so default colours swap too. A client ignores a key it does not know. */
export type SpanStyle = {
  fg?: CellColor;
  bg?: CellColor;
  bold?: boolean;
  dim?: boolean;
  italic?: boolean;
  underline?: boolean;
  inverse?: boolean;
  strike?: boolean;
};

/** Chosen by the daemon when an upload completes. */
export type AttachmentId = string;

/** Words of a task's text between its image references. */
export type TextPart = {
  text: string;
};

/** An image a task's text names, where it names it. */
export type ImagePart = {
  /** The Attachment; only `id` when the image is gone. */
  image: {
    id: AttachmentId;
    name?: string;
    /** As Attachment.mime. */
    mime?: string;
    bytes?: number;
    /** As Attachment.width. */
    width?: number;
    /** The picture's height in pixels; present exactly when width is. */
    height?: number;
  };
  /** The words in the reference's brackets; what a client shows when it cannot draw the image. */
  caption: string;
  /** true when the image is no longer kept: the client shows the caption without a picture. */
  gone?: boolean;
  /** Where the image is stored. Only for an agent caller, which reads it by path; a member or founder client never gets it. */
  path?: string;
  /** true when the founder deleted the image (attachment.remove), always with gone: the client says it was deleted. */
  removed?: boolean;
};

/** The request's ref: 12 lowercase hex characters, unique and not guessable from another request's. The integer id stays the request's key everywhere else. */
export type RequestRef = string;

/** One host this machine can be reached on from another device. */
export type NetworkAddress = {
  /** An IPv4 literal or a name: what network_addresses and device.pair's address take. */
  host: string;
  /** lan: a private IPv4 (10/8, 172.16/12, 192.168/16) of a LAN or Wi-Fi interface. tailscale: the Tailscale interface's 100.64/10 address. tailscale_name: the MagicDNS name (*.ts.net), served on that address. mdns: name.local, served on every LAN address. */
  kind: "lan" | "tailscale" | "tailscale_name" | "mdns";
  /** The interface it is on; empty for mdns, which spans them. */
  interface: string;
  /** For a lan address, what its interface is: wifi or ethernet, by the machine's own name for its port (macOS networksetup, Linux /sys/class/net); null when it is neither (a Thunderbolt bridge) or cannot be told, and for every other kind. */
  medium: ("wifi" | "ethernet") | null;
  /** A door is open for it now. */
  listening: boolean;
  /** How it is served when chosen: tls for lan and mdns, none for the Tailscale kinds (unless the daemon was given -cert). */
  encryption: "tls" | "none";
};

/** The hosts this machine can be reached on, read now: loopback and public addresses are never listed. */
export type ConnectionAddresses = {
  addresses: NetworkAddress[];
  /** SettingsValues.network_addresses. */
  network_addresses: string[] | null;
};

/** A request named by its integer id, or by its ref: msg_ and the 12 hex characters, or the hash alone, or a prefix of at least 6 of them that begins only one request the caller may read (an ambiguous one is bad_request). A request the caller may not read is not_found, the same answer as one that does not exist. */
export type RequestName = number | string;

/** What the machine and each agent use, measured every 15 s: one ps read for every agent. A figure the daemon could not read is 0. */
export type Resources = {
  /** When it was measured. */
  at: Timestamp;
  /** Per agent with a terminal pane: its pane process and every process under it. */
  agents: { [key: string]: {
    /** CPU in percent of one core, summed over the tree (ps %cpu): over 100 on several cores. */
    cpu_pct: number;
    /** Memory summed over the tree: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
    rss_bytes: number;
  } };
  machine: {
    /** Free space of the volume the daemon home is on. */
    disk_free_bytes: number;
    disk_total_bytes: number;
  };
};

/** How the person's agent list and dock show agents and workspaces, the same on every device. */
export type NavPrefs = {
  /** Pinned agents in the person's order: the dock shows them first and the list on top. No name twice. */
  pins: Who[];
  /** The list shows only agents with something unread or waiting on the person. */
  unread_only: boolean;
  /** State groups the list hides: needs (waiting, blocked), working, waking, idle, sleeping (parked, none). */
  hidden: ("needs" | "working" | "waking" | "idle" | "sleeping")[];
  /** tree: team, lead, members by parent. flat: urgency first, then by name. */
  layout: "tree" | "flat";
  /** The person's order for the tree layout: agents under one parent, and the top-level agents, stand in this order; one not listed (a new agent) comes after the listed ones, by name. The flat layout ignores it. No name twice. */
  order: Who[];
  /** The sections the list shows folded: a workspace's by its key (Workspace.key), a group's as `group:` and its id (WorkspaceGroup.id). None twice. */
  folded: string[];
  /** The person's order of the workspaces, by key (Workspace.key): every list of workspaces stands in it; one not listed (a new workspace) comes after the listed ones, in the order of workspaces.list. None twice. */
  workspace_order: WorkspaceRef[];
  /** For you items the founder put off, by `kind:id` (ForYouItem.kind and id, such as `task:42`). prefs.set merges this key entry by entry: an entry sets or replaces one item, null clears it; the other entries stay, so two devices deferring different items lose nothing. An entry holds only for the ask it was given for: a newer ask on the item ends it. One whose time passed or whose task ended puts nothing off; the daemon drops it once its item waits no more. An item with no entry is put off only by the day its agent gave it (task.comment.add from). */
  later?: { [key: string]: Later | null };
};

/** Any keys of NavPrefs; each given key replaces the stored value whole, except `later`, which merges entry by entry. */
export type NavPrefsChanges = {
  /** Pinned agents in the person's order: the dock shows them first and the list on top. No name twice. */
  pins?: Who[];
  /** The list shows only agents with something unread or waiting on the person. */
  unread_only?: boolean;
  /** State groups the list hides: needs (waiting, blocked), working, waking, idle, sleeping (parked, none). */
  hidden?: ("needs" | "working" | "waking" | "idle" | "sleeping")[];
  /** tree: team, lead, members by parent. flat: urgency first, then by name. */
  layout?: "tree" | "flat";
  /** The person's order for the tree layout: agents under one parent, and the top-level agents, stand in this order; one not listed (a new agent) comes after the listed ones, by name. The flat layout ignores it. No name twice. */
  order?: Who[];
  /** The sections the list shows folded: a workspace's by its key (Workspace.key), a group's as `group:` and its id (WorkspaceGroup.id). None twice. */
  folded?: string[];
  /** The person's order of the workspaces, by key (Workspace.key): every list of workspaces stands in it; one not listed (a new workspace) comes after the listed ones, in the order of workspaces.list. None twice. */
  workspace_order?: WorkspaceRef[];
  /** Entries to set or clear in NavPrefs.later: an entry sets or replaces one item's deferral, null clears it; the other items stay. A key is `kind:id` of a For you item (kind task, comment or machine: a prompt, a proposal or a macOS ask cannot be put off); an entry has exactly one of until and after_task. An until that has passed means now: the item is back in the turn, also before the day its agent gave it, which null leaves standing. */
  later?: { [key: string]: Later | null };
};

/** The person's view preferences, one set for the founder's devices, kept by the daemon. A new daemon serves the defaults: no pins, unread_only false, hidden empty, layout tree, order empty. */
export type Prefs = {
  nav: NavPrefs;
};

/** The last long action of a subject that is not dismissed, running or ended (action.cancel cancels a running one that is cancellable), in the list that subject's screen reads: a workspace's move, an agent's start or takeover of a chat, an account's login, a person's GitHub connection, a machine's update or take-over as main, a pairing. Absent before the first and once it is dismissed. It stays until the next action of its kind for the subject begins, so a screen can say how it ended after the window that began it is closed. A restart of Handline ends one still running as failed, saying so. said is the whole reason a failed one ended, as the person reads it. */
export type LastAction = {
  id: number;
  /** move: a workspace's move to another machine. task_move: a task's move to another machine. agent_device_move: an agent's move to another device without a task, or its return to Automatic. agent_start: a new agent's first start (agent.create), kept on the agent. continue_chat: an agent taking over a person's own chat, kept on the agent. login: an account's login (account.login). github: a person's GitHub connection (github.connect). update: a machine's Update (device.update). make_main: a machine taking over as the main computer (device.make_master). pair: a pairing code's life (device.pair). cli_update: a vendor's CLI being installed or updated on a machine (device.install_cli or device.update_cli). */
  kind: "move" | "task_move" | "agent_device_move" | "agent_start" | "continue_chat" | "login" | "github" | "update" | "make_main" | "pair" | "cli_update";
  state: "running" | "done" | "failed" | "cancelled";
  /** The stage it reached: for a move wait (stop when told Move now), clone, send, place, then done; for an agent start, start; for a takeover, note; for a login or a GitHub connection, waiting. */
  stage: string;
  /** For a task or agent device move, the destination node id. */
  target?: string;
  /** What happened, as the person reads it; empty while it runs. */
  said: string;
  /** Unix seconds. */
  started_at: number;
  /** Unix seconds; absent while it runs. */
  ended_at?: number;
  /** How far a running action has come, when it can count: done of of, in the unit of its stage (a move's folders cloned, bytes sent, worktrees placed, agents let go). Absent for a kind or a stage that cannot count, and until the total is known; absent once it ended. Written by the daemon with the stage, never worked out by a screen. */
  progress?: {
    done: number;
    of: number;
  };
  /** True while a running action can still be cancelled (action.cancel): a cancel now would undo it. False past its point of no return (a move after it commits to the target), for a kind that has no cancel, and once it ended. */
  cancellable?: boolean;
};

export type ReadCursor = {
  /** The newest stream cursor when this read began. An event above it may be in the answer already (applying it again changes nothing); none at or below it is missing. A client drops the events at or below it for this answer. */
  cursor: number;
};

/** Something the machine needs of the founder, which no agent has: not a task and not an inbox message. */
export type MachineNeed = {
  /** disk: free space is under 10 GB. It stays until space is back over the floor plus 2 GB. slow: Handline's requests have been slow for several minutes, while the setting slow_watch is on. It stays until 15 minutes pass without a slow one. */
  kind: "disk" | "slow";
  since: Timestamp;
  /** The item in plain words: the machine's device name, and the free space or that Handline is slow. */
  text: string;
  /** Kind slow only: the figures of the slow spell. */
  slow?: Slowness;
};

/** One recorded spell of slow requests. */
export type SlowSpell = {
  id: number;
  started_at: Timestamp;
  last_slow_at: Timestamp;
  /** Null while the spell is on. */
  ended_at: Timestamp | null;
  /** It opened too soon after a told spell, so it sent no notice. */
  quiet: boolean;
  seconds: number;
  causes: string[];
  programs: string[];
  start: SlowMinute;
  worst: SlowMinute;
  latest: SlowMinute;
  worst_seconds: number;
  /** The CPU profile taken at the start, on the main computer; empty when none was. */
  profile: string;
};

/** What the machine was doing in one slow minute. */
export type SlowMinute = {
  at: Timestamp;
  load: number;
  cores: number;
  /** The share of one core the daemon used. */
  daemon_cpu_pct: number;
  /** The stages of a tick that ran long just before; empty when none did. */
  slow_tick: string;
  /** Calls refused for a locked database since the first slow minute. */
  locked: number;
  /** The processes using the most CPU, by executable name alone. */
  top: {
    name: string;
    cpu: number;
  }[];
  /** The slowest methods, by average. */
  methods: {
    method: string;
    n: number;
    avg_ms: number;
    max_ms: number;
  }[];
};

/** A spell of slow requests on the main computer, as it stands. */
export type Slowness = {
  /** The name of the device that is slow. */
  device: string;
  /** How long a request takes now: the average of the slowest kind of request in the latest slow minute. */
  seconds: number;
  /** locked: a request failed because the database was locked. busy: the device's load is over twice its cores while Handline uses less than one core. handline: neither, so the cause is Handline itself. locked and busy may both hold; handline stands alone. */
  causes: ("busy" | "locked" | "handline")[];
  /** The names of up to three programs using the most CPU, most first; empty when none could be read. */
  programs: string[];
};

/** attachment.remove deleted this image or file: a client marks every ImagePart and CommentFile with this id gone and removed, without refetching. */
export type AttachmentRemoved = {
  id: AttachmentId;
};

/** Why a For you item is out of its group and when it returns: at the time `until`, or when the task `after_task` is done or discarded; exactly one is present. The founder's choice, kept in NavPrefs.later under the item's `kind:id`, else the day the asking agent gave (task.comment.add from), as until; the daemon reads it in the for_you count, Task.waiting and Task.status (on and reason later) and AgentView.waits_on, and the apps hide and return the item on their clock and on task.changed. */
export type Later = unknown | unknown;

/** One open item waiting on the founder. A task given to the founder (or the ask on it) is `task`, an agent's `@human` ask in a task comment is `comment`, an agent's open permission prompt or dialog is `prompt`, a proposal that waits is `proposal` (a run proposal on the task its agent raised it on, standing for the owner's turn it put there, and listed with need running while the run it started runs), something the machine needs is `machine`, and macOS permission windows an agent's command raised, while one is up, are `macos` (news only: the person answers them in the macOS window, so their need is alert and no count holds them). A plain say is not an item: nothing is asked. */
export type ForYouItem = {
  kind: "task" | "comment" | "prompt" | "proposal" | "machine" | "macos" | "offline_device";
  /** task: the task number. comment: the comment's number (InboxItem.comment), or the request's ref for an ask that is on no task. prompt: Prompt.id. proposal: the proposal's id (Proposal.id). machine: the warning, `disk`, `slow`, `login:<account>`, `delivery:<ref>` or `undelivered:<task>`. macos: MacAsk.id. offline_device: the node id and its last-seen Unix timestamp, joined by @. The pair (kind, id) names the item, as in the keys of NavPrefs.later. */
  id: string;
  /** Who asks; null for the machine. */
  agent: Who | null;
  /** One line: a task's title, a comment's first line, a prompt's command or tool, a proposal's title, the warning in plain words. */
  title: string;
  /** The task the item is on; null for one on no task. The items of one task are one row of the turn and one in the count. */
  task: number | null;
  /** Kind machine, the disk and slow warnings only: the node id of the machine whose disk is low or that is slow. */
  machine?: NodeRef;
  /** Kind offline_device: the node, when its offline spell began, and the movable tasks. */
  offline_device?: {
    node: string;
    since: Timestamp;
    tasks: {
      task: number;
      from: string;
    }[];
  };
  /** What the item asks of the founder, set from what it is, as RequestsViewRow.need: approval (its task is Ready for their Approve), decision (their turn or a decision raised for them on a task, or a prompt that is not a permission), question (an ask in a comment, or on no task), permission (a permission prompt), proposal, review (a review offer), running (a run the founder allowed, while it runs: listed with its Stop, in no count), alert (the machine needs something done by hand, or a macOS permission window is up), note (news of a task, which its holder acts on). An alert, a note or a running run is in no count. */
  need: "approval" | "decision" | "question" | "permission" | "proposal" | "review" | "running" | "alert" | "note";
  /** When it began to wait, or came back from later. */
  since: Timestamp;
  /** Only while the item is put off, by the founder (NavPrefs.later) or by the day its agent gave it, and that is not over. */
  later?: Later;
  /** Kind prompt only: the prompt itself, as the agent's own detail gives it, its kind, tool, command, reason and lines included, so a client words the item from it. */
  prompt?: Prompt;
  /** Kind macos only: the windows and what raised them. */
  macos?: MacAsk;
};

/** The data of a for_you.opened event: an item joined the count (it opened, or came back from Later). */
export type ForYouOpened = {
  item: ForYouItem;
  /** The count with it. */
  count: number;
  /** The item's agent by the name the person uses, absent when it has none but its key. The event's title has each key ref written out as @ and that name, for a reader with no directory (a push note). */
  agent_name?: string;
  /** The item's notice for the person; absent when its kind is switched off. */
  notice?: Notice;
  /** What changed in requests.view with this event; on the last event of a change that moves what it answers, absent on the others. */
  requests?: RequestsChange;
};

/** The data of a for_you.closed event: an item left the count (answered anywhere, closed, discarded, withdrawn, or deferred). */
export type ForYouClosed = {
  kind: "task" | "comment" | "prompt" | "proposal" | "machine";
  id: string;
  /** The count without it. */
  count: number;
  /** The id of the notice to take down (Notice.id); absent while another open item still holds that id. */
  withdraw?: string;
  /** What changed in requests.view with this event; on the last event of a change that moves what it answers, absent on the others. */
  requests?: RequestsChange;
};

/** The data of a for_you.changed event: something requests.view answers changed (a decided task moved on, a row's title, state or unread comments) and no item opened or closed. */
export type ForYouChanged = {
  requests: RequestsChange;
};

/** The data of a for_you.settled event, sent when settled.get's answer changes: every agent went still or got busy again, or has now been still for two minutes. It changes nothing requests.view answers, and is the same for every person. */
export type ForYouSettled = {
  /** Every agent has been still for two minutes. */
  settled: boolean;
  /** When every agent went still, unix seconds; null while one is busy. */
  settled_since: number | null;
};

/** The data of a for_you.notice event: a notice with no item behind it, a done task (Notice.kind `done`). It changes nothing requests.view answers. */
export type ForYouNotice = {
  notice: Notice;
  /** The person's count now. */
  count: number;
};

/** A notification for one person, written by the daemon for every device alike, desktop and phone, in English: what to do and where. Only what only the person can act on is one. A newer notice with the same id takes the older one's place; for_you.closed withdraws it by id. */
export type Notice = {
  /** One per task (`task:<n>`, also for an ask in a comment on it), else the For you item's `kind:id`: the collapse id on a phone. */
  id: string;
  /** What the person is asked to do. Each kind has its setting push_<kind>; one switched off gets no notice. */
  kind: "allow" | "decide" | "review" | "done" | "by_hand";
  /** The kind's verb and where: `Allow a command · harbor` (a proposal by its kind: `Allow a rules change`, `Allow a team change`, a bundle `Allow 3 changes`), `Decide · <workspace>`, `Review · <workspace>`, `Done · <workspace>`, `Do by hand · <machine>`; no ` · ` part when there is no workspace. */
  title: string;
  /** One line of plain words, at most about 180 characters: `<agent>: <task title>` (a proposal with no task: the first line of why it asks; an ask on no task: its first line), or the machine's own line for by_hand (`Claude account2 needs logging in`). Names written out; never a command, path, key, sha or task number. */
  body: string;
  /** Shown with no sound: every done notice, and every notice while push_sound is off. */
  silent: boolean;
  /** For a proposal that can be allowed from its notice, the proposal.list digest at the time of the notice. Absent for preferences proposals, prompt text changes and proposals that require secret values. The recipient opens a preferences proposal to review and decide it. */
  subject?: string;
};

/** A machine a daemon runs on. The pause is a machine's state: with several machines each has its own. */
export type Machine = {
  /** The machine's id: made once by its daemon and kept, so a rename keeps it. */
  id: NodeRef;
  /** The machine's name as its owner set it (the computer name), else its host name. */
  name: string;
};

export type VendorStatus = {
  /** The vendor as account.add takes it: claude, codex, or another the daemon has a driver for. */
  vendor: string;
  /** The command the daemon runs for it, for example "codex". */
  binary: string;
  /** Whether the command is on the daemon's PATH, read at each call. */
  installed: boolean;
  /** A shell command that installs it, for a client to show and copy, for example "curl -fsSL https://chatgpt.com/codex/install.sh | CODEX_NON_INTERACTIVE=1 sh". */
  fix: string;
  /** As MissingTool.install, while installed is false. */
  install?: ToolInstall;
};

export type ToolInstall = {
  /** The install window's handle, as tools.install answered it and terminal.attach takes it. */
  terminal: string;
  /** Whether its command failed (one that ends 0, the tool found, closes its window): false while it runs; git's runs until Apple's installer closes, and fails when the command line tools did not come. The window's last line says how it failed. */
  ended: boolean;
};

/** One thing search found, with what opens it: a task by its number, a comment by its task and its id, a message by its number and the chat that shows it. */
export type SearchHit = {
  /** task: a task, found by its title, its brief or what its end kept; comment: a comment on a task; message: a chat message. */
  kind: "task" | "comment" | "message";
  /** When the task was opened, or the comment or message written. */
  at: Timestamp;
  /** One line of the text around the first match, at most 160 characters, with … where it was cut. A mention is as stored (<@key>). */
  snippet: string;
  /** Only a task: where the text was found, the first of these that holds it. result is its done evidence or its report. */
  field?: "title" | "brief" | "result";
  /** A task: its number. A comment: the task it is on. A message: the first task it delivers, when it delivers one. */
  task?: number;
  /** The title of `task`. */
  title?: string;
  /** Only a comment: its id (Comment.id). */
  comment?: number;
  /** Only a message: its number; chat.locate gives the page around it. */
  request?: number;
  /** Only a message: the agent whose chat shows it. */
  agent?: Who;
  /** A comment: its author. A message: who sent it. */
  from?: Who;
};

/** One setting at one scope, as the registry lists it: what it is, its value in force, its default there, and its last change. */
export type SettingItem = {
  /** The setting's name, as setting.set takes it. */
  key: SettingKey;
  /** The setting's name for a person. */
  label: string;
  /** The heading it is listed under. */
  group: string;
  kind: "bool" | "int" | "number" | "choice" | "text" | "list";
  /** Every scope the setting is kept at. */
  scopes: ("cluster" | "workspace" | "agent" | "device" | "account" | "person")[];
  /** Kind choice: the values it takes. Kind int: the only whole numbers it takes, when not every one from min to max (cpu_limit_pct). */
  choices?: (string | number)[];
  /** What a change does to a running session: next_session, a launch reads it, so it applies from the session's next fresh start (a person's change starts one at an idle moment); told, a kept rule the session is told of in a message; none, it is read as it goes and nothing waits on a session. */
  effect: "next_session" | "told" | "none";
  /** Kind int or number: the least value. */
  min?: number;
  /** Kind int or number: the greatest value; absent for no bound. */
  max?: number;
  /** The owner's settings screens show it; absent: it is set through hl or an agent. */
  surface?: boolean;
  /** The value in force at this scope: its own, or what it follows. */
  value: unknown;
  /** What it stands at with no value of its own here: for an agent or a workspace the team's value, for the team the built-in, for a device the one its Mac app's build reads; null for none (a value that follows another setting, or a device with no Mac app open). */
  default: unknown;
  /** It has a value of its own here that is not the default: Changed, which Reset undoes. */
  differs: boolean;
  /** Who changed it last at this scope (an agent's or person's key); null when no change is recorded. */
  changed_by: unknown;
  /** When, unix seconds; null with changed_by. */
  changed_at: unknown;
  /** For a team value of a setting an agent or a workspace also keeps: the agents' keys (a rule: the workspaces' names) whose own value differs. Absent otherwise. */
  differ?: string[];
};

/** Every setting kept at one scope, in the order screens list them. */
export type SettingsList = {
  scope: "cluster" | "workspace" | "agent" | "device" | "account" | "person";
  /** The agent's key, the workspace's id, the device's node id, the account's name, the person's key; empty for the team. */
  target: string;
  settings: SettingItem[];
};

/** What changed in requests.view (at decided_limit 10), carried by the for_you event that ends a change of it. A row's key is `t` and its task number, or for a row with no task its source, `:` and its id. A client builds each section from order, taking a row from rows or else from its own answer, and reads the answer again when one is in neither. */
export type RequestsChange = {
  view: {
    /** By section, the key of each of its rows, in order: a row not in rows is the one the section held before. */
    order: {
      turn: string[];
      alerts: string[];
      running: string[];
      later: string[];
    };
    /** By section, the rows new to it or changed since the change before, by row key. */
    rows: {
      turn: { [key: string]: RequestsViewRow };
      alerts: { [key: string]: RequestsViewRow };
      running: { [key: string]: RequestsViewRow };
      later: { [key: string]: RequestsViewRow };
    };
    counts: RequestsCounts;
    /** The whole decided page, only when it changed; with decided_more. */
    decided?: RequestsDecision[];
    decided_more?: boolean;
    /** The whole ended list, only when it changed. */
    ended?: EndedRequest[];
    /** The whole list of requests in progress, only when it changed. */
    in_progress?: InProgressRequest[];
  };
  /** The stream cursor of the moment the change was read at; a client whose own read began at or after it already has what it says. Absent on a daemon that does not say: the event's own cursor stands then. */
  at?: number;
};

/** The macOS permission windows one command of an agent raised on a machine, while one is up and after. macOS alone answers such a window, on the machine it is on; the daemon reads that a window was asked for, by which process, and how it went from that machine's tccd log and window list, and says which agent's command it was. It is not a Prompt: it has no choices, and prompt.answer never reaches it. */
export type MacAsk = {
  /** Its id: ForYouItem.id of its macos item. */
  id: string;
  /** The node id of the machine the windows are on (Machine.id). */
  node: NodeRef;
  /** That machine's name. */
  machine: string;
  /** The agent whose program asked; null for a program under Handline's name that leads to no agent. */
  agent: Who | null;
  /** The task the agent held when the first window was asked; null for none. */
  task: number | null;
  /** The command that asked, as the agent's running call says it (the chat keeps it so), else the process's own command line; empty when neither was read. */
  command: string;
  /** When its first window was asked for. */
  since: Timestamp;
  /** The command is over while a window may still be up: a window outlives what raised it. */
  ended: boolean;
  /** Each window, in the order asked. */
  asks: {
    /** What macOS asks for, as System Settings names it: Desktop folder, Downloads folder, Screen Recording, Accessibility, Automation, Camera. */
    name: string;
    /** waiting: its window is up. allowed, denied: as the person answered it. answered: its window went and the log does not say how. */
    state: "waiting" | "allowed" | "denied" | "answered";
    /** When it was asked for, or when it left waiting. */
    at: Timestamp;
  }[];
};

/** The config.yaml settings setting.set writes, by key: any of SettingsValues' keys; null removes one. */
export type SettingsChanges = {
  /** The team's name, one line. A board without one gets two random words in Title Case ("Blue Harbor") at the daemon's start; the owner renames it. A write is trimmed; a blank one, one over 40 characters, more than one line or null is bad_request naming cluster_name: a team always has a name. */
  cluster_name?: string;
  /** Once the context passes the compact line, nothing more is typed into a running turn: what arrives goes to the fresh session. A task in progress closes (done or handed on) before the compact runs; between turns of that task what arrives is typed as usual. Off: the compact waits for the turn to end and holds what arrives for 10 minutes at most. Per agent with `agent`: that agent's own switch, over the global one. null removes the key (back to the default). */
  compact_at_task_end?: boolean | null;
  /** The effort a new claude agent gets when it is made without one. Existing agents keep theirs. null removes the key (back to the default). */
  default_effort_claude?: ("low" | "medium" | "high" | "xhigh" | "max") | null;
  /** The effort a new codex agent gets when it is made without one; codex runs xhigh and max as high. Existing agents keep theirs. null removes the key (back to the default). */
  default_effort_codex?: ("low" | "medium" | "high" | "xhigh" | "max") | null;
  /** The model a new claude agent gets when it is made without one: an agent.options model alias or a full model id, passed to the CLI as is. One word, not starting with -. Existing agents keep theirs. null removes the key (back to the default). */
  default_model_claude?: string | null;
  /** The model a new codex agent (one hired by proposal; agent.create makes claude agents) gets when it is made without one, passed to codex as is. One word, not starting with -. Default "": codex's own default. Existing agents keep theirs. null removes the key (back to the default). */
  default_model_codex?: string | null;
  /** The daemon restarts itself when its own code changed (hl dev-mode). null removes the key (back to the default). */
  dev_mode?: boolean | null;
  /** Keep the machine from idle sleep: off; on (held while the daemon runs); working (held while an agent is mid-turn, released when the last one stops). The daemon holds macOS caffeinate -i; closing the lid still sleeps. Applied at the next tick, without a restart. null removes the key (back to the default). */
  keep_awake?: ("off" | "on" | "working") | null;
  /** Hosts the network listener serves, from connection.addresses, each on the -listen port: a door on each of their addresses, made again within seconds when the setting or the interfaces change (no restart). The web page is served on each. null (the default) serves each host a live pairing code or a paired device names (device.pair opens a door for the host it names), and loopback alone while there is neither; [] serves none. For tests and servers: a person never sets it. A host the machine has no address for now is served when it has one again. A write answers unreachable_devices: the paired devices whose host is no longer served. A host the machine cannot be reached on is refused, gate address. A client connected through a host it drops is cut off before the answer; its retry with the same request_id reads it. null removes the key (back to the default). */
  network_addresses?: string[] | null;
  /** Under the pace usage policy, how many points of the week an account may run ahead of its pace line and still count as ahead, not over (a person may lose a day of work, and what is spent early is drawn from later). Beyond it the account is over its pace. Fast has no weekly line, so it is not read there. null removes the key (back to the default). */
  pace_ahead_pts?: ("0" | "10" | "20" | "30") | null;
  /** The folder a new workspace's folder, or a clone, is made in when none is given; ~/Handline unless set. Workspaces made before keep their folders. A write takes an absolute folder path; anything else is bad_request naming projects_folder. null removes the key (back to the default). */
  projects_folder?: string | null;
  /** Whether a notice plays the system sound; off, every Notice is silent. The shell that raises notices reads this. null removes the key (back to the default). */
  push_sound?: boolean | null;
  /** Cancel a read of the daemon's board that runs past this long, and log it with its statement: off, the default, or 10s, 30s, 1m, 5m. A read that runs for minutes keeps the board's log from being checkpointed and slows every read. A read already returning rows is ended at its next row. Re-read every 10 seconds, without a restart. null removes the key (back to the default). */
  read_deadline?: ("off" | "10s" | "30s" | "1m" | "5m") | null;
  /** Whether the lead's first task may read the first line of each recent ask the person typed to their own Claude Code and Codex (how they already work); asked on the Bring your setup card (setup.scan). On unless set off. null removes the key (back to the default). */
  recent_asks?: boolean | null;
  /** Watch for slowness: tells the owner when Handline is slow for several minutes, and records why (hl daemon slow). null removes the key (back to the default). */
  slow_watch?: boolean | null;
  /** The release channel the team updates from, kept on the board: the main computer's Mac app follows it (app.set_channel, at each connect and each change) and every other Mac's app runs its release. null until the first app of a main computer told the one it reads, which the team then keeps. It has no default to go back to. */
  update_channel?: "stable" | "nightly" | "canary";
  /** The team's usage policy: whether extra hands (a subagent, a seat that takes a task while its agent is busy) start while an account is over its pace for the week. pace, the default: a subagent starts only while its agent's account is behind or ahead of its pace line, and a seat only while some account it may run on is; else the agent does the work itself. fast: they start until an account's limit. Neither holds an agent's own work, a person's message, or a subagent of a defined type (one with a definition file), and neither decides which account anything runs on. An unknown pace holds nothing. null removes the key (back to the default). */
  usage_policy?: ("pace" | "fast") | null;
};

/** Every global setting by its config.yaml name, with its default; every one is the founder's to set. Per-account keys (label, usage recovery, cycle) are setting.set at the account; per-agent keys are setting.set at the agent and schedule.*; a key marked Per agent is also set at an agent. */
export type SettingsValues = {
  /** The team's name, one line. A board without one gets two random words in Title Case ("Blue Harbor") at the daemon's start; the owner renames it. A write is trimmed; a blank one, one over 40 characters, more than one line or null is bad_request naming cluster_name: a team always has a name. */
  cluster_name?: string;
  /** Once the context passes the compact line, nothing more is typed into a running turn: what arrives goes to the fresh session. A task in progress closes (done or handed on) before the compact runs; between turns of that task what arrives is typed as usual. Off: the compact waits for the turn to end and holds what arrives for 10 minutes at most. Per agent with `agent`: that agent's own switch, over the global one. */
  compact_at_task_end?: boolean;
  /** The effort a new claude agent gets when it is made without one. Existing agents keep theirs. */
  default_effort_claude?: "low" | "medium" | "high" | "xhigh" | "max";
  /** The effort a new codex agent gets when it is made without one; codex runs xhigh and max as high. Existing agents keep theirs. */
  default_effort_codex?: "low" | "medium" | "high" | "xhigh" | "max";
  /** The model a new claude agent gets when it is made without one: an agent.options model alias or a full model id, passed to the CLI as is. One word, not starting with -. Existing agents keep theirs. */
  default_model_claude?: string;
  /** The model a new codex agent (one hired by proposal; agent.create makes claude agents) gets when it is made without one, passed to codex as is. One word, not starting with -. Default "": codex's own default. Existing agents keep theirs. */
  default_model_codex?: string;
  /** The daemon restarts itself when its own code changed (hl dev-mode). */
  dev_mode?: boolean;
  /** Keep the machine from idle sleep: off; on (held while the daemon runs); working (held while an agent is mid-turn, released when the last one stops). The daemon holds macOS caffeinate -i; closing the lid still sleeps. Applied at the next tick, without a restart. */
  keep_awake?: "off" | "on" | "working";
  /** Hosts the network listener serves, from connection.addresses, each on the -listen port: a door on each of their addresses, made again within seconds when the setting or the interfaces change (no restart). The web page is served on each. null (the default) serves each host a live pairing code or a paired device names (device.pair opens a door for the host it names), and loopback alone while there is neither; [] serves none. For tests and servers: a person never sets it. A host the machine has no address for now is served when it has one again. A write answers unreachable_devices: the paired devices whose host is no longer served. A host the machine cannot be reached on is refused, gate address. A client connected through a host it drops is cut off before the answer; its retry with the same request_id reads it. */
  network_addresses?: string[] | null;
  /** Under the pace usage policy, how many points of the week an account may run ahead of its pace line and still count as ahead, not over (a person may lose a day of work, and what is spent early is drawn from later). Beyond it the account is over its pace. Fast has no weekly line, so it is not read there. */
  pace_ahead_pts?: "0" | "10" | "20" | "30";
  /** The folder a new workspace's folder, or a clone, is made in when none is given; ~/Handline unless set. Workspaces made before keep their folders. A write takes an absolute folder path; anything else is bad_request naming projects_folder. */
  projects_folder?: string;
  /** Whether a notice plays the system sound; off, every Notice is silent. The shell that raises notices reads this. */
  push_sound?: boolean;
  /** Cancel a read of the daemon's board that runs past this long, and log it with its statement: off, the default, or 10s, 30s, 1m, 5m. A read that runs for minutes keeps the board's log from being checkpointed and slows every read. A read already returning rows is ended at its next row. Re-read every 10 seconds, without a restart. */
  read_deadline?: "off" | "10s" | "30s" | "1m" | "5m";
  /** Whether the lead's first task may read the first line of each recent ask the person typed to their own Claude Code and Codex (how they already work); asked on the Bring your setup card (setup.scan). On unless set off. */
  recent_asks?: boolean;
  /** Watch for slowness: tells the owner when Handline is slow for several minutes, and records why (hl daemon slow). */
  slow_watch?: boolean;
  /** The release channel the team updates from, kept on the board: the main computer's Mac app follows it (app.set_channel, at each connect and each change) and every other Mac's app runs its release. null until the first app of a main computer told the one it reads, which the team then keeps. It has no default to go back to. */
  update_channel?: ("stable" | "nightly" | "canary") | null;
  /** The team's usage policy: whether extra hands (a subagent, a seat that takes a task while its agent is busy) start while an account is over its pace for the week. pace, the default: a subagent starts only while its agent's account is behind or ahead of its pace line, and a seat only while some account it may run on is; else the agent does the work itself. fast: they start until an account's limit. Neither holds an agent's own work, a person's message, or a subagent of a defined type (one with a definition file), and neither decides which account anything runs on. An unknown pace holds nothing. */
  usage_policy?: "pace" | "fast";
};

export interface CoreMethods {
  "hello": { params: {
  /** name/version of the caller. */
  client: string;
  /** The protocol the client will speak. */
  protocol: number;
  /** Device token; network listener only. */
  token?: string;
  /** The founder key, from the founder's own key file; local socket only. Wrong key: refused, gate `role`. */
  key?: string;
  /** The git sha the client was built from. When it is not the daemon's own, the daemon logs it once on this connection; nothing is refused. */
  client_build?: string;
  /** The directory the client runs in. A person's agent names resolve in the workspace whose project folder holds it; elsewhere only workspace names and handles resolve. An agent's resolve in its own workspace whatever this says. */
  cwd?: string;
  /** Local socket only: a record for the daemon to keep, which a command that writes nothing to the database cannot make itself. {agent: the $HANDLINE_AGENT it ran as, kind: verb_chain (a state-changing command ran) or nested_claude_refused, argv: its first three arguments, chain: the programs above it as program:pid joined by ' > '}. The daemon writes one event of that kind for the agent with argv and chain as its payload, only when the caller is proven to be that agent's own session; any other note, or one it cannot read or write, is dropped and changes nothing. */
  note?: { [key: string]: unknown };
}; result: {
    /** Newest protocol the daemon speaks. */
    protocol: number;
    /** Oldest client protocol it still serves. */
    min_client: number;
    /** The loaded build's identity: its git sha, or <version>+<sha>[-dirty] for a release build. */
    daemon: string;
    /** The same build identity as `daemon`, under the name daemon.status uses, so a client compares its own build with one field. */
    version?: string;
    /** The absolute path of the executable this process runs. */
    exe?: string;
    schema: number;
    role: Role;
    caller: Caller;
    capabilities: Capabilities;
    /** local: the Unix socket on this machine; network: the paired-device listener (WebSocket over TLS) */
    transport: "local" | "network";
    methods: MethodInfo[];
  } };
  "whoami": { params: { [key: string]: unknown }; result: {
    caller: Caller;
    role: Role;
    /** The same list hello gives, with allowed flags for this caller. */
    methods: MethodInfo[];
  } };
  "subscribe": { params: {
  topics: Topic[];
  /** Last cursor seen. Absent: live only. A cursor older than the daemon keeps, or with more than 500 subscribed events after it, is answered by a `gap` notice (reason retention) instead of a replay; the connection stays open. Up to 500 events behind, every missed event is replayed in full, in cursor order, before any live one. */
  since?: number;
  /** replay (the default): what was missed after `since` is sent first, as `since` says. latest: nothing missed is sent, neither a replay nor a gap; the reply's cursor is the newest and only later events follow. A client that resumes at the latest reads again what it shows: each read a stream event keeps current says its `cursor`, and an event at or below it is in that answer already. */
  resume?: "replay" | "latest";
  /** Only events of this agent, plus events that carry no agent. Meant for the chat topic. */
  agent?: Who;
}; result: {
    /** The newest cursor at subscribe time. */
    cursor: number;
  } };
  "unsubscribe": { params: {
  topics: Topic[];
}; result: { [key: string]: unknown } };
  "daemon.slow": { params: { [key: string]: unknown }; result: {
    /** Newest first. */
    spells: SlowSpell[];
  } };
  "daemon.status": { params: { [key: string]: unknown }; result: DaemonStatus & ReadCursor };
  "daemon.pause": { params: {
  /** Go on by itself at this time; absent pauses until daemon.resume. A time not in the future is bad_request. */
  until?: Timestamp;
  request_id: RequestId;
}; result: Accepted };
  "daemon.resume": { params: {
  request_id: RequestId;
}; result: Accepted };
  "lease.take": { params: {
  agent: Who;
  /** port, or the name of a shared run the agent takes (run.list). */
  kind: string;
  /** A lease kept across commands (hl use <kind> --hold) rather than one for the calling process. */
  hold?: boolean;
}; result: {
    /** The lease, for lease.release. */
    lease: number;
    /** How long the ask waited. */
    waited_s: number;
    /** A port lease: the port, given to the command as $HL_PORT. */
    port?: number;
  } };
  "lease.release": { params: {
  agent: Who;
  lease?: number;
  /** port, or the name of a shared run the agent takes (run.list). Empty or absent: every kind. */
  kind?: string;
}; result: {
    /** How many leases were given back. */
    released: number;
  } };
  "lease.extend": { params: {
  agent: Who;
  /** port, or the name of a shared run the agent takes (run.list). Empty or absent: every kind. */
  kind?: string;
}; result: {
    /** The leases extended. */
    extended: {
      lease: number;
      /** port or a shared run's scope:name. */
      kind: string;
      /** When the lease now reaches its max_hold. */
      max_hold_at: string;
    }[];
  } };
  "lease.get": { params: { [key: string]: unknown }; result: {
    kinds: {
      /** port, or a shared run's scope:name (mac:xcode, w3:xcode). */
      kind: string;
      /** A shared run's at_once; 0 is no limit, as a port's always is. */
      max: number;
      held: {
        lease: number;
        agent: AgentRef;
        since: string;
        /** Taken with --hold, rather than for one command. */
        hold: boolean;
        /** Its processes at the last sample: the hl use process and its descendants, or the agent's processes of a hold's kind. */
        pids: number[];
        /** A reservation: the task it is kept for until its agent runs hl use on it (lease_claim). */
        reserved_for?: number;
        /** A reservation: when it goes to the next ask if not taken. */
        until?: Timestamp;
        /** A port lease: its port. */
        port?: number;
      }[];
      queue: {
        agent: AgentRef;
        since: string;
        /** 1 is next. */
        position: number;
        /** The wait in words, for the agent view: 'waiting for a turn at xcode, 2nd in line, held by a and b'. */
        says: string;
        /** The task the ask blocks (its gate waits on this lease); absent for a call held open. */
        task?: number;
      }[];
    }[];
  } };
  "run.list": { params: {
  agent?: Who;
}; result: {
    runs: {
      /** Its lease kind, scope:name (lease.get). */
      kind: string;
      name: string;
      /** mac, or the workspace's key (w3). */
      scope: string;
      /** A program (xcodebuild), a program and its first words after its flags (go test), a script path (tools/check.sh, also as ./, bash or an absolute path), or a preset. */
      cmds: string[];
      at_once: number;
      why: string;
      set_by: AgentRef | PersonRef;
      set_at: Timestamp;
      held: {
        agent: AgentRef;
        since: Timestamp;
        hold: boolean;
      }[];
      waiting: {
        agent: AgentRef;
        since: Timestamp;
        position: number;
        /** The task the ask blocks; absent for a call held open. */
        task?: number;
      }[];
    }[];
    /** The patterns a run may cover that name what Handline already knows: @build-test (a test or build run), @simulator, @browser. */
    presets: string[];
  } };
  "run.set": { params: {
  name: string;
  scope: "mac" | "workspace";
  workspace?: string;
  cmds: string[];
  at_once?: number;
  why?: string;
  request_id: RequestId;
}; result: Accepted };
  "run.remove": { params: {
  name: string;
  scope: "mac" | "workspace";
  workspace?: string;
  request_id: RequestId;
}; result: Accepted };
  "running.list": { params: { [key: string]: unknown }; result: {
    things: {
      /** What running.stop takes: the machine and the thing on it, the same while it runs. */
      id: string;
      /** The machine it runs on. */
      node: string;
      /** The agent that started it, by key; null for a simulator several agents may have booted. */
      agent: unknown;
      kind: "server" | "simulator" | "app";
      /** A short name: the program and what it was given, or the simulator's or emulator's. */
      name: string;
      /** The folder it runs in, null when it cannot be read. */
      folder: unknown;
      /** The ports it listens on. */
      ports: number[];
      /** TCP listen addresses and ports reported by the machine. An empty array is a successful scan with no listeners; absent means the machine has not reported them. Addresses do not prove HTTP or reachability. Wildcard addresses name all interfaces and cannot be dialed directly. */
      listeners?: {
        /** The listen IP address on the recorded node, including wildcard or loopback addresses. */
        address: string;
        port: number;
      }[];
      since: string;
      /** Memory of all its processes, as load.get counts it. */
      memory_bytes: number;
      /** left_over: to be ended at stops_at. asked: the person asked for it (hl detach --asked), and only their stop ends it. web_tab: its address is open in a web tab, and it stays while it is. */
      state: "left_over" | "in_use" | "asked" | "web_tab";
      /** With asked, why. */
      reason: unknown;
      /** With left_over, when it will be ended. */
      stops_at: unknown;
      /** The task the agent had begun last when it started, null when none is kept. */
      task: unknown;
    }[];
  } };
  "running.stop": { params: {
  ids: string[];
  request_id: RequestId;
}; result: {
    results: {
      id: string;
      stopped: boolean;
      /** Why it did not end. */
      said: unknown;
    }[];
  } };
  "load.get": { params: {
  /** Also give `series` for that many minutes back (0 or absent: none). */
  minutes?: number;
  /** Only this agent's rows (and series). */
  agent?: Who;
}; result: {
    /** The sample these figures are from. */
    at: string;
    /** Seconds between samples. */
    every_s: number;
    machine: {
      /** Logical cores. */
      cores: number;
      /** 1-minute load average. */
      load_1m: number;
      /** load_1m divided by cores. */
      load_per_core: number;
      ram_total_bytes: number;
      ram_used_bytes: number;
      ram_free_bytes: number;
      /** Free on the volume the daemon home is on. */
      disk_free_bytes: number;
      disk_total_bytes: number;
    };
    /** Every running process on the machine. The agents, handline and other add up to it, within rounding: each running process is in exactly one of them. */
    total: {
      /** Summed CPU of the running processes, in percent of one core. */
      cpu_pct: number;
      /** Summed memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
      rss_bytes: number;
      /** How many are running. */
      processes: number;
    };
    /** Agents with a process running or ended in the last 15 minutes, the heaviest first. */
    agents: {
      /** Summed CPU of the running processes, in percent of one core. */
      cpu_pct: number;
      /** Summed memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
      rss_bytes: number;
      /** How many are running. */
      processes: number;
      /** The agent. */
      agent: AgentRef;
      /** Of its running processes, how many were found by their environment. */
      found_by_env: number;
      /** How many by the pane's tree. */
      found_by_tree: number;
      /** Its three heaviest processes by CPU then memory, one that ended included. */
      top: {
        /** Process id. */
        pid: number;
        /** Parent process id (1 once it was reparented to init). */
        ppid: number;
        /** The agent that started it; null when none owns it. */
        agent: AgentRef | null;
        /** How the owner was found: env, the agent's name in the process's own environment (HANDLINE_AGENT, which survives a child reparented to init); tree, a descendant of the agent's terminal pane or of an owned process, for a process that cleared its environment. null when unowned. */
        found_by: ("env" | "tree") | null;
        /** The command and its first arguments, clipped to 120 characters. */
        command: string;
        /** When the process began. */
        started: string;
        /** CPU in percent of one core over the time between its last two samples (a process first seen is its CPU time over its age). */
        cpu_pct: number;
        /** Memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
        rss_bytes: number;
        /** false: it ended after `sampled`, and this is its last row, kept for 15 minutes. */
        running: boolean;
        /** The sample this row is from. */
        sampled: string;
      }[];
    }[];
    /** Handline's own processes no agent owns: the daemon and what descends from it (the terminal server it starts included), and the desktop app the daemon runs from with its helpers and descendants. */
    handline: {
      /** Summed CPU of the running processes, in percent of one core. */
      cpu_pct: number;
      /** Summed memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
      rss_bytes: number;
      /** How many are running. */
      processes: number;
      /** Its heaviest 20 running processes. */
      top: {
        /** Process id. */
        pid: number;
        /** Parent process id (1 once it was reparented to init). */
        ppid: number;
        /** The agent that started it; null when none owns it. */
        agent: AgentRef | null;
        /** How the owner was found: env, the agent's name in the process's own environment (HANDLINE_AGENT, which survives a child reparented to init); tree, a descendant of the agent's terminal pane or of an owned process, for a process that cleared its environment. null when unowned. */
        found_by: ("env" | "tree") | null;
        /** The command and its first arguments, clipped to 120 characters. */
        command: string;
        /** When the process began. */
        started: string;
        /** CPU in percent of one core over the time between its last two samples (a process first seen is its CPU time over its age). */
        cpu_pct: number;
        /** Memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
        rss_bytes: number;
        /** false: it ended after `sampled`, and this is its last row, kept for 15 minutes. */
        running: boolean;
        /** The sample this row is from. */
        sampled: string;
      }[];
    };
    /** Every other running process: neither an agent's nor Handline's. */
    other: {
      /** Summed CPU of the running processes, in percent of one core. */
      cpu_pct: number;
      /** Summed memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
      rss_bytes: number;
      /** How many are running. */
      processes: number;
      /** Its heaviest 20 running processes. */
      top: {
        /** Process id. */
        pid: number;
        /** Parent process id (1 once it was reparented to init). */
        ppid: number;
        /** The agent that started it; null when none owns it. */
        agent: AgentRef | null;
        /** How the owner was found: env, the agent's name in the process's own environment (HANDLINE_AGENT, which survives a child reparented to init); tree, a descendant of the agent's terminal pane or of an owned process, for a process that cleared its environment. null when unowned. */
        found_by: ("env" | "tree") | null;
        /** The command and its first arguments, clipped to 120 characters. */
        command: string;
        /** When the process began. */
        started: string;
        /** CPU in percent of one core over the time between its last two samples (a process first seen is its CPU time over its age). */
        cpu_pct: number;
        /** Memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
        rss_bytes: number;
        /** false: it ended after `sampled`, and this is its last row, kept for 15 minutes. */
        running: boolean;
        /** The sample this row is from. */
        sampled: string;
      }[];
    };
    /** Every process an agent owns, ended ones included, then the heaviest of handline, then the heaviest of other. */
    processes: {
      /** Process id. */
      pid: number;
      /** Parent process id (1 once it was reparented to init). */
      ppid: number;
      /** The agent that started it; null when none owns it. */
      agent: AgentRef | null;
      /** How the owner was found: env, the agent's name in the process's own environment (HANDLINE_AGENT, which survives a child reparented to init); tree, a descendant of the agent's terminal pane or of an owned process, for a process that cleared its environment. null when unowned. */
      found_by: ("env" | "tree") | null;
      /** The command and its first arguments, clipped to 120 characters. */
      command: string;
      /** When the process began. */
      started: string;
      /** CPU in percent of one core over the time between its last two samples (a process first seen is its CPU time over its age). */
      cpu_pct: number;
      /** Memory: on macOS the physical footprint, which counts what is compressed or swapped; resident memory elsewhere. */
      rss_bytes: number;
      /** false: it ended after `sampled`, and this is its last row, kept for 15 minutes. */
      running: boolean;
      /** The sample this row is from. */
      sampled: string;
    }[];
    /** The cost of measuring. */
    sampling: {
      /** Samples taken since the daemon started. */
      samples: number;
      /** Mean time one sample took (reading the process table and the environment of each new process). */
      mean_ms: number;
    };
    /** Present with `minutes`: each agent's per-minute rows for the window, oldest first; the key "" is the processes no agent owns. Kept for 7 days. */
    series?: { [key: string]: {
      /** The minute. */
      minute: string;
      /** Mean of the agent's summed CPU over the minute's samples. */
      cpu_avg_pct: number;
      /** Highest. */
      cpu_max_pct: number;
      /** Mean memory. */
      rss_avg_bytes: number;
      /** Highest. */
      rss_max_bytes: number;
      /** Most processes at once. */
      processes_max: number;
    }[] };
  } | null };
  "search": { params: {
  /** The text to find, 1 to 200 characters once trimmed. Letters match whatever their case (ASCII); % and _ are plain characters. */
  query: string;
  /** The most hits of each kind, default 10, at most 50. */
  limit?: number;
}; result: {
    /** The tasks, then the comments, then the messages; each kind newest first. */
    hits: SearchHit[];
    /** A kind had more hits than `limit`. */
    more: boolean;
  } };
  "operation.get": { params: {
  operation: string;
}; result: Operation & ReadCursor };
  "prefs.get": { params: { [key: string]: unknown }; result: Prefs & ReadCursor };
  "prefs.set": { params: {
  changes: {
    nav: NavPrefsChanges;
  };
  request_id: RequestId;
}; result: Accepted };
  "hook.record": { params: {
  agent: Who;
  kind: string;
  at: Timestamp;
  data: { [key: string]: unknown };
  request_id: RequestId;
}; result: Accepted & {
    /** Only for a Stop: the text that keeps the turn going, when a founder's message typed in this turn has no answer; the hook answers with it. Absent when there is none. A hook the daemon does not answer in time gets none. */
    nudge?: string;
  } };
  "work.committed": { params: {
  folder: string;
}; result: Accepted };
  "subagent.start": { params: {
  agent: Who;
  session_id?: string;
  description?: string;
  subagent_type?: string;
  run_in_background?: boolean;
  defined?: boolean;
  tool_use_id?: string;
  pictures?: string[];
  request_id: RequestId;
}; result: {
    /** Why the subagent may not start, in plain words; the hook denies the call with it. Absent when it may start, and then its start is recorded. */
    deny?: string;
  } };
  "connection.addresses": { params: { [key: string]: unknown }; result: ConnectionAddresses };
  "settings.get": { params: {
  /** Return that agent's own overrides in `overrides`. */
  agent?: Who;
}; result: Settings };
  "settings.list": { params: {
  /** An agent's own values. */
  agent?: Who;
  /** A workspace's own values, by its name: its kept rules. */
  workspace?: string;
  /** A device's own values, by its name, its device id or its node id; empty is the daemon's own. Its Mac app keeps them and reports them (app.state, or a lent Mac's heartbeat); none while no app is open there. */
  device?: string;
  /** An account's own values, by its name. */
  account?: string;
  /** A person's own values, by their key (p2): account_split, how the agents on their accounts are placed. */
  person?: string;
}; result: SettingsList };
  "setting.set": { params: {
  /** A setting's key, or env.<NAME> for an environment variable (a shell name; HANDLINE_* is Handline's own; a value with no NUL): a value sets it, reset takes this scope's value away. A team reset removes it where no narrower scope sets it. An agent's change takes the founder's OK, as every setting's does. */
  key: SettingKey;
  /** An agent's own values. */
  agent?: Who;
  /** A workspace's own values, by its name: its kept rules, its icon, tint and session_mode. */
  workspace?: string;
  /** A machine's own values, by its name, its device id or its node id; empty is the daemon's own. on, cpu_limit_pct, cellular_limit and share are on its node row. */
  device?: string;
  /** An account's own values, by its name: its alias, usage recovery, pause, month cycle and its last day, and plan fee. */
  account?: string;
  /** A person's own values, by their key (p2): account_split, how the agents on their accounts are placed. */
  person?: string;
  /** The new value, of the setting's kind. Required unless reset. */
  value?: unknown;
  /** Back to the default at this scope: an agent's or a workspace's own value goes and it follows the team's; the team's goes back to the built-in. repo and cluster_name have none (bad_request). */
  reset?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "secrets.list": { params: {
  /** An agent's own. */
  agent?: Who;
  /** A workspace's own, by its name. */
  workspace?: string;
}; result: {
    secrets: {
      /** The environment variable a session gets it as. */
      name: string;
      scope: "cluster" | "workspace" | "agent";
      /** The agent's key or the workspace's name; empty for the team. */
      target: string;
      /** Kept for runs only: no session gets it, a run proposal names it. */
      runs_only: boolean;
      set_at: Timestamp;
    }[];
  } };
  "secret.set": { params: {
  /** The environment variable: letters, digits and _, not starting with a digit; HANDLINE_* is Handline's own. */
  name: string;
  /** Not empty. Kept only in the protected store's secrets folder, which no session may read; never in a reply, log, event or database row. */
  value: string;
  /** An agent's own. */
  agent?: Who;
  /** A workspace's own, by its name. */
  workspace?: string;
  /** Kept for runs only: in no session's environment, only in that of a run proposal's command that names it (ProposalArgs.secrets), and masked in what the agent is told of the run; a program running as the same Mac user can read it while the run is going. A name is one secret at its scope: keeping it in one mode removes the same name kept there in the other mode, in the same write. */
  runs_only?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "secret.remove": { params: {
  /** The environment variable: letters, digits and _, not starting with a digit; HANDLINE_* is Handline's own. */
  name: string;
  /** An agent's own. */
  agent?: Who;
  /** A workspace's own, by its name. */
  workspace?: string;
  /** The one kept for runs only. */
  runs_only?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "secret.mode": { params: {
  /** The secret's environment variable name. */
  name: string;
  /** An agent's own. */
  agent?: Who;
  /** A workspace's own, by its name. */
  workspace?: string;
  /** true keeps it for runs only (no session gets it), false gives it to the agents' sessions. */
  runs_only: boolean;
  request_id: RequestId;
}; result: Accepted };
  "warning.dismiss": { params: {
  /** The warning's id: PendingRequest.id of a row whose source is machine. */
  id: string;
  request_id: RequestId;
}; result: Accepted };
  "screen.list": { params: {
  agent: Who;
}; result: {
    windows: {
      id: number;
      app: string;
      /** "" for an app with none. */
      bundle: string;
      title: string;
    }[];
  } };
  "screen.shot": { params: {
  agent: Who;
  /** The app's name or bundle id as screen.list shows it; its front window is taken. The app asked for is the window's, by its process's bundle id, never by a name. */
  app?: string;
  /** A window id from screen.list; wins over app. */
  window?: number;
  /** What the capture is for, shown to the person asked. Blank is bad_request, field why, saying the flag. */
  why: string;
  /** A key the caller makes once per capture and sends on each try: a try after a daemon restart takes back the prompt of the one before. */
  ask: string;
  /** Keep the capture at device pixels; without it the PNG is scaled down to one pixel per point. */
  full?: boolean;
}; result: {
    path: string;
    app: string;
    title: string;
    window: number;
  } };
  "screen.see": { params: {
  agent: Who;
  /** The app's name or bundle id as screen.list shows it; its front window is used. */
  app?: string;
  /** A window id from screen.list; wins over app. */
  window?: number;
  /** What it is for, shown to the person asked. Blank is bad_request, field why. */
  why: string;
  /** A key the caller makes once per call and sends on each try: a try after a daemon restart takes back the prompt of the one before. */
  ask: string;
  /** Keep the picture at device pixels; without it one pixel per point. */
  full?: boolean;
}; result: {
    path: string;
    app: string;
    title: string;
    window: {
      id?: number;
      x?: number;
      y?: number;
      width?: number;
      height?: number;
    };
    /** Picture pixels per point; points of an act are in picture pixels. */
    scale: number;
    tree: string;
    elements: number;
  } };
  "screen.control": { params: {
  agent: Who;
  /** The app's name or bundle id as screen.list shows it; its front window is used. */
  app?: string;
  /** A window id from screen.list; wins over app. */
  window?: number;
  /** What it is for, shown to the person asked. Blank is bad_request, field why. */
  why: string;
  /** A key the caller makes once per call and sends on each try: a try after a daemon restart takes back the prompt of the one before. */
  ask: string;
  action: "click" | "type" | "key" | "scroll";
  /** An element number from screen.see. */
  element?: number;
  /** A point in picture pixels, with y, when no element is named. */
  x?: number;
  y?: number;
  /** For type. */
  text?: string;
  /** For key: a key (return) or a combination (cmd+a). */
  key?: string;
  /** For scroll. */
  direction?: "up" | "down" | "left" | "right";
  /** For scroll; default 1. */
  pages?: number;
  /** For click: left, right or middle. */
  mouseButton?: string;
  /** For click; default 1. */
  clickCount?: number;
}; result: {
    action: string;
    window: {
      id?: number;
      x?: number;
      y?: number;
      width?: number;
      height?: number;
    };
    element?: number;
    point?: { [key: string]: unknown };
    diff: {
      added?: string[];
      removed?: string[];
      added_count?: number;
      removed_count?: number;
    };
    suspected_noop: boolean;
    verification?: string;
    delivery?: string;
    path: string;
    scale: number;
  } };
  "screen.history": { params: {
  /** Default 100, at most 500. */
  limit?: number;
}; result: {
    captures: {
      /** The event's id; screen.picture reads its picture by it. */
      id: number;
      at: Timestamp;
      agent: AgentRef;
      /** The task the agent held, 0 for none. */
      task: number;
      app: string;
      title: string;
      ok: boolean;
      /** ok, refused or failed. */
      status: string;
      reason: string;
      /** The file is still on disk. */
      has_picture: boolean;
    }[];
  } };
  "screen.picture": { params: {
  id: number;
}; result: {
    mime: string;
    data: string;
  } };
  "screen.icon": { params: {
  /** An app's bundle id. */
  bundle: string;
}; result: {
    mime: string;
    data: string;
  } };
  "screen.always": { params: { [key: string]: unknown }; result: {
    apps: {
      bundle: string;
      /** The app's name when it was allowed. */
      name: string;
      /** capture: agents may capture its windows; control: they may also drive it. */
      kind: "capture" | "control";
      since: Timestamp;
    }[];
  } };
  "screen.always_remove": { params: {
  /** An app's bundle id. */
  bundle: string;
  request_id: RequestId;
}; result: Accepted & {
    /** false when the app was not on the list. */
    removed: boolean;
  } };
  "land.handoff": { params: {
  agent: Who;
  task: number;
  to: Who;
}; result: {
    command: string;
  } };
  "land.check": { params: {
  agent: Who;
  tip: string;
}; result: {
    ok: boolean;
    why: string;
  } };
}

export const CORE_METHODS: { [K in keyof CoreMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "hello": { role: "anonymous", callers: null, write: false, since: 1 },
  "whoami": { role: "agent", callers: null, write: false, since: 1 },
  "subscribe": { role: "agent", callers: null, write: false, since: 1 },
  "unsubscribe": { role: "agent", callers: null, write: false, since: 1 },
  "daemon.slow": { role: "agent", callers: null, write: false, since: 1 },
  "daemon.status": { role: "agent", callers: null, write: false, since: 1 },
  "daemon.pause": { role: "owner", callers: null, write: true, since: 1 },
  "daemon.resume": { role: "owner", callers: null, write: true, since: 1 },
  "lease.take": { role: "agent", callers: null, write: false, since: 1 },
  "lease.release": { role: "agent", callers: null, write: false, since: 1 },
  "lease.extend": { role: "agent", callers: null, write: false, since: 1 },
  "lease.get": { role: "agent", callers: null, write: false, since: 1 },
  "run.list": { role: "agent", callers: null, write: false, since: 1 },
  "run.set": { role: "agent", callers: null, write: true, since: 1 },
  "run.remove": { role: "agent", callers: null, write: true, since: 1 },
  "running.list": { role: "owner", callers: null, write: false, since: 1 },
  "running.stop": { role: "owner", callers: null, write: true, since: 1 },
  "load.get": { role: "agent", callers: null, write: false, since: 1 },
  "search": { role: "member", callers: null, write: false, since: 1 },
  "operation.get": { role: "member", callers: null, write: false, since: 1 },
  "prefs.get": { role: "member", callers: ["member", "owner"], write: false, since: 1 },
  "prefs.set": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "hook.record": { role: "agent", callers: ["agent"], write: true, since: 1 },
  "work.committed": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "subagent.start": { role: "agent", callers: ["agent"], write: true, since: 1 },
  "connection.addresses": { role: "owner", callers: null, write: false, since: 1 },
  "settings.get": { role: "owner", callers: null, write: false, since: 1 },
  "settings.list": { role: "agent", callers: ["agent", "member", "owner"], write: false, since: 1 },
  "setting.set": { role: "agent", callers: ["agent", "member", "owner"], write: true, since: 1 },
  "secrets.list": { role: "agent", callers: ["agent", "member", "owner"], write: false, since: 1 },
  "secret.set": { role: "owner", callers: ["owner"], write: true, since: 1 },
  "secret.remove": { role: "owner", callers: ["owner"], write: true, since: 1 },
  "secret.mode": { role: "owner", callers: ["owner"], write: true, since: 1 },
  "warning.dismiss": { role: "member", callers: null, write: true, since: 1 },
  "screen.list": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "screen.shot": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "screen.see": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "screen.control": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "screen.history": { role: "member", callers: null, write: false, since: 1 },
  "screen.picture": { role: "member", callers: null, write: false, since: 1 },
  "screen.icon": { role: "member", callers: null, write: false, since: 1 },
  "screen.always": { role: "member", callers: null, write: false, since: 1 },
  "screen.always_remove": { role: "owner", callers: null, write: true, since: 1 },
  "land.handoff": { role: "agent", callers: ["agent"], write: false, since: 1 },
  "land.check": { role: "agent", callers: ["agent"], write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const CORE_APP_CACHE: { [K in "hello" | "whoami" | "subscribe" | "unsubscribe" | "daemon.slow" | "daemon.status" | "lease.take" | "lease.release" | "lease.extend" | "lease.get" | "run.list" | "running.list" | "load.get" | "search" | "operation.get" | "prefs.get" | "work.committed" | "connection.addresses" | "settings.get" | "settings.list" | "secrets.list" | "screen.list" | "screen.shot" | "screen.see" | "screen.control" | "screen.history" | "screen.picture" | "screen.icon" | "screen.always" | "land.handoff" | "land.check"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "hello": false,
  "whoami": false,
  "subscribe": false,
  "unsubscribe": false,
  "daemon.slow": false,
  "daemon.status": {"resource": "status", "feed": "status"},
  "lease.take": false,
  "lease.release": false,
  "lease.extend": false,
  "lease.get": {"resource": "leases", "feed": null},
  "run.list": {"resource": "runs", "feed": null},
  "running.list": {"resource": "running", "feed": null},
  "load.get": {"resource": "load", "feed": null},
  "search": {"resource": "search", "feed": null},
  "operation.get": {"resource": "operation", "id": "operation", "feed": "operations"},
  "prefs.get": {"resource": "prefs", "feed": "prefs"},
  "work.committed": false,
  "connection.addresses": {"resource": "addresses", "feed": null},
  "settings.get": {"resource": "settings", "feed": null},
  "settings.list": {"resource": "settings_list", "feed": null},
  "secrets.list": {"resource": "secrets_list", "feed": null},
  "screen.list": false,
  "screen.shot": false,
  "screen.see": false,
  "screen.control": false,
  "screen.history": {"resource": "screen-history", "feed": null},
  "screen.picture": false,
  "screen.icon": false,
  "screen.always": {"resource": "screen-always", "feed": "agents"},
  "land.handoff": false,
  "land.check": false,
};

/** x-app-write of each write (x-app in core.json). */
export const CORE_APP_WRITES: { [K in "daemon.pause" | "daemon.resume" | "run.set" | "run.remove" | "running.stop" | "prefs.set" | "hook.record" | "subagent.start" | "setting.set" | "secret.set" | "secret.remove" | "secret.mode" | "warning.dismiss" | "screen.always_remove"]: { kind: WriteKind; label: string } | false } = {
  "daemon.pause": {"kind": "authored", "label": "pause new work"},
  "daemon.resume": {"kind": "authored", "label": "resume new work"},
  "run.set": {"kind": "decided", "label": "keep a shared run"},
  "run.remove": {"kind": "decided", "label": "remove a shared run"},
  "running.stop": {"kind": "uncached", "label": "stop running programs"},
  "prefs.set": {"kind": "authored", "label": "save view preferences"},
  "hook.record": false,
  "subagent.start": false,
  "setting.set": {"kind": "authored", "label": "save setting"},
  "secret.set": {"kind": "decided", "label": "save secret"},
  "secret.remove": {"kind": "decided", "label": "remove secret"},
  "secret.mode": {"kind": "authored", "label": "change secret mode"},
  "warning.dismiss": {"kind": "authored", "label": "dismiss a warning"},
  "screen.always_remove": {"kind": "authored", "label": "remove always-allowed app"},
};

/** x-ref: an entity's key. A screen shows the entity's name, never this. The brand is optional, so a plain string is still
 * one (a fixture, a param a person typed), while one kind's key is not another's. */
export type AccountRef = string & { readonly __ref?: 'account' };
export type AgentRef = string & { readonly __ref?: 'agent' };
export type NodeRef = string & { readonly __ref?: 'node' };
export type PersonRef = string & { readonly __ref?: 'person' };
export type WorkspaceRef = string & { readonly __ref?: 'workspace' };

export const PROTOCOL = 1;

export type ErrorCode = "not_found" | "refused" | "daemon_busy" | "bad_request" | "internal" | "daemon_down";
export const RPC_CODES: { [K in ErrorCode]: number | null } = {
  not_found: -32001,
  refused: -32002,
  daemon_busy: -32004,
  bad_request: -32600,
  internal: -32603,
  daemon_down: null,
};

export interface Notifications {
  event: Event;
  master_door: {
  addrs: string[];
  fp: string;
};
  gap: {
  reason: "retention" | "slow_client";
  cursor: number;
  topic?: Topic;
};
  frame: {
  terminal: string;
  seq: number;
  full: boolean;
  lines?: Row[];
  changed?: {
    y: number;
    row: Row;
  }[];
  cursor: Cursor;
  /** Present on a `styled` attach's frames and absent on a text one's, so a connection that watches one terminal in both formats can tell which attach a frame belongs to. */
  format?: "styled";
};
  resize: {
  terminal: string;
  seq: number;
  cols: number;
  rows: number;
};
  marker: {
  terminal: string;
  seq: number;
  at: Timestamp;
  kind: "daemon_typed" | "control";
  actor: Actor | null;
  text?: string;
  /** The attach this notice belongs to, whose counter `seq` is: a terminal watched in both formats is sent each of these twice. Additive: a client that does not know it ignores it. */
  format: "text" | "bytes" | "styled";
};
  holder: {
  terminal: string;
  seq: number;
  holders: InputHolder[];
  /** The attach this notice belongs to, whose counter `seq` is: a terminal watched in both formats is sent each of these twice. Additive: a client that does not know it ignores it. */
  format: "text" | "bytes" | "styled";
};
  output: {
  terminal: string;
  seq: number;
  /** Base64 of what the program wrote. */
  data: string;
};
  snapshot: {
  terminal: string;
  seq: number;
  reason: "resize" | "slow_client";
  cols: number;
  rows: number;
  /** Base64, as in the attach snapshot. */
  data: string;
  alt_screen: boolean;
  cursor: {
    x: number;
    y: number;
  };
  cursor_visible: boolean;
};
  run: {
  terminal: string;
  seq: number;
  run: TerminalRun;
  format: "bytes";
};
  closed: {
  terminal: string;
  seq: number;
  format: "bytes";
};
  doc_changed: {
  agent: string;
  path: string;
  doc: string;
  /** The doc's version after these updates. */
  version: number;
  updates: DocUpdate[];
};
  doc_closed: {
  agent: string;
  path: string;
  doc: string;
  reason: "gone" | "unreadable";
};
  screen_frame: {
  agent: string;
  source: ScreenSource;
  seq: number;
  data: string;
  width: number;
  height: number;
};
  screen_action: {
  agent: string;
  source: ScreenSource;
  act: string;
  box: ScreenBox | null;
  at: Timestamp;
};
  screen_holder: {
  agent: string;
  source: ScreenSource;
  holder: ScreenHolder;
};
  screen_ended: {
  agent: string;
  source: ScreenSource;
};
  webtab_open: {
  open: string;
  agent: string;
  url: string;
  /** The node of the runner the agent runs on, whose localhost the page loads; absent for an agent on the master. */
  node?: string;
  /** Absent unless the phone the person used last asked to see agent's pages: lay the new page out at this size, as a touch device when touch, and keep it so until the agent's page is held and given back (webtab_holder) or the person picks another size. */
  view?: {
    width: number;
    height: number;
    touch: boolean;
  };
};
  webtab_go: {
  open: string;
  tab: string;
  url: string;
  /** The node of the runner the agent runs on, whose localhost the page loads; absent for an agent on the master. */
  node?: string;
};
  webtab_close: {
  tab: string;
};
  webtab_user: {
  tab: string;
  agent: string | null;
  /** The node of the runner the agent runs on; absent for an agent on the master, and for none. */
  node?: string;
};
  webtab_look: {
  tab: string;
  act: string;
  box: ScreenBox | null;
};
  webtab_watch: {
  tab: string;
  on: boolean;
};
  webtab_input: {
  tab: string;
  event: ScreenInput;
};
  webtab_holder: {
  tab: string;
  name: string | null;
  /** Present only when a device took the page with a view (screen.take width, height, touch): lay the tab out at this size, as a touch device when touch, while it is held; when name is null go back to the size the tab had before. A holder that took it without a view sets none. */
  view?: {
    width: number;
    height: number;
    touch: boolean;
  };
};
  webtab_dial: {
  tab: string;
  dial: string;
};
  webtab_page: {
  agent: string;
  tab: string;
};
  screen_stopped: {
  agent: string;
  source: ScreenSource;
  /** When the owner stopped the agent's use of the source (UTC, ISO 8601), null once it has it back. */
  stopped: string | null;
};
  screen_needs: {
  agent: string;
  source: ScreenSource;
  needs: "login" | null;
  /** What the login is for, in the agent's words; absent with needs null. */
  for?: string;
};
}

/** The state words the daemon sends; an open set, so a client keeps a fallback. */
export const STATE_WORDS = ["running", "idle", "queued", "starting", "parked", "waiting", "stalled", "no_terminal"] as const;

/** x-status: the state and reason every agent and task carries; open sets for a client, which shows `text` for a word it does not know. */
export const STATUS_STATES = ["preparing", "starting", "running", "waiting", "stopped", "idle", "off", "done"] as const;
export const STATUS_REASONS = ["work", "restart", "retry", "launch", "turn", "watch", "handoff", "background", "you", "later", "opener", "task", "owner", "clock", "move", "load", "devices_busy", "devices_standby", "devices_closed", "paused", "wall", "full", "stalled", "none", "done", "discarded"] as const;

/** x-task-state-groups: the states a tasks.list state filter names; any other word names only itself. */
export const TASK_STATE_GROUPS: Record<string, readonly string[]> = {"open": ["queued", "doing"], "closed": ["done", "discarded"]};

export const ROLE_ORDER: Role[] = ["anonymous", "agent", "member", "owner"];

export type WriteKind = "authored" | "decided" | "uncached";
