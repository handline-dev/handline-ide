<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# repos methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `repos.list` | member |  | none | `{repos}` |  |  | `repos`, snapshot |
| `repos.recent` | member |  | none | `{folders}` |  |  | `recent_repos`, snapshot |
| `repos.chats` | owner |  | `path` | `{chats}` | `bad_request` |  | not cached |
| `repo.set` | owner | yes | `path`, `script?`, `copy?`, `request_id` | `Accepted` | `not_found`, `bad_request`, `refused` | state | decided: save project setup |
| `folder.clone` | owner | yes | `url`, `path?`, `machine?`, `request_id` | `Accepted & {path}` | `refused`, `bad_request` | state | decided: clone |
| `worktrees.list` | member |  | `repo?`, `owner?` | `{worktrees, prs_unavailable}` |  |  | `worktrees`, snapshot |
| `worktree.diff` | member |  | `path`, `file?`, `against?` | `{path, file, diff, truncated, against, base_ref, files}` | `not_found`, `bad_request`, `refused` |  | `worktree-diff`, snapshot |
| `desks.list` | agent |  | `repo?` | `{desks}` |  |  | not cached |
| `desk.pin` | owner | yes | `desk`, `to?`, `request_id` | `Accepted` | `bad_request` |  | authored: pin a desk |
| `files.list` | member |  | `agent`, `query?`, `limit?` | `{files, more}` | `bad_request`, `not_found` |  | `files`, snapshot |
| `file.read` | owner |  | `agent?`, `path` | `{text, size, truncated, mtime, etag}` | `bad_request`, `not_found`, `refused` | denied | `file`, snapshot |
| `file.write` | owner | yes | `agent?`, `path`, `text`, `etag`, `request_id` | `{size, mtime, etag}` | `bad_request`, `not_found`, `refused` | denied, stale, too_big | decided: save file |
| `file.get` | owner |  | `agent?`, `path`, `offset?`, `thumb?` | `{mime, bytes, offset, data, done}` | `bad_request`, `not_found`, `refused` | denied, machine | not cached |
| `doc.open` | owner |  | `agent`, `path` | `{doc, version, text}` | `bad_request`, `not_found`, `refused` | too_big | not cached |
| `doc.push` | owner | yes | `agent`, `path`, `doc`, `version`, `updates`, `request_id` | `{version}` | `bad_request`, `not_found`, `refused` | behind, reopen, too_big | uncached: edit |
| `doc.pull` | owner |  | `agent`, `path`, `doc`, `version` | `{version, updates}` | `bad_request`, `not_found`, `refused` | reopen | not cached |
| `doc.close` | owner |  | `agent`, `path` | `object` | `bad_request` |  | not cached |

### `repos.list`

Repos.

### `repos.recent`

Git folders not in repos.list, for the first-run repo pick. First the ones the person ran Claude Code or Codex sessions in over the last 30 days, most sessions first, at most 12: read from ~/.claude/projects and ~/.codex/sessions, only each session's folder and its file's time, never what was said; a linked worktree counts as its main checkout. Then, from a scan of the home folder, at most 12 more, newest first: found by folder stats alone, up to three levels below home, within about 300 ms; no symlink, other volume, dot folder, app bundle, media library, ~/Documents, ~/Desktop, ~/Downloads, ~/Library, ~/Pictures, ~/Music, ~/Movies or ~/Applications is entered.

### `repos.chats`

One folder's Claude Code chats, newest first, at most 50, for the person to pick the ones a new workspace's lead carries on from: read from ~/.claude/projects on this machine, only each chat's id, title, branch and file time, never what was said. A chat run in a linked worktree (<repo>/.claude/worktrees) counts for its repo, as repos.recent counts it; one whose folder is gone is not listed. Owner only: the chats are the machine's own person's. The title is the chat's latest custom-title line, else its agent-name line, else null; the branch is the latest gitBranch in the end of the file, else null. Nothing of a chat goes to a log or the database. Codex chats are not listed yet.

### `repo.set`

Set the worktree setup (Repo.setup) of a repo on this machine: the files copied into each new worktree and the script run there. Owner only. An omitted field is kept, null or empty clears it; naming neither is bad_request. Takes effect for worktrees made after it, never one already made. Kept in the protected store, which no agent can write.

### `folder.clone`

