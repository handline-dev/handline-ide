// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, AccountRef, AgentRef, AttachmentId, Duration, ImagePart, PersonRef, Prompt, ReadCursor, RequestId, RequestName, RequestRef, Role, TextPart, Timestamp, Topic, Who, WriteKind } from './core.ts';
import type { Task } from './tasks.ts';

export type InboxItem = {
  id: number;
  ref?: RequestRef;
  kind: string;
  agent: Who | null;
  title: string;
  body: string;
  evidence: string | null;
  task: number | null;
  created: Timestamp;
  read: boolean;
  prompt: Prompt | null;
  /** Only on a card the daemon raised after its own recovery failed: the action to offer as a button. open_terminal opens the item's agent's terminal, since every step the daemon could take was taken. */
  fix?: "open_terminal";
  /** Only on an ask an agent's task comment raised by naming `@human` (task.comment.add): that comment's id on `task`. A client opens the comment itself. Absent on any other item. */
  comment?: number;
};

/** Landing state of a message; open set. */
export type Landing = "queued" | "typed" | "delivered" | "withdrawn";

/** One request between the person and an agent. */
export type ChatMessage = {
  /** Request id. */
  id: number;
  ref?: RequestRef;
  at: Timestamp;
  /** When the request entered its current state (queued, typed, landed, withdrawn...). Never null; the creation time until it first changes. */
  state_at: Timestamp;
  from: AgentRef | PersonRef;
  to: AgentRef | PersonRef;
  state: string;
  landing: Landing;
  sending_reason: string | null;
  body: string;
  delivered_at: Timestamp | null;
  typed_at: Timestamp | null;
  landed_at: Timestamp | null;
  parent: number | null;
  /** The words of the parent message this one quotes, when it was sent with quote: as chat.send kept them, whitespace collapsed. Absent with no quote. */
  quote?: string;
  /** For a person's message that answered the question its agent waited on (chat.send): the id of that kind prompt item, whose answer note holds the same words. The app draws the words once, as this message, and the question settled where it was asked. Absent on any other message. */
  answers?: number;
  kind: string;
  tasks: {
    id: number;
    title: string;
  }[];
  /** Only in chat.search hits: the agent whose chat shows the message. */
  agent?: AgentRef;
  /** Only for a message to a structured agent, while it is drawn (a withdrawn one is not). Changes ride the chat event. See x-delivery. */
  receipt?: Receipt;
  /** Every attachment of the message (images, files, folders), in order: those the body names that are still kept, then those sent in `attachments`. Absent when it has none. */
  attachments?: Attachment[];
  /** The paths the founder sent by reference (chat.send refs), as sent. Absent when it has none. */
  refs?: string[];
  /** `body` cut at the images it names, in order, then one part per image sent with it in `attachments` that the body does not name (an empty caption); present only when the message has an image. The text parts joined give `body` with each reference left out. */
  parts?: (TextPart | ImagePart)[];
  parent_item?: {
    /** The transcript item id. */
    id: number;
    /** The reply's first 300 characters (Unicode code points, no ellipsis) when the message was sent. */
    text: string;
  } | null;
  /** One-tap buttons for a message to the founder that waits on a decision about a task it is tied to. Present only while that task is owned by the founder and open (OK, No). Never read from the words; gone once the task changes, so a client refetches when a task event arrives. A tap calls `verb` with `params` (the client adds request_id); an action with `needs` takes that param from the person first. No answer state: each is an ordinary task verb. */
  actions?: ChatAction[];
  /** On a message of the founder's to an agent: the request task made from it (task.request); null for none. */
  request_task?: number | null;
  /** The runs of this message's command blocks, one per block, oldest start first. Absent when none was started. Phone and PC draw 'Running · 4s', 'Done · exit 0 · 3s', 'Failed · exit 1 · 3s' or 'Stopped' from it. */
  runs?: CommandRun[];
  /** Only in chat.page, chat.locate and chat.line: the part of the chat the line is in, as the id of the request that begins it: a person's message to the agent or a task given to it (which the chat may not list itself), from when it was sent, also while it waits in the queue; one taken back before the agent had it begins none. 0 for the lines before any. A line in the second a part begins is in that part; what a person's ! line printed is in the line's. */
  part?: number;
  /** The first 300 characters (Unicode code points, no ellipsis) of the message `parent` names. Absent with no parent, for one with no words, and for what another person and an agent said to each other. */
  parent_text?: string;
};

/** One line of an agent's chat that is new or reads otherwise than when it was last told, as chat.page gives it, its `part` included: exactly one of `message` and `item`. It takes the place of the line with its id, so a page read before with the events since applied is the page read again. A line can change its `part`: when a request is taken back before the agent had it, the lines it held are told again in the part before, and when one begins a part in the second of lines already told. Four things are not told: rows the daemon drops as a transcript grows long, an image or file removed (attachment.removed), a command typed at the terminal itself, save one read with a person's ! line, and what a ! line printed over 15 minutes after it landed. */
export type ChatLine = {
  message?: ChatMessage;
  item?: TranscriptItem;
  /** The rows of the tasks the line names, as chat.page's `tasks`; absent when it names none. A row that changes later is told by task.changed. */
  tasks?: Task[];
};

/** A line the chat lists no more, by its id: exactly one of `message` and `item`. One the client does not hold is dropped. */
export type ChatLineRemoved = {
  message?: number;
  item?: number;
};

