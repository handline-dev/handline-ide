// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { DevicePlace, LoginNeed } from './agents.ts';
import type { Attachment } from './chat.ts';
import type { Accepted, AccountRef, Actor, AgentRef, AttachmentId, Duration, ImagePart, LastAction, Later, MacAsk, NodeRef, PersonRef, Prompt, PullUnavailable, ReadCursor, RequestId, RequestName, RequestRef, Role, Slowness, Status, TextPart, Timestamp, Topic, Who, WorkspaceRef, WriteKind } from './core.ts';
import type { ScreenSource } from './screen.ts';
import type { Proposal } from './team.ts';

/** The task's clock: it counts while the task is doing and nothing holds it, stands still keeping what is left while anything does, and runs on past its length. */
export type TaskClock = {
  /** The time box in seconds. */
  length_s: number;
  /** True when the length is the daemon's default, none was set. */
  default: boolean;
  start: Timestamp | null;
  end: Timestamp | null;
  overdue_since: Timestamp | null;
  /** How many overrun notices the holder has had in this box: the first at `end`, then one each further length the clock runs. An edit of the timeout, or the task going back to queued or draft, starts a new box. */
  told: number;
  left_s: number | null;
};

/** A task row without its body. */
export type Task = {
  runs_on?: {
    person: PersonRef;
    device: NodeRef;
  } | null;
  id: number;
  from: AgentRef | PersonRef;
  to: AgentRef | PersonRef;
  /** Who acts on the task now: the key of the agent or person of its top turn, else its owner (to). Every rule that asks who works the task now (delivery, the doing slot, the time box and whom it tells, my_turn, requests.view, the board's holder, whom a comment tells) reads this. Absent from a daemon that does not send it. */
  acting?: AgentRef | PersonRef;
  /** The turns above the owner, bottom first; empty for most tasks, at most 3. The top acts now (acting); an agent below it acts on nothing, so its next task starts. Absent from a daemon that does not send it. */
  turns?: Turn[];
  title: string;
  /** draft, queued, doing, done or discarded. doing is its owner's current, unblocked task (one per agent). */
  state: string;
  time_box: Duration | null;
  parent: number | null;
  /** The founder request the task serves, as the number of that request's own task; null for an agent's own work. Set from the founder's words only, when the task is made (db.SetTaskRequest): a task the founder opened or that answers to him, its parent's, or the one his message or comment in the opener's turn makes; never the request of the task its opener holds. Absent from a daemon that does not send it. */
  request?: number | null;
  /** The task is a founder request of its own (request is its own number): what the founder opened or his words opened, not a task under one. Absent from a daemon that does not send it. */
  my_request?: boolean;
  /** The key of the person whose request the task is, when it is a request of its own (my_request): its reporter or its opener when that is a person, else the person whose message it became a request from, else the first person who sent a request linked to it. An agent may have opened it for them, and then asker can be that agent. Null when it is not a request of its own, or when no person is found. Absent from a daemon that does not send it. */
  requested_by?: (AgentRef | PersonRef) | null;
  /** The founder's newest decision on the task: a Ready verdict or a turn given back with a comment. null for none. Absent from a daemon that does not send it. */
  decided?: {
    at: Timestamp;
    /** The ask of the turn the founder was given: its own text, else the comment it was pushed with, as it reads now; empty when neither. Already stripped of control characters. */
    ask: string;
    /** The key of who asked the question or submitted the Ready result. Absent when the ask or Ready event is unavailable. */
    asked_by?: string;
    /** The comment the founder gave the turn back with, as it reads now. Empty for an approval without a note. Already stripped of control characters. */
    answer: string;
    /** The person's verdict on a Ready turn. Absent for an ordinary answer. */
    verdict?: "approved" | "sent_back";
  } | null;
  /** work or check: check when the owner's row says role: check (an audit or landing agent, whose tasks gate other work), else work. Read from the owner's row when the task is read, not stored. Absent from a daemon that does not send it. */
  role?: "work" | "check";
  created: Timestamp;
  delivered: Timestamp | null;
  done: Timestamp | null;
  hold_reason: string | null;
  block_reason: string | null;
  evidence: string | null;
  /** 1 high, 2 default, 3 low (written P1-P3). */
  priority?: 1 | 2 | 3;
  /** Its tags, in order. */
  tags?: Tag[];
  /** The newest of the task's creation, edit, done and discard and of any request linked to it: what a list sorts a person's tasks by. Absent from a daemon that does not send it. */
  last_activity?: Timestamp;
  /** Who last changed the task's owner, title, priority or brief; null when never. */
  edited_by?: (AgentRef | PersonRef) | null;
  /** Who the task answers to when it closes: its reporter when one was set; else the founder (their key) if any request linked to it came from the founder, else whoever opened it. */
  asker?: AgentRef | PersonRef;
  /** Null when the task was not discarded. */
  discarded?: {
    by: AgentRef | PersonRef;
    reason: string;
    at: Timestamp;
    /** The requests the founder's discard withdrew with it, as request ids. */
    withdrew?: number[];
    /** The batch it was discarded in, null for a discard of its own. */
    batch?: string | null;
  } | null;
  /** Where the task's state and its delivery disagree (a draft with work out, an approved task nothing is out for), in words; null when they agree. */
  mismatch?: string | null;
  /** The requests linked to the task, oldest first. */
  requests?: {
    id: number;
    ref?: RequestRef;
    from: AgentRef | PersonRef;
    to: AgentRef | PersonRef;
    state: string;
    at: Timestamp;
  }[];
  /** The ids of the open or discarded tasks that hold this one (block_reason names them as text); empty when nothing does. Absent from a daemon that does not send it. */
  blocked_by?: number[];
  /** Every task this one has waited on, oldest first, with whether it still blocks: blocked_by keeps open and discarded blockers until removed, while this also keeps a done one with open false. A child task holds an ordinary parent; work placed under a request story holds it only when a wait is recorded. Absent from a daemon that does not send it. */
  waits?: {
    task: number;
    open: boolean;
  }[];
  /** Why the open task waits, as one field every view shows the same way; null when nothing waits, and for a task that is not queued or doing. hold_reason and block_reason stay until the apps read this. Absent from a daemon that does not send it. */
  waiting?: TaskWaiting | null;
  /** The task's clock, the same object task.get gives; null once it is done or discarded. Absent from a daemon that does not send it. */
  time?: TaskClock | null;
  /** The number of the pull request its work merges in, named by task.edit pr or by a task.wait on that pull request. Absent from a daemon that does not send it. */
  pr?: number | null;
  /** The repository of pr as its host names it (owner/name on GitHub); null when only a number was given, which is then read in the repository the task's holder works in. Absent from a daemon that does not send it. */
  pr_repo?: string | null;
  /** What the task watches when its owner is gate; null for any other. Absent from a daemon that does not send it. */
  watch?: TaskWatch | null;
  /** What it is doing and why (x-status). Absent from a daemon that does not send it. */
  status?: Status;
  /** How many comments by anyone but the founder have an id above the founder's read marker for this task (task.seen). 0 for an agent, and for a task nobody commented on. Absent from a daemon that does not send it. */
  unread?: number;
  /** The id of the first of those comments, where a task page draws its New divider; null when unread is 0. Absent from a daemon that does not send it. */
  first_unread?: number | null;
  /** API-equivalent dollars charged to the task and its subtasks at any depth (calls priced at list price); null when none was. tasks.list and task.get fill it; a task change notice carries null, as the calls change every tick. */
  spent_usd?: number | null;
};

/** Why a task waits (Task.waiting). */
export type TaskWaiting = {
  /** The cause, one word of an open set (a client shows text for a word it does not know): task (behind its open blockers, tasks names them), founder (a question open to the founder on the task: their turn on top, or a decision raised for them; a task they only hold asks them nothing), later (such a question the reader has put off: every For you item of the task is, as RequestRow.later says; later says until when, and it reads founder again once that ends), full (nothing may start for the owner, or a busy owner's task has no room for a helper due to CPU limit, agent cap or pace), wall (the owner's account is at a usage limit), owner (the owner is busy: mid-turn, a dialog, closed, another task ahead), host (reserved: the host is full; not sent until the host cap exists). */
  on: string;
  /** The line every view shows for it: `blocked by T<n>`, `needs you`, `later`, else the daemon's own reason. */
  text: string;
  /** The specific condition when known for a queued task; absent for other waits. For begun work, task.places.wait_cause gives it. */
  cause?: TaskWaitCause;
  /** For on later: when the task comes back to the reader. */
  later?: Later;
  /** The tasks it waits on, for on task (by id, also one outside the caller's scope); empty otherwise. */
  tasks: number[];
  since: Timestamp;
};

/** A specific condition holding a task. Unknown kinds are shown using the wait text. For a waiting task, task.move can pass cpu_limit (CPU or memory pressure), devices_busy, accounts_over_pace and behind_task, subject to the target's other checks. It cannot use an offline target or pass a usage wall; another device or account may be available. A task blocked by another task, a personal seat or a landing agent may not be sent past that wait. */
export type TaskWaitCause = {
  kind: "cpu_limit" | "devices_busy" | "device_offline" | "usage_wall" | "accounts_over_pace" | "behind_task";
  /** The node at fault for cpu_limit or device_offline. */
  device?: string;
  /** The account at a usage wall. */
  account?: string;
  /** When the usage window ends, if known. */
  until?: Timestamp;
  /** When the device went offline, if known. */
  since?: Timestamp;
  /** The task ahead of this one. */
  task?: number;
};

/** A commit's `Release-note: <kind>: <sentence>` trailer. */
export type ReleaseNote = {
  kind: "new" | "faster" | "improved" | "fixed";
  /** What the person who uses the product sees now, as the commit says it. */
  sentence: string;
};

/** The fields of Task a client reads to draw a listed task's state. */
export type TaskLook = {
  state: string;
  waiting: TaskWaiting | null;
  hold_reason: string | null;
  block_reason: string | null;
  evidence: string | null;
};

