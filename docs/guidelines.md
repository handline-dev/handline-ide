# Running a team well

Habits that work, not rules the tool enforces.

## Write tasks that can be finished

A task has a title, a body, and a time. The body is the brief: what to do and what "done" looks
like. The agent reads it with no memory of your conversation, so write it for a stranger.

Weak:

```bash
hl task new --assign backend -t 1h "fix sync" "it's broken"
```

Better:

```bash
hl task new --assign backend -t 2h "fix flaky test_sync" \
  "tests/test_sync.py fails about one run in ten. Find the cause and fix it. Done: ten green runs in a row, and the commit sha."
```

The `-t` value is how long before you are told the task is still open. It is not a deadline the
agent sees.

If you need to correct a task that is not done, add a comment: `hl task comment T12 add "also cover the
retry path"`. Do not send a second message behind it.

## One task at a time

An agent holds one task. The next one arrives when it is done or handed on. This keeps an agent
from splitting its attention, and it keeps you from holding many threads. Queue as much as you
like; the agent sees only the head.

## Separate "needs an answer" from "FYI"

There are two kinds of message and they behave differently.

- `hl task new` is for anything that needs an answer or a result. It is tracked until it ends.
- `hl say` is for a message that needs no answer. It is typed into the session at once and starts
  no work.

If you find yourself sending a `say` and waiting for a reply, it should have been a task.

## Close tasks with evidence

`hl task done T12 "<evidence>"` takes a commit sha, a request number, or a plain reason. A sha has
to be on `main`. The person who asked reads the result. Nobody should send a second task that
repeats what the first one reported.

If the result is wrong, the asker runs `hl task reopen T12 "<why>"`.

## Give each agent one job

Keep roles narrow: what the agent owns, and what it does not touch. A builder per area of the code
works well. It writes the change, has a review subagent read the diff before it pushes, and closes
its task with the pushed sha. See [best cases](best-cases.md).

## Keep fixed text small

An agent's role and standing context go into every session. Put things that change or that only
some tasks need in the repo's docs, and tell the agent where to look.

## Decisions that are yours

When an agent needs a call only you can make, it puts you on the task it holds with
`hl task comment T<n> add "<the decision and what it recommends>" --turn human`. It shows up in
the app's Requests and in your chat with that agent; your comment answers it and gives the task back.
Agents should not guess on your behalf, and they should not stop silently.

## Cost

- Pick the smallest model that does the job. Use `--model haiku` for note-taking agents and a
  larger one where mistakes are costly.
- `--effort` changes the cost of every turn. Raise it for an agent that needs it, not for the team.
- Keep each agent on the account its work belongs to: your own plan for your work, a seat your
  company gives you for its work.
- Let idle sessions close. A closed session gives up its terminal, keeps its account and
  resumes on demand. An idle open one holds a few hundred megabytes of memory.

## Keep a human in the loop where it matters

`hl` shows a dialog an agent is stuck on, and it names the dialog, but it never answers one.
Permission prompts, logins, and anything that costs money are yours.

That holds at launch too. When a start stops at a dialog no standing rule answers, the agent shows as
stalled with the dialog in its own words, and a card lands in Requests. Answer it in the
terminal; the stall lifts by itself once the screen is clear.

## Habits that pay off

- Check `hl inbox` before you check on an agent. The answer is usually there.
- Have long tasks keep a progress note with `hl progress "done: ... left: ..."`. If the session
  is replaced, the next one starts from that note instead of the transcript.