export type TranscriptItem = {
  /** Its time and its source's row, so it never changes. For kind reply it is also what chat.send takes as parent_item. A reply has one of two sources, told apart by the last digit of its number within the second: a structured session's text block (even; the same id on every read and in the live event's `item`) and the answer to a request (odd); each is the same on every read, and chat.page lists both. Source numbers within the second: 0 reply, 1 prompt, 2 task event, 3 tool call or thinking block (its number is its place in the agent's transcript rows), 4 session start (its number is the session_starts row), 5 bash command (its number is its place in the session's transcript). */
  id: number;
  at: Timestamp;
  kind: "reply" | "tool" | "thinking" | "prompt" | "task_event" | "session" | "task_batch" | "bash" | "task_comment" | "account_moved" | "move_failed" | "tool_moved" | "concurrent_work" | "macos_answered" | "stopped" | "plan";
  /** For kind tool: what the call was asked (the command, else the path, pattern, address or description), in chat.page, chat.transcript, chat.locate and chat.line only its first line that is not blank, cut to 200 code points; chat.step gives it whole. For kind thinking: the summary of the agent's thinking, as the agent's session kept it, only in chat.step's answer. */
  text?: string;
  /** For kind reply: the images its text names that are still kept, in order, each once, so a client can size each before it arrives. Absent when it has none. */
  attachments?: Attachment[];
  tool?: string;
  /** For kind tool: the one-line description the agent gave the call (a Bash call's `description` input), when it gave one; `text` stays what it was asked. */
  description?: string;
  /** For kind tool: the text the tool printed, as the store holds it, only in chat.step's answer. For kind bash: the command's output, in every read. Absent when the store holds none. */
  output?: string;
  /** For kind tool: how many lines its output has as the store holds it; for kind thinking: how many lines its text has. Absent when there is none: then chat.step has nothing more to show for it but a diff (see `added`) or the whole `text`. */
  lines?: number;
  /** For kind tool: true when the call's result came back as an error (a Bash call that exited non-zero, a refused command, a tool that errored). Absent when the call succeeded or has no result yet. */
  failed?: boolean;
  /** For kind tool or bash: how many lines the store cut from the end of the output (it keeps the start). 0 or absent when nothing was cut. */
  dropped_lines?: number;
  /** For kind tool or thinking: the id of the tool item whose call started the subagent that made this step. Absent for the agent's own steps. A subagent's own text is no item: the calling item's `output` (chat.step) is its final word. */
  parent?: number;
  /** For kind tool, once its result came, only in chat.step's answer: the file change an edit or a write over an existing file made, as hunks from the start, cut like `output`. Absent for a call that changed no file. */
  diff?: {
    hunks: {
      /** The hunk's first line in the file before. */
      old_start: number;
      /** The hunk's first line in the file after. */
      new_start: number;
      /** The hunk's lines, each starting with "+" (added), "-" (removed) or " " (unchanged). */
      lines: string[];
    }[];
    /** How many lines were cut from the end of the change. 0 when nothing was. */
    dropped_lines: number;
  };
  /** For kind tool, when its result made a file change (chat.step's `diff`): the lines the whole change added, the cut ones included. */
  added?: number;
  /** For kind tool, when its result made a file change (chat.step's `diff`): the lines the whole change removed, the cut ones included. */
  removed?: number;
  /** For kind plan: the agent's plan as its newest plan call of the turn gave it (Claude's TodoWrite, Codex's update_plan), in order. A later plan call in the same turn changes this item (the same id, sent again as a chat.line); the next turn's plan call is a new item. */
  steps?: {
    text: string;
    status: "pending" | "in_progress" | "completed";
  }[];
  /** For kind plan: when the plan call that set the step now in progress to in_progress was made. Absent when no step is in progress. */
  started_at?: Timestamp;
  /** For kind tool: true while the call runs: it has no result and the agent's turn is still going, or it was started in the background and its job is in the agent's background list (AgentView.background). Absent once it stops; a chat.line sends the item again then. */
  running?: boolean;
  /** Kind reply only: the runs of this reply's command blocks (shell.open block "r<id>:<n>"), one per block, oldest start first, as ChatMessage.runs. Absent when none was started. A start and an end send the item again as a chat.line. */
  runs?: CommandRun[];
  /** Prompt card; `open` says whether it can still be answered. */
  prompt?: Prompt;
  open?: boolean;
  /** For kind prompt, once it is answered or closed: how it ended, as the daemon wrote it when it closed. Answered through Handline (prompt.answer): `label` is the words for the choice (Allowed, Allowed always or Denied for a permission; Answered for a question, with the picked labels or the typed text as `note`; Cancelled for Esc), `note` a deny's reason when there is one, `by` who answered (a person or a paired device, by name) and `at` when. Closed with no answer here: `label` Answered in the terminal (a hook's question whose tool ran, or whose agent moved on) or Withdrawn (its call went: cancelled, the turn or session ended, the hour passed, or no call took it back after a restart), `by` empty and `at` when it closed. Absent while the prompt is open and unanswered. */
  answer?: {
    label: string;
    note?: string;
    by: AgentRef | PersonRef;
    at: Timestamp;
  };
  task_event?: {
    /** unblocked: its last open blocker (closed_task) closed; who closed it. In the chat of the agent acting on the task; in chat.page and chat.locate in that of the agent told to go on with it, and every other change in that of the agent that made it, whoever has the task now (one a person made is in none). */
    event: "opened" | "changed" | "done" | "withdrawn" | "unblocked";
    task: number;
    request: number | null;
    evidence: string | null;
    /** Who did it: the key of the agent or person that opened, changed, closed or withdrew the task. */
    who: AgentRef | PersonRef;
    /** unblocked only: the blocker whose close freed the task. */
    closed_task?: number;
    /** What a `changed` event changed: `assigned to X, priority 2 -> 1`, `title changed`, `handed to X`. Absent when the event word says it all. An open set: a client draws a word it does not know as text. */
    change?: string;
    /** Only in chat.page and chat.locate: the task's title now; empty when the task is gone. */
    title?: string;
    /** Only in chat.page and chat.locate, on a change that gave the task to someone (opened, handed on, reassigned): the key of who was given it. */
    assignee?: AgentRef | PersonRef;
    /** Only in chat.page and chat.locate, on a `changed` event: each field it changed, named as in task.history. A state (draft, queued, doing) has no `was`. */
    fields?: {
      field: string;
      /** The first line of what it was, cut to 200 code points; empty when it had none. */
      was?: string;
      /** The first line of what it became, cut the same; empty when it was taken off. */
      now: string;
    }[];
  };
  /** For kind session: a conversation of this agent began here, or it was restarted into the same one. Listed for every session start that did not resume the old conversation, and for a resume whose cause is `restart`, `settings_applied` or `move` or that changed a setting, once its session id is known (a fresh launch has none for its first seconds). When one begins the daemon publishes the item as a chat.line, as it does a reply. */
  session?: {
    id: string;
    started: Timestamp;
    handoff: string | null;
    /** Why the conversation began. Words the daemon writes: `launch` (first start of a spawned agent), `start` (work arrived for a closed agent), `wake` (a closed agent woken), `restart`, `fresh close` (the old conversation was closed and not resumed; the one word with a space), `move` (to another account), `handoff` (folded into a handoff), `chat_continued` (the agent took over a chat of the person's), and, where the daemon knows it, `context_full`, `settings_applied`, `crash_recovery`, `cache_expired` (the agent's prompt cache had lapsed, so the new conversation began from its handoff; its line is dated just before the message that woke it). Open set: a client draws a word it does not know as text. Absent from a daemon that does not serve it. */
    cause?: string;
    /** The session went on with the same conversation (a restart, not a new conversation). Absent means false. */
    resumed?: boolean;
    /** What the settings of this start changed from the session before, in words a person reads: `model changed (opus-5-5 -> sonnet-5-5), team rules changed (shared/team/handline.md)`. Empty when nothing did. Absent means empty. */
    changed?: string;
    /** Lines added and removed in each part `changed` names, for the parts whose earlier text the daemon kept. Absent means none. */
    changed_lines?: LineChange[];
    /** On a resumed start (resumed true): the handoff note the agent wrote in the record its close took; null when the record holds none. Absent on a new conversation, whose handoff is in `handoff`, and from a daemon that does not serve it. */
    handoff_note?: string | null;
    /** On a start whose cause is `chat_continued` (the agent took over one of the person's own chats, chats.continue): which chat. Absent on any other start, and when the daemon no longer holds the takeover's event. */
    takeover?: {
      /** The id of the chat taken over, as chats.list gives it. */
      chat: string;
      /** The tool the chat was had in: `claude` or `codex`; empty when the chat could not be read. */
      tool: string;
      /** The chat's title; empty when the chat could not be read. */
      title: string;
      /** A handoff note was written from the chat; false means the agent starts from the commands that read it. */
      note: boolean;
    };
  };
  /** For kind bash: a person's ! line as it ran, without the !. */
  command?: string;
  /** For kind bash: what it printed, cut as a tool's output is, with dropped_lines saying how much. A command that succeeds can have its stderr here. Absent until done. */
  stdout?: string;
  /** For kind bash: as stdout. The transcript records no exit code, and neither field says whether the command failed. */
  stderr?: string;
  /** For kind bash: its output is recorded. The live event says the same id again when it is. */
  done?: boolean;
  /** For kind bash: the id of the person's message that sent this line, to draw the two as one row. Absent when none is known, for a line typed at the terminal or sent before messages recorded their landing. */
  request?: number;
  /** For kind task_batch: a batch discard, shown once in the chat of whoever made it. */
  task_batch?: {
    batch: string;
    who: AgentRef | PersonRef;
    tasks: {
      task: number;
      title: string;
      reason: string;
    }[];
  };
  /** For kind task_comment: a task comment, as a card in an agent's chat. turn: the founder's turn put on the task, in the chat of the agent below it; answer: the founder's comment that gave the turn back, in the chat of the agent it went back to; note: an `@human` comment (news, no turn), in its author's chat. comment, only in chat.page and chat.locate: any other comment the agent wrote, in its own chat. The card opens the task; the answer is written there. */
  task_comment?: {
    task: number;
    /** The comment (Comment.id); null for a turn put on with no comment (Turn.comment), whose text is the turn's ask. */
    comment: number | null;
    kind: "turn" | "answer" | "note" | "comment";
    /** Who wrote it: the agent's key, or the person's for an answer. */
    who: AgentRef | PersonRef;
    /** The comment's text as it reads now (edited or not); empty when it was deleted. */
    text: string;
  };
  /** Kind account_moved: the agent landed on another account, a line in its own chat. */
  account_moved?: {
    from: AccountRef;
    to: AccountRef;
    /** `manual` for a person's move (agent.move, agent.move_now), `policy` for the daemon's. An open set. */
    cause: string;
    /** Whether the agent's handoff note was in when the move began; false means the next session starts from the daemon's own record. */
    note_written: boolean;
    /** Whether the launch on the new account resumed the session, so the conversation went along and no note was needed. */
    resumed: boolean;
    /** Why it moved: one sentence for a person, with the numbers that decided it. */
    reason: string;
  };
  /** Kind tool_moved: the agent's new conversation started on another tool, a line in its own chat, written when that conversation starts. */
  tool_moved?: {
    /** The tool it ran before, as a person knows it: Claude Code, Codex. */
    from: string;
    /** The tool it runs now. */
    to: string;
    by: (AgentRef | PersonRef) | null;
  };
  /** Kind move_failed: a person's kept move could not run when the turn ended or the note was in, and is dropped, not retried. */
  move_failed?: {
    to: AccountRef;
    /** Why, in the daemon's words. */
    reason: string;
  };
  /** Kind concurrent_work: a line in an agent's own chat where work beside its own started (a task that came to it mid-turn went to a seat of it) or ended. The task's title and commits are the task's, read as for the other task lines; chat.transcript with agent = seat and task = task_id reads that work's conversation. */
  concurrent_work?: {
    task_id: number;
    /** The key of the seat that does the work (a<n>): agents.list names it with hired_from, the agent this chat is of. */
    seat: AgentRef;
    phase: "started" | "ended";
    /** Phase ended only: how the task ended for the seat: done, handed on (to another, or back to the agent), or discarded. */
    ended?: "done" | "handed_off" | "discarded";
  };
  /** Kind macos_answered: a line in an agent's own chat for a macOS permission window its command raised that is no longer up (MacAsk), one for each window. */
  macos_answered?: {
    /** MacAsk.asks name: what macOS asked for. */
    name: string;
    /** How it went, as MacAsk.asks state. */
    state: "allowed" | "denied" | "answered";
  };
  /** Kind stopped: the record in an agent's own chat of a stop that asked for a person (the needs_you cards Stopped answering, Won't start, Woke but didn't start, folder trust, a start-up dialog, no account can run it), written when the agent works again. While it lasts, needs_you says it. */
  stopped?: {
    /** The stop's kind: stuck, start, wake, trust, dialog or login. */
    kind: string;
    /** The words of the needs_you card it was. */
    title: string;
    since: Timestamp;
    ended_at: Timestamp;
    /** The daemon's own reason, for a Details fold; null for none. */
    detail: string | null;
  };
  /** Only in chat.page, chat.locate and chat.line: the part of the chat the line is in, as the id of the request that begins it: a person's message to the agent or a task given to it (which the chat may not list itself), from when it was sent, also while it waits in the queue; one taken back before the agent had it begins none. 0 for the lines before any. A line in the second a part begins is in that part; what a person's ! line printed is in the line's. */
  part?: number;
  /** For kind tool: the name of the lent Mac a Bash call's hl use ran its heavy run on (a lent_run naming the call), for a line that reads Ran on <name>; absent when it ran here. */
  ran_on?: string;
};