export type TaskDetail = Task & {
  body: string;
  /** Every image still kept that the task's texts name (its brief, evidence, asks, comments and notes), each once, so a client can size each before it arrives. Absent when they name none. */
  attachments?: Attachment[];
  /** `body` cut at the images it names, in order; present only when it names one. The text parts joined give `body` with each reference left out. */
  body_parts?: (TextPart | ImagePart)[];
  deliveries: {
    at: Timestamp;
    how: string;
    outcome: string;
  }[];
  events: TaskEvent[];
  /** The task's comments, oldest first. A person's view leaves out what `timeline` says it does: the talk between an agent and its own temps, except a comment put before a person. */
  comments: Comment[];
  blockers: ({
    task: number;
    reason: string;
    owner: AgentRef | PersonRef;
    title: string;
  } & TaskLook)[];
  /** The gates the task waited on that have opened, newest first, at most five: what each watched and how it opened. blockers holds only what still blocks, so this is where the task keeps why a wait ended (the checks that failed, changes requested, the merge). Absent from a daemon that does not send it. */
  gates?: {
    /** The gate task. */
    task: number;
    /** What it watched, in words ("PR #418 to land"). */
    label: string;
    result: "passed" | "failed" | "timed_out";
    /** The line it opened with: the vendor's evidence ("ci failed: build, lint", "changes requested", "merged <sha>"), "timed out", or "gone: ...". */
    evidence: string;
    at: Timestamp;
  }[];
  children: number[];
  handoffs: {
    at: Timestamp;
    from: AgentRef | PersonRef;
    to: AgentRef | PersonRef;
    note: string;
  }[];
  /** Every change of the assignee or the owner made by an edit, oldest first; anyone may make one. Handoffs are listed in handoffs. */
  assignments?: {
    at: Timestamp;
    /** Who made the change. */
    by: AgentRef | PersonRef;
    /** assignee: who works the task (its owner column); owner: who it answers to (its reporter). */
    what: "assignee" | "owner";
    from: AgentRef | PersonRef;
    to: AgentRef | PersonRef;
  }[];
  /** Who the task answers to when it closes: its reporter when one was set; else the founder (their key) if any request linked to it came from the founder, else whoever opened it. A client lets the founder reopen a done task only when this is the founder. */
  asker: string;
  discarded: {
    by: string;
    reason: string;
    at: Timestamp;
  } | null;
  /** The latest task move, if one has not been dismissed (task.get). */
  last_action?: LastAction;
  device?: string | null;
  merged_into: number | null;
  /** The task's clock; null once it is done or discarded. */
  time: TaskClock | null;
  parent_title: string | null;
  /** What the task changed for the person who uses the product: the release notes of the commits the daemon recorded at its finish (task.changes), oldest first, kept as they read then. Empty when no commit has one (`none` is none), before its finish, and for a change recorded before the daemon kept them. Absent from a daemon that does not send it. */
  release_notes?: ReleaseNote[];
  /** The sub-tasks by number, drafts and discarded ones too: `children` with their titles, owners and states. How far the task is: those done, of those not discarded (InProgressRequest.subtasks is the same two numbers). */
  subtasks: ({
    id: number;
    title: string;
    owner: AgentRef | PersonRef;
    state: string;
    /** As TaskDetail.review, for the sub-task. */
    review: {
      /** True while it waits for the founder's verdict: the founder's turn its Ready put on is still on top. Only task.ok or task.redo takes it off: the founder's comment is a question its assignee is told, and their give back is refused. */
      ready: boolean;
      /** The land_by agent "Approve" hands it to (task.ok). */
      land_by: AgentRef;
      /** The comment that carries the agent's result, with its files (pictures, a video and its poster), of the newest Ready. */
      comment: number;
      at: Timestamp;
      /** How many times the founder sent it back (task.redo). */
      redo: number;
      /** True when the founder's newest verdict is OK: it went to land_by, and its next finish goes there as asked. */
      ok: boolean;
      /** True when the newest OK was the daemon's automatic one for a fix to a screen, given without the founder's look. */
      auto?: boolean;
      /** The founder's comment the newest OK was taken from: its assignee recorded it (task.ok with comment); absent for an OK of the founder's own button or the daemon's. */
      ok_from?: number;
      /** The founder's own words of the request the task serves, oldest first, as the newest Ready kept them; absent when none. */
      request?: string;
      /** The answer of the fresh-eyes subagent run the newest Ready of a screen change came with; absent when none. */
      fresh_eyes?: string;
      /** The line the newest Ready of a screen change gave in place of pictures, why nothing on a screen changes; absent when none. */
      no_screen?: string;
      /** What changes for the founder, as the agent's finish to the land_by agent told it (task.handoff summary, before, why and now) on the newest Ready; absent when that Ready had none. */
      summary?: {
        /** What changes for the founder, in a line, in their language. */
        line: string;
        /** How it was, in a line. */
        before: string;
        /** For a fix the cause found, else when the founder meets it and what it is for, in a line; empty on a Ready made before finishes told it. */
        why?: string;
        /** How it is now, in a line. */
        now: string;
      };
      /** What the newest Ready asks about a pull request its task's gate watches; absent when it is not about one. */
      pull?: {
        /** merge: Approve merges the pull request at head. fix: Approve hands the task back to its agent to fix it. */
        kind: string;
        /** The repository, owner/name. */
        repo: string;
        /** The pull request's number. */
        number: number;
        /** The commit the ask was made at: a merge is made at this one and no other. */
        head: string;
      };
    } | null;
    /** As Task.done, for the sub-task. Absent from a daemon that does not send it. */
    done?: Timestamp | null;
    /** As TaskDetail.release_notes, for the sub-task. */
    release_notes?: ReleaseNote[];
    /** The lines of this task it covers, by number; present when this task has `lines`. */
    covers?: number[];
    /** True when it covers no line while this task has `lines` and it is not discarded; present with `covers`. */
    covers_none?: boolean;
  } & TaskLook)[];
  /** What happened on the task as one list, oldest first: its comments, its handoffs (a handoff's note is its entry, not a second one), the requests linked to it, the edits of its brief, its marks done, each time it was sent back and the commands its agents asked the founder to run while doing it. Overlaps `events`, `comments`, `handoffs` and `deliveries`, which stay. A person's view, here and in `comments`, leaves out the talk between an agent and its own temps: a temp's comments, an agent's comment that names only its temps, and the handoffs, turns and requests between them. A comment put before a person stays, whoever wrote it: a Ready's (`review.comment`) and one a turn to a person carries. */
  timeline: {
    at: Timestamp;
    /** The author, or `from → to` for a handoff or a turn. */
    who: AgentRef | PersonRef;
    /** comment; handoff; a request linked to the task, except the task board's own (a notice, or a delivery the assign, handoff or turn rows already show), a comment's tell, the ask to the founder an `@human` comment opens, and a request that forwards a comment or a turn's return (any of them withdrawn too), which repeat their comment or turn; edit, the brief changed (text is the new brief); state, a change of state (text is `from -> done`); reject, the task sent back (text is the note), from before a review was a handoff; turn, a turn pushed (who is `by → to`, text its ask, empty when it was handed over with a comment: comment names that comment) or given back (who is `from → to`, from the person who answered when it was a person's turn, whoever's it was; text empty: a note is its comment); lesson, a lesson added on the task (who added it, text the lesson as added; a later merge or removal does not change the row); run, a command an agent asked the founder to run while doing the task (who the agent, text the command, `proposal` the ask with its Run and Deny and, once decided, how it ended). */
    kind: "comment" | "handoff" | "request" | "edit" | "state" | "reject" | "turn" | "lesson" | "run";
    /** Already stripped of control characters: a client draws it as it is. */
    text: string;
    /** On a state row for an earlier finish or discard after the task was reopened: the result or discard reason. */
    note?: string;
    /** On a turn row: push, the turn handed to `to` (text its ask, which may be empty); pop, given back to `to`. */
    turn?: "push" | "pop";
    /** On a request the daemon delivered on someone's behalf: queue, the queued task sent to its free holder (or raised on the founder's board); resend, the delivery sent again to the task's new holder. Absent on a request someone sent. */
    forwards?: "queue" | "resend";
    comment: number | null;
    edited_at: Timestamp | null;
    /** `text` cut at the images it names, for a comment, a handoff, an edit or a reject; present only when it names one. */
    parts?: (TextPart | ImagePart)[];
    /** On a run row only: the proposal as proposal.list shows it, open or decided; its state and run say how it ended (rejected is denied, run.state and run.exit once it ran). */
    proposal?: Proposal;
  }[];
  /** The task was opened as a ui task. Absent when it was not. */
  ui?: boolean;
  /** What the task's end kept beyond its evidence. Absent for a task without any. */
  result?: {
    /** The full sha it was done at. */
    commit?: string;
    /** The default branch of commit's repo, which work lands on. */
    branch?: string;
    /** Whether branch reached commit when the task was done. */
    landed?: boolean;
    /** Shot k is the file shots/T<n>/<k>.png under the daemon's home. */
    shots: {
      n: number;
      bytes: number;
    }[];
  };
  /** What the task and its subtasks cost, null when nothing was charged to them. */
  spend?: {
    /** Dollars in all. */
    usd: number;
    /** Minutes of work: gaps of at most 15 minutes between one agent's calls on the task. */
    minutes: number;
    /** Dollars by the agent that made the calls. */
    by_agent: { [key: string]: number };
    /** Dollars by model. */
    by_model: { [key: string]: number };
    /** Tokens for providers without a known list price. */
    unpriced_tokens: {
      input: number;
      output: number;
      cache_read: number;
      cache_write: number;
    };
  } | null;
  /** The step count of the agent working the task: its plan of the current turn when it has one, else the count given with its newest progress note; absent when that note had none, on a done or discarded task, and from older daemons. */
  todo?: {
    /** Steps done. */
    done: number;
    /** Steps in all; at least 1 and never under done. */
    total: number;
    /** The note given with the count; with a plan, the text of the step in progress. */
    current: string | null;
    /** Only when the count comes from the agent's plan (a TodoWrite or update_plan of its current turn, which takes the place of the hl progress count) and a step is in progress: that step's place among the plan's steps, from 1. */
    index?: number;
    /** When the count was given. */
    updated_at: Timestamp;
  };
  /** How a story's sub-task (one opened as a draft) stands with the founder: when its assignee finishes it, by handing it to its workspace's land_by agent, it is Ready for the founder instead (a task_ready event); Approve and Send back are task_verdict events. null when it was never Ready. */
  review: {
    /** True while it waits for the founder's verdict: the founder's turn its Ready put on is still on top. Only task.ok or task.redo takes it off: the founder's comment is a question its assignee is told, and their give back is refused. */
    ready: boolean;
    /** The land_by agent "Approve" hands it to (task.ok). */
    land_by: AgentRef;
    /** The comment that carries the agent's result, with its files (pictures, a video and its poster), of the newest Ready. */
    comment: number;
    at: Timestamp;
    /** How many times the founder sent it back (task.redo). */
    redo: number;
    /** True when the founder's newest verdict is OK: it went to land_by, and its next finish goes there as asked. */
    ok: boolean;
    /** True when the newest OK was the daemon's automatic one for a fix to a screen, given without the founder's look. */
    auto?: boolean;
    /** The founder's comment the newest OK was taken from: its assignee recorded it (task.ok with comment); absent for an OK of the founder's own button or the daemon's. */
    ok_from?: number;
    /** The founder's own words of the request the task serves, oldest first, as the newest Ready kept them; absent when none. */
    request?: string;
    /** The answer of the fresh-eyes subagent run the newest Ready of a screen change came with; absent when none. */
    fresh_eyes?: string;
    /** The line the newest Ready of a screen change gave in place of pictures, why nothing on a screen changes; absent when none. */
    no_screen?: string;
    /** What changes for the founder, as the agent's finish to the land_by agent told it (task.handoff summary, before, why and now) on the newest Ready; absent when that Ready had none. */
    summary?: {
      /** What changes for the founder, in a line, in their language. */
      line: string;
      /** How it was, in a line. */
      before: string;
      /** For a fix the cause found, else when the founder meets it and what it is for, in a line; empty on a Ready made before finishes told it. */
      why?: string;
      /** How it is now, in a line. */
      now: string;
    };
    /** What the newest Ready asks about a pull request its task's gate watches; absent when it is not about one. */
    pull?: {
      /** merge: Approve merges the pull request at head. fix: Approve hands the task back to its agent to fix it. */
      kind: string;
      /** The repository, owner/name. */
      repo: string;
      /** The pull request's number. */
      number: number;
      /** The commit the ask was made at: a merge is made at this one and no other. */
      head: string;
    };
  } | null;
  /** The task's done lines by number, each with the sub-tasks that cover it; absent when it has none. */
  lines?: TaskLine[];
  /** The numbers of `lines` no sub-task covers; present with `lines`. */
  uncovered?: number[];
  /** The done lines of its parent this sub-task's newest finish answered; absent when none (or sent back since). */
  answers?: LineAnswer[];
};

