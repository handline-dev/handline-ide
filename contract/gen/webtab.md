<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# webtab methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `webtab.set` | owner | yes | `tab`, `url`, `title`, `endpoint`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.drop` | owner | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |

### `webtab.set`

The desktop app tells the daemon one of its web tabs an agent can drive: its address, its title and the endpoint its page is served on. Sent again on each change of address or title and on each connect; a tab already told is replaced. The daemon keeps the tabs in memory only, and the endpoint in no log, event or database row: the write keeps no reply and leaves no event. A tab goes with webtab.drop, or with the connection that told it.

### `webtab.drop`

The desktop app tells the daemon a web tab is gone. A tab not told is accepted too. Keeps no reply and leaves no event.

