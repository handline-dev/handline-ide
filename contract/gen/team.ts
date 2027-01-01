// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { AgentLook, OperationStarted } from './agents.ts';
import type { Attachment } from './chat.ts';
import type { Accepted, AgentRef, AttachmentId, LastAction, NodeRef, PersonRef, ReadCursor, RequestId, Role, Timestamp, Topic, Who, WorkspaceRef, WriteKind } from './core.ts';

export type TeamAgent = {
  /** The agent's key (a17). */
  key: AgentRef;
  /** The word the caller uses for this agent: its name in the caller's workspace, another workspace's lead by that workspace's name, any other agent as name (workspace). */
  name: string;
  role: string;
};

export type Proposal = {
  id: number;
  /** What the proposal is about, as the card heads it `<kind> <agent>`: the key of its subject whenever the subject exists. An agent's key for context, retire, run, schedule, secret, settings and call (the agent that asked); the person's key for preferences; the workspace's key for rules. Text only where there is no entity yet: the new agent's name for add, the new workspace's name for team, `machine` for rules about the machine, `<N> changes` for a bundle. */
  agent: AgentRef | PersonRef | WorkspaceRef;
  /** One line, the card's head: `<kind> <agent>`; a bundle's is `bundle <N> changes`. Text from agents' names; draw as text. */
  title: string;
  /** What approving does, in words, one change per line. Not a unified diff. */
  diff: string;
  /** open: waits for the founder; with `error` set, the founder allowed it and its apply was refused, nothing was changed, and allowing it again (with other answers) applies it again. applying: approved by the founder and held until each agent in `waiting_on` ends its turn; the daemon then closes those sessions, applies the change and restarts each agent that stays; it turns approved once the change is applied (an agent that stays and does not start at once is `follow_up`, not a failure), or open again with `error` when the change itself is refused; `settled` stays null and the founder is offered no action meanwhile. approved: decided and applied. rejected. withdrawn: taken back by its author or the founder. An open set: a client draws a word it does not know as text, offers no action on it and does not count it. See proposal.list for the proposal file's own states. */
  state: string;
  /** Set only while state is applying: the agents whose running turn the change waits on, by their names before the change. A card names them. */
  waiting_on?: Who[];
  /** Set only while state is applying: when the proposal turned applying. With `waiting_on` it tells the card since when and why it waits (those agents' turns are running); proposal.apply_now ends the wait. */
  waiting_since?: Timestamp;
  /** Set on an approved proposal whose change is applied but an agent it renamed is not running yet. Absent when the change needs no start or the start went through; it is removed when the start succeeds. The change is applied either way: a client never draws it as not applied or offers approve again. */
  follow_up?: {
    agent: Who;
    /** waiting: the start is put off for machine load and the daemon makes it by itself when the load drops; the card shows no retry. failed: the start failed for another reason and only the founder's Start now (agent.force_start) retries it. An open set: draw a word you do not know as text. */
    state: string;
    /** Why, from the daemon (the held limit or the failure), one line. */
    text: string;
  };
  created: Timestamp;
  /** Digest of what the proposal changes as drawn; proposal.decide's approve hands it back. */
  subject: string;
  /** Who asked: an agent's key, or the person's for the founder's own change (a retire held for a running session, say); a client draws a person key as the person, never as an agent. Text from the daemon's record; optional. */
  requested_by?: AgentRef | PersonRef;
  /** Why it asks, as the agent wrote it. Text only, from an agent: a client draws it as plain text, never as markup, and drops control characters. Optional; on a call, the `why` the agent gave with it. */
  reason?: string;
  /** Only on a call of workspace.move: the facts the card was made with, read when the card was made and not changed after. Text from agents' and machines' names; draw as text. */
  move?: {
    /** The workspace's name. */
    workspace: string;
    /** The machine it is on, by name. */
    from: string;
    /** The machine it moves to, by name. */
    to: string;
    /** The names of the agents that pause while it moves. */
    agents: string[];
    /** How many folders it holds. */
    folders: number;
    /** How many worktrees its folders keep on the main computer. */
    worktrees: number;
  };
  /** The founder's note on the decision (why it was rejected, say), as proposal.decide took it. Absent when the founder gave none or it is still open. */
  note?: string;
  /** The pictures the founder sent with the note, as proposal.decide took them (attachment.get serves each). Absent when none. */
  images?: AttachmentId[];
  /** The owner's comment that approved it, when an agent named it as their OK (proposal.propose comment); absent for one the owner decided on its card. */
  comment?: number;
  /** The task its asking agent was doing when it asked, on any kind; task.get's timeline shows a run proposal there as a run row. Absent when the agent was doing none, or the founder asked. */
  task?: number;
  /** Set on a sandbox ask (`hl propose sandbox`): the one entry it asks for. Its approve names a `grant` (once or always); nothing else does. Absent on every other proposal. Text from an agent; draw as text. */
  sandbox?: {
    kind: "host" | "command" | "write" | "cert";
    /** Empty for cert. */
    value: string;
    /** How the approve allowed it: once (the asking agent's next session) or always (the workspace's list). Absent until it is approved. */
    grant?: "once" | "always";
  };
  /** The fields the proposal asks for (vendor, model, effort, group, repo, to, then each `set <key>`). Every value is text from an agent (same rule as `reason`); optional, and a key it did not ask for is absent. Absent for kind bundle: its `diff` carries the changes. members, repos, relation, response and context texts are in `diff` only. */
  asked?: {
    vendor?: string;
    model?: string;
    group?: string;
    repo?: string;
    /** rename: the new name. */
    to?: string;
    /** `set <key>`: each agent setting asked for, key to value. */
    sets?: { [key: string]: string };
    /** settings: each key put back to its default at the proposal's scope, key to the default's text. */
    resets?: { [key: string]: string };
    effort?: string;
  };
  error?: string | null;
  settled?: Timestamp | null;
  /** Each change approving makes, in the order it is applied: the proposal itself, or each step of a bundle. A context step is one entry per file it replaces. proposal.list only: the proposals events leave it out. Optional: absent from a daemon that does not serve it. */
  changes?: {
    /** The step's kind, as Proposal.kind words it. */
    kind: string;
    /** The step's subject as the proposal names it, as Proposal.agent does: an agent's name, or for team the name it sets. */
    agent: AgentRef | PersonRef | WorkspaceRef;
    /** This step's lines of Proposal.diff. */
    diff: string;
    /** Context only: the instruction it replaces, role, base or rules. */
    file?: string;
    /** Context only: the file's whole text in force while waiting, at rejection, or just before an approved step applied. An empty string means no previous text. Omitted when the previous text is unknown. A client diffs it against `after` and renders it as plain text. */
    before?: string;
    /** Context only: the whole text approving sets, trimmed as it is kept. Text from an agent: draw as plain text. */
    after?: string;
    /** Retire only, while open: what its apply would meet now, by a dry run of the agent's worktrees, in plain sentences: one for the worktrees that hold work (`Has unmerged work: 2 changed files and 1 commit`, the counts summed), or why the step would be refused even so (a locked worktree). Absent when it meets nothing. Read again within 10 seconds of a change. */
    preflight?: string;
    /** Retire only, while open, when a worktree of the agent holds work: the answers proposal.decide takes for it in `worktrees`, the default first. save keeps the work on a new branch rescue/<agent>-<date> and removes the worktree; force removes it with what it holds. With no answer, save. */
    worktree?: ("save" | "force")[];
    /** Add only: the agent's job in one line, what the person gains by it, as the bundle's change gave it (`job`). Text from an agent: draw as plain text. Absent when none was given. */
    job?: string;
  }[];
  /** What the proposal does: add, retire, rename, team, settings, context, schedule, sandbox (one entry for the agent's sandbox_allow; diff says it in plain words, `reach pypi.org`), rules (kept rules of the workspace whose key `agent` is, or of the machine default when it is `machine`), run (a shell command the founder runs with the approve), call (an agent's call of a write its role may not make, made as the owner with the approve: x-asks) or bundle (several changes decided once). Never a bundle's step: hang (a thing the agent wants to hang in its workspace's office, raised by office.change) or preferences (a review of proposed changes to the recipient's kept preferences). An open set: a client draws a word it does not know as text. */
  kind?: string;
  /** Kind run only: the command and, once the approve started it, its run. The run's output goes to the proposing agent: a card says so before the press. Its last rows stay here too, as output, for the person who ran it. */
  run?: {
    /** The command in full, as it will run; text from an agent: draw it as text, never cut. */
    command: string;
    /** The absolute folder it runs in. */
    cwd: string;
    /** Hints for reading, from the text alone: delete, overwrite, network, outside, outside_home, privilege. Never a gate, and none is not safe. An open set: draw a word you do not know as text. */
    risks: string[];
    /** The secrets it names, each kept by the founder for runs only: the command gets them in its environment, and NAME_FILE the path of the file that keeps it; no session does. Empty for none; a card shows them before the press. */
    secrets: string[];
    /** Absent until the approve started it; then running, done (exit 0), failed (another exit) or stopped (its window closed first), as CommandRun.state. An open set. */
    state?: string;
    /** The run's window, as terminal.attach takes it; set once started. */
    terminal?: string;
    started?: Timestamp;
    ended?: Timestamp;
    /** The exit status once done or failed. */
    exit?: number;
    /** Once it ended with a status: the last 200 rows of its window, at most 20000 characters (the end kept), so a card shows them after the window is gone. Absent when it kept none. */
    output?: string;
    /** Only when the run was stopped because its device was removed: the name the device had, "" when that is not known. Absent for every other stop. */
    removed_device?: string;
  };
  /** Kind secret only: what the agent asks to change: names to add, kept names to delete, kept names to move between its sessions and runs only. The owner answers with proposal.secret_save; no value is ever here. */
  secret?: {
    /** agent or workspace: where the values are kept (secret.set agent, or the asking agent's workspace). An open set: draw a word you do not know as text. */
    scope: string;
    names: {
      name: string;
      /** add: keep it, with the value the answer gives (or the one kept already); remove: delete the kept one; mode: move the kept one to runs_only, its value staying in the store. */
      op: "add" | "remove" | "mode";
      /** Its value is a file's text: the card offers Choose file. */
      file: boolean;
      /** The mode it is kept in after the answer; a remove's, the mode it is kept in now. */
      runs_only: boolean;
      /** When the one kept now was set (an add's in its mode, a mode change's in its mode before, a remove's); absent when none is. An add kept already shows kept, with Replace; its value may then be left out of the answer. */
      kept_at?: Timestamp;
      /** A mode change only: the mode it is kept in now. */
      from_runs_only?: boolean;
    }[];
  };
  /** Kind hang only: what approving hangs in the workspace's office, by the agent, as an office.change hang op does. */
  hang?: {
    workspace: WorkspaceRef;
    kind: "file" | "picture" | "link" | "page";
    /** As OfficePin.ref of its kind: the whole URL, the app's path or the attachment's id. Text from an agent: draw it whole, as text. */
    ref: string;
    title?: string;
    /** The piece it hangs on; absent, a stand is placed for it. */
    piece?: string;
    /** The square the stand goes nearest to, as OfficeOp.at; absent, a free place near the door. */
    at?: number[];
    /** A file's or picture's attachment (attachment.get serves it); absent once it is no longer kept. */
    file?: Attachment;
    /** The destination available on the current office layout for an open proposal. Read the proposal again on office.changed for its workspace. */
    place?: HangPlace;
    /** The name of the available place, ready to show in Where. */
    where?: string;
    /** Why the open proposal has no available place. */
    place_error?: string;
  };
  /** Bundle only: what the lead saw of how the person works that led to the proposal, two or three lines in the order given (hl propose bundle --saw). Text from an agent: draw as plain text. Absent when none was given. */
  saw?: string[];
  /** Bundle only: the team template the proposal follows (hl propose bundle --template), as team.templates names it. Absent when it names none. */
  follows?: {
    /** The team template's key, which team.templates lists. */
    name: string;
    /** The team template's title, the link's words. */
    title: string;
  };
};