export type Working = {
  turn_running: boolean;
  line: string | null;
  since: Timestamp | null;
};

/** Where a message to a structured agent is on its way into the CLI. Only for an agent whose AgentView.structured is true; see x-delivery. */
export type Receipt = {
  /** queued: held by the daemon behind a running turn, not written to the CLI. sent: written to the CLI, not yet echoed. confirmed: the CLI echoed the message's uuid. unknown: written, and the daemon or the CLI ended before the echo; never written again. */
  state: "queued" | "sent" | "confirmed" | "unknown";
  /** The message's uuid, derived by the daemon from the request_id; the id the transcript stream's turn_start carries. Read it, do not compute it. */
  uuid: string;
  /** The seq of the transcript event that carries this uuid, when there is one; absent otherwise (a message that joined a running turn has no turn_start of its own). Best effort; a client does not wait for it. */
  seq?: number;
};

/** A file the person attached to a message: an image, any other file, or a folder of files (x-attachments, folders). The file lives on the daemon's machine; a client draws an image with attachment.get. */
export type Attachment = {
  id: AttachmentId;
  /** The file name the client gave, with no folder in it (the daemon cuts one off). Shown to the person; never used as a path. */
  name: string;
  /** The type the file was put with. For a PNG, JPEG, GIF or WebP it is the type its first bytes say; for any other file it is the type the client gave, kept as sent. A folder is inode/directory. */
  mime: string;
  /** The file's size; for a folder, the sum of its files so far. */
  bytes: number;
  /** The picture's width in pixels as it is drawn (a JPEG's Exif orientation applied), read from its header when it was put, so a client can size it before it arrives. Absent when the header could not be read, or for an image put before it was kept. */
  width?: number;
  /** The picture's height in pixels; present exactly when width is. */
  height?: number;
  /** Only for a folder (mime inode/directory): how many files it holds so far. */
  files?: number;
};