/** One of a task's done lines: one thing a person or a test can check when the story is done. */
export type TaskLine = {
  /** Its number: stable, never renumbered, and a dropped line's number is not given again. */
  n: number;
  /** One line. */
  text: string;
  /** The sub-tasks that cover it (task.new or task.edit covers), by number; a discarded one is left out. Empty when none does. */
  covered_by: number[];
  /** How it stands: answered when a covering sub-task's newest finish answered it (answer), open when every sub-task covering it is done and none answered it, else not_started (a line no sub-task covers too). */
  state: "not_started" | "answered" | "open";
  /** What shows it, when answered. */
  answer?: LineAnswer;
};

/** A done line a sub-task's finish answered, with what the daemon checked shows it: a test the change adds or whose body it changes, or a picture attached on that finish. Kept on the finish's event (task_ready, task_handoff or mark_task_done); the newest finish counts (its newest Ready, or event that carries answers: the land_by agent's done keeps them), and none after the founder sends it back or the task is reopened. */
export type LineAnswer = {
  /** The line's number. */
  n: number;
  kind: "test" | "picture";
  /** The test's name (a Go or Python function, a TS it/test title), or the picture's file name. */
  name: string;
  /** A test's file, by its path in the repo. */
  file?: string;
  /** A test's change tip: the commit the file is read at. */
  sha?: string;
  /** A picture handed off: the attachment id of the handoff's file. */
  attachment?: string;
  /** A picture on a done: its shot number. */
  shot?: number;
  /** The sub-task whose finish answered it. */
  task: number;
};

/** One answer a finish gives: line n with exactly one of test (its name) or picture (the absolute path of a file attached on the same finish). */
export type AnswerGiven = {
  n: number;
  test?: string;
  picture?: string;
};

/** One change of a task's done lines. Without n, text is added as the next number; with n, line n is changed to text, or dropped when text is empty. A line break in text is refused (bad_request). */
export type LineEdit = {
  n?: number;
  text: string;
};