/** What the proposal changes, by kind (hl propose). Every kind needs name. */
export type ProposalArgs = {
  /** The agent the proposal is about (the new agent's name for add; the new workspace's name for team; for rules a workspace's key or name, or `machine` for the machine default). */
  name: string;
  /** add only: the name of the group of its workspace the new agent joins, made when there is none. */
  group?: string;
  repo?: string;
  model?: string;
  effort?: string;
  vendor?: string;
  /** rename: the new name. */
  to?: string;
  /** team: each a suffix (`sea` is `name.sea`) or a full name. */
  members?: string[];
  /** team: repo by member. */
  repos?: { [key: string]: string };
  /** settings: setting keys as settings.list names them, each value as text, at the scope of agent, workspace, device or account (none: the team); a key no setting has whose name a secret could have is refused, pointing to hl propose secret. context: whole new texts keyed `role`, `base` or `rules`; empty text or control characters other than tab and newline is bad_request. sandbox: `kind` (host, command, write or cert) and `value` (empty for cert), checked as setting.set checks an entry of sandbox_allow; one the agent has already is bad_request. rules: kept rule keys, each value as text (a list with commas, true or false), empty to put it back to the wider scope's; what setting.set would refuse is refused. rules and sandbox draft a settings proposal: rules at the workspace (the machine default at the team), sandbox the one entry its Allow allows, once for the asking agent's next session or always for its workspace (proposal.decide grant). */
  sets?: { [key: string]: string };
  /** settings: keys to put back to their default at the scope, so the wider scope's value applies; the card shows the default each falls back to. A key in sets too, one with no default (repo, cluster_name) or one at its default already is refused. */
  resets?: string[];
  /** settings, rules, sandbox: the owner's comment on an open task the asking agent holds that orders the change: the proposal is applied at once, as approved by that comment, which approves this one proposal only (one named by an earlier proposal is refused, gate founder, as is another's comment or one on a task the agent does not hold or that is closed). A comment's text is not read, so it approves only a change of a model, an effort, context_k, compact_at_task_end, look, icon or tint that moves no agent to another tool: a proposal that changes any other setting, a rules and a sandbox proposal with them, is raised for the owner as one without comment, said says which settings held it, and the comment stays unused. Who wrote it is what the daemon kept, where no agent writes, when an owner's call added it: a comment with no such record (one added before it kept them, or a row written into the board) is refused, gate founder; a task's records go once it is done or discarded, a comment's once it is deleted. */
  comment?: number;
  /** bundle: the steps, at most 40, each judged against the roster the earlier ones leave. name is then ignored (send the count, `3 changes`). */
  changes?: { [key: string]: unknown }[];
  /** schedule: add a schedule to `name`, edit one of its (give was_cron for which; cron and message are then the new ones, a missing one stays), or remove one (was_cron). */
  action?: "add" | "edit" | "remove";
  /** schedule add, edit: five cron fields; it may not fire more than once an hour (bad_request). */
  cron?: string;
  /** schedule add, edit: the text typed at the agent each time, at most 1000 characters. */
  message?: string;
  /** schedule edit, remove: the cron of the existing schedule. */
  was_cron?: string;
  /** schedule edit, remove: its message, when two of the agent's schedules share the cron. */
  was_message?: string;
  /** run: the shell command the founder's approve runs in a terminal window, 1 to 4000 characters, no NUL. One string, run by the window's shell: a pipeline or `&&` is one proposal. */
  command?: string;
  /** run: the folder it runs in; it must be a directory when proposed. A relative one is taken from the agent's worktree; kept absolute. */
  cwd?: string;
  /** run: the names of secrets the founder keeps for runs only (secret.set runs_only) for the agent, its workspace or the team; the command gets each in its environment, read at the start. One not kept so is bad_request, naming the hl propose secret that asks for it. secret: the names to add, each a valid secret name (as secret.set's), at most 20 with files, remove, to_runs and to_env; a name once among them. */
  secrets?: string[];
  /** secret: names whose value is a file (the card offers Choose file); each is asked too, named in secrets or not. */
  files?: string[];
  /** secret: keep every added secret for runs only (secret.set runs_only). */
  runs_only?: boolean;
  /** secret: kept names to delete, each kept at the scope in either mode; one not kept is refused. */
  remove?: string[];
  /** secret: kept names to move to runs only, each kept for the sessions now; one not kept, or kept for runs only alone, is refused. */
  to_runs?: string[];
  /** secret: kept names to move to the sessions, each kept for runs only now; one not kept, or kept for the sessions alone, is refused. */
  to_env?: string[];
  /** secret: keep them for the asking agent (the default; a temp's are its agent's) or for its workspace. */
  scope?: "agent" | "workspace";
  /** bundle: the key of the team template it follows, as team.templates lists it; an unknown one is refused. Shown as Proposal.follows. */
  template?: string;
  /** bundle: two or three lines of what the lead saw of how the person works, each one line of at most 120 characters, said as what the person does. Shown as Proposal.saw. */
  saw?: string[];
};

