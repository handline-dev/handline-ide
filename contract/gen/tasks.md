<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# tasks methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `tasks.list` | agent |  | `owner?`, `acting?`, `reporter?`, `from?`, `state?`, `tags?`, `parent?`, `under?`, `request?`, `my_requests?`, `decided_since?`, `ids?`, `before?`, `order?`, `cursor?`, `limit?`, `all?`, `everyone?`, `my_turn?`, `reason_gaps?` | `{items, more, reason_gaps, next} & ReadCursor` |  |  | `tasks`, fed by tasks |
| `task.get` | agent |  | `task` | `TaskDetail & ReadCursor` | `not_found` |  | `task` by task, fed by tasks |
| `task.history` | agent |  | `task` | `{task, rows}` | `not_found`, `bad_request` |  | `task-history` by task, snapshot |
| `task.time` | agent |  | `task` | `{task, start, end, segments, estimate, expected, box} & ReadCursor` | `not_found`, `bad_request` |  | `task-time` by task, fed by tasks |
| `task.pr` | member |  | `task` | `TaskPR \| null` | `not_found`, `bad_request` |  | `task-pr` by task, snapshot |
| `task.changes` | member |  | `task`, `commit?`, `files?` | `{task, commits, commit, files, diff, sections, truncated, left_out}` | `not_found`, `bad_request` |  | `task-changes`, snapshot |
| `task.file` | member |  | `task`, `repo`, `commit`, `path`, `from`, `to` | `{lines, total, from, to}` | `not_found`, `bad_request` |  | not cached |
| `task.new` | agent | yes | `owner`, `reporter?`, `title`, `body?`, `time_box?`, `parent?`, `no_parent?`, `request?`, `this_device?`, `duplicate_ok?`, `blocked_by?`, `watch?`, `priority?`, `estimate?`, `tags?`, `say?`, `expects?`, `ui?`, `draft?`, `lines?`, `covers?`, `request_id` | `Accepted & {task}` | `refused` | duplicate_title | authored: new task |
| `task.handoff` | agent | yes | `task`, `to`, `note?`, `files?`, `branch?`, `summary?`, `before?`, `why?`, `now?`, `no_screen?`, `answers?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | not from the app |
| `task.turn.pop` | agent | yes | `task`, `outcome`, `note?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | decided: give back |
| `task.done` | agent | yes | `task`, `evidence?`, `request?`, `repo?`, `reason?`, `branch?`, `commit?`, `shots?`, `answers?`, `request_id` | `Accepted & {gate}` | `refused`, `not_found`, `bad_request` | open_children | authored: mark it done |
| `task.reopen` | agent | yes | `task`, `note?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: reopen |
| `task.progress` | agent (only agent) | yes | `task?`, `note`, `done?`, `total?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | not_self | not from the app |
| `task.begin` | agent | yes | `title`, `body?`, `message`, `priority?`, `expects?`, `why?`, `request_id` | `Accepted & {task}` | `refused` |  | not from the app |
| `task.start` | agent | yes | `task`, `request_id` | `Accepted` | `refused`, `not_found` |  | not from the app |
| `task.seen` | member | yes | `task`, `upto?`, `request_id` | `Accepted` | `not_found`, `bad_request` |  | authored: mark seen |
| `requests.seen_all` | member (only member, owner) | yes | `workspace?`, `request_id` | `{accepted, said, replayed, marked}` | `bad_request` |  | decided: mark all read |
| `settled.get` | member |  | none | `{settled, settled_since}` |  |  | not cached |
| `requests.view` | member |  | `decided_limit?` | `RequestsView & ReadCursor` |  |  | `requests-view`, fed by for_you |
| `task.comment.add` | agent | yes | `task`, `text`, `now?`, `reply?`, `revises?`, `turn?`, `done?`, `owner?`, `later?`, `from?`, `page?`, `files?`, `request_id` | `Accepted & {comment}` | `refused`, `not_found`, `bad_request` |  | authored: add comment |
| `task.comment.recipients` | agent |  | `task`, `text`, `now?` | `{recipients}` | `not_found`, `bad_request` |  | `comment-recipients`, fed by tasks |
| `task.comment.edit` | agent | yes | `task`, `comment`, `text`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: edit comment |
| `task.comment.delete` | agent | yes | `task`, `comment`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: delete comment |
| `task.send_now` | member | yes | `task`, `request_id` | `Accepted` | `refused`, `not_found` |  | decided: run this one now |
| `task.queue` | agent | yes | `tasks`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: queue |
| `task.draft` | agent | yes | `tasks`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: move it back to draft |
| `task.merge` | agent | yes | `into`, `tasks`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: merge |
| `task.release` | agent | yes | `task`, `to?`, `reason?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: release |
| `task.request` | agent | yes | `request`, `title?`, `owner?`, `request_id` | `Accepted & {task, existing}` | `refused`, `not_found`, `bad_request` |  | decided: make a request |
| `task.wait` | agent | yes | `task`, `watch`, `then?`, `time_box?`, `request_id` | `Accepted & {gate}` | `refused`, `not_found`, `bad_request` |  | not from the app |
| `task.discard` | agent | yes | `task?`, `tasks?`, `reason?`, `reasons?`, `confirm_request_work?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` |  | authored: discard |
| `task.board` | agent |  | `everyone?` | `{mine}` |  |  | `board`, fed by tasks |
| `task.places` | member |  | `task` | `{can_move, wait_reason, wait_cause, shared, chosen, automatic, edits_may_stay, places}` | `not_found`, `bad_request` |  | `task-places` by task, fed by tasks |
| `task.move` | member (only member, owner) | yes | `task`, `from`, `to`, `now?`, `request_id` | `{accepted, action}` | `refused`, `not_found`, `bad_request` | role, state, device | decided: move task |
| `task.move_now` | member (only member, owner) | yes | `task`, `request_id` | `{accepted}` | `refused`, `bad_request` | role, state | decided: move task now |
| `task.move_cancel` | member (only member, owner) | yes | `task`, `request_id` | `{accepted}` | `refused`, `bad_request` | role, state | decided: cancel task move |
| `task.edit` | agent | yes | `task`, `owner?`, `reporter?`, `title?`, `body?`, `evidence?`, `time_box?`, `priority?`, `estimate?`, `blocked_by?`, `unblock?`, `parent?`, `no_parent?`, `request?`, `no_request?`, `add_tags?`, `remove_tags?`, `request_id`, `pr?`, `pr_repo?`, `lines?`, `covers?` | `Accepted` | `refused`, `not_found` |  | authored: edit |
| `task.ok` | agent | yes | `task`, `comment?`, `note?`, `ready?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | settled | decided: Approve |
| `task.redo` | member | yes | `task`, `note?`, `images?`, `to?`, `ready?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | settled | decided: Send back |
| `lesson.add` | agent (only agent) | yes | `text`, `task?`, `about?`, `said?`, `request_id` | `Accepted & {id}` | `refused`, `not_found`, `bad_request` |  | not from the app |
| `lesson.merge` | agent (only agent) | yes | `ids`, `text`, `about?`, `said?`, `request_id` | `Accepted & {id}` | `refused`, `bad_request` |  | not from the app |
| `lessons.list` | agent |  | `agent?`, `owner_rules?` | `{agent, items, bytes, cap}` |  |  | not cached |
| `lesson.remove` | owner | yes | `id`, `request_id` | `Accepted` | `not_found`, `bad_request` |  | authored: remove a lesson |

### `tasks.list`

Task rows. Newest id first. To read every task, call with `all: true` and `limit: 200`, then again with `before` set to the smallest `id` of the page before, until `more` is false: nothing is skipped or repeated, because a page is the rows with an id below `before`. The caller's own scope still applies (its own tasks for an agent, unless `everyone`).

### `task.get`

One task with body, delivery history and linked events.

### `task.history`

Every change to a task, newest first: one row per field changed, with who made it, the value before and after, and when. It is read from the events each task write keeps in its own transaction, so it is never edited or deleted; a fix is a later row. A deleted comment's words stay in it. Anyone may edit a task (task.edit); this history is what makes that safe to undo by hand.

### `task.time`

Where a task's time went, from its opening to its end (or now): segments in order that cover it with no gap or overlap, and the split of its time box. Read from what the daemon already records (the task's state events, its turns, its blockers and children, its asks of the founder, its acting agent's parks and starts); nothing is timed twice. Where two causes overlap, the stretch shows one, in this order: waiting on the founder, blocked by a task, waiting on another agent, queued, at an account's wall, starting, working.

### `task.pr`

A task's pull request as its host has it now: where it stands, the checks that failed by their latest run, the review's decision. null for a task that names none (Task.pr). The daemon reads it with the gh CLI's own login on the machine it runs on and keeps the answer about a minute; a gate on the same pull request and its branch's verdict in worktrees.list come from the same read. What could not be read is said in unavailable, never left out.

### `task.changes`

What a task changed in code: its commits, the ones the daemon recorded at its finish (a handoff to the land_by agent, a done: the finishing agent's branch, its commits off the default branch that are not another task's), found by their sha, or, once a rebase, an amend or a conflict fix gave one a new sha, by its author date, email and subject, which those keep, in the repo of its owner's workspace (every agent's repo when the owner is no agent): on origin/<default branch> (landed) and on any local branch not on it, so every agent's worktree branch is seen. A change that is on two branches (a rebased copy) shows once: the landed copy, else the newest. With `commit`, the files and diff are that commit's; without, the whole task's: one range when the commits follow each other in one repo, else each file's changes from each commit in turn. The diff holds only the files asked for in `files`, so a view loads each file's diff when it needs it.

### `task.file`

Read lines of a changed file at the right-hand commit named by task.changes. Only files in that task's diff section may be read.

### `task.new`

Create a task. The founder or a member device opens one for an agent only, and it opens queued. An agent owning it to `human` is refused as task.handoff does; a task begun from the founder's message answers to the founder (task.begin). The owner may not be the caller: a task an agent takes on itself is begun from the founder's message (task.begin). An agent may not open a task owned by human: the task is the agent's, and the founder's decision is a turn on it (task.comment.add with turn human).

### `task.handoff`

Hand a task to another agent. Anyone may hand an open task on, not only its owner (the asker takes a task back so). It moves who acts on the task: its owner, or with turns open the agent of its top turn; it is refused to an agent that is the owner below the turns or already has a turn on it. task.history's row names who made the move (by). An agent's handoff to `human` adds the note as a comment and puts the founder's turn on it (Turn.comment), as task.comment.add with turn human does; it needs a note. The task stays the agent's and waits on the founder. The founder may hand a task to `human`. A story's sub-task (opened as a draft) that its assignee hands to its workspace's land_by agent does not go there: it is Ready for the founder (TaskDetail.review), the note a comment carrying the result with any files and the founder's turn on it, until task.ok hands it on or task.redo sends it back; it needs a note. That holds until the founder's newest verdict is OK. While it is Ready, an agent's handoff of it is refused, save the agent that made it handing it to the land_by agent again with another change: that replaces the Ready (a new task_ready on the new note, the founder's turn moved to it, the old comment kept), never with an automatic approval; the same change is refused ("this result is already the one Ready").

### `task.turn.pop`

End the top turn on a task: pass, or send it back with why. By the agent of the top turn or the founder. The turn comes off and the one below acts again: an agent gets the task at the front of its queue, with the note as a comment. A pass of a turn pushed with on_pass done closes the task with its evidence through the usual done gates instead; when a gate refuses (open children), the turn still comes off and the refusal is added to the note. While human is on top, the founder's comment on the task (task.comment.add) is a pass with the comment as its note, and the founder's give back is a pass with none. On a task Ready for the founder (TaskDetail.review.ready) neither passes: their give back is refused ("T<n> is Ready for you: answer it with Approve or Send back"), and their comment leaves the turn on and is told to the agent below it.

### `task.done`

Finish a task with evidence. Exactly one of evidence, request or reason-with-evidence; none or two is bad_request. A commit and shots are optional, for any task; when given they are kept with the task (task.get result). A done by the assignee, the owner (who the task answers to, the opener unless another is named) or the founder closes the task: nothing waits on an accept. When an agent finishes a new request story with given work open and no other waits, it ends the story's own part, keeps its result, and releases work of the same request waiting for that part. The story waits for the given work, then returns to its agent to close with the result of the whole. Drafts do not hold it. A person cannot finish it while given work remains. New given work reopens a closed story without reopening its own part; a discarded story refuses work. The founder's done with evidence words on a task they own whose card still waits on them closes that card with the words, so the asker is told; the words decide nothing more. It says `T<n> decided`. The agent acting on the task (Task.acting) may close it as its assignee may. A done clears its turns and tells the agents that held them. An agent's done whose evidence words link to exactly one pull request of the GitHub origin of the folder of the agent acting on the task, with no commit or shots, does not close the task: what would refuse the done its merge makes (open children, blockers, a review the workspace asks for) refuses it now; else it opens the gate task.wait then done opens on that pull request until landed, so the merge closes the task with its commit and red CI, changes asked or a close give it back; it says the gate, and result.gate is its id. Where GitHub is not set up the done closes the task now and says so.

### `task.reopen`

Reopen a done task: anyone may, with a reason the opener and assignee are told. A discarded task comes back as a draft, to be queued again. A reopened task goes to its owner with no turns.

### `task.progress`

Record progress (hl progress): on a task, or with no task on the caller's request in progress, else the task it holds, else the agent, even when it holds no task.

### `task.begin`

Start a task the founder told the caller to do, without approval: opened for the caller, linked to the founder's message, and answering to the founder (its reporter is human).

### `task.start`

Pick up a task as the caller's current one.

### `task.seen`

Record that the founder has a task in front of them: its comments up to a number, and its result when it has ended. What it moves: the founder's read marker for the task (a named cursor, task_seen:<person>:<task>), which only goes forward. Task.unread and Task.first_unread count the comments above it. It never reads away something that is waiting for an answer (a question to the founder, a decision, a permission request): those end only by answering. A task with no marker counts from a floor set once when the daemon first ran this version, so comments from before it do not show as new. On a task that has ended it also marks the result seen, so it is no longer new in requests.view, whatever upto says; a task reopened and ended again is unseen again. A client calls it when the task page opens, and again when a new comment arrives while the page is open and in view. It sends the tasks feed event, so every device updates.

### `requests.seen_all`

Mark the person's ended requests seen. Marks the caller's currently ended requests as seen, as in requests.view Done. A workspace limits the action to requests whose last agent is in that workspace. Requests that end later remain unseen; questions and decisions waiting for an answer are not changed.

### `settled.get`

Whether every agent of the daemon has stopped, for a device that gathers its notices to show them then. An agent is busy while a turn runs or its session starts or restarts, while it is ready for a queued task, and while a request or message to it has not reached it. One waiting on a person, walled by a usage limit, paused or off is not busy. The daemon decides it, as one answer for all its agents. A change of the answer is a for_you.settled event, so a client reads this once and follows the event; the answer is read again on a reconnect.

### `requests.view`

The whole Requests tab in one reply: the founder's turn, the machine's alerts, the rows put off, what they decided, and the counts. The daemon decides every section and counts it; every surface shows those counts. Any change to what it answers is an event on the for_you topic (for_you.opened, for_you.closed, else one for_you.changed), and the one that ends a change carries what changed in it at decided_limit 10 (RequestsChange): a client patches its answer in place and reads it again only on a gap or when a row it is to keep is not in its answer. No notes: an `@human` comment shows in its agent's chat, and a daemon notice is a for_you event.

### `task.comment.add`

Add a comment; anyone may. It is told only to an agent that has to act on it: one that names agents as @name is told to those only; one that names no one is told to the task's assignee (its holder) and, when the founder wrote it on a task no agent holds, who the task answers to (its reporter, else its opener); with now every one of those readers, mid-turn too. The founder's comment that gives their turn back, or asks on a task Ready for them, reaches the agent below their turn unless it names only other agents. It is never told to its writer. task.comment.recipients says who will be told before posting. The founder is told by one inbox line per request (a task made from their message, task.request) while it stays unread, counting the agents' new comments. A reader at its prompt is told at once and a reader mid-turn at the end of its turn. comment.edit and comment.delete are told the same way. A temp at work on the task writes no comment: its words go to the agent it stands in for (with turn, as that agent's turn) and the result carries no comment. A comment asks the founder nothing unless it carries turn human: that is their turn on the task. One whose first word is `@human` is news for them: it moves no turn. A person's comment that names another person on the board (@handle) puts that person's turn on the task, the comment its ask, as turn human does; an agent's naming a person, a person's naming themself or the person whose question they answer, and a comment with turn or a new assignee, on a task Ready for its person or waiting on a run proposal, moves no turn. An agent's comment that names a task (T<n>) that does not exist is refused, the refusal giving the newest task number. While human is the top turn (Task.acting), the founder's comment passes that turn, the comment its note (task.turn.pop), except one that names only other agents or names other people (it asks them and the turn stays), and except on a task Ready for them (TaskDetail.review.ready): there it is a question told to the agent below the turn, the task stays Ready, and a turn with it is refused. With turn, the comment also puts `turn` on top of the task in the same transaction and is that turn's message (Turn.comment): by the agent acting on the task or the founder (on an agent's draft with no turn, the agent that answers for its opener may put a person's turn on it), refused as a turn is when `turn` is the owner or already has a turn, the task carries 3 turns, or it is ended. An agent is delivered the task with the comment; human is not delivered to: the task waits on the founder (requests.view, my_turn), no agent is alarmed and its time box starts again when the turn ends. While the founder's turn is on top, the agent below adding another comment with turn human moves that turn to the new comment. A person's turn on a draft leaves it a draft, and no request of theirs (for_you, requests.view) until it is queued; their comment passes it back to the draft's opener with a notice, nothing delivered, and Run (task.queue) clears it.

### `task.comment.recipients`

Who a comment would be told to, before it is posted: the rule task.comment.add uses, computed without writing anything. Given the task, the comment text, and whether it would be sent now, returns one row per agent task.comment.add would tell, each with why: `asked` (the text names it as @name; a comment that names someone is told to those only), `assignee` (the task's holder, told of a comment that names no one, and of the founder's naming no other agent that gives their turn back or asks on a task Ready for them) or `owner` (who the task answers to, when the comment is sent now or is the founder's on a task no agent holds, and the agent a temp holding the task stands in for, of the founder's comment) or `last_writer` (the last agent that commented on the task, for the founder's comment naming no one on a task they hold). An agent that fits several is named once, by the first of asked, last_writer, assignee, owner. The caller is the writer and is never listed; one that names no one on a task an agent holds returns the holder only; the founder's on a task they hold returns the last_writer, or nothing when no agent wrote there. The founder's comment that passes their turn is told by who holds the task after it.

### `task.comment.edit`

Edit a comment: its author or the founder. An edit that drops `@human` withdraws an ask the comment opened (task.comment.add).

### `task.comment.delete`

Delete a comment: its author or the founder. Deleting a comment withdraws the ask it opened (task.comment.add).

### `task.send_now`

While new work is paused (daemon.pause), give this one queued task to its agent now, as one the founder sent: it is told, and its agent starts or wakes for it as for a person's message. The pause stays and holds the rest. Refused when nothing is paused, or when the pause is not what holds the task: it is not queued, not for an agent, or already told.

### `task.queue`

Approve draft tasks to run: anyone may; each task's opener and assignee are told, and a turn its opener put on it is cleared.

### `task.draft`

Send queued or doing tasks back to draft: anyone may; each task's opener and assignee are told. A holder working the task is told to stop and moved on to its next task, and commits or changes it left in its worktree are kept in a comment on the task. A draft clears the task's turns, telling the agents that held them: it goes back to its owner.

### `task.merge`

Fold tasks into one: the kept task takes their titles, requests and sub-tasks; anyone may, and the opener and assignee of each are told.

### `task.release`

Take a doing task back to queued or draft: anyone may, with a reason the opener and assignee are told (and the founder, for a task begun on their message). With turns open (Task.turns): by the top turn's agent or the founder it is a send_back of that turn with the reason (task.turn.pop); by anyone else, the owner too, it is refused: the top turn is popped first.

### `task.request`

Make a founder's chat message a request: a task the founder opened (opened_by the person's key), owned by the lead the message was sent to. The message is its brief, with the images it was sent with; no comment is written in the founder's name, and the task's timeline has no row for that message. A message converts once; a second call returns the task already made from it. The founder, or the agent the message was sent to, may call it.

### `task.wait`

Make a task wait on outside state: a gate on watch (as task.new with owner gate), the task blocked by it and, when doing, released, all in one write, so the task never waits on a gate that blocks nothing. The task comes back to its holder's queue when the gate opens. A watch on a pull request also names it as the task's (Task.pr, Task.pr_repo), in the same write. With then done the gate closes the task when it passes, in place of giving it back. The wait blocks the task whoever acts on it: the slot freed is the acting agent's (Task.acting).

### `task.discard`

Throw away a task that is not done: anyone may, with a reason the opener, assignee and asker are told. A request still open on it refuses an agent; the founder's discard withdraws each open request and tells its target. A person's discard of a request also discards its open work when confirmed; an agent's discard of a request with open work is refused. tasks in place of task discards a batch in one call, all or none, with one discard_batch event: the one task_batch card in the caller's chat. A request that already landed in its agent's session does not refuse the task's asker or the founder: the task is discarded, that request closes with it and its holder is told why; anyone else is refused. A discard clears the task's turns and tells the agents that held them.

### `task.board`

The caller's open tasks, and who holds each now. The founder's board is the tasks the founder owns.

### `task.places`

Where the caller may have a task's work run, answered by the rules task.move goes by, so a menu made from it offers nothing the move refuses.

### `task.move`

A person moves an assigned task to another permitted machine, takes it over when its machine is offline, or sends a task waiting for its agent or a helper to a helper on a chosen machine. Started work resumes from the copied commit and handoff. When its old machine is online, Handline tries to carry its uncommitted edits too; the task note says what came along or stayed behind. Ignored files, secret paths, and new files over 10 MiB stay behind. Waiting work starts from its last copied commit, or fresh when it has none. to automatic takes away the person's choice on this task: a started one stays where it is and its later sessions start there, one not started is placed when it starts, and one whose device is offline or gone moves to the first device that can take it. to equal to from, when no person chose it, keeps it there as their choice and moves nothing. The agent's own pick is not changed by this method, but a task set to automatic no longer goes by it: it is placed as if there were none, until a person chooses a device for it. A move is an action: a retry with the same request_id returns the same action, and a second move waits for the first to end.

### `task.move_now`

Tell a task move waiting for a turn to stop that turn and continue with its handoff. A move already past waiting is refused. Concurrent Move now and Cancel requests settle in the order they are recorded; only one can win. Only the person who began the move, or an owner, may say either. action.cancel cancels a move too, while it waits.

### `task.move_cancel`

Cancel a task move while it waits for the turn. Once stopping starts it is refused. Concurrent Move now and Cancel requests settle in the order they are recorded; only one can win. Only the person who began the move, or an owner, may say either. action.cancel cancels a move too, while it waits.

### `task.edit`

Change a task: owner (an agent giving it to `human` is refused, as task.handoff does), reporter, title, priority, body, result and time box, by anyone (the body at any state, a closed task included; the time box until it is delivered), except the result, which only the founder changes. Waiting on other tasks is added (blocked_by) or removed (unblock) with it. It moves under another task (parent) or to the top (no_parent). Its opener or the founder sets or clears the founder request it serves (request, no_request). Never silent: the opener and assignee are told (a move tells the old and new parent's owners one line each), and the edit is kept with who made it. A new owner (assignee) moves who acts as task.handoff does: with turns open it replaces the top turn's agent; an agent's owner `human` puts the founder's turn on. blocked_by and unblock block the task whoever acts on it: the slot freed is the acting agent's (Task.acting).

### `task.ok`

"Approve": the founder's verdict on a story's sub-task that is Ready. Their turn on it comes off and it is handed to the land_by agent it waited for (TaskDetail.review.land_by), with the agent's result as the note, as the agent's own handoff would have been. A task_verdict event (ok) records it. Its assignee, or the agent that made it Ready, records it so from the founder's comment it names (comment): the same verdict, which also keeps the agent (by) and the comment (evidence), and TaskDetail.review.ok_from shows it. Refused (`refused`): a task that is not Ready now (never finished, or already answered); an agent caller with no comment, one that neither holds nor made the task Ready, a person who is not on the board, and a comment that is not from a person on the board or came before the newest Ready; a ready that is not the newest Ready's comment ("a newer result came: look again").

### `task.redo`

"Send back": the founder sends a story's sub-task that is Ready back to its assignee, optionally with a note kept as their comment. A task_verdict event (redo) records it, and TaskDetail.review.redo counts them. The agent's next finish is Ready again. Bad request (`bad_request`, field note): no note. Refused (`refused`): a task that is not Ready now; an agent caller (gate role); a ready that is not the newest Ready's comment ("a newer result came: look again").

### `lesson.add`

An agent keeps one thing it learned (from a Send back, on task): its next sessions start with it in their launch prompt. With about founder, it adds a preference to the owner's rules, which agents receive according to rule scope. Writes a `lesson` event on the task. Refused (`refused`) when the lessons would pass their 3 KB limit (the prompt section; the founder's have their own): merge similar ones first with lesson.merge; or when said is not the founder's. Not found: no such task.

### `lesson.merge`

An agent replaces two or more of its live lessons (or with about founder, of the founder's) with one: they are kept, marked merged into it; its task is the newest source's that names one. Refused (`refused`): an id that is not one of the caller's live lessons, or a merge still past the 3 KB limit.

### `lessons.list`

An agent's live lessons or a person's preferences, oldest first, and how many of the limit's bytes they take.

### `lesson.remove`

The founder removes one of an agent's lessons; it is kept, marked removed with who and when. Not found (`not_found`, data.what `lesson`): no live lesson of that id.