export type ChatAction = {
  key: "ok" | "no";
  label: string;
  verb: "task.done" | "task.handoff";
  task: number;
  /** The verb's params but request_id. */
  params: { [key: string]: unknown };
  /** A param the person must write before the tap sends. */
  needs?: string;
};

/** One run of a command block of a message or of an agent's reply (shell.open command and block): the last run only. */
export type CommandRun = {
  /** "<message id>:<n>" for a chat message's block or "r<item id>:<n>" for a reply item's, as shell.open took it. */
  block: string;
  /** The run's window, as terminal.attach takes it; gone once the window is closed. */
  terminal: string;
  started_at: Timestamp;
  /** running: the command has not ended. done: it ended with exit 0. failed: it ended with another exit status. stopped: its window was closed before it ended, so there is no exit status. */
  state: "running" | "done" | "failed" | "stopped";
  /** The command's exit status; only when state is done or failed. A command ended by a signal reads 128 plus the signal, as a shell says it. */
  exit?: number;
  /** Seconds from start to end; only when state is done or failed. */
  seconds?: number;
  /** Only for the run of a person's `!` message (chat.send), once it ended with a status: the last 200 rows of its window, at most 20000 characters (the end kept), so the card shows them after the window is gone. */
  output?: string;
};

/** Lines added to and removed from one text part since the session before: every non-blank line, in order, up to 32 KiB over all of a start's parts. */
export type LineChange = {
  /** Which part, as `changed` names it: `team rules`, `team instructions`, `role` or `standing context`. Open set. */
  part: string;
  added: string[];
  removed: string[];
  /** How many more added and removed lines there were than are listed. Absent means 0. */
  more?: number;
  /** The part's whole text at this start. Absent when the part is now empty or its text did not fit the start's 256 KiB (kept in order over its parts). */
  text?: string;
};

