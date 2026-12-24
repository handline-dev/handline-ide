<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# webtab methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `webtab.set` | owner | yes | `tab`, `url`, `title`, `endpoint`, `can_back?`, `can_forward?`, `loading?`, `open?`, `user?`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.drop` | owner | yes | `tab`, `closed?`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.serve` | owner | yes | `stop?`, `readies?`, `used?`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.view` | owner | yes | `stop?`, `width?`, `height?`, `touch?`, `used?`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.open` | agent | yes | `url?`, `request_id` | `{tab, endpoint, machine, moved}` | `refused`, `bad_request` | role, state, input_holder, web_tab_away, web_tab_closed | not from the app |
| `webtab.use` | agent | yes | `tab`, `request_id` | `{tab, endpoint}` | `refused`, `bad_request`, `not_found` | role, state, input_holder, web_tab_away, stopped | not from the app |
| `webtab.mine` | agent |  | none | `{tab, endpoint, machine, moved}` | `refused`, `bad_request` | role, input_holder, web_tab_away, web_tab_closed, stopped | not cached |
| `webtab.list` | agent |  | none | `{served, tabs}` | `refused`, `bad_request` | role | not cached |
| `webtab.release` | agent | yes | `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.close` | agent | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role, state | not from the app |
| `webtab.frame` | owner | yes | `tab`, `data`, `width`, `height`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.passkey` | owner | yes | `tab`, `pending`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.held` | owner | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request` | role | not from the app |
| `webtab.continue` | owner | yes | `tab`, `request_id` | `Accepted` | `refused`, `bad_request` | role, state | not from the app |
| `webtab.here` | owner | yes | `agent`, `tab`, `request_id` | `Accepted` | `refused`, `bad_request`, `not_found` | role, state | not from the app |

### `webtab.set`

The desktop app tells the daemon one of its web tabs an agent can drive: its address, its title and the endpoint its page is served on. From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. Sent again on each change of address, title or what its bar shows (can_back, can_forward, loading) and on each connect; a tab already told is replaced. The daemon keeps the tabs in memory only, and the endpoint in no log, event or database row: the write keeps no reply and leaves no event. A tab goes with webtab.drop, or with the connection that told it: at once on this machine's socket; a network connection's tabs are kept 15 s for the same device's app coming back (webtab.serve), refused meanwhile. The endpoint an app on another machine tells is on its own loopback: the agent is given this machine's own endpoint to that page instead (webtab_dial). A tab id another app told is refused, gate state. A set with open is the tab an agent's webtab.open waits for: that agent uses it and opened it.

### `webtab.drop`

The desktop app tells the daemon a web tab is gone. From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. A tab not told, or told by another app, is accepted and changes nothing. Keeps no reply and leaves no event.

### `webtab.serve`

The desktop app says this connection opens and closes web tabs for agents (webtab_open, webtab_close), is told who uses each (webtab_user) and when to dial back for a page's socket (webtab_dial), or with stop that it no longer does. From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. Until a connection has said it, webtab.open is refused and an agent's hl browser uses its own browser. Several apps serve at once: an agent's new page is asked of the app used last (used), none used yet of this machine's app, then the app that said it last; an app that tells no tab within 3 s is passed over, the last one asked having the whole wait. It lasts while that connection does; a network connection that answers no ping for 10 s counts as gone. Each tab's notices go to the app that told it. A tab the same device's app tells again (webtab.set) within 15 s of its connection ending is that app's again, under the same endpoint; one it does not tell goes. Keeps no reply and leaves no event. Which agent uses which tab is kept in memory only: a daemon that starts again knows none, and the app forgets them when its connection drops.

### `webtab.view`

A device of the owner's that only watches and takes over pages (the phone) says its view and when it was last used, without serving tabs. From the owner's own device over a direct door; an agent, another person's device, the app on this machine (it serves, webtab.serve) and the relay are refused. The device never serves tabs. Where the device is the one used last, newer than the app an agent's new page would open on, that page is still made on the app used last but laid out at this view (webtab_open carries it) and the device is told (webtab_page). A device on the relay is never the one used last. It starts the ping that counts the connection as gone after 10 s, which ends a hold it took (screen.take). Keeps no reply and leaves no event.

### `webtab.open`

An agent asks for a web tab of its own: the tab it uses, else a new one the app opens beside its chat. The caller is the agent itself, on this machine. The tab it uses is answered while it is on the app the person used last, or nobody has said which that is; with url its page is first readied for that address (webtab_go), made anew where it loads in another session; otherwise a new one opens by the order of webtab.serve and the old one is let go of (closed when it was opened for the agent). One final answer: once the app told the new tab (webtab.set with the notice's open), within 20 s, and then served its page under a new token (webtab_user), within 20 s more; else refused, gate state, and a tab that came is closed. Refused, gate state, when no app serves web tabs (webtab.serve), the agent runs on another machine, or a new tab is needed while an open of its own already waits. The endpoint is in no log, event or kept reply. While a person holds the agent's page it is refused, gate input_holder: no endpoint reaches the agent until they go back to anything else in the app. Also gate input_holder, to try again: while the tab it uses is still being given to it, with url while that tab is readied for another open of its own, and when the tab stops being its own while it is readied. While the tab it uses is readied for url it is refused, gate web_tab_away, when the app does not answer that within 20 s, or is on another machine and goes away, naming the machine, and gate web_tab_closed when the person closes the tab. A tab whose app is away already is not waited for: a new one opens.

### `webtab.use`

An agent takes a web tab to drive: one it opened, or one the person opened. The caller is the agent itself. One agent at a time on a tab: one another agent uses is refused, gate state, with `<agent> is using this tab`. Taking another tab lets go of the one it used. The answer waits up to 20 s for the page served under a new token, else refused, gate state, and the tab is not the agent's. The password fields a person typed into on the page and did not submit are emptied before the answer; one that cannot be emptied is refused, gate state. The endpoint is in no log, event or kept reply. While a person holds the agent's page it is refused, gate input_holder: no endpoint reaches the agent until they go back to anything else in the app. Asked for the tab it uses already, while the app that tab is on is gone and may come back, it is refused, gate web_tab_away, naming that machine. Refused, gate stopped, after the owner stopped its use of the tab (screen.stop): webtab.open opens a new one.

### `webtab.mine`

An agent's own read of the web tab it uses. The caller is the agent itself. tab and endpoint are null when it uses none. A tab still being given to it (webtab.use or webtab.open not answered yet) is refused, gate input_holder. While a person holds the agent's page it is refused, gate input_holder: no endpoint reaches the agent until they go back to anything else in the app. While the app the page is on is gone and may come back, it is refused, gate web_tab_away, naming that machine. After the person closed its tab it is refused, gate web_tab_closed, until it asks to open, take or let go of one (webtab.open, webtab.use, webtab.release), a person moves its page (webtab.here) or its session ends. Refused, gate stopped, after the owner stopped its use of the tab (screen.stop): webtab.open opens a new one.

### `webtab.list`

An agent's own read of the app's web tabs, its own first. The caller is the agent itself. The tabs it uses or opened come first, then the rest by id. No endpoint.

### `webtab.release`

An agent lets go of the web tab it uses, and closes it when it opened it. The caller is the agent itself. An agent with no tab is accepted too. A tab it opened is closed (webtab_close); one the person opened stays. While a person holds the agent's page it is refused, gate input_holder.

### `webtab.close`

An agent closes a web tab it opened. The caller is the agent itself. A tab it did not open is refused, gate state. The app closes it (webtab_close). While a person holds the agent's page it is refused, gate input_holder.

### `webtab.frame`

The desktop app sends a picture of a watched web tab's page (webtab_watch): the daemon passes it to the people watching the agent's browser. From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. Sent only while the tab is watched, and only when its picture changed. One for a tab nobody watches now is accepted and dropped. Keeps no reply and leaves no event.

### `webtab.passkey`

The desktop app says whether a watched web tab's page waits on a passkey or security key request (WebAuthn), which nobody can give it there: the daemon passes it to the people watching the agent's browser (AgentScreen.passkey_pending). From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. Sent while the tab is watched (webtab_watch): once when the watch starts and at each change, and false when it ends or the page is left. One for a tab nobody watches now is accepted and dropped. Keeps no reply and leaves no event.

### `webtab.held`

The desktop app says the person typed in a password field of a web tab's page: the agent using it pauses. Their other clicks and keys hold nothing: the app only makes the agent's input wait for a short quiet (2 s). From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. The agent using the tab is held, as screen.take holds a source: each of its hl browser verbs is refused with `<person> has the page` until webtab.continue. A tab no agent uses is accepted and holds nothing. Keeps no reply and leaves no event.

### `webtab.continue`

The person gives a web tab back to the agent using it (they go back to anything else in the app). From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. The password fields the person typed into and did not submit are emptied first, then the agent may act again and, if it was refused meanwhile, is told so in one line. Refused, gate state, when the fields could not be emptied: the page stays the person's. A tab no agent uses is accepted. The hold also ends with the agent's session, or when the tab or its app goes: the fields are then emptied before an agent is next given the page (webtab.use).

### `webtab.here`

A person's Open here: the app gives an agent's page to a tab of its own, opened at the same address. From the app on this machine, or on another of the owner's own devices over a direct door; an agent, another person's device and the relay are refused. Answered once the tab is the agent's and its page is served under a new token and emptied (webtab_user), within 20 s. The tab the agent used before is let go of, closed when it was opened for it; a page of its own browser is no longer used. The agent's next webtab.mine or webtab.open says moved. Not found for a tab this app did not tell; refused, gate state, for one another agent uses or an agent on another machine. Keeps no reply and leaves no event.

