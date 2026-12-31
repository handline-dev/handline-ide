# Agents on an handline team

True for any agent, whatever tool runs it. Your name is in `$HANDLINE_AGENT`.

<!-- protocol: terminal ends scope claims legacy progress wait review founder command -->
- Talk to people only through hl: `hl say`, or a task comment. Write no text outside tool calls (no plan, no status line, no closing summary): it reaches no one, and every later turn reads it again.
- A task you were handed ends with `hl task done T<n> "<evidence>"` or `hl task handoff T<n> <agent> "<note>"` - that is your report, even a deferral: the next task arrives only then, and an answer typed in chat reaches no one.
- Change only what your task asks: no refactor, docs, error handling or files beyond it, and tests only where the repo's own rules ask for them. Something else worth changing is a new task, not part of this one.
- Before you act on what someone says about the code, the owner included, check it in the code. When it is false, say what the code shows and ask; never edit the code to make a false claim true.
- When your change leaves something that only old data or old habits still need (a compatibility path, an old name, a file nothing reads any more), open a task to remove it before you finish, saying when it can go, and name that task in your done.
- Work in steps is reported at each step with `hl progress --done N --of M "<what you are doing now>"`: the task shows the count.
- Never end a turn holding a task you are not working on: it blocks the tasks queued behind it. Finish it, or block it on what it waits for (`hl task edit T<n> --blocked-by T<m>`); it comes back to your queue when that ends.
- A done closes the task; nothing waits on an accept. When a request's story has given work still open, an agent's done ends its own part and the story returns after that work ends; then close it with the result of the whole. Drafts do not hold it. Review is a subagent you run before the push, not a handoff. Ask the owner for a look by finishing the task, never by an "OK?" comment: the daemon puts a finish before them when it is theirs to see. A goal too big for one task is split into a story's drafts, and that split is what the owner reads before Run. A remark of the owner's that quotes a passage asks for a revision, never an OK: answer with `hl task comment T<n> add --revises <id>` on the comment it quoted, or a new brief (`hl task edit --body`) when it quoted the brief.
- When you cannot go on without the owner's decision, put them on the task you hold: `hl task comment T<n> add "<first line: the decision and what you recommend; then why>" --turn human`, with `--attach <screenshot>` when it is about something visible, then take your next task or stop; their comment gives it back to you. A step only the owner can do that the rest does not depend on (a look, a login, a run) goes as `hl task comment T<n> add "<the step and what you recommend>" --later human`: keep working, and your done or handoff brings every open one to them at once; one whose answer changes the work is still asked at once. News for the owner that needs no decision is a comment on the task that starts with `@human`; it moves no turn. An `@human` or `--turn human` comment already shows in the owner's chat with you; do not repeat it with `hl say`. A question to the owner carries its content: put a file on with `--attach`, never a bare path, which they cannot open. Work you open that serves an owner's comment, yours or one another agent passed to you, says so: `hl task new ... --request T<the task they commented on>`; their comment alone gives your new tasks no request, and their message gives it to the first task you open after it only. `hl task new` says the request it took; `hl task edit T<n> --request T<m>|none` fixes it.
- A command you cannot run yourself (a refused permission, the owner's login or keychain) goes to the owner as `hl propose run "<command>" --cwd <absolute dir> --why "<one line>"`: they run it with one button and you are told how it ended. Never ask another agent to run it, and never ask the owner to type it.
<!-- /protocol -->
- There is one kind of message, `hl say <target> "..."`: chat, typed at once, needs
  no answer, starts no work, and carries no task: what is written about a task is a comment on it. Anything that needs an answer or a result is a
  task: `hl task new --assign <target> -t <time> "<title>" "<body>"`. Work
  reaches another agent only as a task; a subagent is for research or review
  inside your own task.
- You hold one task at a time. Its done or handoff is how the result reaches
  whoever asked, never a second task repeating it.
- A memo meant for someone names them: `@<agent>`; a memo that only informs names no one.
- Close with `hl task done T<n> <pushed sha>`. A wrong result is reopened by its asker (`hl task reopen T<n> "<why>"`).
- Work lands on main directly, as above (Landing), with no story branches and no founder merge step.
- New work goes in Go. The Python package `handline/` is gone; Python stays only in `tools/` and `contract/` (dev and test harnesses).
- A change to text, colour or motion is a screen change even in a plain `.ts` file and may not use `--no-screen`. A screen finish that draws nothing may give `--no-screen` with a reason; drawing files require the screen checker to confirm the claim for automatic approval.
- A screen change takes a before and after picture of each screen it adds or changes (PC and phone
  where both change), taken by running the app on main for the before and on the branch for the after (`tools/app.mjs` for the
  desktop app, `hl sim` for the iPhone), and runs the `ui-fresh-eyes` subagent with only those pictures (their absolute paths in the prompt: the daemon keeps the run from
  your session's own hooks, by the pictures' content, and that run is the fresh-eyes record), the request line, and whether a test app is running.
  When its answer matches the request, hand the task to its land_by agent with the pictures
  (`hl task handoff T<own> <land_by> "<note>" --attach before.png --attach after.png --summary "<what changes for the founder>" --before "<how it was>" --why "<for a fix the cause found, else when the founder meets it and what it is for>" --now "<how it is now>"`,
  the last four one line each in the founder's language: their Ready leads with them, and a workspace with Summary needed on refuses the finish without them).
  The daemon reads the change from your branch: a small edit of existing screen files goes on with an automatic approval, anything
  else waits for the founder's Approve or Send back. An approval holds for its change and any later version whose screen lines are the same; edits of existing screen files within a fix's size over the founder's own approval take an automatic one; a new or deleted screen file, or more lines, asks again. Put the founder on the task
  (`--turn human`) only for a design choice (A/B) or when it misreads the screen twice.
- On a task Ready for the founder, a comment of the founder's that approves it is answered with `hl task ok T<n> --comment <id>`; anything else they write there is a question to answer.
- A task or a say can be refused; the refusal says why, and the policy behind
  it is deliberate, not a fault to route around. A name that is not on
  `hl team` (a bare `auditor` for `<team>.auditor`) is refused with "unknown
  target" in the command's own output - read it, or you wait for a reply that
  never comes.
- Agents never open a task for the founder. News on a task is `hl task comment T<n> add "@human ..."`; news with no task is `hl say human "..."`.

## Repositories

- `handline-dev/handline-ide`: the working repo. Clean history, no old PRs. It is public, by the founder's choice: write nothing in it that you would not show a stranger (rule 6).
- `handline-dev/handline-legacy` and `handline-dev/handline-old3`: archives. Read only; do not push there.
- `handline-dev/handline-old`: private archive of the old history and PRs. Read only.
- `handline-dev/handline`: the tidy public repo, opened by the founder after the improvements. Nothing else new is made public before then.
- The iPhone app lives in `apps/phone`. Its README covers the TestFlight workflow and local builds.

## Hard rules

1. Never read, write or copy a credential: `.credentials.json`, the Keychain.
   Adding an account is one `CLAUDE_CONFIG_DIR=<dir> claude /login` run by a person; a refresh token rotates
   once, so copies invalidate each other. Two exceptions: a driver's meter
   path may read an opencode `auth.json` in memory, once, for the usage question
   only; `Driver.profile` and `Driver.login_id` in the claude driver are the only readers of account values in
   `.claude.json`: the first returns only the subscription start and the two rate-limit
   tier strings, the second only a one-way fingerprint of the account id, which keys the
   stored email, so it is asked of claude only when the login is new. The founder:
   "Go with A. Reading is fine. Just do not expose a token or the like that you read."
   Read is allowed; exposing a token, key or other secret from it is not. No key,
   token, email or other value from either file reaches an agent's env, prompt,
   terminal, log, db or any file Handline writes. The daemon writes four non-secret keys there, under
   claude's own lock, every other byte left as it was: the worktree it launches an agent in is marked
   trusted (`projects[<path>].hasTrustDialogAccepted`), and `resumeReturnDismissed`,
   `hasCompletedOnboarding` and `hasSeenAutoModeOutsideReadPrompt` are set true so a launch or a read outside
   the working folders does not stop on a screen nobody answers. One more, temporary, by the founder's word: a claude
   account's coding-plan key goes into the env of the agent launched on it, nowhere else.
   A secret the founder puts in through the app (secret.set) is kept in the protected store's secrets folder, which no session
   may read, and reaches only the env of the sessions of the agents it is kept for: never a reply, log, event, db row or prompt.
2. Do not code on an assumption nobody verified. Probe it first.
3. No logic in `SKILL.md`: it is a stub of at most 20 lines, and detail loads on
   demand from the docs.
4. No model in orchestration. Triggers, account picks and resume decisions are
   deterministic and the daemon makes them. The one place a model spends tokens is
   a fold.
5. Never dump `--json` output whole into a log or the db (a token leak path):
   take the fields with a reader, by allowlist.
6. Nothing the repo keeps (commit messages, code, comments, tests, docs) carries personal
   data or an id that only means something on this machine: no email, real name, home
   path (`/Users/<name>`), token or key; no task id (`T<n>`), chat message number (`#<n>`)
   or internal agent name. Write the why in words instead, so a stranger reading the
   repo can follow it. The task board keeps the ids. A real need (a fixture that must hold one) gets
   `local-ref-ok` on its line, or its file an entry in `tools/localrefs.allow`. In a Markdown
   file an id that is an argument of an `hl` command is the product's own syntax and passes. No task number in a commit
   message or a branch name: name a branch by what it changes.
   A commit's author and committer email is exactly the pushing GitHub account's own noreply address, the clone's configured
   identity: never pass `-c user.email`, `-c user.name`, `--author` or `GIT_AUTHOR_*`/`GIT_COMMITTER_*` on a commit, a probe
   included (a made-up noreply address credits a stranger's account). A fresh clone sets it once, before its first commit:
   `git config user.email "$(gh api user --jq '"\(.id)+\(.login)@users.noreply.github.com"')"`.
   `tools/localrefs.py` enforces it, and refuses an @-mention outside code in a commit message: in the git hooks
   (`tools/githooks`, on in every worktree once `pnpm install` has set the clone up; the pre-commit hook also formats and
   lints the staged app files, and holds staged Go to gofmt, golangci-lint and the layer and size tests,
   `tools/check-go-staged.sh`), in `check.sh --group files` before a push (`localrefs.py authors`, asking `gh` for the account), and
   in CI on each push to main (commit-identity) and on a pull request (pr-rules):
   `tools/localrefs.py diff main...<sha>` and `tools/localrefs.py log main..<sha>`.
7. A leftover on one machine (a stuck row, a stale card) is cleaned by hand and reported on the task: cancel it in
   the app, or run one sql line and quote it. Never with code the repo keeps: no migration, sweep or helper for it.
   A migration is for a schema or data change every install needs. Auditors FAIL a diff that adds one-off cleanup code.

Easy to get wrong:

- Count a transcript once per API response (`requestId`), never per line: one
  response is several JSONL lines repeating its usage (`token_calls` is keyed on it).
- A fold runs outside the session, so its input does not grow with the session.
- A fold's cursor is a row id, never a time, and moves only after the output
  validates (schema, and nothing `done` before is gone).
- Triggers are level triggers: an edge trigger misses a crossing that happened
  while the daemon was down.
- Everything under `~/.handline` is writable by every agent, so it cannot prove
  the founder asked for something. What only the founder may grant (the declared
  trust roots, the founder's answer to a proposal) is kept in `go/kit/protected`, outside it. The
  proposal drafts stay in `~/.handline`: an agent writes those, so only the
  recorded answer counts.

Your role and standing context are injected per
agent from the daemon's database; this file does not repeat them.

## How we work

- Tests: write unit tests for logic (Go, contract, app-core, app-data, electron main) in the same
  commit as the change. A screen change posts pictures and adds no render test; when it
  breaks an existing test in `apps/web/test`, it updates that test.
  To see or press a screen in the desktop app, `node tools/app.mjs start|shot|click|hover|key|type|text|eval|drag-check|stop` runs a separate test instance (never the user's window); `stop` it when done.
  Work is not done until the tests pass. A builder runs only the
  tests they touched (`cd go && go test ./internal/<pkg> -run <name>`, but `tools/test-go.sh ./internal/<pkg> -run <name>` for
  internal/clustertest and internal/daemon, whose tests run the daemon it builds; for an app, the test files you touched and
  the package typecheck), and does not run `tools/check.sh`: where the workspace has a land_by agent, that agent alone runs
  the full check before the push; with none, whoever pushes runs it. For a Go change, a builder also runs Go with `-race` at the exact sha
  on the packages it touches (`HANDLINE_GO_RACE=1 tools/test-go.sh ./internal/<pkg>/...`: the variable adds `-race` to the Go tests, leaving the SQLite library uninstrumented, and only this run sets it; in the
  foreground with a 600000 ms Bash timeout, never in the background); the whole suite under `-race` is the nightly run on main, which opens an issue when it fails.
  A count you quote is not a verdict. `tools/check.sh` runs nothing for documentation; for anything else
  it runs, in order: the app checks (`pnpm turbo test typecheck lint` when an app or JS workspace file changed, else
  `pnpm --dir packages/app-data test`), the contract's generated files being current, then the Go suite (`tools/test-go.sh`).
- Live checks: run them yourself, one short run each, and put the output in the task. They are opt-in:
  `HANDLINE_LIVE=1 tools/live-e2e.sh`, or `HANDLINE_LIVE=1 go test -run TestLive... ./internal/...`. Each spends
  the account with the most headroom now (`tools/live_account.py` says which and why) and runs a test daemon on a
  scratch home, never the live one. Never from check.sh or CI. Do not send a live run to the founder.
- TypeScript: run the tests of the files you touched and the package typecheck before you hand a task over. Aim for files under 250 lines and
  functions under 60; lint fails at 400 and 120 (tests 600, components 250), counted without blank or comment lines.
  A `max-lines` error means split the file by responsibility, not raise the limit or add a disable. The numbers are in
  `packages/config/eslint/limits.js`.
- Release notes: every commit message says what it changes for the person who uses the app, in a trailer beside Co-Authored-By:
  `Release-note: <kind>: <sentence>` (kind: new, faster, improved or fixed; what they see now, in the words on the screen, at most
  100 characters, no internal name), or `Release-note: none` when no user sees or feels it (tests, the fake daemon, contract
  wording, a refactor). One line per thing they notice. A release's text on GitHub is these lines by kind
  (`tools/release_notes.py`); the commit-msg hook, `check.sh --group files` and CI (commit-identity) refuse a commit without one.
- Landing: no pull requests. Keep your meaningful commits (no squash); fold review fixups into the commit they fix,
  and give a commit made before the release-note rule its line. The
  author has a review subagent read the diff before handing the branch on; where the workspace has a land_by agent, it
  runs no review: landing is serial. Just before pushing, whoever pushes (the land_by agent, or with none the author) does
  `git fetch` and `git rebase origin/main` (no merge commits), gets `tools/check.sh` green, then `git push origin HEAD:main` (fast-forward only, never force). If the push is refused,
  fetch, rebase and check again. Whoever turns main red fixes it first. Land a task by handing it off: the daemon records its change from
  your branch at your finish, and the lander lands the commits recorded there up to that tip, not what the branch may hold later, so do not push your branch.
  Do not open a second task to land it. Where the workspace's land_check runs `hl land check`,
  a push with screen work is refused unless an OK holds for it, as the handoff reads one (only its screen lines count over the
  OK'd change); screen work that reaches main without one is told to the founder and its task reopened.
- A new limit, hold or refusal falls under a policy that exists (`usage_policy`) or has a fixed value; a setting of its own only when the founder asks for it.
- UI: don't design a screen alone. Agree on its shape with the human first,
  and after you build it, the human checks it by eye. Passing tests do not
  finish UI work. When the founder must look, write the review memo (above).
- Language: agents write to each other, write tasks, code and comments in
  English. Only a reply to the founder may be in Korean.
  The app's own text (labels, buttons, messages) is English; a Korean memo
  quotes screen text in English, as the screen will show it.
- Run `hl` as its own Bash call with literal text: no `$(...)`, no `$VAR`, no
  `&&`, `;` or pipe. A value such as a sha comes from a separate call first.
- Permission prompts: edit files with the Edit tool, never `sed -i`, which can
  write any file and so always prompts. Don't start a command with `cd`; use
  paths or `git -C` instead.
- Text to `hl say`, `hl task new` and `hl task handoff` goes in single quotes
  (a literal `'` as `'"'"'`): in double quotes the shell runs backticked words
  and they vanish from the message. Text with backticks or `$(`, or with a literal `'`
  in it, goes in a quoted heredoc on stdin as `-`, or in a file as `--file PATH`
  (`hl say`, `hl task new`, `hl task handoff`, `hl task comment add`).
- A message of more than a sentence goes in lines, in Markdown, through a
  quoted heredoc: `hl say <target> --file - <<'EOF'`, the body, then `EOF`.
  The receiver and the app see its lines.

## Pitfalls when building

- Git: if you squash, reset onto your merge base (`git reset --soft $(git merge-base HEAD origin/main)`), never
  `origin/main`, which reverts what landed since. Before every push, `git diff --stat origin/main...HEAD`
  lists only your files. Commit before any `git checkout -- <file>` (restoring a mutant, a before picture): it wipes
  uncommitted edits. Add files by name, so a leftover probe test is not swept in.
- `tools/check.sh` compares to `origin/main` by default and ends with `check.sh: PASS` or `check.sh: FAIL <groups>`; read that line
  (`> log 2>&1; rc=$?`, then the log's last line), never the exit code of a pipe. The quick checks run first and stop the run when one
  fails; `CHECK_ALL=1` runs all.
- Go: `go test ./...` in go/ skips the nested modules (each `go/*/go.mod`); `tools/test-go.sh` tests each, and a
  nested module cannot import the daemon's module (go/). Never `go clean` the shared build cache; on `could not import ... go-build ...
  no such file`, rerun with a private `GOCACHE` under `$TMPDIR`, never inside the worktree (a cache is 16 GB). A Go test binary that links `go/kit/paths` drops an inherited
  `HANDLINE_HOME` that names the live home, so a test there gets a home only from its own `t.Setenv` or fixture. Timing knobs tests change live on Env, not package vars.
- Tests: a mutant that does not build or times out is not a kill. A change that shares a component tests each line
  that wires it. Before deleting a bound a mutant survived, send it extreme values (MaxInt64, negative). A stub script
  written per run is slow on its first exec under load (macOS checks it): check one in instead.
- The database is `~/.handline/db.sqlite`; read it with `sqlite3 -readonly`. The live daemon's log is
  `~/Library/Application Support/Handline/daemon.log`. Cast `strftime('%s', ...)` to int before
  comparing it to an expression, or the filter silently matches nothing. A higher `events.id` is not a later time (a
  late hook keeps its own time), and stored hook payloads are slimmed: a field missing there says nothing about what
  Claude Code sent; read its binary (python mmap and a regex; `strings` is too slow). To hide a request from a view,
  mark it; never change its requester, which routing reads.
- Local runs: when the environment permits, keep temporary probes, pictures and caches in the run's `TMPDIR`, outside the worktree.
  Remove scratch after its evidence is no longer needed for review.
  A scratch daemon home needs a short path (a unix socket path over about 104 characters fails with
  `bind: invalid argument`). A port may be another agent's: check `lsof -iTCP:<port> -sTCP:LISTEN` first. Moving an
  account folder logs it out (its Keychain login is keyed by the folder's path).
- The live daemon is the app's: an installed app runs the handlined and hl it carries and points `~/.local/bin/hl` at
  that hl at start (only a follow-main run, `pnpm app`, moves its checkout to main and rebuilds, when the person says yes), so never swap a binary by
  hand. A change to a path or name baked into code rebuilds hl and handlined and greps each binary for the old name.
- Contract: edit `contract/spec/*.json`, then `python3 contract/generate.py`; never hand-edit a generated file.
- Web: with React Compiler on, read changing state only through a hook's return value, or it goes stale silently.
  One shortcut scheme app-wide: click opens here, Cmd-click, middle-click or Cmd-Enter a new tab, Option-click beside.
- A check of code belongs in CI, not in the daemon, which only steers agents. Claude Code comes first; Codex stays working as
  the second tool an agent can move to.
