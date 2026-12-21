<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# office methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `office.get` | agent |  | `workspace` | `Office` | `not_found`, `refused` |  | `office` by workspace, fed by office |
| `office.offer` | owner | yes | `workspace`, `layout`, `request_id` | `Accepted` | `bad_request`, `not_found`, `refused` |  | decided: keep the office as drawn |
| `office.change` | agent | yes | `workspace`, `base`, `ops`, `said?`, `dry_run?`, `request_id` | `{version, change, placed, said, proposal}` | `bad_request`, `not_found`, `refused` |  | decided: change the office |
| `office.undo` | agent | yes | `workspace`, `change`, `request_id` | `{version, change}` | `bad_request`, `not_found`, `refused` |  | decided: undo an office change |
| `office.reset` | owner | yes | `workspace`, `request_id` | `Accepted` | `not_found`, `refused` |  | decided: reset the office |
| `office.restore` | owner | yes | `workspace`, `request_id` | `Accepted` | `not_found`, `refused` |  | decided: bring back the office's arrangement |
| `office.changes` | agent |  | `workspace`, `limit?` | `{changes}` | `not_found`, `refused` |  | `office-changes` by workspace, fed by office |

### `office.get`

An office as arranged, or as the app last drew it, with who may change it. An agent reads only its own workspace's office (refused, gate not_self).

### `office.offer`

The office as the app draws it while nobody has arranged it: the layout the first change starts from. Kept only while the office is not arranged; an arranged office is left as it is (said says so). A layout that does not hold together (a piece with no footprint, two pieces with one id) is bad_request.

### `office.change`

Change an office: move, place, remove, hang and unhang, all or nothing. The first change arranges it from the layout last offered. Refused, gate state, when base is not the version (read it again), when nothing was offered to start from, or when an op breaks a rule: a piece off the floor, on another, shutting floor off from the door or out of reach of it, fewer desks than the team, the founder's desk removed, a locked piece moved by an agent; the reason names the piece. Gate state too when there is no free place for a hang with no piece. An agent that may not hang things and sends one hang alone is not refused: when the hang fits, the owner is asked (proposal), and their approve makes it, by that agent, on the office as it is then. Gate role when the office rules do not let the caller arrange, or hang in any other change, and for lock, unlock and share from an agent; not_self for another workspace's office. dry_run checks and changes nothing (change null).

### `office.undo`

Take back one change of an office, if what it changed still stands as it left it. The undo is a change of its own. Refused, gate state, for a change already undone or one a later change built on (a piece it placed has moved since); gate role as office.change.

### `office.reset`

Set an office's arrangement aside: the app draws it as it would again, and office.restore brings the arrangement back. Its changes stay listed. One arrangement is kept aside per workspace, the last one reset: resetting another arrangement sets it aside in its place. A reset is no change: office.changes lists none.

### `office.restore`

Bring back the arrangement office.reset set aside, as it was: each change made on it can be undone again. Refused, gate state, when no arrangement is aside, or when the office is arranged now (arranged again since the reset). Agents that joined since get a desk of their own soon after, as in any arranged office. A restore is no change: office.changes lists none.

### `office.changes`

An office's changes, newest first.

