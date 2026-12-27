<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# chats methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `chats.list` | agent |  | `machine?`, `folder?`, `since_days?`, `before?`, `before_id?` | `{chats}` | `bad_request`, `refused` | owner | not cached |
| `chats.read` | agent |  | `machine?`, `id`, `page?` | `{id, tool, folder, title, pages, page, text}` | `bad_request`, `refused` | owner | not cached |
| `chats.search` | agent |  | `machine?`, `words`, `folder?`, `since_days?` | `{hits}` | `bad_request`, `refused` | owner | not cached |
| `chats.continue` | agent | yes | `agent`, `chat`, `machine?`, `request_id` | `Accepted` | `bad_request`, `refused`, `not_found` | owner, terminal_lock, state | decided: continue chat |

### `chats.list`

The person's own Claude Code and Codex chats on a machine, newest first, at most 50: id, tool, folder, first ask, last time, messages and branch. A chat the person's own login holds, never an agent's account folder; a chat a program ran with -p or the SDK, and one whose folder is gone, are left out. Read only. They are the files of that machine's person: that person, an owner, and an agent of that person's read them, on this machine or another; anyone else is refused (gate owner).

### `chats.read`

One page of a person's chat, condensed: what the person and the agent said in order and one line for each thing the agent ran, edited or read, with no tool output, thinking or system text. A page is about 3000 tokens; pages says how many there are. Read only. Refused as chats.list refuses the machine's chats (gate owner).

### `chats.search`

The condensed lines of a person's chats that hold every one of the words (any case), with the chat's id and the page the line is on; at most 30. Read only. Refused as chats.list refuses the machine's chats (gate owner).

### `chats.continue`

An agent takes over one of the person's own chats: a handoff note is written from it and the agent restarts fresh from that note. The note is written from the chat's condensed form (the newest pages, what chats.read gives) outside any session, on one of Handline's accounts, never on the person's own login. It ends with where the chat is and the command that reads it. When no note can be made (the writer failed, no account has room, or the chat holds too little text) the agent starts from a short record naming the chat, its folder and the read commands instead. The restart waits for a turn under way to end, as session.restart with force does; an agent asking for itself is restarted once its turn ends. Its work folder stays its own worktree. A chat id no chat has is refused (bad_request), and so is a chat the caller may not read, as chats.list refuses its machine's (gate owner): the note is made from it. The agent's event chat_continued records the chat and whether a note was made.