export type Person = {
  /** p<n>. */
  key: PersonRef;
  /** The person's display name. Starts with the account profile name when an invite is accepted, if available. Empty until named. */
  display_name: string;
  /** The word other people address them by (@handle), made from their display name. Null until named. */
  handle: string | null;
  role: "owner" | "member";
  /** The owner removed them (person.remove): kept so their past words still name them, with no device and no login. */
  removed: boolean;
  /** The person's progress through joining, which the daemon keeps and the app shows as it is: failed when no invite link could be made, invited while the link works, expired once its time has passed, accepted once they accepted the invite and their first device has yet to join, joined once in the team. Absent for removed people and on older daemons. */
  join_state?: "failed" | "invited" | "expired" | "accepted" | "joined";
  /** The invite's original expiry while the person is invited, expired or accepted, and the time they were added, already past, while no link could be made (failed). The link is spent once accepted. null once joined and for a person added before. */
  invited_until: Timestamp | null;
  /** When the current invite link was made, or when the row was added if no link was made. Kept on every row whose invited_until is not null. null otherwise. */
  invited_at: Timestamp | null;
  /** The invite link person.invite or person.new_link gave last, before acceptance. To an owner only. */
  invite_link?: string;
  /** The person's own Handline account, as the account server named it: for the owner, the main computer's sign-in (absent while it is signed out, signin.out); for an invitee, the account they accepted with. To that person and to owners only. */
  account?: {
    email: string;
    /** The sign-in it went through; absent when the account server did not say. */
    provider?: "google" | "github";
  };
  /** The AI tools (vendors, `claude`, `codex`, ...) the person has: those of an account kept for them (accounts `owner`) that is logged in on any machine, sorted. Empty for a person with none; absent for a removed person. */
  tools?: string[];
  /** What the person is drawn as in the Town, in the same form as an agent's look, except that its head may also be `own`, the person's own figure, with a top and bottom and no kind or skin. First set at join for an invitee. The person can change it with person.set_look. */
  look?: AgentLook;
  /** The tasks that wait between this person and the person reading: a task waits on someone while it is an item of their For you that is not put off (for_you), the one verdict every read takes. Absent from the reader's own row and a removed person's. people.changed follows a task coming to wait on a person or ceasing to. */
  waits?: {
    /** IDs of the tasks this person asked for (opened, or answers to them) that wait on the reader. */
    on_you: number[];
    /** IDs of the tasks the reader asked for that wait on this person. */
    on_them: number[];
  };
  /** Whether the person has the app open now: true while any of their devices holds a connection to this team, or for the owner the app on the main computer its local one. Kept in memory only; false for a removed person. */
  here: boolean;
  /** Where they are while here: the workspace whose office their most recently reporting connection has open (presence.office), "phone" when only their phones are connected and none reported one, null otherwise. */
  office: WorkspaceRef | "phone" | null;
};

