<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# chats methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `chats.list` | agent |  | `machine?`, `folder?`, `since_days?` | `{chats}` | `bad_request` |  | not cached |
| `chats.read` | agent |  | `machine?`, `id`, `page?` | `{id, tool, folder, title, pages, page, text}` | `bad_request` |  | not cached |
| `chats.search` | agent |  | `machine?`, `words`, `folder?`, `since_days?` | `{hits}` | `bad_request` |  | not cached |

### `chats.list`

The person's own Claude Code and Codex chats on a machine, newest first, at most 50: id, tool, folder, first ask, last time, messages and branch. A chat the person's own login holds, never an agent's account folder; a chat a program ran with -p or the SDK, and one whose folder is gone, are left out. Read only.

### `chats.read`

One page of a person's chat, condensed: what the person and the agent said in order and one line for each thing the agent ran, edited or read, with no tool output, thinking or system text. A page is about 3000 tokens; pages says how many there are. Read only.

### `chats.search`

The condensed lines of a person's chats that hold every one of the words (any case), with the chat's id and the page the line is on; at most 30. Read only.

