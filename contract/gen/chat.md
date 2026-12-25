<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# chat methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `chat.transcript` | member |  | `agent`, `limit?`, `task` | `{items, working} & ReadCursor` | `not_found`, `bad_request`, `refused` |  | `chat-transcript` by agent, fed by chat |
| `chat.page` | member |  | `agent`, `before?`, `limit?` | `{messages, items, tasks, from, before, more, working, wrote_at} & ReadCursor` | `not_found`, `bad_request` |  | `chat-page` by agent, fed by chat |
| `chat.locate` | member |  | `request`, `agent?`, `limit?` | `{agent, message, messages, more_older, more_newer, transcript, tasks}` | `not_found`, `bad_request` |  | `chat-locate`, snapshot |
| `chat.step` | member |  | `agent`, `item` | `TranscriptItem` | `not_found`, `bad_request`, `refused` |  | `chat-step` by item, snapshot |
| `chat.search` | agent |  | `agent?`, `query`, `with?`, `since?`, `limit?` | `{messages}` | `bad_request`, `not_found`, `refused` | role | `chat-search`, snapshot |
| `chat.send` | member | yes | `agent`, `body`, `task?`, `parent?`, `quote?`, `attachments?`, `refs?`, `parent_item?`, `delivery?`, `request_id` | `Accepted & {request, receipt, terminal}` | `refused`, `not_found`, `bad_request` | role, state | authored: send |
| `chat.send_now` | member | yes | `request`, `request_id` | `Accepted & {receipt}` | `refused`, `not_found`, `bad_request` |  | decided: send now |
| `chat.cancel` | member | yes | `request`, `confirm?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | settled | decided: withdraw |
| `chat.seen` | member | yes | `agent`, `up_to`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: mark seen |
| `chat.seen_all` | member | yes | `request_id` | `Accepted` | `refused`, `bad_request` |  | authored: mark all read |
| `attachment.put` | member | yes | `name`, `mime`, `bytes`, `offset?`, `upload?`, `data`, `folder?`, `rel_path?`, `destination?`, `terminal?`, `draft?`, `request_id` | `Accepted & {upload, received, attachment, path}` | `refused`, `not_found`, `bad_request` | role, limit, state, unsupported | decided: attach image |
| `attachment.folder` | member | yes | `name`, `draft?`, `request_id` | `Accepted & {attachment}` | `refused`, `bad_request` | role, limit, state | decided: attach folder |
| `attachment.discard` | member | yes | `drafts`, `request_id` | `Accepted & {discarded, kept}` | `refused`, `bad_request` | role | decided: discard unsent uploads |
| `attachment.get` | member |  | `id`, `path?`, `thumb?`, `offset?` | `{mime, bytes, offset, data, done}` | `refused`, `not_found`, `bad_request` | role | not cached |
| `attachment.files` | member |  | `id` | `{files}` | `refused`, `not_found`, `bad_request` | role | `attachment-files` by id, snapshot |
| `attachment.remove` | owner | yes | `id`, `dry_run?`, `request_id` | `Accepted & {removed_from}` | `refused`, `not_found`, `bad_request` | role | decided: delete the photo |
| `inbox.list` | agent |  | `unread?`, `kind?`, `agent?`, `before?`, `limit?`, `wait_s?` | `{items, more} & ReadCursor` |  |  | `inbox`, fed by inbox |
| `inbox.queue` | agent |  | `whose?`, `all?`, `since?`, `wait_s?` | `{whose, newest, head, fresh_held, on_hold, history, waiting, lines, dealt}` | `refused`, `bad_request` | listing | not cached |
| `request.read` | agent |  | `id`, `wait_s?` | `{id, ref, requester, target, kind, state, created, chain_depth, parent, body, answer, parts, refs}` | `not_found`, `bad_request` |  | not cached |
| `request.withdraw` | agent | yes | `id`, `reason?`, `request_id` | `{ok, said}` | `bad_request` |  | not from the app |
| `inbox.mark_read` | agent | yes | `ids`, `request_id` | `Accepted` | `not_found`, `refused`, `bad_request` |  | authored: mark read |
| `answer.add` | owner | yes | `folder?`, `vendor?`, `title?`, `label?`, `request_id` | `Accepted` | `refused`, `bad_request` | unsupported | decided: add standing answer |

### `chat.transcript`

What a seat of an agent did for one task: its replies, tool calls, thinking, prompt cards and session starts, oldest first, with its working state. A task's concurrent work, read the same during it and after it ends. A tool or thinking item carries only what its folded row shows: no `output`, `diff` or thinking text, and a tool's `text` cut to its first line; `lines`, `added` and `removed` say there is output or a file change, and chat.step reads the item whole.

### `chat.page`

One stretch of an agent's chat, whole: its messages, the agent's steps and its own task changes together, with the tasks they name. A chat is cut in parts, each begun by what the agent was given (see `part`), and a page is whole parts, never a piece of one: the newest, or those before `before`, up to `limit` of them or until they hold 400 steps (tool calls, thinking blocks and replies), whichever comes first. The part that reaches 400 is in it whole, and the pages joined are the chat. A part with no message and no step does not count toward the limit. A line's part does not change as older pages are read.

### `chat.locate`

Where a message sits (its msg_ name, a bare hash or its number): its conversation, and the parts of it around the message with their transcript. not_found when the request does not exist or no chat draws it (withdrawn, or never reached its target). The window is whole parts of the chat (chat.page): the one that holds the message, then older ones up to half of `limit` or 200 steps, and newer ones the same. When the request exists and only no chat draws it, the not_found data also carries `from`, `to` and `body` of that request (body as typed, control characters stripped), so a client can say what it was; for a request that does not exist it carries none of them.

### `chat.step`

One tool or thinking item of an agent's transcript whole: its output, file change, thinking text and full text. The item as chat.page gives it, with what that leaves out: a tool item's `output` and `diff` and its whole `text`, a thinking item's `text`. `running` is not said: the transcript's item and its live event say it. An item id that is not one of this agent's tool or thinking items is not_found (what: item).

### `chat.search`

Find messages by text; each hit carries the agent whose chat lists it (the jump is chat.locate). An agent searches only its own messages: `agent` absent is the caller, any other name is refused (gate role).

### `chat.send`

A message to an agent through the daemon's delivery (queued, typed, landed); needs no input hold. With parent, a reply to a message. To a structured agent the request_id is the operation id and the result carries a receipt. From a person (the founder or a member device), to a terminal agent, which takes the person's words mid-turn too, the call answers once the message is typed into its session; other calls on the connection are answered meanwhile. Not typed within 10 minutes, it is taken back (withdrawn) and the call is refused (gate state), and a retry does not send it again. The one exception is a message to a structured agent: its receipt is already the outcome, written or queued behind the turn running there, which the app shows as a queued bubble that chat.send_now and chat.cancel act on; that call answers at once and the message is never withdrawn. An agent's call (hl say, hl reply) answers once the message is written, and it is queued until the target takes it. A message that opens a task answers once the task is written; telling the agent is delivery. A person's message to an agent whose open prompt is a question a call waits on (a Chat session's stream or the hook) answers that question with its words at once, as prompt.answer {text} does, rather than wait behind the turn the question keeps running; of an ask with several questions it answers the one open now. It is kept as the person's line, landed and never delivered (the session has the words as the answer), with `answers` naming the prompt item; the prompt row records the answer and who gave it, and the call answers at once with `request`. A message with attachments, refs, a named image or parent answers nothing and goes as any other, and so does one to an agent whose open prompt is a permission, whose deny is an action, or a prompt no call waits on: it is held as before. The founder's `!` command is never an answer. A person's message to another person's agent, with a task or without, goes to their own seat of it, made on first use, which keeps their chat and serves them on their accounts; their own agent's goes to the agent itself. The founder's (owner's) message whose body starts with `!` (not a Markdown image) is a command, not words; a member's is words: it is kept as a message (landed) but never delivered to the agent, and its command (the body after the `!`, trimmed) starts at once, whatever the agent is doing, in a window of its own beside the agent in its worktree, as shell.open with block "<message id>:1000" would. The call answers once the window is open, with `terminal`; the run is in the message's `runs`. A refusal (no worktree, a host that cannot run, the shells limit) keeps nothing. With attachments, refs, a named image, quote, parent or parent_item it is bad_request. Its agent is not told how it ended: the founder's next message to that agent carries, above its words, each such run of that agent that ended since and no message carried yet (`Before this, the founder ran in your worktree: `<command>`, exit N` and its last 40 rows inside <bash-stdout> tags, or `stopped`), each run once. To a structured agent the result holds `receipt`; to a terminal agent it does not. A repeat (the same request_id and params) returns replayed true and the receipt as it is now, not the first reply, and writes nothing; see x-delivery. A repeat of an operation that was withdrawn is refused (gate state): a retry does not bring back what the person took back. With attachments, the delivered text ends with one path line per attachment, then one per ref (x-attachments). With parent_item the delivered text begins with the reply quoted, each line after `> `, then a blank line, then the body. The quote is the reply's first 300 characters, counted as Unicode code points (not UTF-16 units), with no ellipsis added; the daemon cuts, once, and keeps the same text with the message (ChatMessage.parent_item), so a client draws it without reading the transcript again and the stored and the delivered quote are the same.

### `chat.send_now`

Write a queued message now, ahead of the daemon's delivery order; the request keeps its id and goes on as sent. To a terminal agent, from a person, it answers once the message is typed, as chat.send does, and is taken back past 10 minutes. For a message to a structured agent whose receipt is queued: written to the CLI with priority now, receipt sent. Any other receipt is refused (gate state), including a message written meanwhile. The daemon makes the release atomic with its queue, so a write that has started is never promoted twice. A terminal agent's message is as before.

### `chat.cancel`

Take back a message the person sent, delivered or not. The person's own undo. A message not yet delivered is taken back and nobody is told. To a structured agent a message whose receipt is queued is withdrawn the same way, with no confirm: it was never written to the CLI. A delivered one (receipt sent, confirmed or unknown, or a terminal agent's delivered message) is closed as rejected after confirm, its agent is told to stop and whatever queued behind it moves up. A withdrawn operation is dropped from chat.page and a chat.send of its request_id is refused (gate state). A message the person did not send, or one already closed, is refused (gate state).

### `chat.seen`

Record that the person has an agent's messages in front of them, up to a message number. What it moves: the agent's messages to the person up to up_to leave the FOR YOU list as new (the mailbox's unseen count). Only that list forgets; decisions still count in the summary. An ask raised by a task comment stays open past up_to (task.comment.add says what closes it). A client sends the newest of the agent's messages that has been in view, never merely loaded, so opening a chat clears only what it showed.

### `chat.seen_all`

Record that the person has every agent's messages in front of them, up to the newest message now. chat.seen for every agent that has written to the person, with up_to the highest message number when the call runs, so a message that arrives after the call stays unseen. Unlike chat.seen it marks what the client may not have drawn yet: it is the person's explicit Mark all read.

### `attachment.put`

Upload a file for a message, in chunks; the last chunk returns the Attachment to name in chat.send. See x-attachments. A chunk whose offset is not `received` is bad_request, field offset, and the reply's data says what the daemon holds, so a client that lost a reply resumes from there; the same request_id and params replays as for every write and writes nothing. When received reaches bytes the daemon checks an image type (PNG, JPEG, GIF, WebP) by the first bytes, takes any other file as sent, and answers with `attachment`; a size over 10 MiB, an unsent total over its limit or too many open uploads is refused, gate limit, and the partial upload is dropped. An upload id that is unknown or expired is not_found. With folder, the file is one of that folder's (x-attachments, folders) and the reply's attachment is the folder as it is now; a folder unknown or expired is not_found, what attachment, and one over 2000 files is refused, gate limit. A folder's file is kept as sent: no image check by its first bytes, no 10 MiB cap (only the unsent total), and an empty one is taken as a single empty chunk (bytes 0). Every refusal of a folder's file names its rel_path first, and the daemon logs it. With destination drop (a file dropped on a shell or command window): owner only, as typing there is (refused, gate role); the window must be an open shell or command window of the terminal given (not_found, what terminal, for an agent's own terminal or a handle no such window has; refused, gate state, for a command that has ended or a machine not reached); the file is one, up to 100 MiB (refused above, gate limit, the size in the reason), of any type, never an attachment, and folder and rel_path are bad_request. Its chunks go to the window's machine, the file keeps its own name in a folder of its own there, and the reply has no attachment: the last one has path. It is removed when the window closes (a command window stays after its command ends, until it is closed or run again), and the run's output an agent is told of masks the text of a small one (up to 64 KiB), so the window's own output does not show it; a command can still copy it elsewhere.

### `attachment.folder`

Open a folder attachment that attachment.put then fills file by file, for a dropped folder. See x-attachments, folders. An empty name is bad_request, field name. An agent is refused, gate role, as for attachment.put; more than 60 unsent uploads and folders open at once is refused, gate limit.

### `attachment.discard`

Give back unsent uploads by the draft keys the client made for them. See x-attachments. Deletes the caller's unsent uploads with these keys, even partial uploads and folders, and frees their capacity before answering. A sent or referenced attachment is kept. A key with no matching upload, including another person's key, adds nothing to either count. Each key stays discarded for this person for 1 hour, so a first chunk or a folder arriving later with that key is refused, gate state. A discard leaves no deletion marker on the attachment and emits no attachment.removed event. An agent is refused, gate role.

### `attachment.get`

Read an attached image, a comment's file or a file inside a folder, or a small copy of an image, for drawing. See x-attachments. An id that no longer exists (never put, or kept past its time) is not_found. path reads one file of a folder: a path with an empty, . or .. part, a leading /, or a part that is a link is bad_request, field path, so nothing outside the folder is read; path on an attachment that is not a folder, or naming a directory, is bad_request, field path; thumb with path is bad_request, field thumb; a path the folder does not hold is not_found, what attachment. A folder file's mime is by its ending, else by its first bytes.

### `attachment.files`

List the files of a folder attachment. See x-attachments, folders. An attachment that is not a folder is bad_request, field id; one that no longer exists is not_found. Each file is read with attachment.get and path.

### `attachment.remove`

The founder deletes an image or a comment's file everywhere it is named; dry_run counts the places first. See x-attachments. The file is deleted at once, wherever it is named: in a chat message, a task's brief, a comment or a note, or carried as a comment's file. Every read that names the id then answers as for an image no longer kept, ImagePart and CommentFile with gone: true, and with removed: true as well, so a client tells a deletion from an expiry; attachment.get is not_found. The texts that name it are not changed. ChatMessage.attachments and turn_start.attachments still list the id; a client reads gone and removed from parts. The event attachment.removed goes on the chat and tasks topics. An id removed already is accepted with removed_from 0, so a retried tap is no error; one never put is not_found, what attachment. A dry run writes nothing and keeps no reply under the request_id. An agent or member caller is refused, gate role. Agents are not told: one that was given the path keeps its line, and reading it later fails.

### `inbox.list`

Inbox items; an agent sees its own.

### `inbox.queue`

An inbox as hl inbox prints it. An agent's inbox is the one request at the head of its queue (the oldest queued one whose routing was checked; a say is never the head), and with `all` every request ever sent to it. The founder's is the mailbox folded to one line per agent, a decision keeping its own line, and with `all` the 20 most recent requests to or from the founder that are no longer queued. An agent may list its own inbox and those of the agents it supervises; the founder any. Nothing is marked read: the caller sends inbox.mark_read for the head it showed.

### `request.read`

One request whole, as hl read prints it. Any caller may read any request, with both of its ends named; a request to an agent that the routing table has not passed yet is not_found to that agent. The founder reading one opens it: it is marked read, and when it is one the founder asked, its answer is marked told. A member's device reading it opens nothing. With `wait_s` the call holds while the request is queued; `state` says whether it settled, and a wait that ends with it still queued opens nothing.

### `request.withdraw`

Take back a request of your own before it is delivered, as hl withdraw does. The caller is the requester: an agent's session withdraws that agent's request, and the founder's key withdraws the founder's own. A request that is not the caller's, one already delivered or closed, and an id that does not exist are not errors: the reply has `ok` false and `said` gives the reason.

### `inbox.mark_read`

Mark items read; an id that is not yours is not_found. For the founder, every message of an agent up to the newest id named is read; a decision or a reply owed is never read away, so such an id, and what lies past it, stays unread (refused, gate state, when nothing could be read). For an agent only the head of its own queue can be read, as `hl inbox` does; another id of its own is refused, gate state. An ask raised by a task comment (InboxItem.comment) is read only by naming its own id: reading an agent's messages past it leaves it open.

### `answer.add`

Save a standing answer: a folder to trust, or a dialog rule (vendor, title and label). Blank fields add nothing; a half-filled rule is refused. Founder because the dialog-rule store and trust are the founder's alone: an agent that could write them could answer its own dialogs. A dialog rule (vendor, title, label) is refused, gate unsupported, and nothing is saved, because the daemon answers no dialog (x-dialogs); a folder is saved.