export type Workspace = {
  /** w<n>. */
  key: WorkspaceRef;
  name: string;
  /** Its default folder, the first of folders; "" when it has none. */
  folder: string;
  /** Its other folders, in the order they were added. */
  added_folders: string[];
  /** The key of its lead agent; null before it has one. */
  lead: AgentRef | null;
  /** The key of the agent that leads it once its lead is retired: the oldest other agent in it that is not a seat (a temp lent from an agent), by the lowest key number compared as a number (a9 before a10). null when there is none, and the workspace goes with the lead. */
  next_lead: AgentRef | null;
  /** Every folder of the workspace, the default first. Each agent works in one of them (agents.list folder) and reads the others. */
  folders: WorkspaceFolder[];
  /** How its agents' sessions run unless an agent's own session_mode says: terminal or chat; chat for a new workspace. */
  session_mode: "terminal" | "chat";
  /** The name of the icon the app draws it with, from the app's own list, or an uploaded image as a png, jpeg or webp data URL; absent when it is drawn with its letter. */
  icon?: string;
  /** The colour the app draws it in, 0 to 5; absent when the colour is picked from its key. */
  tint?: number;
  /** The node id of the machine it runs on, as node.status lists it: its agents' sessions start there and nowhere else. */
  machine: NodeRef;
  /** Its groups in their order; absent when it has none. AgentView.group says which one an agent is in. */
  groups?: WorkspaceGroup[];
  /** Present and true from workspace.create with a carry until its lead's first turn ends with a Stop, or one hour after the call when it does not: a failed turn (StopFailure) or a session's end (SessionEnd) leaves the carry for the lead's next launch to give again, so it ends neither. The lead is reading what it carried, and the app shows its New team card loading. Absent otherwise. workspaces' topic announces both changes. */
  bringing_in?: boolean;
  /** Present while a move of it runs (its last_action is running), absent before and after: the stage it is in and when that stage began, as the action keeps them, and how far it is. The counts are known only to the daemon process running the move: they are 0 for a stage this process has not counted. A restart of the daemon ends the move (its action ends failed). workspaces' topic announces a stage at once and a count at most once a second. */
  moving?: {
    /** In this order; a stage with nothing to do is left out. wait: its agents' turns end (done of total agents let go, waiting names those still in a turn). stop: the owner told the move to go on now (workspace.move.now): the turns still running are stopped and each agent writes its handoff note before it is let go; counted as wait. clone: the target clones each folder that has a remote from it, done of total folders (left out when no folder has one). send: what the remote lacks goes over the link (the commits it does not have, changed and ignored files, whole folders with no remote), done of total bytes (total is 0 until known; done is never over total). place: the target puts it in place, done of total worktrees made (a target on an older Handline does not say: done stays 0). A move off an offline machine has only clone, done of total folders. */
    stage: "wait" | "stop" | "clone" | "send" | "place";
    /** The node id of the machine it moves to, from the start of the move. */
    to: NodeRef;
    /** When the stage began, unix seconds. */
    since: number;
    done: number;
    total: number;
    /** In stage wait, the names of the agents still in a turn; empty otherwise. */
    waiting: string[];
  };
  /** The last move of this workspace (kind move) that is not dismissed. */
  last_action?: LastAction;
};

/** A kept rule in force for a workspace (docs/design/people-workspaces.md "Workspace rules"): its value, and whether the workspace or the machine default sets it. */
export type WorkspaceRule = {
  /** The rule's key. */
  key: "accounts" | "agent_cap" | "tools_deny" | "mode_max" | "review_required" | "summary_required" | "fold_required" | "land_by" | "land_check" | "handoff_check" | "screen_check_by" | "office_arrange" | "office_hang";
  /** accounts and tools_deny: a list of names; agent_cap: a whole number; mode_max: plan, default, acceptEdits or auto; review_required: true or false; summary_required: true or false, whether a finish handed to land_by must say what changes for the founder (task.handoff summary, before, why and now); fold_required: true or false, whether a handoff to land_by and a push are refused while a later commit of a task rewrites lines an earlier commit of the same task added; land_by: an agent's key (setting.set takes its name too, and refuses one no agent has); land_check: a shell command; handoff_check: a shell command hl runs before a handoff to land_by; screen_check_by: an agent's key (setting.set takes its name too), the agent a finish with screen work goes to for a design check before it is Ready for the owner; office_arrange: who may arrange the office besides the founder, lead or team (empty: only the founder); office_hang: true or false, whether the team may hang things in it. 0, an empty list or name and false are no rule. */
  value: unknown;
  /** Whether the value is a rule, not 0, empty or false. */
  on: boolean;
  /** workspace: set on it, beating the machine default; machine: the machine default, the value each workspace gets (not a total across the machine). */
  source: "workspace" | "machine";
  /** The key of the person who set it. */
  set_by: PersonRef;
  /** When, unix seconds. */
  set_at: number;
};

export type WorkspaceFolder = {
  /** The folder, an absolute path: a git checkout's top, or a plain folder. */
  path: string;
  /** The folder's own name, the last part of its path. */
  name: string;
  /** Whether it is a git checkout: an agent there works in a worktree of it, on its own branch; in a plain folder it works in the folder itself. */
  git: boolean;
  /** Whether it is the workspace's default folder, where a new agent works unless told another. */
  default: boolean;
};

/** A group of a workspace: a named set of its agents and nothing more. No rule, permission or routing reads it. It has an agent at least: it goes with its last one. */
export type WorkspaceGroup = {
  /** Stays through a rename. */
  id: number;
  /** 1 to 32 letters, its own in the workspace, letter case aside; never none. */
  name: string;
};

