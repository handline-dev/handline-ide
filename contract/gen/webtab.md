<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# webtab methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `webtab.set` | owner | yes | `tab`, `url`, `title`, `endpoint`, `can_back?`, `can_forward?`, `loading?`, `open?`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.drop` | owner | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.serve` | owner | yes | `stop?`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.open` | agent | yes | `url?`, `request_id` | `{tab, endpoint}` | `refused`, `bad_request` | role, state, input_holder | not from the app |
| `webtab.use` | agent | yes | `tab`, `request_id` | `{tab, endpoint}` | `refused`, `bad_request`, `not_found` | role, state, input_holder | not from the app |
| `webtab.mine` | agent |  | none | `{tab, endpoint}` | `refused`, `bad_request` | role, input_holder | not cached |
| `webtab.list` | agent |  | none | `{served, tabs}` | `refused`, `bad_request` | role | not cached |
| `webtab.release` | agent | yes | `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.close` | agent | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role, state | not from the app |
| `webtab.frame` | owner | yes | `tab`, `data`, `width`, `height`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.passkey` | owner | yes | `tab`, `pending`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.held` | owner | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.continue` | owner | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request` | role, state | not from the app |

### `webtab.set`

The desktop app tells the daemon one of its web tabs an agent can drive: its address, its title and the endpoint its page is served on. Sent again on each change of address, title or what its bar shows (can_back, can_forward, loading) and on each connect; a tab already told is replaced. The daemon keeps the tabs in memory only, and the endpoint in no log, event or database row: the write keeps no reply and leaves no event. A tab goes with webtab.drop, or with the connection that told it. A set with open is the tab an agent's webtab.open waits for: that agent uses it and opened it.

### `webtab.drop`

The desktop app tells the daemon a web tab is gone. A tab not told is accepted too. Keeps no reply and leaves no event.

### `webtab.serve`

The desktop app says this connection opens and closes web tabs for agents (webtab_open, webtab_close) and is told who uses each (webtab_user), or with stop that it no longer does. Local socket only. Until a connection has said it, webtab.open is refused and an agent's hl browser uses its own browser. The last connection to say it is the one asked; it lasts while that connection does. Keeps no reply and leaves no event. Which agent uses which tab is kept in memory only: a daemon that starts again knows none, and the app forgets them when its connection drops.

### `webtab.open`

An agent asks for a web tab of its own: the tab it uses, else a new one the app opens beside its chat. The caller is the agent itself, on the app's own machine. One final answer: once the app told the new tab (webtab.set with the notice's open), within 20 s, and then served its page under a new token (webtab_user), within 20 s more; else refused, gate state, and a tab that came is closed. Refused, gate state, when no app serves web tabs (webtab.serve), the agent runs on another machine, or an open of its own already waits. The endpoint is in no log, event or kept reply. While a person holds the agent's page it is refused, gate input_holder: no endpoint reaches the agent until they go back to anything else in the app.

### `webtab.use`

An agent takes a web tab to drive: one it opened, or one the person opened. The caller is the agent itself. One agent at a time on a tab: one another agent uses is refused, gate state, with `<agent> is using this tab`. Taking another tab lets go of the one it used. The answer waits up to 20 s for the page served under a new token, else refused, gate state, and the tab is not the agent's. The password fields a person typed into on the page and did not submit are emptied before the answer; one that cannot be emptied is refused, gate state. The endpoint is in no log, event or kept reply. While a person holds the agent's page it is refused, gate input_holder: no endpoint reaches the agent until they go back to anything else in the app.

### `webtab.mine`

An agent's own read of the web tab it uses. The caller is the agent itself. tab and endpoint are null when it uses none. A tab still being given to it (webtab.use or webtab.open not answered yet) is refused, gate input_holder. While a person holds the agent's page it is refused, gate input_holder: no endpoint reaches the agent until they go back to anything else in the app.

### `webtab.list`

An agent's own read of the app's web tabs, its own first. The caller is the agent itself. The tabs it uses or opened come first, then the rest by id. No endpoint.

### `webtab.release`

An agent lets go of the web tab it uses, and closes it when it opened it. The caller is the agent itself. An agent with no tab is accepted too. A tab it opened is closed (webtab_close); one the person opened stays. While a person holds the agent's page it is refused, gate input_holder.

### `webtab.close`

An agent closes a web tab it opened. The caller is the agent itself. A tab it did not open is refused, gate state. The app closes it (webtab_close). While a person holds the agent's page it is refused, gate input_holder.

### `webtab.frame`

The desktop app sends a picture of a watched web tab's page (webtab_watch): the daemon passes it to the people watching the agent's browser. Local socket only, and refused to an agent. Sent only while the tab is watched, and only when its picture changed. One for a tab nobody watches now is accepted and dropped. Keeps no reply and leaves no event.

### `webtab.passkey`

The desktop app says whether a watched web tab's page waits on a passkey or security key request (WebAuthn), which nobody can give it there: the daemon passes it to the people watching the agent's browser (AgentScreen.passkey_pending). Local socket only, and refused to an agent. Sent while the tab is watched (webtab_watch): once when the watch starts and at each change, and false when it ends or the page is left. One for a tab nobody watches now is accepted and dropped. Keeps no reply and leaves no event.

### `webtab.held`

The desktop app says the person typed in a password field of a web tab's page: the agent using it pauses. Their other clicks and keys hold nothing: the app only makes the agent's input wait for a short quiet (web_quiet_s). Local socket only. The agent using the tab is held, as screen.take holds a source: each of its hl browser verbs is refused with `<person> has the page` until webtab.continue. A tab no agent uses is accepted and holds nothing. Keeps no reply and leaves no event.

### `webtab.continue`

The person gives a web tab back to the agent using it (they go back to anything else in the app). Local socket only. The password fields the person typed into and did not submit are emptied first, then the agent may act again and, if it was refused meanwhile, is told so in one line, as with screen.give_back. Refused, gate state, when the fields could not be emptied: the page stays the person's. A tab no agent uses is accepted. The hold also ends with the agent's session, or when the tab or its app goes: the fields are then emptied before an agent is next given the page (webtab.use).