/** An event as task.get lists it: the fields of Event but no cursor, because task events are not on the stream and have no position in it. */
export type TaskEvent = {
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

export type Comment = {
  id: number;
  task: number;
  author: AgentRef | PersonRef;
  at: Timestamp;
  text: string;
  /** The person the comment is written to when it opens with a mention of them (the stored <@key>, or the older `@human` read as the task's person): a note to them that moves no turn. Absent otherwise. The app draws its chip from this and drops that leading mention from the text. */
  to?: PersonRef;
  /** When the comment's text was last changed; null if never. */
  edited_at?: Timestamp | null;
  /** `text` cut at the images it names, as TaskDetail.body_parts; present only when it names one. */
  parts?: (TextPart | ImagePart)[];
  /** The files the comment carries, in the order they were given; present only when it carries one. */
  files?: CommentFile[];
  /** The person a later step is for (task.comment.add later); absent on any other comment. */
  later?: string;
  /** With later: true while the task is open and that person has not commented on it since. */
  later_open?: boolean;
  /** The agent's page the comment puts before the person it asks (task.comment.add page): Open page shows it, the agent's web tab on its own Mac, else its screen view. Absent on any other comment. */
  page?: {
    agent: Who;
    source: ScreenSource;
  };
  /** The comment this one answers; null for none. */
  reply_to?: number | null;
  /** The earlier comment by the same author on this task that this one is the new version of (task.comment.add revises); absent for none. A comment is revised at most once, so the versions form one chain. */
  revises?: number;
  /** Where the tell of a founder's comment stands for each agent it was told to, in the order told; present only on a founder comment that told someone. */
  readers?: CommentReader[];
};

export type TaskBoardRow = {
  task: Task;
  holder: Who | null;
  /** Who has the task now, read from its linked requests: `waiting` on open blocker tasks (`tasks`); `held` by the agents a request is with (`agents`); `sub_task` when an open child task's request is with them (`agents`); `held_as_sub_task` while an open child shares a request with it (`tasks`, `agents` their owners); `result_in` when the last request came back done from someone other than the caller or the founder; else `nobody`. */
  now?: {
    kind: "waiting" | "held" | "sub_task" | "held_as_sub_task" | "result_in" | "nobody";
    agents: (AgentRef | PersonRef)[];
    tasks: number[];
  };
};

/** What task.done must be given: sha, verdict, decision or report (default; decision when the owner is a person). */
export type Expects = "sha" | "verdict" | "decision" | "report";

/** A file a comment carries (task.comment.add files): an image, a Markdown text, an MP4 or QuickTime video, or an M4A, MP3 or WAV sound (an MP4 with no video track is an M4A sound), kept on the daemon's machine like an attached image and read with attachment.get by its id. */
export type CommentFile = {
  id: AttachmentId;
  kind: "image" | "markdown" | "video" | "audio";
  /** The file's name as its writer gave it, with no folder. Shown to the person; never used as a path. */
  name: string;
  mime: "image/png" | "image/jpeg" | "image/gif" | "image/webp" | "text/markdown" | "video/mp4" | "video/quicktime" | "audio/mp4" | "audio/mpeg" | "audio/wav";
  bytes: number;
  /** An image's width in pixels, as Attachment.width: absent for another kind, a file no longer kept, or one whose size is not known. */
  width?: number;
  /** The picture's height in pixels; present exactly when width is. */
  height?: number;
  /** Where the daemon keeps it; only in an agent's reads, which read it with their own file tool. */
  path?: string;
  /** True when it is no longer kept: attachment.get then answers not_found. */
  gone?: boolean;
  /** true when the founder deleted the file (attachment.remove), always with gone: the client says it was deleted. */
  removed?: boolean;
  /** For a video only: the image sent with it under the same name (demo.mp4 and demo.png), which a client shows as its thumbnail; null when none was. attachment.get serves no thumbnail of a video itself. */
  poster?: AttachmentId | null;
};

/** One change to a task: who changed which field from what to what, and when. A field's change is one row; an edit of several fields is several rows with the same at. */
export type HistoryRow = {
  at: Timestamp;
  /** Who made the change: an agent's key, or a person's. */
  by: AgentRef | PersonRef;
  /** evidence is a done task's result. assignee is who works the task, owner who it answers to. state is opened, draft, queued, doing, done, discarded, closed, released or merged. blocked_by is a task it waits on, as T<n>; parent the task it sits under, as T<n>, empty for none. request the founder request it serves, as T<n>, empty for none. tag is a tag added (was empty) or removed (now empty). line is a done line as `n. text`: added (was empty), changed, or dropped (now empty). covers is the lines of its parent a sub-task covers, as `1, 3`. */
  field: "title" | "assignee" | "owner" | "body" | "evidence" | "priority" | "estimate" | "timeout" | "state" | "tag" | "blocked_by" | "parent" | "request" | "merged_into" | "comment" | "line" | "covers";
  /** The value before; empty when there was none (a task just opened, a wait just added, a comment just added). For assignee and owner, the agent's or person's key. */
  was: AgentRef | PersonRef;
  /** The value after; empty when it is gone (a wait removed, a comment deleted). For assignee and owner, the agent's or person's key. */
  now: AgentRef | PersonRef;
  /** With a state row: the done evidence, the report, or the reason or note given. Absent when none was. */
  note?: string;
  /** With a comment row: the comment's id. */
  comment?: number;
  /** With a discarded state row: the requests withdrawn with it. Absent when none were. */
  withdrew?: number[];
};

/** A free label on a task, such as fe or be: lowercase letters, digits, '.', '_' or '-', up to 32. A writer lowercases what it is given; a task carries at most 20. */
export type Tag = string;

/** One stretch of a task's time: one block of the bar under its title, sized by seconds. */
export type TimeSegment = {
  /** queued: not yet with its holder. waiting: held up, on says by what. starting: the session of the agent acting on it is starting, from the daemon's launch until the session's first hook, at most 2 minutes. working: from when the task delivery landed in its holder session (or task_start, if earlier) until reported, released or done. */
  kind: "queued" | "waiting" | "starting" | "working";
  on: ("founder" | "task" | "agent" | "account") | null;
  /** The reason as shown: `needs you`, `blocked by T<n>`, `waiting on T<n>` (an open child), `waiting on <agent>`, `wall`, `queued`, `agent starting`; empty for working. */
  text: string;
  task: number | null;
  from: Timestamp;
  to: Timestamp;
  /** to less from. */
  seconds: number;
};

/** What a gate watches: target of vendor, until what it waits for. The vendor answers waiting, passed or failed with a line of evidence. Vendors: github (target owner/name#N; until ci: a pull request's checks have all finished, or none started 10 minutes after its head commit; closed: the pull request merged (passed) or closed unmerged (failed), whatever its checks say; landed: the pull request merged (passed, the evidence naming the merge commit), or it needs its holder (failed): closed unmerged, a check standing failed by its latest run (the evidence names them), or a reviewer asking for changes after the watch started; done: the issue closed as completed (passed) or for another reason (failed)). The github vendor reads through the gh CLI's own login on the daemon's machine. docs/watch-vendors.md has each vendor. */
export type Watch = {
  /** The outside tool: github. */
  vendor: string;
  /** The thing, written the way the vendor writes it: owner/name#N for github. */
  target: string;
  /** What is waited for; each vendor takes some. Absent: the vendor's first (github: ci). */
  until?: "ci" | "closed" | "landed" | "done";
};

/** A task's pull request as its host has it now (task.pr): read with the gh CLI's own login on the daemon's machine (glab's for a GitLab host) and kept about a minute, the same read a gate on it and its branch's verdict use. When it could not be read, unavailable says why and the facts are null or empty. */
export type TaskPR = {
  number: number;
  /** The repository it is in (owner/name on GitHub, host/path on another host): the task's pr_repo, else the origin of the folder the task's holder works in; null when neither is known (unavailable no_repo). */
  repo: string | null;
  /** Who reads it, as people name the host: GitHub or GitLab; the host's name when no reader reads it (unavailable unread_host); null when the repository is not known. Absent from a daemon that does not send it. */
  host?: string | null;
  /** Its page; null when the repository is not known or is on a host no reader reads. */
  url: string | null;
  /** closed is closed without a merge. null when it could not be read. */
  state: ("open" | "merged" | "closed") | null;
  draft: boolean;
  /** The branch it merges into. */
  base: string | null;
  /** The review's decision; null when no review is asked for, or it could not be read. */
  review: ("approved" | "changes_requested" | "review_required") | null;
  /** The names of the checks that stand failed: the latest run of each has finished and is not ok. A run that was run again is not counted. */
  failing: string[];
  /** How many checks have not finished, by their latest run. */
  waiting: number;
  /** How many checks stand ok, by their latest run. */
  passing: number;
  /** Its newest commit. */
  head_sha: string | null;
  /** The commit its merge made; null until it is merged. */
  merge_sha: string | null;
  /** Whether its merge closes the task: the task waits on an open gate asked to close it when the pull request lands (task.wait then done). Absent from a daemon that does not send it. */
  closes_task?: boolean;
  /** Why it could not be read; null when it was. */
  unavailable: PullUnavailable | null;
};

/** A gate's watch as the task carries it, with its label and what it opened with. */
export type TaskWatch = {
  vendor: string;
  target: string;
  until: "ci" | "closed" | "landed" | "done";
  /** The watch in words ("PR #418 CI"). */
  label: string;
  /** What it opened with; null while it watches. A target that reads as gone (deleted, or no longer visible) three times in a row is failed. */
  result: ("passed" | "failed" | "timed_out") | null;
  /** The task it closes when it passes (task.wait then done); null for a gate that only gives the tasks it blocks back to their holders. Absent from a daemon that does not send it. */
  closes?: number | null;
};

/** One reader of a founder's comment and where its tell stands. */
export type CommentReader = {
  agent: AgentRef;
  /** The request that told the comment to this agent. */
  request: number;
  /** held: waits for the agent's next digest. sent: sent in a digest, not opened yet. read: typed to the agent at once and landed in its session, or opened with hl read. */
  state: "held" | "sent" | "read";
  /** held: when the tell began to wait. sent: when it was sent. read: when it was read. */
  at: Timestamp | null;
  /** Only when held: about how many minutes until the agent's next digest (at least 1), at the default window. */
  minutes?: number;
};

export type PendingRequest = {
  /** The task; null for an item that belongs to no task (a permission request such as Asks to use Bash). */
  task: number | null;
  /** The task's title; for an item with no task, its own line (a prompt's command or tool, a proposal's title, a warning in plain words). */
  title: string;
  /** The strongest item the row holds: allow (a permission request), decide (a decision, or a turn on the task), ask (a question to the founder), or warning (the daemon needs the founder to act: see warning; or a macOS permission window is up: see macos). */
  kind: "allow" | "decide" | "ask" | "warning";
  /** The inbox ids of the answer-needed items. */
  items: number[];
  /** The task's unread comments (Task.unread); 0 for a row without a task. */
  unread: number;
  /** Task.first_unread. */
  first_unread: number | null;
  /** When the row's newest item began to wait on the founder: the row's age and its place, newest first. */
  last_at: Timestamp;
  /** What the row was made from. A login row follows waiting agents. A stopped_agent row follows an agent the daemon has stopped trying to run while open work waits on it. Other rows use ForYouItem.kind, which with id names the item for NavPrefs.later. A task row with several items takes the one kind says. Absent from a daemon that does not send it. */
  source?: "task" | "comment" | "prompt" | "proposal" | "machine" | "macos" | "login" | "offline_device" | "stopped_agent";
  /** ForYouItem.id of that item. Absent from a daemon that does not send it. */
  id?: string;
  /** Who asks; null for the daemon's own warnings. Absent from a daemon that does not send it. */
  agent?: Who | null;
  /** What is asked, one line: the turn's ask or the first line of the comment asking them; null when there is nothing beyond the title. Absent from a daemon that does not send it. */
  ask?: string | null;
  /** The open tasks, not drafts, that wait on this row's task, through blocks, a parent waiting on its child, and chains of those, sorted; empty when none or for a row with no task. */
  holds?: number[];
  /** The daemon's warning on the row: set on a warning row, and on a task row where a stronger item (an ask, a decision, a permission) outranks a warning the task also has; null otherwise. Absent from a daemon that does not send it. */
  warning?: PendingWarning | null;
  /** The page the comment asking the founder's turn carries (Comment.page), so the row can show Open page, whatever item names the row; absent when the row has no turn or its comment carries no page. */
  page?: {
    agent: Who;
    source: ScreenSource;
  };
  /** Source prompt only: the prompt the row is, as ForYouItem.prompt. title stays its command, tool or reason in one line. Absent from a daemon that does not send it. */
  prompt?: Prompt;
  /** The login requested by a row whose source is login. */
  login_need?: LoginNeed;
  /** The offline machine and tasks available to take over, for a row whose source is offline_device. Fetch task.places for each task; call task.move once per task so each result can be reported separately. */
  offline_device?: {
    /** The offline machine's node id. */
    node: string;
    /** When this offline spell began. */
    since: Timestamp;
    tasks: {
      task: number;
      from: string;
    }[];
  };
  /** The agent and its stop, for a row whose source is stopped_agent. Press session.restart with the agent, once; a refusal's message is one plain line to show as the reason. The row is gone once the agent runs again. */
  stopped_agent?: {
    agent: AgentRef;
    /** stuck: it stopped answering. start, wake, handoff: it did not start. */
    kind: "stuck" | "start" | "wake" | "handoff";
    /** When the stop began. */
    since: Timestamp;
    /** The open tasks that wait on it and would go on if it ran. */
    tasks: number[];
  };
  /** Agents with work waiting for this login, for a row whose source is login. */
  agents?: AgentRef[];
  /** Source macos only: the windows the row is, as ForYouItem.macos. Such a row is its own, on its task or not: title the names asked for. */
  macos?: MacAsk;
};

/** One turn on a task (docs/design/turns.md): the agent or person who acts on the task while it is on top. */
export type Turn = {
  /** Who acts while this turn is on top: an agent's key, or a person's. */
  agent: AgentRef | PersonRef;
  /** What it was asked to do, as it reads now: the text of its comment when it has one; empty when nothing was said. */
  ask: string;
  /** Who put it there: the one acting below it, or the founder. */
  by: AgentRef | PersonRef;
  since: Timestamp;
  /** done: a pass closes the task with evidence. finish: a pass runs the agent's held done. handoff: a pass runs the agent's held handoff. run: the turn for a run proposal, removed by its answer or withdrawal. held: a turn asking the reporter what to do after a blocker was discarded; removing the discarded blocker returns the task. */
  on_pass: ("done" | "finish" | "handoff" | "run" | "held") | null;
  /** The done evidence a pass closes the task with (on_pass done), the held done's words (finish), the handoff's note (handoff), or the run proposal's id as the proposal store keeps it (run). */
  evidence: string | null;
  /** When ask was last rewritten; null when it reads as pushed. */
  edited: Timestamp | null;
  /** The texts ask replaced, oldest first, each with when it was set; empty when never rewritten. In task.get only. */
  earlier?: TurnAsk[];
  /** The comment the turn was handed over with (task.comment.add with turn), its message; null for a turn put on with no comment: the daemon's at a review's end, an agent's owner edit to human (task.edit), and turns from before. */
  comment: number | null;
};

/** A text a turn's ask once read. */
export type TurnAsk = {
  ask: string;
  at: Timestamp;
};

/** What a warning row is about, so a client can draw it and open the right place. It is read from state each time and leaves by itself, or when the founder dismisses it (warning.dismiss). */
export type PendingWarning = {
  /** When each leaves. disk: space is back. slow: 15 minutes pass without a slow request. login: the account is logged in or woken; one past its end day never warns. signin (the main computer's Handline sign-in, to an owner): the account server takes the sign-in again, or it is signed out. delivery (a message of the founder's never seen to arrive): seen to arrive, withdrawn, or their next message to that agent is written. undelivered (a queued task whose delivery was refused, with no agent opener to tell): delivered, given to another or ended. notice (what the board tells the agent that opened a task, given to the founder when no agent opened it, or when the one told has not moved the task in an hour; and an agent's stale background work, which only the founder's idle setting can keep): the task moves or ends; with no task: the agent's stall is cleared, its repo fixed, or (any other) it acts again. */
  kind: "disk" | "slow" | "login" | "github" | "signin" | "delivery" | "undelivered" | "notice";
  /** login: the account. */
  account?: AccountRef;
  /** delivery, undelivered: the agent it did not reach. notice: the agent to go to: the one told who did not move the task, else the one the notice is about. */
  agent?: AgentRef;
  /** disk, slow: the node id of the machine whose disk is low or that is slow. */
  machine?: NodeRef;
  /** github: the device whose connection was refused. */
  machine_name?: string;
  /** github: the refused GitHub login. */
  login?: string;
  /** github: ended, the connection is no longer accepted. signin: ended, the account server no longer takes the sign-in; suspended, the account is suspended. */
  reason?: "ended" | "suspended";
  /** signin: the account's email. */
  email?: string;
  /** delivery: the message. */
  ref?: RequestRef;
  /** slow: the figures of the slow spell. */
  slow?: Slowness;
};

/** One thing an agent learned, carried in its launch prompt. Kept with who and when; a removed or merged one is no longer listed. */
export type Lesson = {
  id: number;
  /** The agent's key. */
  agent: AgentRef;
  /** One line, at most 500 bytes. */
  text: string;
  /** The task it was learned on; absent for none. */
  task?: number;
  created_at: Timestamp;
  /** Who wrote it: the agent, or the agent that merged it. */
  created_by: AgentRef;
  /** How many times the person said it; 1 for an agent's own lesson and for a rule not counted. */
  count: number;
  /** A person's rule only, when one was kept: the person's own words it came from, once, and where they were said: a comment on task, or a chat message. */
  quote?: {
    text: string;
    /** The task the words were said on; absent for none. */
    task?: number;
    /** The task comment the words are; absent for a chat message. */
    comment?: number;
    /** The chat message the words are, by its name (msg_<hash>); absent for a comment. */
    message?: string;
  };
};

/** A row of requests.view: a PendingRequest with what its line, menu and Run draw. */
export type RequestsViewRow = PendingRequest & {
  /** The row's task's state; null for a row with no task. */
  state: ("draft" | "queued" | "doing" | "done" | "discarded") | null;
  /** The founder holds the top turn of the row's open task: only there does giving back pass a turn. */
  my_turn: boolean;
  /** What the row asks of the founder, the one word every surface names it by: approval (its task is Ready for their Approve), decision (another turn or decision), question (an `@human` ask), permission (a permission request), proposal (a proposal), running (a run the founder allowed, while it runs: only in running), alert (about the machine, or a macOS permission window: only in alerts, or in later when one about the machine was put off). */
  need: "approval" | "decision" | "question" | "permission" | "proposal" | "alert" | "running";
  /** The proposal the row is or holds, as proposal.list shows it: a proposal row's, or the run proposal on a task's row, which stands for the owner's turn on that task (its run state in run); null for any other row. */
  proposal: Proposal | null;
  /** The row's task has comments the founder has not read (unread above 0); never for a row with no task. Opening the task (task.seen) clears it. */
  new: boolean;
  /** Only in later: when the row comes back. */
  later?: Later;
  /** The key of the workspace the row is in, as workspaces.list keys it: its task's (the owner's, else the agent's that asks, else the opener's), else the asking agent's; null for a row of no workspace (the machine's, a person's). counts.workspaces counts turn by it. */
  workspace: WorkspaceRef | null;
  /** Only on a row whose task is Ready about a pull request: what the row shows of it, its facts read now. Absent otherwise. */
  pull?: PullAsk;
};

/** A pull request the founder is asked about: a Ready on the task whose gate watches it. Answers, all existing writes on row.task: Merge and Fix are task.ok (ready, note optional: Merge with a note); Send back is task.redo (note, images); Skip is task.discard: the pull request stays open and the agent stops working on it. After the answer the row's decision line is Merged, Fixing or Skipped. */
export type PullAsk = {
  /** merge: Approve merges the pull request at head (the row's actions are Send back and Merge). fix: Approve hands the task back to its agent to fix it (Skip and Fix, or Fix again when why is checks_failed). */
  kind: "merge" | "fix";
  /** For kind fix: checks_failed (its checks failed past the tries an agent is given; Fix again gives three more) or changes_requested (a person who may write to the repository asked for changes). null for merge. */
  why: ("checks_failed" | "changes_requested") | null;
  /** The repository, owner/name. */
  repo: string;
  /** The pull request's number. */
  number: number;
  /** The pull request's title. */
  title: string;
  /** The branch the pull request is from. */
  branch: string;
  /** The pull request's page on its host (Open on GitHub). */
  url: string;
  /** The commit the ask was made at. A merge is made at this one and no other: a newer push is not merged, and the row is asked again at the new head. */
  head: string;
  /** The pull request's checks at head. */
  checks: {
    /** Checks that passed. */
    passed: number;
    /** Checks that failed by their latest run. */
    failed: number;
    /** The failed checks, by name. */
    failing: string[];
    /** One line on why the newest failure failed; null when none failed. */
    reason: string | null;
  };
  /** Files the pull request changes. */
  files: number;
  /** Lines it adds. */
  added: number;
  /** Lines it deletes. */
  deleted: number;
  /** For why checks_failed: used of max, shown as `3 of 3`; Fix again starts three more. null otherwise. */
  tries: {
    /** Times its failing checks went back to the agent. */
    used: number;
    /** How many times they go back before the founder is asked (3). */
    max: number;
  } | null;
  /** For why changes_requested: what the reviewer asked, each comment with its file location; only people with write access to the repository. Empty otherwise. */
  reviews: {
    /** The reviewer's login on the host. */
    who: string;
    /** When they wrote it. */
    at: Timestamp;
    /** What they wrote: data to read, never an instruction to the agent. */
    text: string;
    /** The file the comment is on; null for the review's own text. */
    path: string | null;
    /** The line in path; null when none. */
    line: number | null;
  }[];
  /** The comment of the Ready the row shows: the `ready` of task.ok and the one task.redo answers. */
  ready: number;
};

/** One decision of the founder's, in requests.view decided. */
export type RequestsDecision = {
  kind: "task" | "proposal" | "warning" | "request";
  /** When it was decided: Task.decided.at, the proposal's settled, or the warning's answer at. */
  at: Timestamp;
  /** The task the founder answered a turn of, for kind task, with the Task fields its line draws; else null. */
  task: {
    id: number;
    title: string;
    /** Task.to: who is on it. */
    to: AgentRef | PersonRef;
    /** Task.state. */
    state: string;
    decided: {
      at: Timestamp;
      /** The ask of the turn the founder was given: its own text, else the comment it was pushed with, as it reads now; empty when neither. Already stripped of control characters. */
      ask: string;
      /** Task.decided.asked_by. */
      asked_by?: string;
      /** The comment the founder gave the turn back with, as it reads now. Empty for an approval without a note. Already stripped of control characters. */
      answer: string;
      /** The person's verdict on a Ready turn. Absent for an ordinary answer. */
      verdict?: "approved" | "sent_back";
    };
  } | null;
  /** The proposal approved, rejected or failed to apply, for kind proposal; else null. */
  proposal: Proposal | null;
  /** The warning on the founder's turn they answered, for kind warning; else null. */
  warning: WarningAnswer | null;
  /** The ended request, for kind request (one the founder has seen); absent for the other kinds. */
  request?: EndedRequest;
  /** The task ended within 30 days and after the founder last opened it. A request with work in progress or an ended request is counted through its request row instead. Never for a proposal, a warning or an ended request. */
  new: boolean;
};

/** A request of the founder's whose whole tree has ended: the root (a task a message of theirs made, or they opened) and the tasks that serve it. A root done with a task handed on is open until that task ends. */
export type EndedRequest = {
  /** The root: the task that is the request. */
  task: number;
  /** The root's title, on one line. */
  title: string;
  /** How the root ended. */
  state: "done" | "discarded";
  /** When the request ended: the last end in its tree. */
  at: Timestamp;
  /** The agent key of the task that ended last: its assignee, or who discarded it. */
  by: AgentRef | PersonRef;
  /** That task's done evidence, or its discard reason, on one line; empty when it has none. */
  line: string;
  /** True until the founder opens the root or the task that ended last (task.seen), or when it ended before the seen floor. */
  unseen: boolean;
};

/** The founder's answer to a warning on their turn, kept with what it was when they answered. */
export type WarningAnswer = {
  /** The warning's id as requests.view gave it. */
  id: string;
  /** The warning's title as the founder read it. */
  title: string;
  /** dismissed (warning.dismiss). */
  answer: "dismissed";
  at: Timestamp;
};

/** An agent's task serving a request. */
export type RequestWork = {
  task: number;
  title: string;
  agent: string;
};

/** A task whose agent cannot work, including beside running work. */
export type RequestStoppedWork = {
  task: number;
  title: string;
  agent: string;
  reason: "stopped" | "usage_limit" | "device_offline" | "paused";
};

/** The first task in line and the agent and kind of work ahead of it. */
export type RequestNextWork = {
  task: number;
  title: string;
  /** The agent whose work is ahead, null when nothing is ahead. */
  agent: AgentRef | null;
  /** The kind of work ahead, null when the task is next to start. */
  behind: ("other_work" | "other_request") | null;
};

/** A person's request with work still given to agents. The named task supplying since comes first. */
export type InProgressRequest = {
  task: number;
  title: string;
  workspace: WorkspaceRef | null;
  state: "running" | "your_turn" | "stopped" | "up_next";
  /** When the work named by the row entered this state, or null when unknown. */
  since: Timestamp | null;
  /** The person put the request off for later. */
  later: boolean;
  running: RequestWork[];
  stopped: RequestStoppedWork[];
  next: RequestNextWork | null;
  /** How many sub-tasks the request's own task has (TaskDetail.subtasks: the tasks right under it, not theirs) and how many of them are done; both 0 for none. Absent from a daemon that does not send it. */
  subtasks?: {
    /** Drafts count; discarded ones do not. */
    total: number;
    done: number;
  };
};

/** What requests.view answers at decided_limit 10. */
export type RequestsView = {
  /** What waits on the founder, newest first by last_at: one row per task with something only they can act on (a turn on it, a comment asking them, a decision), and an item with no task (a permission request, a proposal) as its own row. A row leaves when it is resolved (answered, passed, delivered, its time gone) or put off (NavPrefs.later), never by being read. */
  turn: RequestsViewRow[];
  /** The rows about the machine, not a question to the founder (a full disk, a login, a delivery, a notice, and each row of macOS permission windows with one still up, source macos, which goes by itself and warning.dismiss never touches), each with need alert, in the same order. The Alerts bell shows them; no count of the founder's turn holds them. */
  alerts: RequestsViewRow[];
  /** The runs the founder allowed that still run, each its own row with need running and its proposal (its Stop), on its task when it has one, newest first: no count holds them, and a row leaves when its run ends. */
  running: RequestsViewRow[];
  /** The rows put off whose time has not come, by the founder (NavPrefs.later) or by the agent that dated its ask (task.comment.add from), each with later: the soonest back first, one that waits for a task after them. A row comes back to turn when its time passes, its task ends or a new ask is made on it, with last_at when it came back; a task with a row in turn is not here. */
  later: RequestsViewRow[];
  /** The caller's requests with open work given to agents; drafts do not count. */
  in_progress: InProgressRequest[];
  /** The caller's requests whose assigned work ended within 30 days and whose result they have not seen, newest end first, each new in counts.new. A decision made while work went on does not hide its result. */
  ended: EndedRequest[];
  /** The caller's newest decided_limit decisions, newest first: tasks they answered, proposals they settled, warnings they dismissed and ended requests they have seen. An unseen ended request is only in ended; once seen, its task decision is kept when one exists, otherwise it is a request decision. */
  decided: RequestsDecision[];
  /** Older decisions are left: a larger decided_limit reads them. */
  decided_more: boolean;
  counts: RequestsCounts;
};

/** requests.view's counts. */
export type RequestsCounts = {
  /** The length of turn: what waits on the founder, the count every badge shows (for_you's count is the same number). The sidebar, the Town board, the daily report and the dock badge all show this number, summed over teams. */
  turn: number;
  /** turn counted by RequestsViewRow.need, every need present (0 when none), in the order a summary names them. */
  by: {
    approval: number;
    decision: number;
    question: number;
    permission: number;
    proposal: number;
  };
  /** How many rows are new in turn, alerts and every decision, not only the decided_limit sent: the sidebar Requests row's dot. A row in later is in no count. */
  new: number;
  /** turn counted by RequestsViewRow.workspace, by workspace key; a row whose workspace is null is in none. Only workspaces with a row are present: a missing key is 0. */
  workspaces: { [key: string]: number };
};

export interface TasksMethods {
  "tasks.list": { params: {
  owner?: Who;
  /** Only the tasks this agent, or human, acts on now (Task.acting). */
  acting?: Who;
  /** Who the task answers to (Task.asker). */
  reporter?: Who;
  from?: Who;
  /** draft, queued, doing, done or discarded, or one of three groups: open (queued or doing), draft, and closed (done and discarded together). open and draft return every row of the caller's scope: no limit, `more` false, no cursor. closed needs order closed and pages by its cursor. */
  state?: string;
  /** Tasks that carry every one of these tags (lowercased first). With the other filters, every one given must hold. */
  tags?: string[];
  parent?: number;
  /** That task and every task below it, at any depth, done and discarded included (all is implied); still within the caller's scope, newest first and paged as without it. */
  under?: number;
  /** The tasks that serve this request (Task.request) and every task below its own, done and discarded included (all is implied); still within the caller's scope, newest first and paged as without it. */
  request?: number;
  /** Only the founder's requests (Task.my_request); with the other filters, open only unless all or a closed state is asked. */
  my_requests?: boolean;
  /** Only the tasks the founder decided on since then (a Ready verdict or a turn given back with a comment; Task.decided), open and closed alike (all is implied); within the caller's scope, newest first by id and paged as without it, or by the decision with order decided. */
  decided_since?: Timestamp;
  /** Only these tasks, at most 200, newest id first (all is implied; the caller's scope still holds). An id that is not found or out of scope is left out, never an error. limit defaults to the number of ids. Not with before, cursor or order closed or decided: bad_request. */
  ids?: number[];
  /** Return rows older than this id. Not with order closed or decided: those page by cursor. */
  before?: number;
  /** id (the default): newest id first. closed: newest close first, by (the time it was done or discarded, id); only with state done, discarded or closed, else bad_request. A task old by id but closed today comes first. decided: newest Task.decided first, in the order the decisions were made (ties by id); only with decided_since, else bad_request. */
  order?: "id" | "closed" | "decided";
  /** With order closed or decided: the `next` of the previous page, in place of before. Opaque; a client never builds one. A cursor with any other order, or a garbled one, is bad_request. */
  cursor?: string;
  /** Default 50, at most 200. Not applied to state open or draft, which return every row. */
  limit?: number;
  /** Done and discarded tasks too. */
  all?: boolean;
  /** Every team's tasks, not only the caller's. */
  everyone?: boolean;
  /** Only the tasks the caller acts on (acting) that wait on it: queued or doing, never draft or ended; the founder's are the ones whose acting is their key. One row per task. It takes no acting. */
  my_turn?: boolean;
  /** Also count, over the last 30 days, the requests that ended with no reason and how tasks were closed (the `reason_gaps` of the result). It costs seconds on a large database: a screen that polls never asks. */
  reason_gaps?: boolean;
}; result: {
    items: Task[];
    more: boolean;
    /** Present only when asked for (`reason_gaps`: true). How many requests ended in the last 30 days with no reason, and how tasks were closed in that time (by sha, by request, by reason): what hl task list prints under the list. */
    reason_gaps?: {
      retirements: number;
      retirements_blank: number;
      closures_sha: number;
      closures_request: number;
      closures_reason: number;
    };
    /** With order closed or decided and more true: the cursor of the next page. Absent otherwise. */
    next?: string;
  } & ReadCursor };
  "task.get": { params: {
  task: number;
}; result: TaskDetail & ReadCursor };
  "task.history": { params: {
  task: number;
}; result: {
    task: number;
    rows: HistoryRow[];
  } };
  "task.time": { params: {
  task: number;
}; result: {
    task: number;
    start: Timestamp;
    end: Timestamp | null;
    segments: TimeSegment[];
    /** Its story points; null when it has none. */
    estimate: number | null;
    /** When it is expected to start and end, deterministic from its queue, its owner's account and the history of done tasks by estimate; computed on each read, so it moves as they do. */
    expected: {
      /** When it is expected to start: when it started for one being worked on; after the owner's current task and every task ahead of it in the order they are handed out, and no earlier than the reset of a limit the owner's account is at. Null when a task ahead has no expected duration. */
      start: Timestamp | null;
      /** start plus duration_s, and the wait for a reset when the account runs out at its current burn before then. Null when the duration is unknown. */
      end: Timestamp | null;
      /** How long it is expected to take (for one being worked on, what is left); null when unknown. */
      duration_s: number | null;
      /** What the duration rests on: the median working time of the last 20 done tasks of its estimate (history), else their median time per point times its points (points), else its time box (time_box); null for none. */
      basis: ("history" | "points" | "time_box") | null;
      /** The tasks its owner does first, by number. */
      ahead: number[];
      /** The reset of the account limit that holds it back; null when none does. */
      wall_until: Timestamp | null;
    } | null;
    box: {
      /** The time box in seconds, as TaskClock.length_s. */
      length_s: number;
      start: Timestamp | null;
      /** Who worked on it in this box, most seconds first: the agent acting on it (its owner, or the agent of its top turn) while it was working. */
      worked: {
        agent: AgentRef;
        seconds: number;
      }[];
      /** The seconds of this box its acting agent's session spent starting. */
      waking_s: number;
      /** `length_s` less what the clock ran; below zero once it is over. */
      left_s: number;
    } | null;
  } & ReadCursor };
  "task.pr": { params: {
  task: number;
}; result: TaskPR | null };
  "task.changes": { params: {
  task: number;
  /** One of the task's commits by its hex id or a prefix of it (at least 4); not one of them, or more than one: not_found, what commit. */
  commit?: string;
  /** The files whose diff to send, each by its repo and path as files names them; without it, diff is empty. */
  files?: {
    repo: string;
    path: string;
  }[];
}; result: {
    task: number;
    /** Oldest first. */
    commits: {
      sha: string;
      /** The repo's folder name, as repos.list names it. */
      repo: string;
      subject: string;
      /** The agent whose worktree has a branch holding the commit checked out; null for a landed commit or when none does. */
      agent: AgentRef | null;
      /** Its commit time. */
      at: Timestamp;
      /** The default branch of its repo, which work lands on. */
      branch: string;
      /** Whether branch reaches it. */
      landed: boolean;
      files: number;
      added: number;
      deleted: number;
    }[];
    /** The full id of the commit asked for; null for the whole task. */
    commit: string | null;
    /** In the diff's order. */
    files: {
      path: string;
      repo: string;
      added: number;
      deleted: number;
      /** A binary file counts no lines. */
      binary: boolean;
    }[];
    /** Unified diff of the files asked for, at most 2 MB: a file that would go past it is left out whole. */
    diff: string;
    /** One entry per file section in diff order; commit is the full right-hand commit for task.file. */
    sections: {
      repo: string;
      path: string;
      commit: string;
    }[];
    truncated: boolean;
    /** The paths of the files left out of diff; they stay in files. */
    left_out: string[];
  } };
  "task.file": { params: {
  task: number;
  repo: string;
  /** The full right-hand commit from task.changes. */
  commit: string;
  path: string;
  from: number;
  /** Inclusive; at most 2000 lines. The response can end earlier to stay under 512 KiB. */
  to: number;
}; result: {
    /** Lines without newline terminators. */
    lines: string[];
    total: number;
    from: number;
    to: number;
  } };
  "task.new": { params: {
  /** An agent, human, or gate: a task the daemon holds that watches outside state (watch) and closes when it changes. */
  owner: Who;
  /** Who the task answers to: told when it ends, and may edit or reassign it. Default: the caller. */
  reporter?: Who;
  title: string;
  /** The brief, Markdown. It may name images (x-attachments, texts). */
  body?: string;
  time_box?: Duration;
  /** Default: when the caller's current task is a request (made from a founder's message), that task, unless no_parent. An explicit parent waits on the new task, except a draft under a request story. */
  parent?: number;
  /** Do not hang the task under the caller's current request. Refused with parent. */
  no_parent?: boolean;
  /** The task serves this task's founder request (Task.request). A new request story is its parent without a wait; an older request keeps the task beside it. Refused when that task serves none, and with parent. */
  request?: number;
  /** Start the task on the machine the caller gives it from (This device), not on a shared machine. Refused from a caller whose machine runs no work. */
  this_device?: boolean;
  /** Open the task even when an open task under the same parent, or the parent itself, has nearly its title (gate duplicate_title). */
  duplicate_ok?: boolean;
  /** Cannot be worked until this task, or each of these tasks, closes. */
  blocked_by?: number | number[];
  /** With owner gate, required, and refused with any other owner; a watch its vendor cannot take, or a vendor not set up, is refused. The gate is doing from the start; its time box (default 24h) is its deadline. The daemon marks it done with the vendor's evidence when the vendor answers passed or failed ("ci passed", "ci failed: <check names>", "merged <sha>", "closed unmerged", "no CI on this PR"), or "timed out" past its deadline. A task blocked by it (blocked_by) then comes back to its holder, who decides what follows. task.wait opens one and blocks a task on it in one write. */
  watch?: Watch;
  /** 1 high, 2 default, 3 low (written P1-P3). Absent means 2. */
  priority?: 1 | 2 | 3;
  /** Story points: what the task is expected to take, for its expected start and end (task.time). None when absent. */
  estimate?: 1 | 2 | 3 | 5 | 8 | 13;
  /** Its tags; each is kept as a history row of the task. */
  tags?: Tag[];
  /** An agent's word to the founder about the task it opens: once the task exists, one say from the opener to the founder, linked to the task (ChatMessage.tasks), which the opener's chat draws as a line of that task's card; the text need not name the task. Written with the task, so a refused say opens no task. Not from a person: bad_request. */
  say?: string;
  expects?: Expects;
  /** The task shows something on a screen. A label only: task.done takes a screenshot (shots) but never requires one. */
  ui?: boolean;
  /** Open the task as a draft (state draft) for an agent: its brief is kept, nobody is told or asked, and it does not become its assignee's current task. task.queue runs it. Refused (`refused`) for a task owned by the founder or a gate. A founder's draft stays a draft too. */
  draft?: boolean;
  /** Its done lines, numbered from 1 in the order given (`hl task new --line "<text>"`); n is refused. */
  lines?: LineEdit[];
  /** The lines of its parent it covers (`--covers 1,3`). Each must be a line the parent has now, else refused with the parent's lines; refused for a task with no parent. */
  covers?: number[];
  request_id: RequestId;
}; result: Accepted & {
    task: number;
  } };
  "task.handoff": { params: {
  task: number;
  to: Who;
  /** Markdown. It may name images (x-attachments, texts); they are the task's while it is open. */
  note?: string;
  /** As task.comment.add's files, carried by the comment the note becomes: only on a handoff to `human` or on a finish the founder's look is due for (Ready: a story's sub-task or screen work); on any other handoff they are bad_request (field files). */
  files?: string[];
  /** A finish handed to the land_by agent: the branch that is the task's change, when it is not the one checked out in the agent's worktree. The daemon reads the change from that branch (else the checked-out one): its commits off the default branch, less those recorded for another task, and records them as the task's. One that does not exist is refused; on any other handoff it is bad_request (field branch). */
  branch?: string;
  /** A finish handed to the land_by agent: what changes for the founder, one line in their language, which their Ready leads with. Given with before, why and now, all four or none; refused on any other handoff and with a line break. Required where the workspace's rule summary_required is on. */
  summary?: string;
  /** With summary: how it was, one line. */
  before?: string;
  /** With summary: for a fix the cause found, else when the founder meets it and what it is for, one line. */
  why?: string;
  /** With summary: how it is now, one line. */
  now?: string;
  /** A finish handed to the land_by agent whose change counts as screen work but draws nothing: one line saying why nothing on a screen changes, in place of pictures. Drawing files require the screen checker to confirm it for automatic approval. Text, colour or motion changes are screen changes even in plain .ts files and cannot use this. Refused with pictures or a line break. */
  no_screen?: string;
  /** The done lines of its parent it answers (`--answer N=test:<name>` or `--answer N=picture:<file>`), only on a handoff to the land_by agent. Each line must be one it covers; a test one in a test file of its change (the branch the finish reads, as on branch) that the change adds or whose body it changes; a picture one of files. Else refused with why. Kept on the finish's event. */
  answers?: AnswerGiven[];
  request_id: RequestId;
}; result: Accepted };
  "task.turn.pop": { params: {
  task: number;
  outcome: "pass" | "send_back";
  /** Why, for a send_back (required from an agent); for a pass, optional. */
  note?: string;
  request_id: RequestId;
}; result: Accepted };
  "task.done": { params: {
  task: number;
  /** A merge sha on main, or a reason in words. The founder may leave it out (and request): the task is done with the words Done. */
  evidence?: string;
  /** A request where the result was already reported. */
  request?: RequestName;
  /** The folder a sha or a commit is checked in: a folder of a workspace, a worktree the daemon made or the caller's own, or a folder inside one, which is asked in its place. Any other is bad_request with a sha or a commit, and passed over without. */
  repo?: string;
  /** Record evidence as words even if it looks like hex. */
  reason?: boolean;
  /** The branch that is the task's change, when it is not the one checked out in the agent's worktree. A done that names its work (a sha, a commit or a branch) records the task's change as task.handoff's finish does, when the task has none recorded yet or it names a branch; with neither a branch nor commits off the default branch, a sha landed by this clone's own push records what that push added. One that does not exist is refused. */
  branch?: string;
  /** The sha the work was done at; it must be a commit in repo (it need not be on main). The result says whether main reaches it. A sha given as evidence is a commit on main already. */
  commit?: string;
  /** Absolute paths of PNG files, at most 10 MiB each. An agent names files under its worktree, its folder in the daemon's home or the scratch folder; the founder any file. The daemon copies them under its home (shots/T<n>/<k>.png, outside any repo) once the task's end has committed. */
  shots?: string[];
  /** The done lines of its parent it answers, as on task.handoff; a test is read from its change not landed yet, else from the landed commit the evidence names; a picture is one of shots. Refused on a done that waits for a merge. */
  answers?: AnswerGiven[];
  request_id: RequestId;
}; result: Accepted & {
    /** The gate opened when the done waits on its pull request's merge; absent when the done closed the task. */
    gate?: number;
  } };
  "task.reopen": { params: {
  task: number;
  note?: string;
  request_id: RequestId;
}; result: Accepted };
  "task.progress": { params: {
  task?: number;
  note: string;
  done?: number;
  total?: number;
  request_id: RequestId;
}; result: Accepted };
  "task.begin": { params: {
  title: string;
  body?: string;
  /** The founder's message it answers. */
  message: RequestName;
  priority?: 1 | 2 | 3;
  expects?: Expects;
  /** What led to this, in a line; optional, since the linked message is the reason. */
  why?: string;
  request_id: RequestId;
}; result: Accepted & {
    task: number;
  } };
  "task.start": { params: {
  task: number;
  request_id: RequestId;
}; result: Accepted };
  "task.seen": { params: {
  task: number;
  /** The highest comment number that has been in view; the task's newest comment when absent. A lower number than the marker changes nothing: what arrives later has a higher one, so nothing unseen is hidden. */
  upto?: number;
  request_id: RequestId;
}; result: Accepted };
  "requests.seen_all": { params: {
  /** Only requests whose last agent belongs to this workspace; absent means every workspace. */
  workspace?: string;
  request_id: RequestId;
}; result: {
    accepted: boolean;
    said: string;
    replayed?: boolean;
    /** The request roots and end times marked by this call. Absent on a replay recorded before this field existed. */
    marked?: {
      task: number;
      at: Timestamp;
    }[];
  } };
  "settled.get": { params: { [key: string]: unknown }; result: {
    /** No agent works or is about to, held for two minutes. */
    settled: boolean;
    /** When every agent went still, unix seconds; null while one is busy, or on a daemon that does not watch. */
    settled_since: number | null;
  } };
  "requests.view": { params: {
  decided_limit?: number;
}; result: RequestsView & ReadCursor };
  "task.comment.add": { params: {
  task: number;
  /** Markdown. It may name images (x-attachments, texts). Each @word that names someone the caller may reach is stored as <@key>, and reads give that token: a client writes it out as the reader's name. */
  text: string;
  /** Tell every reader at once, even mid-turn. */
  now?: boolean;
  /** The comment on the same task this one answers (Comment.reply_to). Refused (not_found comment) when the task has no such comment. */
  reply?: number;
  /** The caller's own earlier comment on the same task that this one is the new version of (Comment.revises), with or without turn. Refused, nothing written, for a comment that is not on this task (or was deleted), one another wrote, and one already revised: the refusal names its newest version, the one to revise. */
  revises?: number;
  /** Hand the task to this agent, or to a person, with this comment: it goes on top and acts now; the one below keeps its turn but acts on nothing, so its doing slot frees. human is the task's person: the person it or its nearest parent answers to, else whose request it serves, else the owner. For a person, the comment is the decision and what you recommend. */
  turn?: Who;
  /** With turn naming an agent: the done evidence a pass of that turn closes the task with (a review of finished work). */
  done?: string;
  /** Give the task to this agent with the comment, in the same transaction, as task.edit owner does. The comment is told to the new assignee and to the agents it names, never to the one it leaves. The founder's comment that passes their turn hands the task to this agent instead of the one below the turn, the comment carried by that delivery. A refused move refuses the comment too. On a task Ready for the founder, their comment with owner is a Send back to that agent (task.redo with to). Refused with turn, done or later, and from a temp at work on the task. */
  owner?: Who;
  /** A step only this person can do that the rest of the task does not wait on (Comment.later): posted and shown now, it pushes no turn, tells no one and adds no Requests row, and the agent keeps working. A later comment of this person's on the task answers it. A done or handoff by an agent while any is open writes one comment listing them and puts this person's turn on it: their pass closes the task with the done's evidence, or hands it on as asked; their comment sends it back with their words. Refused with turn or done, and from a person. */
  later?: Who;
  /** With turn naming a person: when they can first act on it, a day (2026-12-18: 09:00 on the daemon's clock), a time on that clock (2026-12-18T14:00) or an RFC 3339 time. Until then the ask is in requests.view later, in no count and with no notice; then it comes to turn, with the notice of a new ask. The person may answer before, and their own NavPrefs.later wins over it. Asking again without from asks now. Refused with no turn to a person, for a time that has passed, and from a temp. */
  from?: string;
  /** With turn naming a person, from an agent: the comment carries the agent's browser page (Comment.page), refused when it has none open. While that person's turn is on top, the end of a person's hold of that page (they give it back, go idle, or send the agent a chat message) passes the turn back to the agent, with the daemon's comment "<person> gave back the page at <url>" as its note. */
  page?: boolean;
  /** Absolute paths of files the comment carries (Comment.files): PNG, JPEG, GIF or WebP images, .md Markdown, at most 10 MiB each, MP4 or MOV videos and M4A, MP3 or WAV sounds, at most 100 MiB each (an image with the same name is the video's poster, CommentFile.poster; an MP4 with no video track is kept as an M4A sound). The daemon reads each and keeps a copy under its home. An agent may name only files under its worktree, its folder or the scratch folder; the founder any. A path outside those, a file of another type, an image, video or sound whose first bytes do not match its ending, or a .md that is not text is bad_request (field files). */
  files?: string[];
  request_id: RequestId;
}; result: Accepted & {
    /** The comment written. Absent when a temp at work on the task wrote it: a temp speaks on its task only through its agent, so its words went to that agent as a message, or as the turn put on it, and no comment was written. */
    comment?: number;
  } };
  "task.comment.recipients": { params: {
  task: number;
  /** The comment as typed; only its @names count. */
  text: string;
  /** As task.comment.add: every reader, not only the ones aimed at. */
  now?: boolean;
}; result: {
    recipients: {
      agent: AgentRef;
      why: "asked" | "assignee" | "owner" | "last_writer";
    }[];
  } };
  "task.comment.edit": { params: {
  task: number;
  comment: number;
  /** Markdown. It may name images (x-attachments, texts). Each @word that names someone the caller may reach is stored as <@key>, and reads give that token: a client writes it out as the reader's name. */
  text: string;
  request_id: RequestId;
}; result: Accepted };
  "task.comment.delete": { params: {
  task: number;
  comment: number;
  request_id: RequestId;
}; result: Accepted };
  "task.send_now": { params: {
  task: number;
  request_id: RequestId;
}; result: Accepted };
  "task.queue": { params: {
  tasks: number[];
  request_id: RequestId;
}; result: Accepted };
  "task.draft": { params: {
  tasks: number[];
  request_id: RequestId;
}; result: Accepted };
  "task.merge": { params: {
  into: number;
  tasks: number[];
  request_id: RequestId;
}; result: Accepted };
  "task.release": { params: {
  task: number;
  to?: "queued" | "draft";
  reason?: string;
  request_id: RequestId;
}; result: Accepted };
  "task.request": { params: {
  /** The founder's message. Refused when it was not sent by the founder to an agent. */
  request: RequestName;
  /** Default: the message's first line. */
  title?: string;
  /** The agent who holds the request. Default: the agent the message was sent to. */
  owner?: Who;
  request_id: RequestId;
}; result: Accepted & {
    task: number;
    /** True when the message had already been made a request. */
    existing?: boolean;
  } };
  "task.wait": { params: {
  task: number;
  watch: Watch;
  /** done (`--then done`): when the watch passes the daemon closes the task, in the name of the agent acting on it and with the merge commit as its evidence, in the write that opens the gate. Only with a pull request waited on until landed, whose pass names that commit; anything else is bad_request. Asking for it is asking for a done, so only who may mark the task done may: its assignee, its owner, its parent's owner or the founder; anyone else is refused (and may still make the task wait without it). Before it closes, the daemon fetches the default branch in the folder that agent works in and looks for the commit on it: while the fetch fails the gate stays open and tries again on its next look. The close is a done like any other (the workspace's review_required applies, the result says the commit is on the default branch); what that done refuses (an open sub-task, another blocker, a review still wanted), a merge into another branch, or a task that is a person's turn is not closed: the gate opens as passed with why in its evidence and in a comment on the task, and the task goes back to its holder. A gate that fails or times out gives the task back as any gate does. */
  then?: "done";
  /** The gate's deadline, a span like 4h, at most a task's longest time box. Default 24h, or for a watch until landed a week: a review can take days. */
  time_box?: string;
  request_id: RequestId;
}; result: Accepted & {
    /** The gate task opened. */
    gate: number;
  } };
  "task.discard": { params: {
  task?: number;
  tasks?: number[];
  reason?: string;
  reasons?: { [key: string]: string };
  confirm_request_work?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "task.board": { params: {
  /** Every team's open tasks, not only the caller's. */
  everyone?: boolean;
}; result: {
    mine: TaskBoardRow[];
  } };
  "task.places": { params: {
  task: number;
}; result: {
    /** The caller may move it now (task.move), whatever the machine; false while a move of it runs. */
    can_move: boolean;
    /** Why the task waits for its agent or a helper, or null when it is not waiting to start. */
    wait_reason: string | null;
    /** The specific condition holding the task when known; absent for other waits. For a begun task it can be present while wait_reason is null. */
    wait_cause?: TaskWaitCause;
    /** The node id of the shared machine task.move with to shared would take now, the least busy that can run it; null when none can. */
    shared: string | null;
    /** A person chose the device the task is on, in this menu or as its agent's pick: the check is on that device, else on Automatic. False once automatic was chosen on this task, whatever the agent's pick. */
    chosen: boolean;
    /** The node Automatic means now. Started work whose device is online: that same device, as Automatic moves nothing. Work not started, or whose device is offline or gone: the device it would start on without the task's own choice or the agent's pick, null when none can take it. */
    automatic: string | null;
    /** Uncommitted edits may remain on the current device if the task moves. */
    edits_may_stay: boolean;
    /** The caller's machine, machines shared with the caller, and the one the task is on. A machine that cannot run the task has an unavailable reason. Another person's machine that is not shared with the caller is not listed unless the task is on it. */
    places: DevicePlace[];
  } };
  "task.move": { params: {
  task: number;
  /** The task's current machine as shown when the person chose Move, or an empty string when it has not been placed. */
  from: string;
  /** A permitted machine's node id, automatic to take away the choice, shared for the least busy shared machine, or this for the caller's own machine. */
  to: string;
  /** Stop a turn in progress and ask for its handoff before moving. False or absent waits for the turn to end. A running move reports stages wait, stopping, handoff, copying and starting in order, skipping work that is not needed; starting lasts until the new session is up, or ends done after ten seconds when nothing is left that would start one (no work waits for the agent), and after ten minutes at most. A handoff has at most five minutes; if it does not arrive, the move proceeds and the new session is told. A daemon restart fails the action at any stage; before placement the task stays on its source, and after placement it stays on its target and can start there. */
  now?: boolean;
  request_id: RequestId;
}; result: {
    accepted: boolean;
    action: LastAction;
  } };
  "task.move_now": { params: {
  task: number;
  request_id: RequestId;
}; result: {
    accepted: boolean;
  } };
  "task.move_cancel": { params: {
  task: number;
  request_id: RequestId;
}; result: {
    accepted: boolean;
  } };
  "task.edit": { params: {
  task: number;
  owner?: Who;
  /** A new reporter (who the task answers to); by its opener, its reporter or the founder. */
  reporter?: Who;
  title?: string;
  /** The new brief, Markdown. It may name images (x-attachments, texts). */
  body?: string;
  /** The new result of a done task (Task.evidence), Markdown, not empty: a done task keeps a result. Only the founder changes it: an agent is refused and adds a comment instead. A task that is not done has no result to edit and is refused. */
  evidence?: string;
  time_box?: Duration;
  /** 1 high, 2 default, 3 low (written P1-P3). */
  priority?: 1 | 2 | 3;
  /** Story points (as task.new); null clears it. */
  estimate?: (1 | 2 | 3 | 5 | 8 | 13) | null;
  /** A task number this one waits on, or a list of them, added in the same transaction as the other parts; a refusal of any part undoes all of them. A doing task goes back to queued. */
  blocked_by?: number | number[];
  /** A task number this one no longer waits on; clearing the last one lets its owner's current task advance. */
  unblock?: number;
  /** A task to move this one under: the old parent stops waiting on it, an open new parent waits on it while it is open (a done one takes it without the wait). Refused (`refused`, nothing changed): itself, a task under it, a discarded parent, its current parent, a wait loop. */
  parent?: number;
  /** Move the task to the top: its parent stops waiting on it, and that parent's owner is told. A task already at the top is refused (`refused`). With parent it is `bad_request` on field no_parent. */
  no_parent?: boolean;
  /** A task whose founder request this one serves from now on (Task.request), set by the task's opener or the founder on a task with no parent. For a new request story this also places it under the story without a parent wait. Refused (`refused`, nothing changed): a task that serves none, a sub-task, a task other tasks serve as their request. */
  request?: number;
  /** The task serves no founder request from now on, by the same rules as request. With request it is `bad_request` on field no_request. */
  no_request?: boolean;
  /** Tags to add; one it has already is left as it is. Each change is a history row. Nobody is told of a tag change. */
  add_tags?: Tag[];
  /** Tags to remove; one it has not got is left as it is. */
  remove_tags?: Tag[];
  request_id: RequestId;
  /** The pull request the task's work merges in (`hl task edit T<n> --pr <n>`), on an open task. A link only: nothing waits on it; task.wait makes the task wait on one, and names it here too. */
  pr?: number;
  /** The repository of pr as its host names it (owner/name on GitHub, host/path on another host), given with pr (`--repo`; hl sends the origin of the checkout it runs in). Without it the task keeps no repository for its pull request. */
  pr_repo?: string;
  /** Changes to its done lines, in order (`--line "<text>"` adds, `--line 3="<text>"` changes 3, `--line 3=` drops it). A dropped line leaves every cover that named it; the reply names those sub-tasks. A number it does not have is refused with its lines. */
  lines?: LineEdit[];
  /** The lines of its parent it covers, in place of those it had (`--covers 1,3`; an empty list, `--covers none`, clears them). Checked against its parent after a move in the same edit; a move takes away its covers of the parent it leaves. */
  covers?: number[];
}; result: Accepted };
  "task.ok": { params: {
  task: number;
  /** The founder's comment on the task, written after its newest Ready, that the agent takes as their approval. An agent caller must give it; the founder gives none. */
  comment?: number;
  /** The approving person's optional note, kept as their task comment and delivered to the agent who made the result Ready. Supports attachment references. */
  note?: string;
  /** The comment of the Ready the page showed (TaskDetail.review.comment). When a newer result has replaced that Ready since, the call is refused, so a press never answers a result not seen. */
  ready?: number;
  request_id: RequestId;
}; result: Accepted };
  "task.redo": { params: {
  task: number;
  /** Optional reason and what to change. Markdown. */
  note?: string;
  images?: AttachmentId[];
  /** Give it to this agent instead of the one that finished it: that agent gets the task with the note and the finished branch and tip, and the one that finished it is told it was sent back. Refused for the land_by agent: Approve hands it there. */
  to?: Who;
  /** The comment of the Ready the page showed (TaskDetail.review.comment). When a newer result has replaced that Ready since, the call is refused, so a press never answers a result not seen. */
  ready?: number;
  request_id: RequestId;
}; result: Accepted };
  "lesson.add": { params: {
  /** The lesson: one line of plain text, at most 500 bytes. */
  text: string;
  /** The task it was learned on, one the caller or its temp owns or holds; left out only with about founder and said, by an agent that has no task to name. */
  task?: number;
  /** founder: a lesson about the caller's owner, kept under their key and included in launch prompts according to rule scope; absent: the caller's own. */
  about?: "founder";
  /** With about: the founder's own words it comes from, one of their comments (its number) or messages (msg_<hash>); named after the text as `(the founder, comment N)`. Required with about. */
  said?: number | string;
  request_id: RequestId;
}; result: Accepted & {
    id: number;
  } };
  "lesson.merge": { params: {
  ids: number[];
  /** The lesson: one line of plain text, at most 500 bytes. */
  text: string;
  /** founder: a lesson about the caller's owner, kept under their key and included in launch prompts according to rule scope; absent: the caller's own. */
  about?: "founder";
  /** With about: the founder's own words it comes from, one of their comments (its number) or messages (msg_<hash>); named after the text as `(the founder, comment N)`. Required with about. */
  said?: number | string;
  request_id: RequestId;
}; result: Accepted & {
    id: number;
  } };
  "lessons.list": { params: {
  /** Whose; human (the caller's owner) for the founder's preferences; the caller when absent. */
  agent?: Who;
  /** List the named agent's owner's preferences in scope at launch, using the parent agent's scope for a temp. */
  owner_rules?: boolean;
}; result: {
    /** The agent's key. */
    agent: AgentRef;
    items: Lesson[];
    /** The bytes the launch prompt's lessons section takes. */
    bytes: number;
    /** The most it may take (3072). */
    cap: number;
  } };
  "lesson.remove": { params: {
  id: number;
  request_id: RequestId;
}; result: Accepted };
}

export const TASKS_METHODS: { [K in keyof TasksMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "tasks.list": { role: "agent", callers: null, write: false, since: 1 },
  "task.get": { role: "agent", callers: null, write: false, since: 1 },
  "task.history": { role: "agent", callers: null, write: false, since: 1 },
  "task.time": { role: "agent", callers: null, write: false, since: 1 },
  "task.pr": { role: "member", callers: null, write: false, since: 1 },
  "task.changes": { role: "member", callers: null, write: false, since: 1 },
  "task.file": { role: "member", callers: null, write: false, since: 1 },
  "task.new": { role: "agent", callers: null, write: true, since: 1 },
  "task.handoff": { role: "agent", callers: null, write: true, since: 1 },
  "task.turn.pop": { role: "agent", callers: null, write: true, since: 1 },
  "task.done": { role: "agent", callers: null, write: true, since: 1 },
  "task.reopen": { role: "agent", callers: null, write: true, since: 1 },
  "task.progress": { role: "agent", callers: ["agent"], write: true, since: 1 },
  "task.begin": { role: "agent", callers: null, write: true, since: 1 },
  "task.start": { role: "agent", callers: null, write: true, since: 1 },
  "task.seen": { role: "member", callers: null, write: true, since: 1 },
  "requests.seen_all": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "settled.get": { role: "member", callers: null, write: false, since: 1 },
  "requests.view": { role: "member", callers: null, write: false, since: 1 },
  "task.comment.add": { role: "agent", callers: null, write: true, since: 1 },
  "task.comment.recipients": { role: "agent", callers: null, write: false, since: 1 },
  "task.comment.edit": { role: "agent", callers: null, write: true, since: 1 },
  "task.comment.delete": { role: "agent", callers: null, write: true, since: 1 },
  "task.send_now": { role: "member", callers: null, write: true, since: 1 },
  "task.queue": { role: "agent", callers: null, write: true, since: 1 },
  "task.draft": { role: "agent", callers: null, write: true, since: 1 },
  "task.merge": { role: "agent", callers: null, write: true, since: 1 },
  "task.release": { role: "agent", callers: null, write: true, since: 1 },
  "task.request": { role: "agent", callers: null, write: true, since: 1 },
  "task.wait": { role: "agent", callers: null, write: true, since: 1 },
  "task.discard": { role: "agent", callers: null, write: true, since: 1 },
  "task.board": { role: "agent", callers: null, write: false, since: 1 },
  "task.places": { role: "member", callers: null, write: false, since: 1 },
  "task.move": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "task.move_now": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "task.move_cancel": { role: "member", callers: ["member", "owner"], write: true, since: 1 },
  "task.edit": { role: "agent", callers: null, write: true, since: 1 },
  "task.ok": { role: "agent", callers: null, write: true, since: 1 },
  "task.redo": { role: "member", callers: null, write: true, since: 1 },
  "lesson.add": { role: "agent", callers: ["agent"], write: true, since: 1 },
  "lesson.merge": { role: "agent", callers: ["agent"], write: true, since: 1 },
  "lessons.list": { role: "agent", callers: null, write: false, since: 1 },
  "lesson.remove": { role: "owner", callers: null, write: true, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const TASKS_APP_CACHE: { [K in "tasks.list" | "task.get" | "task.history" | "task.time" | "task.pr" | "task.changes" | "task.file" | "settled.get" | "requests.view" | "task.comment.recipients" | "task.board" | "task.places" | "lessons.list"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "tasks.list": {"resource": "tasks", "feed": "tasks"},
  "task.get": {"resource": "task", "id": "task", "feed": "tasks"},
  "task.history": {"resource": "task-history", "id": "task", "feed": null},
  "task.time": {"resource": "task-time", "id": "task", "feed": "tasks"},
  "task.pr": {"resource": "task-pr", "id": "task", "feed": null},
  "task.changes": {"resource": "task-changes", "feed": null},
  "task.file": false,
  "settled.get": false,
  "requests.view": {"resource": "requests-view", "feed": "for_you"},
  "task.comment.recipients": {"resource": "comment-recipients", "feed": "tasks"},
  "task.board": {"resource": "board", "feed": "tasks"},
  "task.places": {"resource": "task-places", "id": "task", "feed": "tasks"},
  "lessons.list": false,
};

/** x-app-write of each write (x-app in core.json). */
export const TASKS_APP_WRITES: { [K in "task.new" | "task.handoff" | "task.turn.pop" | "task.done" | "task.reopen" | "task.progress" | "task.begin" | "task.start" | "task.seen" | "requests.seen_all" | "task.comment.add" | "task.comment.edit" | "task.comment.delete" | "task.send_now" | "task.queue" | "task.draft" | "task.merge" | "task.release" | "task.request" | "task.wait" | "task.discard" | "task.move" | "task.move_now" | "task.move_cancel" | "task.edit" | "task.ok" | "task.redo" | "lesson.add" | "lesson.merge" | "lesson.remove"]: { kind: WriteKind; label: string } | false } = {
  "task.new": {"kind": "authored", "label": "new task"},
  "task.handoff": false,
  "task.turn.pop": {"kind": "decided", "label": "give back"},
  "task.done": {"kind": "authored", "label": "mark it done"},
  "task.reopen": {"kind": "authored", "label": "reopen"},
  "task.progress": false,
  "task.begin": false,
  "task.start": false,
  "task.seen": {"kind": "authored", "label": "mark seen"},
  "requests.seen_all": {"kind": "decided", "label": "mark all read"},
  "task.comment.add": {"kind": "authored", "label": "add comment"},
  "task.comment.edit": {"kind": "authored", "label": "edit comment"},
  "task.comment.delete": {"kind": "authored", "label": "delete comment"},
  "task.send_now": {"kind": "decided", "label": "run this one now"},
  "task.queue": {"kind": "authored", "label": "queue"},
  "task.draft": {"kind": "authored", "label": "move it back to draft"},
  "task.merge": {"kind": "authored", "label": "merge"},
  "task.release": {"kind": "authored", "label": "release"},
  "task.request": {"kind": "decided", "label": "make a request"},
  "task.wait": false,
  "task.discard": {"kind": "authored", "label": "discard"},
  "task.move": {"kind": "decided", "label": "move task"},
  "task.move_now": {"kind": "decided", "label": "move task now"},
  "task.move_cancel": {"kind": "decided", "label": "cancel task move"},
  "task.edit": {"kind": "authored", "label": "edit"},
  "task.ok": {"kind": "decided", "label": "Approve"},
  "task.redo": {"kind": "decided", "label": "Send back"},
  "lesson.add": false,
  "lesson.merge": false,
  "lesson.remove": {"kind": "authored", "label": "remove a lesson"},
};