/** One change to a workspace's groups. make: a group called name with agents, at least one, after the others. move: agent to group, null for none. rename: group to name. remove: group, whose agents are then in none. reorder: groups, the id of each group once, in the new order. A group left with no agent goes. */
export type GroupOp = {
  op: "make" | "move" | "rename" | "remove" | "reorder";
  /** make, rename. */
  name?: string;
  /** make. */
  agents?: Who[];
  /** move. A seat is refused: it goes with its agent. */
  agent?: Who;
  /** move, rename, remove: the group's id. null, for move alone: no group. */
  group?: unknown;
  /** reorder. */
  groups?: number[];
};

/** One change to a workspace's groups: who made it and when, what it did and why, the change it undid (undoes) and the one that undid it (undone_by). */
export type GroupChange = {
  id: number;
  /** The key of the agent or person who made it. */
  by: AgentRef | PersonRef;
  at: Timestamp;
  op: "make" | "move" | "rename" | "remove" | "reorder" | "undo";
  /** What it did, in words a client shows as they are, with the names of that time: moved ui from App to Core. */
  what: string;
  /** One line of why, "" for none. */
  said: string;
  undoes: unknown;
  undone_by: unknown;
};

/** The destination shown before allowing a hang. A named piece uses piece and generation. A new stand uses stand and at. */
export type HangPlace = {
  piece?: string;
  /** An opaque identity for the office drawing that assigned the named piece its ID. */
  generation?: string;
  stand?: "screen" | "easel" | "board";
  at?: number[];
};