Clone a repository into a folder that does not exist yet or is empty, for the first-run folder pick. The call answers once git is done; hanging up stops it. Owner only. Over https, ssh or git only. Neither git nor ssh asks for anything: a repository that needs a password or a host key the Mac does not already have is refused. Refused (gate state), with git's words: path is a folder that is not empty (a name taken by another folder is refused, never given a suffix), git failed, or it ran past 7 minutes; the folder is then not made. said names the url without any user or password in it.

### `worktrees.list`

Worktrees with status, changed files, what each holds beyond its base and its pull request. The worktrees agents work in, each with what it holds that main does not and its size. `repo` narrows them, by the repo's name or path.

### `worktree.diff`

Read-only git diff run by the daemon. Without `file`: the changes to tracked files against HEAD (`against` head, the default), then a new-file diff of each untracked file that .gitignore does not ignore (at most 200; one too big for what is left of the size cap is listed as `(new file, N bytes: not shown)`, not diffed). With `file`: that file alone, untracked or not.

### `desks.list`

The worktree pool's desks: who holds each, who had it last and when, and its pin. A desk is a worktree folder of a project that an agent takes when its session starts and gives back when it closes; the oldest used comes first. `repo` narrows them by the repo's path.

### `desk.pin`

Keeps a desk for one agent or the founder, so no other agent takes it; without `to` it goes to anyone again.

### `files.list`

The files of an agent's worktree, for the chat's @ menu. The files are what git tracks plus the untracked files it does not ignore (`git ls-files --cached --others --exclude-standard`), the regular files among them that are there now. An agent with no worktree, or whose worktree is gone, is not_found. It reads only names and sizes, never a file's content.

### `file.read`

The founder reads a text file in a workspace's folders.

### `file.write`

The founder replaces or creates a .md or .json file in a workspace's folders, if it is still what the etag says.

### `file.get`

The founder reads any file's bytes by its path, a chunk at a time, for drawing a picture or a video or saving it. A file with another hard link, or one that is a symlink, is refused, gate denied or bad_request (field path). A file on a machine that does not answer is refused, gate machine. The daemon logs the path and size once per file, never its content.

### `doc.open`

The founder opens a .md file of an agent's worktree as a shared document: the daemon holds the text, orders every edit, and writes it to the file. The connection gets doc_changed and doc_closed notices for the doc until doc.close or until it closes. Opening a doc the connection has open again is answered the same and sends nothing twice. The text has \n line breaks: a file written with \r\n is held with \n and written back with \r\n. not_found: the file is not there. too_big: the file is over 1 MiB. bad_request (field path): not a file, not UTF-8 text without NUL, or a \r that is not before \n. Path rules and the denied places are file.write's.

### `doc.push`

An editor sends its updates to a shared document, based on the version it has. The updates are applied in order, each on the document the one before it left; every connection that has the doc open (the pusher too) gets one doc_changed with them, each carrying by as the pusher's key. The daemon writes the file about 300 ms after the last push and at the last close. Before each write it reads the file: a change made there that it did not write is first taken in as one update (client `disk`, sent with doc_changed), so the write keeps it; an outside change is never written over. The two are merged line by line: where an editor typed inside a line the outside change also changed, the outside change's line is kept. A write that fails is tried again; a doc whose last editor closed it stays loaded until its write is made. A file found deleted or unreadable then is let go (doc_closed), not written again. A retry with the same request_id is judged again, not replayed: if the first was taken, it answers behind, and doc.pull shows the updates (collab knows its own by client). behind: version is not the current one (data.version is): nothing is taken; pull, rebase, push again. reopen: doc is not the loaded copy (the daemon loaded the file again): open it again. too_big: the document would be over 1 MiB. bad_request (field updates): a ChangeSet whose lengths do not add up to the document it applies to, a line with \r or NUL, or one that cuts a character in two; nothing is taken. bad_request (field path or doc) as doc.open's path, or a missing doc. The doc must be open on this connection: not_found otherwise.

### `doc.pull`

The updates a shared document took after a version, to catch up. updates are those after `version`, in order, and `version` the doc's current one: none when the caller is current. reopen: doc is not the loaded copy, or the version is older than the updates the daemon keeps (the last 1000): open it again. bad_request (field version): above the current version; (field path or doc) as doc.push. The doc must be open on this connection: not_found otherwise.

### `doc.close`

Stop receiving a shared document on this connection. Not an error when the doc is not open here; bad_request (field path) as doc.open's path. When no connection has it open any more, the daemon writes what it has not written (as doc.push says) and lets it go. Closing the connection closes its docs.