export interface ChatMethods {
  "chat.transcript": { params: {
  agent: Who;
  /** The most items, the newest of them, default 50. */
  limit?: number;
  task: number;
}; result: {
    items: TranscriptItem[];
    working: Working;
  } & ReadCursor };
  "chat.page": { params: {
  agent: Who;
  before?: string;
  limit?: number;
}; result: {
    /** The lines of the chat, oldest first, each with its `part`: a person's words with the agent either way (not a person's task delivery or a proposal's outcome, drawn as their cards), what it says to another agent, what another agent sends it with a task or as a temp of it, and what it was sent on a schedule; never the task board's own. A message never delivered (taken back, refused) is not listed, save the task an agent opened, in its own chat. */
    messages: ChatMessage[];
    /** The agent's transcript, oldest first in each part, each with its `part`: its replies, tool calls, thinking, prompt cards and session starts, the task changes it made itself and those that freed a task for it, and its own comments. */
    items: TranscriptItem[];
    /** The tasks the lines name, as tasks.list gives them. */
    tasks: Task[];
    /** When the page's oldest part begins: nothing older is in it. Null when the page reaches the chat's start. */
    from: Timestamp | null;
    /** What to ask the next older page with; null when there is none. */
    before: string | null;
    /** The chat has older parts. */
    more: boolean;
    working: Working;
    /** When the person reading last wrote to the agent, whether this page holds it or not; null for never. */
    wrote_at: Timestamp | null;
  } & ReadCursor };
  "chat.locate": { params: {
  request: RequestName;
  /** Optional: the daemon finds the conversation from the message itself. */
  agent?: Who;
  /** The most parts (chat.page) in the window, default 8. */
  limit?: number;
}; result: {
    /** The agent whose chat shows it. */
    agent: Who;
    message: ChatMessage;
    /** The messages of the window's parts, newest first, containing message. */
    messages: ChatMessage[];
    /** The chat has parts older than the window's. */
    more_older: boolean;
    /** The chat has parts newer than the window's. */
    more_newer: boolean;
    /** The items of the window's parts, oldest first, as chat.page gives them. */
    transcript: TranscriptItem[];
    /** The tasks the lines name, as tasks.list gives them. */
    tasks: Task[];
  } };
  "chat.step": { params: {
  agent: Who;
  item: number;
}; result: TranscriptItem };
  "chat.search": { params: {
  agent?: Who;
  query: string;
  /** Only messages whose other party is this name: an agent, or `human` for the person. When one agent's messages are searched (`agent`, or the caller for an agent), the party other than that agent; when the person searches every agent (no `agent`), messages from or to the name. A name no message has finds nothing. */
  with?: Who;
  /** Only messages sent at or after this time; one that is not a timestamp is bad_request (field since). */
  since?: Timestamp;
  limit?: number;
}; result: {
    messages: ChatMessage[];
  } };
  "chat.send": { params: {
  agent: Who;
  /** Markdown. It may name images (x-attachments, texts), with or without `task`; with `task` it is the task's brief. */
  body: string;
  task?: {
    title: string;
    time_box?: Duration;
  };
  /** The message this one replies to: a reference, for any message whatever it asked of the person. The message is only a say to the agent with the parent link; it answers, settles or changes nothing about the parent. Not with task. A message that does not exist is not_found. The message goes to agent whoever the parent's requester or target is, so a row relayed from another agent can be quoted in this agent's chat. request in the result is the new message. */
  parent?: RequestName;
  /** The words of the parent message this one answers, picked by the person: kept with the message (ChatMessage.quote) and delivered as a `> ` line, then a blank line, above the body. Whitespace is collapsed, and then it must appear in the parent's body, whitespace collapsed the same way, so a quote never shows words the parent did not say. Only with parent; alone, with parent_item or task, empty, longer than 1000 characters as sent, or not in the parent, it is bad_request, field quote. */
  quote?: string;
  /** Attachments from attachment.put (images, files, folders) to send with this message, drawn after those the body names (x-attachments, flow); an id the body names too counts once, and the two together are at most 20 (bad_request, field attachments when the list goes over). Then body may be empty. An id may be sent again. A malformed id or an unfinished upload or a folder with no file finished is bad_request, field attachments; an attachment never put or no longer kept is not_found, what attachment. Not with task (bad_request): a brief names its images in its text. */
  attachments?: AttachmentId[];
  /** Files and folders on the daemon's machine named by absolute path, not copied (x-attachments, refs). Founder only: another caller is refused, gate role. Counted with attachments, at most 20 in all (bad_request, field refs). Then body may be empty. Not with task (bad_request, field refs). */
  refs?: string[];
  /** A reply of the agent's own that this message answers: the `id` of an item of kind reply that chat.page lists for this agent (a structured session's text block, whose live event carries the same id as `item`, or the answer to a request). The agent's turn text has no message number, so it cannot be `parent`; the two do not go together, nor does this with task (bad_request, field parent_item). It may go with attachments. An id that is no item of this agent's transcript, or one of another agent's, is not_found (what: item); one that is not a reply (a tool call, a prompt, a task event, a session) is bad_request. */
  parent_item?: number;
  /** For a structured agent whose turn is running: now joins the running turn, queue (the default) is held by the daemon and written when the turn ends, one message per turn. With no turn running they are the same. A terminal agent accepts the field and ignores it. Another word is bad_request. */
  delivery?: "now" | "queue";
  request_id: RequestId;
}; result: Accepted & {
    request: number;
    receipt?: Receipt;
    /** Only for a `!` message: the window its command runs in, as terminal.attach takes it. */
    terminal?: string;
  } };
  "chat.send_now": { params: {
  /** A ChatMessage.id still in state queued. */
  request: RequestName;
  request_id: RequestId;
}; result: Accepted & {
    receipt?: Receipt;
  } };
  "chat.cancel": { params: {
  request: RequestName;
  /** Needed once the agent has been told the message. Without it the call is refused (gate confirm) and error data.plan holds what cancelling would do and who is told; send it again with confirm true to do it. */
  confirm?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "chat.seen": { params: {
  agent: Who;
  /** The highest message number that has been in view. A lower number than before changes nothing: what arrives later has a higher one, so nothing unseen is hidden. */
  up_to: number;
  request_id: RequestId;
}; result: Accepted };
  "chat.seen_all": { params: {
  request_id: RequestId;
}; result: Accepted };
  "attachment.put": { params: {
  name: string;
  /** The file's type, as a MIME type (`application/octet-stream` when the client does not know). PNG, JPEG, GIF and WebP are checked against the first bytes; any other type is kept as sent. */
  mime: string;
  /** The whole file's size, the same in every chunk of one upload. 0 only for an empty file into a folder. */
  bytes: number;
  /** Where this chunk starts. Default 0. */
  offset?: number;
  /** From the first reply. Absent on the chunk at offset 0 that opens the upload. */
  upload?: string;
  /** The chunk, at most 512 KiB of file. */
  data: string;
  /** A folder from attachment.folder this file goes in. Only on the chunk at offset 0, with rel_path. */
  folder?: AttachmentId;
  /** The file's path inside the folder, `/` between parts: no empty, `.` or `..` part, no leading `/`. folder and rel_path go together, only on the chunk at offset 0: one without the other, or either on a later chunk, is bad_request with that field; a path the folder already holds is bad_request, field rel_path. */
  rel_path?: string;
  /** `drop`: the file was dropped on a shell or command window, named by terminal, that runs on another machine than the app; it is kept on that machine where no agent can read it, and the last chunk's reply says its path there. Absent: a chat attachment. */
  destination?: "drop";
  /** With destination drop, on every chunk: the window's handle, as terminal.attach takes it. */
  terminal?: string;
  /** A client-made draft key. Only on the first chunk (offset 0, without upload), never with folder or destination drop. An invalid key or placement is bad_request, field draft. A key discarded by this person within the last hour is refused, gate state. */
  draft?: string;
  request_id: RequestId;
}; result: Accepted & {
    upload: string;
    /** Bytes held so far. */
    received: number;
    /** Only on the chunk that completes the file. */
    attachment?: Attachment;
    /** With destination drop, only on the chunk that completes the file: its absolute path on the window's machine, to type into the window. */
    path?: string;
  } };
  "attachment.folder": { params: {
  /** The folder's name as dropped, shown to the person. */
  name: string;
  /** A client-made draft key for the folder and its files. An invalid key is bad_request, field draft. A key discarded by this person within the last hour is refused, gate state. */
  draft?: string;
  request_id: RequestId;
}; result: Accepted & {
    /** mime inode/directory, bytes 0, files 0. */
    attachment: Attachment;
  } };
  "attachment.discard": { params: {
  drafts: string[];
  request_id: RequestId;
}; result: Accepted & {
    /** Unsent attachments and unfinished uploads deleted. A folder and its files count as one. */
    discarded: number;
    /** Attachments kept because they were sent or referenced. */
    kept: number;
  } };
  "attachment.get": { params: {
  id: AttachmentId;
  /** For a folder (mime inode/directory): the path of one of its files, as attachment.files lists it. Without it a folder is bad_request, field id. */
  path?: string;
  /** A copy with its longest side at most 320 px, as PNG or JPEG, in one reply (at most 256 KiB). Default false. */
  thumb?: boolean;
  /** Where to read the original from. Default 0. Not with thumb. */
  offset?: number;
}; result: {
    /** The file's type, or the thumbnail's when thumb. */
    mime: string;
    /** The size of the whole original, or of the thumbnail when thumb. */
    bytes: number;
    offset: number;
    /** At most 512 KiB of file; the rest is another call at offset + the length read. */
    data: string;
    /** True when this reply reaches the end. */
    done: boolean;
  } };
  "attachment.files": { params: {
  id: AttachmentId;
}; result: {
    /** Every file of the folder, sorted by path; a directory or a link is not listed. */
    files: {
      /** Its path inside the folder, parts between /; attachment.get takes it as path. */
      path: string;
      /** The last part of path. */
      name: string;
      /** By its ending, else by its first bytes; application/octet-stream when neither says. */
      mime: string;
      /** Bytes. */
      size: number;
    }[];
  } };
  "attachment.remove": { params: {
  id: AttachmentId;
  /** Remove nothing: answer removed_from alone, for the confirm. */
  dry_run?: boolean;
  request_id: RequestId;
}; result: Accepted & {
    /** How many chat messages, task texts and comments name it or carry it, each once; 0 when it was removed already. */
    removed_from: number;
  } };
  "inbox.list": { params: {
  unread?: boolean;
  kind?: string;
  agent?: Who;
  /** Return rows older than this id. */
  before?: number;
  /** Default 50, at most 200. */
  limit?: number;
  /** Hold the call up to this many seconds while no item matches the other params (unread, kind, agent, before; read items count unless unread is true), and return when one arrives (an empty list on timeout). Default 0, at most 600; the call is in flight and the connection is not idle. */
  wait_s?: number;
}; result: {
    items: InboxItem[];
    more: boolean;
  } & ReadCursor };
  "inbox.queue": { params: {
  /** An agent's name, or `human` for the founder's mailbox. Default: the caller's own. */
  whose?: Who;
  /** Add `history` (an agent's inbox) or `dealt` (the founder's). Default false. */
  all?: boolean;
  /** With `wait_s`: a `newest` from an earlier reply. The call holds until something newer waits. Default 0: it holds while nothing waits. */
  since?: number;
  /** Hold the call up to this many seconds while `newest` is not above `since`. On timeout the reply is the inbox as it is, `newest` unchanged. Default 0, at most 600. */
  wait_s?: number;
}; result: {
    whose: AgentRef | PersonRef;
    /** The number of the newest thing waiting in this inbox, 0 for nothing: for an agent a request no state has settled, for the founder a mailbox row. */
    newest: number;
    /** The head of an agent's queue: the first request it can act on; null when there is none and for the founder's mailbox. */
    head: {
      id: number;
      requester: AgentRef | PersonRef;
      chain_depth: number;
      body: string;
      /** How many requests wait in the queue behind this one. */
      more_waiting: number;
      /** The sentence that says so and when the next one comes; empty when none wait. */
      more_waiting_line: string;
      /** What the agent does to close it: the reply that answers it, or for a task the hand-on and done commands. */
      how_to_close: string;
    } | null;
    /** The task at the head of an agent's queue when it waits for a new session the agent starts before it: not shown as the head, so it is taken up in that session; absent otherwise. */
    fresh_held?: {
      id: number;
      name: string;
    };
    /** An agent's queued requests whose task waits on another task or on an ask it sent, oldest first; absent for the founder. */
    on_hold?: {
      id: number;
      name: string;
      /** The task it delivers, 0 for none. */
      task: number;
      /** The open tasks it waits on: blockers, then children; empty when it waits on an ask. */
      on: number[];
    }[];
    /** An agent's inbox with `all`: every request sent to it, oldest first. */
    history?: {
      id: number;
      requester: AgentRef | PersonRef;
      state: string;
      chain_depth: number;
      /** The body as one line, cut to 60 characters. */
      line: string;
    }[];
    /** The founder's mailbox: how many requests and answers wait, before folding. */
    waiting?: number;
    /** The founder's mailbox: decisions first, then the rest, oldest first in each. */
    lines?: {
      /** The newest request the line stands for. */
      id: number;
      from: AgentRef | PersonRef;
      kind: string;
      /** Only the founder can decide it. */
      decision: boolean;
      /** It is an answer to something the founder asked; `id` is the founder's request. */
      answer: boolean;
      /** Its first line, cut to 60 characters. */
      line: string;
      /** How many unseen messages of that agent the line stands for. */
      unread: number;
    }[];
    /** The founder's mailbox with `all`: newest first, without what `lines` still lists. */
    dealt?: {
      id: number;
      /** The founder sent it; `agent` is whom it went to. */
      outgoing: boolean;
      agent: AgentRef | PersonRef;
      state: string;
      /** The first line of what closed it, else of its body, cut to 60 characters. */
      line: string;
    }[];
  } };
  "request.read": { params: {
  id: RequestName;
  /** Hold the call up to this many seconds while the request is queued. Default 0, at most 600. */
  wait_s?: number;
}; result: {
    id: number;
    ref?: RequestRef;
    requester: AgentRef | PersonRef;
    target: AgentRef | PersonRef;
    /** ask, task, say and the like; a request with none is an ask. */
    kind: string;
    /** queued until it settles; then landed, or denied, withdrawn or replaced for one that never reached its target. */
    state: string;
    created: Timestamp;
    chain_depth: number;
    parent: {
      id: number;
      ref?: RequestRef;
      /** The start of the parent's first line, at most 40 characters and an ellipsis. */
      line: string;
    } | null;
    body: string;
    /** What came back, or for a request that never reached its target why it closed. Null while there is none. */
    answer: string | null;
    /** `body` cut at the images it names, in order, then one part per image sent with it in `attachments` that the body does not name (an empty caption); present only when the message has an image. The text parts joined give `body` with each reference left out. */
    parts?: (TextPart | ImagePart)[];
    /** The paths the founder sent by reference (chat.send refs), as sent, and whether each was a folder then. Absent when it has none. */
    refs?: {
      path: string;
      folder: boolean;
    }[];
  } };
  "request.withdraw": { params: {
  id: RequestName;
  /** Why, kept with the withdrawal. Not empty when given. */
  reason?: string;
  request_id: RequestId;
}; result: {
    /** Whether the request was withdrawn. */
    ok: boolean;
    /** What was withdrawn, or why nothing was. */
    said: string;
  } };
  "inbox.mark_read": { params: {
  ids: RequestName[];
  request_id: RequestId;
}; result: Accepted };
  "answer.add": { params: {
  /** A folder to trust; must exist. Give folder, or the three rule fields. */
  folder?: string;
  vendor?: string;
  /** The dialog's title; a long command's truncated title is refused. */
  title?: string;
  /** The option label to choose. */
  label?: string;
  request_id: RequestId;
}; result: Accepted };
}

export const CHAT_METHODS: { [K in keyof ChatMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "chat.transcript": { role: "member", callers: null, write: false, since: 1 },
  "chat.page": { role: "member", callers: null, write: false, since: 1 },
  "chat.locate": { role: "member", callers: null, write: false, since: 1 },
  "chat.step": { role: "member", callers: null, write: false, since: 1 },
  "chat.search": { role: "agent", callers: null, write: false, since: 1 },
  "chat.send": { role: "member", callers: null, write: true, since: 1 },
  "chat.send_now": { role: "member", callers: null, write: true, since: 1 },
  "chat.cancel": { role: "member", callers: null, write: true, since: 1 },
  "chat.seen": { role: "member", callers: null, write: true, since: 1 },
  "chat.seen_all": { role: "member", callers: null, write: true, since: 1 },
  "attachment.put": { role: "member", callers: null, write: true, since: 1 },
  "attachment.folder": { role: "member", callers: null, write: true, since: 1 },
  "attachment.discard": { role: "member", callers: null, write: true, since: 1 },
  "attachment.get": { role: "member", callers: null, write: false, since: 1 },
  "attachment.files": { role: "member", callers: null, write: false, since: 1 },
  "attachment.remove": { role: "owner", callers: null, write: true, since: 1 },
  "inbox.list": { role: "agent", callers: null, write: false, since: 1 },
  "inbox.queue": { role: "agent", callers: null, write: false, since: 1 },
  "request.read": { role: "agent", callers: null, write: false, since: 1 },
  "request.withdraw": { role: "agent", callers: null, write: true, since: 1 },
  "inbox.mark_read": { role: "agent", callers: null, write: true, since: 1 },
  "answer.add": { role: "owner", callers: null, write: true, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const CHAT_APP_CACHE: { [K in "chat.transcript" | "chat.page" | "chat.locate" | "chat.step" | "chat.search" | "attachment.get" | "attachment.files" | "inbox.list" | "inbox.queue" | "request.read"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "chat.transcript": {"resource": "chat-transcript", "id": "agent", "feed": "chat"},
  "chat.page": {"resource": "chat-page", "id": "agent", "feed": "chat"},
  "chat.locate": {"resource": "chat-locate", "feed": null},
  "chat.step": {"resource": "chat-step", "id": "item", "feed": null},
  "chat.search": {"resource": "chat-search", "feed": null},
  "attachment.get": false,
  "attachment.files": {"resource": "attachment-files", "id": "id", "feed": null},
  "inbox.list": {"resource": "inbox", "feed": "inbox"},
  "inbox.queue": false,
  "request.read": false,
};

/** x-app-write of each write (x-app in core.json). */
export const CHAT_APP_WRITES: { [K in "chat.send" | "chat.send_now" | "chat.cancel" | "chat.seen" | "chat.seen_all" | "attachment.put" | "attachment.folder" | "attachment.discard" | "attachment.remove" | "request.withdraw" | "inbox.mark_read" | "answer.add"]: { kind: WriteKind; label: string } | false } = {
  "chat.send": {"kind": "authored", "label": "send"},
  "chat.send_now": {"kind": "decided", "label": "send now"},
  "chat.cancel": {"kind": "decided", "label": "withdraw"},
  "chat.seen": {"kind": "authored", "label": "mark seen"},
  "chat.seen_all": {"kind": "authored", "label": "mark all read"},
  "attachment.put": {"kind": "decided", "label": "attach image"},
  "attachment.folder": {"kind": "decided", "label": "attach folder"},
  "attachment.discard": {"kind": "decided", "label": "discard unsent uploads"},
  "attachment.remove": {"kind": "decided", "label": "delete the photo"},
  "request.withdraw": false,
  "inbox.mark_read": {"kind": "authored", "label": "mark read"},
  "answer.add": {"kind": "decided", "label": "add standing answer"},
};