export interface TeamMethods {
  "proposal.propose": { params: {
  kind: "add" | "retire" | "rename" | "team" | "settings" | "context" | "schedule" | "run" | "sandbox" | "rules" | "secret" | "bundle";
  args: ProposalArgs;
  why?: string;
  request_id: RequestId;
}; result: Accepted & {
    proposal: number;
  } };
  "proposal.withdraw": { params: {
  proposal: number;
  request_id: RequestId;
}; result: Accepted };
  "proposal.secret_save": { params: {
  proposal: number;
  subject: string;
  /** Each added name to its value; {} when the ask adds none or every added one is kept already. */
  values: { [key: string]: string };
  request_id: RequestId;
}; result: Accepted };
  "people.list": { params: { [key: string]: unknown }; result: {
    people: Person[];
  } };
  "presence.office": { params: {
  /** The workspace key whose office this app shows now; null when it shows none. */
  workspace: WorkspaceRef | null;
  request_id: RequestId;
}; result: Accepted };
  "person.invite": { params: {
  /** member when left out. */
  role?: "owner" | "member";
  request_id: RequestId;
}; result: {
    accepted: true;
    /** The invited person's key in people.list. Once they accept, the row can show their account profile name before a device joins. */
    person: PersonRef;
    /** The invite link, https://handline.dev/join/<ticket>, with the inviter's name, the team's name and, for an account server that is not Handline's own, its address (as) in the fragment. It works once, until expires_at. */
    link: string;
    expires_at: Timestamp;
  } };
  "person.new_link": { params: {
  /** The person's key in people.list, whose join_state is failed or expired. */
  person: PersonRef;
  request_id: RequestId;
}; result: {
    accepted: true;
    /** The invited person's key in people.list. Once they accept, the row can show their account profile name before a device joins. */
    person: PersonRef;
    /** The invite link, https://handline.dev/join/<ticket>, with the inviter's name, the team's name and, for an account server that is not Handline's own, its address (as) in the fragment. It works once, until expires_at. */
    link: string;
    expires_at: Timestamp;
  } };
  "person.rename": { params: {
  /** One line of 1 to 64 characters. */
  name: string;
  request_id: RequestId;
}; result: {
    accepted: true;
    /** The handle made from the name: its ASCII letters and digits, else person; unique among people, agents, workspaces and the reserved words, with a number on a clash. A handle that is still the one the name makes is kept. */
    handle: string;
  } };
  "person.set_look": { params: {
  /** `<head>/<top>/<bottom>`, then `/<kind>` for a top other than the sweater, then `/<skin>` for a skin other than the head's own, as an agent's look setting takes it, or `own/<top>/<bottom>` for the person's own figure (no kind or skin); empty clears it. Anything else is refused, gate bad_request, with what a look is. */
  look: string;
  request_id: RequestId;
}; result: {
    accepted: true;
  } };
  "person.join": { params: {
  /** The person's name, one line of 1 to 64 characters. Required on a first iPhone joining through an invite, where it replaces any starting profile name. Another first device supplies it if the team has no profile name for the person. Rejoining after the invite is complete keeps the existing team name. */
  name?: string;
  /** The sign-in's email: only its local part is read, for a handle when the name has no ASCII letter, and it is not kept. */
  email?: string;
  /** The look for the person's first device, in person.set_look form. An empty or omitted value gives a random look. Later devices keep the person's current look. */
  look?: string;
  /** How this device is listed. */
  device_name: string;
  kind?: string;
  /** A mac's or a server's node id, as device.redeem takes it. */
  node?: string;
  machine?: string;
  request_id: RequestId;
}; result: {
    accepted: true;
    /** The person's key. */
    person: PersonRef;
    handle: string;
    /** This device's token at the master, in this one reply only. */
    token: string;
    device: string;
    node: NodeRef | null;
    /** The account server, this device's id there and the owner machines' public keys. */
    relay: { [key: string]: unknown };
  } };
  "person.set_role": { params: {
  /** The person's key, p<n>. */
  person: string;
  role: "owner" | "member";
  request_id: RequestId;
}; result: Accepted };
  "person.remove": { params: {
  /** The person's key, p<n>. */
  person: string;
  request_id: RequestId;
}; result: Accepted };
  "person.leave": { params: {
  request_id: RequestId;
}; result: Accepted };
  "github.list": { params: { [key: string]: unknown }; result: {
    connections: {
      /** The person's key (p2). */
      person: PersonRef;
      /** The GitHub login connected. */
      login: string;
      /** The account's name on GitHub, empty when it has none. */
      name: string;
      /** The node id of the machine it is connected on: a runner's as its heartbeat names it. */
      machine: NodeRef;
      /** The machine's name (its device's); the node id when the team knows no such node. */
      machine_name: string;
      /** The durable connection state, including a login or offline disconnect in progress. */
      state: "connected" | "connecting" | "refused" | "disconnecting";
      /** Ended while the kept connection is refused, including while a replacement login runs. */
      reason: "ended" | null;
    }[];
    /** The caller's last GitHub connection (kind github) that is not dismissed: it says how the connection ended after a restart of Handline, which login (a login of memory) does not. */
    last_action?: LastAction;
    /** The caller's latest GitHub login since the daemon started; absent when there is none. */
    login?: {
      login_id: string;
      state: "waiting" | "done" | "failed" | "cancelled";
      /** Why it failed, one plain line. */
      reason?: string;
      /** The GitHub login connected, once done. */
      account?: string;
      /** The node id of the machine it runs on. */
      machine: NodeRef;
    };
  } };
  "github.connect": { params: {
  machine?: string;
  request_id: RequestId;
}; result: Accepted & {
    /** The action this call began (kind github, state running, cancellable), as last_action lists it: its id is what action.cancel takes, so a client can cancel at once, before any list holds last_action. Absent when the action could not be recorded; login_id still names the login. */
    action?: LastAction;
    login_id: string;
    state: "waiting";
    /** GitHub's device page, which the person opens and types device_code at. */
    url: string;
    /** The one-time code gh printed. Kept in memory for the login only: never in an event, a log or the kept reply a retry gets. */
    device_code: string;
  } };
  "github.disconnect": { params: {
  login: string;
  machine: string;
  request_id: RequestId;
}; result: Accepted };
  "workspaces.list": { params: { [key: string]: unknown }; result: {
    workspaces: Workspace[];
  } };
  "workspace.create": { params: {
  /** The workspace's name: lowercase letters, digits and -, 1 to 32 long, starting with a letter, used by no workspace and no person's handle. A dot or a slash is bad_request, field name. Left out or blank: the folder's name made into one (else "workspace"), with -2, -3 and so on when taken. One a workspace on another folder has is numbered the same way: the operation's agent is the name taken. */
  name?: string;
  /** The workspace's first folder, its default: an absolute path (~ is the home folder), a git checkout or a plain folder, made one. Left out or blank: a new folder ~/Handline/<name> (-2, -3 and so on past one that is there and not empty), made a git checkout. */
  folder?: string;
  /** The workspace's other folders, in order, added as workspace.set add_folder adds one: each an absolute path (~ is the home folder), kept as the top of its git checkout or the plain folder itself, not made one. One that is not a folder is not_found, what folder; one that is, holds or sits in folder or another of folders is bad_request, field folders. They are added inside the operation, before the lead starts, so its session has them from the first. */
  folders?: string[];
  /** A folder's worktree setup (repo.set's script and copy), keyed by its path: folder or one of folders, as given or as kept; any other key, or a value of the wrong shape, is bad_request, field setups. Kept inside the operation before the lead starts, so its first worktree gets it, and kept for the workspace's machine alone: a repo at the same path on another machine does not get it. Two keys for one folder, or a setup repo.set would refuse, is bad_request, field setups, naming the folder, before any operation starts. */
  setups?: { [key: string]: {
    /** RepoSetup.script; trimmed. */
    script?: string;
    /** RepoSetup.copy; each trimmed. */
    copy?: string[];
  } };
  /** The node id of the machine the workspace is made on: its folder is checked, made, made a checkout there, and the workspace runs there. Left out, blank or this machine's: this machine. Another machine offline is refused (gate state). */
  machine?: string;
  /** One of the caller's accounts to pin the lead to: it runs that account's vendor and stays on it. With no account given, the lead uses normal Claude Code placement, or is pinned to the first Codex account by name if the caller has Codex signed in on the workspace's machine and no Claude Code login there. An unknown account is not_found, what account. A known account belonging to someone else is refused (gate role). A named account can be signed out; the lead waits for its login. A retry that starts an existing lead keeps that lead's settings. */
  account?: string;
  /** The lead's role, its first version, written by the caller before the lead starts, so its first session reads it (agent.context.set's text). Empty or with a control character but tab and newline: bad_request, field role. Omitted: the lead starts with the role it is seeded with. */
  role?: string;
  /** The lead's standing context, its first version, kept as role is. Empty or with a control character but tab and newline: bad_request, field base. */
  base?: string;
  /** Chats from the person's own Claude Code to carry on from. For the owner only (a member's call is refused, gate role), into a workspace that runs where they are kept (a call with machine of another is bad_request, field carry); from 1 to 12 chats, and an id that is no chat in the person's own Claude Code is bad_request, field carry. At the lead's launch each chat's file is copied, the original left as it is, into the account config the lead runs on, at the same place, and the lead's handoff names them as a previous session is named, so it starts fresh and searches them for what it needs. Only a Claude Code lead takes them. Workspace.bringing_in is true from the call until the lead's first turn ends with a Stop, or one hour after the call. */
  carry?: {
    /** Session ids repos.chats lists, for the workspace's lead to carry on from. */
    chats: string[];
    /** true: the lead's first turn reads the chats and proposes the members the work needs, one agent add proposal each with the same why, then says in one line what it picked up. false: it says in one line what it picked up and asks whether to carry on. */
    team: boolean;
  };
  request_id: RequestId;
}; result: OperationStarted };
  "workspace.set": { params: {
  /** The workspace's key (w3) or its name, as workspaces.list gives them. An unknown one is not_found, what workspace. */
  workspace: string;
  /** A new name: lowercase letters, digits and -, 1 to 32 long, starting with a letter. */
  name?: string;
  /** A folder to add, an absolute path: a git checkout (kept as its top) or a plain folder. */
  add_folder?: string;
  /** A folder to take away, as workspaces.list gives its path. */
  remove_folder?: string;
  request_id: RequestId;
}; result: Accepted };
  "workspace.delete": { params: {
  /** The workspace's key (w3) or its name, as workspaces.list gives them. An unknown one is not_found, what workspace. */
  workspace: string;
  /** The founder's answer for every worktree of the workspace's agents that holds work, as agent.retire's save and force. keep, which would keep an agent, is bad_request, field worktree, as is any other word. */
  worktree?: "save" | "force";
  request_id: RequestId;
}; result: Accepted };
  "workspace.move": { params: {
  /** The workspace's key (w3) or its name, as workspaces.list gives them. An unknown one is not_found, what workspace. */
  workspace: string;
  /** The machine it moves to: a node id, as node.status lists them. An unknown one is not_found, what machine. */
  machine: string;
  /** True answers only once the move has ended, as the call did before it answered at once; a refusal is then the error. Default false. */
  wait?: boolean;
  request_id: RequestId;
}; result: {
    /** True: the move began, or was refused and stored (see action.state). */
    accepted: boolean;
    /** One sentence for a person: the move's sentence once it ended with wait, else what its action says now. */
    said: string;
    /** The move's action, as workspaces.list last_action has it. */
    action: {
      id: number;
      /** move. */
      kind: string;
      state: "running" | "done" | "failed" | "cancelled";
      stage: string;
      /** What happened, as the person reads it; empty while it runs. */
      said: string;
      /** Unix seconds. */
      started_at: number;
      /** Unix seconds; absent while it runs. */
      ended_at?: number;
    };
    [key: string]: unknown;
  } };
  "workspace.move.now": { params: {
  /** The workspace's key (w3) or its name, as workspaces.list gives them. An unknown one is not_found, what workspace. */
  workspace: string;
  request_id: RequestId;
}; result: Accepted };
  "action.dismiss": { params: {
  /** The action's id, as last_action gives it. An unknown one is not_found, what action. */
  action: number;
  request_id: RequestId;
}; result: Accepted };
  "action.cancel": { params: {
  /** The action's id, LastAction.id. */
  id: number;
  request_id: RequestId;
}; result: Accepted };
  "workspace.rules": { params: {
  /** The workspace's key (w3) or its name, as workspaces.list gives them; absent for the machine default. An unknown one is not_found, what workspace. */
  workspace?: string;
  /** An agent's name, for the workspace it is in, when workspace is absent; an agent in none is given the machine default. */
  agent?: string;
}; result: {
    rules: WorkspaceRule[];
    /** The size of the workspace's rules text in bytes, 0 when it has none. Only with a workspace. */
    text_bytes?: number;
    /** The most bytes the rules text should hold. Only with a workspace. */
    limit_bytes?: number;
  } };
  "team.get": { params: { [key: string]: unknown }; result: {
    agents: TeamAgent[];
    people: {
      key: PersonRef;
      /** The word the caller uses for this person: human for its owner or itself, else the handle or display name. */
      name: string;
    }[];
    /** The workspaces other than the caller's own. */
    workspaces: {
      key: WorkspaceRef;
      name: string;
      /** Its lead agent's key, which receives what is sent to the workspace. */
      lead: AgentRef | null;
    }[];
  } };
  "proposal.list": { params: {
  /** Only the proposals in that state; without it, the list below. */
  state?: string;
}; result: {
    proposals: Proposal[];
  } & ReadCursor };
  "proposal.decide": { params: {
  proposal: number;
  decision: "approve" | "reject";
  note?: string;
  images?: AttachmentId[];
  subject?: string;
  worktrees?: { [key: string]: "save" | "force" };
  grant?: "once" | "always";
  hang_place?: HangPlace;
  request_id: RequestId;
}; result: Accepted };
  "proposal.apply_now": { params: {
  proposal: number;
  request_id: RequestId;
}; result: Accepted };
  "proposal.stop": { params: {
  proposal: number;
  request_id: RequestId;
}; result: Accepted };
  "groups.change": { params: {
  /** The workspace key (w<id>) whose groups they are. */
  workspace: string;
  op: GroupOp;
  /** One line of why, kept with the change. */
  said?: string;
  request_id: RequestId;
}; result: {
    /** The change kept; null when there was nothing to change. */
    change: unknown;
    /** What it did, in words. */
    said: string;
    /** make: the id of the group made. */
    group?: number;
  } };
  "groups.undo": { params: {
  /** The workspace key (w<id>) whose groups they are. */
  workspace: string;
  change: number;
  /** One line of why, kept with the change. */
  said?: string;
  request_id: RequestId;
}; result: {
    change: number;
    /** What it did, in words. */
    said: string;
  } };
  "groups.changes": { params: {
  /** The workspace key (w<id>) whose groups they are. */
  workspace: string;
  limit?: number;
}; result: {
    changes: GroupChange[];
  } };
  "team.templates": { params: { [key: string]: unknown }; result: {
    tags: {
      key: string;
      label: string;
      /** make: what you make; work: the kind of work; size: the team's size. */
      facet: "make" | "work" | "size";
    }[];
    teams: {
      /** The team template's key: what agent.create takes as template and hl propose bundle --template. */
      key: string;
      /** The key of its Town still: the same as key. */
      picture: string;
      title: string;
      /** One line on what the team is. */
      line: string;
      /** How the team works and grows, as Markdown. */
      text: string;
      /** Every tag: what it makes (written), the kinds of work its jobs do and its size (computed). Keys of `tags`. */
      tags: string[];
      /** In hire order; the first is the lead. */
      agents: {
        /** The job's key. */
        job: string;
        /** The job's name. */
        title: string;
        /** A suggested plain name for the agent; empty for none. */
        name: string;
        /** What it owns in this team: the team's own words when it writes them, else its job's. */
        owns: string;
        /** The one line the empty chat's Does shows. */
        does: string;
        does_not: string;
        work_from: "lead" | "schedule" | "person";
        /** The schedules it could run, at most two, all off at hire. */
        schedules: {
          /** The Schedule id formula over cron and message: what schedule.adopt and AgentView.template.suggestions name it by. */
          id: string;
          cron: string;
          /** The cron in words, in the daemon machine's local time. */
          sentence: string;
          message: string;
        }[];
      }[];
      /** The smallest plan that runs the team, computed at load from its jobs and suggested schedules. Claude plans only; null when none is known. */
      plan: {
        vendor: string;
        key: string;
        name: string;
        usd_month: number;
        /** The team's weekly load as a share of that plan's week, rounded. */
        load_pct: number;
      } | null;
    }[];
    jobs: {
      key: string;
      title: string;
      does: string;
      work_from: "lead" | "schedule" | "person";
      owns: string;
      does_not: string;
      size: "large" | "small";
      effort: string;
      tags: string[];
      schedules: {
        /** The Schedule id formula over cron and message: what schedule.adopt and AgentView.template.suggestions name it by. */
        id: string;
        cron: string;
        /** The cron in words, in the daemon machine's local time. */
        sentence: string;
        message: string;
      }[];
      /** The role prompt an agent is hired with. */
      role: string;
    }[];
  } };
  "team.suggest": { params: {
  /** The workspace's key (w3) or its name, as workspaces.list gives them. An unknown one is not_found, what workspace. */
  workspace: string;
}; result: {
    /** The team template's key (team.templates). */
    template: string;
    /** One line: what the folders make, the number of repos when more than one, and whether a review is used. */
    why: string;
    facts: {
      /** A what-you-make tag (team.templates tags) the folders show. */
      tag: string;
      /** How many of the counted workspace folders show it. */
      folders: number;
    }[];
  } };
}

export const TEAM_METHODS: { [K in keyof TeamMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "proposal.propose": { role: "agent", callers: null, write: true, since: 1 },
  "proposal.withdraw": { role: "agent", callers: null, write: true, since: 1 },
  "proposal.secret_save": { role: "owner", callers: ["owner"], write: true, since: 1 },
  "people.list": { role: "agent", callers: null, write: false, since: 1 },
  "presence.office": { role: "member", callers: null, write: true, since: 1 },
  "person.invite": { role: "owner", callers: null, write: true, since: 1 },
  "person.new_link": { role: "owner", callers: null, write: true, since: 1 },
  "person.rename": { role: "member", callers: null, write: true, since: 1 },
  "person.set_look": { role: "member", callers: null, write: true, since: 1 },
  "person.join": { role: "anonymous", callers: null, write: true, since: 1 },
  "person.set_role": { role: "owner", callers: null, write: true, since: 1 },
  "person.remove": { role: "owner", callers: null, write: true, since: 1 },
  "person.leave": { role: "member", callers: null, write: true, since: 1 },
  "github.list": { role: "member", callers: null, write: false, since: 1 },
  "github.connect": { role: "member", callers: null, write: true, since: 1 },
  "github.disconnect": { role: "member", callers: null, write: true, since: 1 },
  "workspaces.list": { role: "agent", callers: null, write: false, since: 1 },
  "workspace.create": { role: "member", callers: null, write: true, since: 1 },
  "workspace.set": { role: "owner", callers: null, write: true, since: 1 },
  "workspace.delete": { role: "owner", callers: null, write: true, since: 1 },
  "workspace.move": { role: "owner", callers: null, write: true, since: 1 },
  "workspace.move.now": { role: "owner", callers: null, write: true, since: 1 },
  "action.dismiss": { role: "owner", callers: null, write: true, since: 1 },
  "action.cancel": { role: "member", callers: null, write: true, since: 1 },
  "workspace.rules": { role: "agent", callers: null, write: false, since: 1 },
  "team.get": { role: "agent", callers: null, write: false, since: 1 },
  "proposal.list": { role: "agent", callers: null, write: false, since: 1 },
  "proposal.decide": { role: "owner", callers: null, write: true, since: 1 },
  "proposal.apply_now": { role: "owner", callers: null, write: true, since: 1 },
  "proposal.stop": { role: "owner", callers: null, write: true, since: 1 },
  "groups.change": { role: "agent", callers: null, write: true, since: 1 },
  "groups.undo": { role: "agent", callers: null, write: true, since: 1 },
  "groups.changes": { role: "agent", callers: null, write: false, since: 1 },
  "team.templates": { role: "agent", callers: null, write: false, since: 1 },
  "team.suggest": { role: "agent", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const TEAM_APP_CACHE: { [K in "people.list" | "github.list" | "workspaces.list" | "workspace.rules" | "team.get" | "proposal.list" | "groups.changes" | "team.templates" | "team.suggest"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "people.list": {"resource": "people", "feed": "people"},
  "github.list": {"resource": "github", "feed": "people"},
  "workspaces.list": {"resource": "workspaces", "feed": "workspaces"},
  "workspace.rules": false,
  "team.get": {"resource": "team", "feed": null},
  "proposal.list": {"resource": "proposals", "feed": "proposals"},
  "groups.changes": {"resource": "group-changes", "id": "workspace", "feed": "workspaces"},
  "team.templates": {"resource": "team-templates", "feed": null},
  "team.suggest": false,
};

/** x-app-write of each write (x-app in core.json). */
export const TEAM_APP_WRITES: { [K in "proposal.propose" | "proposal.withdraw" | "proposal.secret_save" | "presence.office" | "person.invite" | "person.new_link" | "person.rename" | "person.set_look" | "person.join" | "person.set_role" | "person.remove" | "person.leave" | "github.connect" | "github.disconnect" | "workspace.create" | "workspace.set" | "workspace.delete" | "workspace.move" | "workspace.move.now" | "action.dismiss" | "action.cancel" | "proposal.decide" | "proposal.apply_now" | "proposal.stop" | "groups.change" | "groups.undo"]: { kind: WriteKind; label: string } | false } = {
  "proposal.propose": false,
  "proposal.withdraw": {"kind": "decided", "label": "withdraw"},
  "proposal.secret_save": {"kind": "decided", "label": "save secrets"},
  "presence.office": false,
  "person.invite": {"kind": "decided", "label": "invite"},
  "person.new_link": {"kind": "decided", "label": "new link"},
  "person.rename": {"kind": "decided", "label": "rename"},
  "person.set_look": {"kind": "decided", "label": "set look"},
  "person.join": false,
  "person.set_role": {"kind": "decided", "label": "change role"},
  "person.remove": {"kind": "decided", "label": "remove the person"},
  "person.leave": {"kind": "decided", "label": "leave"},
  "github.connect": {"kind": "decided", "label": "connect GitHub"},
  "github.disconnect": {"kind": "decided", "label": "disconnect GitHub"},
  "workspace.create": {"kind": "decided", "label": "create workspace"},
  "workspace.set": {"kind": "authored", "label": "rename workspace"},
  "workspace.delete": {"kind": "decided", "label": "delete workspace"},
  "workspace.move": {"kind": "decided", "label": "move workspace"},
  "workspace.move.now": {"kind": "decided", "label": "move workspace now"},
  "action.dismiss": {"kind": "decided", "label": "dismiss action"},
  "action.cancel": {"kind": "decided", "label": "cancel"},
  "proposal.decide": {"kind": "decided", "label": "answer"},
  "proposal.apply_now": {"kind": "decided", "label": "apply now"},
  "proposal.stop": {"kind": "decided", "label": "stop"},
  "groups.change": {"kind": "authored", "label": "change the groups"},
  "groups.undo": {"kind": "decided", "label": "undo a group change"},
};
