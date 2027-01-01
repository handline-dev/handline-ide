<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# screen methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `screen.attach` | member |  | `agent`, `source` | `ScreenSnapshot` | `not_found`, `bad_request`, `refused` | state | not cached |
| `screen.detach` | member |  | `agent`, `source` | `object` | `bad_request` |  | not cached |
| `screen.take` | member | yes | `agent`, `source`, `force?`, `width?`, `height?`, `touch?`, `request_id` | `Accepted & {holder}` | `refused`, `bad_request` | role, input_holder, state | decided: take over |
| `screen.release` | member | yes | `agent`, `source`, `request_id` | `Accepted & {holder}` | `refused`, `bad_request` | role, input_holder, state | decided: give back |
| `screen.close` | member | yes | `agent`, `source`, `request_id` | `Accepted` | `refused`, `bad_request` | role, input_holder, state | decided: close |
| `screen.stop` | member | yes | `agent`, `source`, `undo?`, `request_id` | `Accepted` | `refused`, `bad_request` | role, state | decided: stop |
| `screen.need` | agent |  | `source`, `for?`, `request_id` | `Accepted & {done}` | `refused`, `bad_request` | role, state, stopped | not cached |
| `screen.input` | member | yes | `agent`, `source`, `event`, `request_id` | `Accepted` | `refused`, `bad_request` | role, input_holder, state, unsupported | uncached: send keys |
| `screen.act` | agent |  | `source`, `kind`, `box?` | `Accepted` | `refused`, `bad_request` | role, input_holder, stopped | not cached |
| `screen.status` | agent |  | `source` | `{holder, watchers, machine}` | `refused`, `bad_request` | role | not cached |

### `screen.attach`

Watch one of an agent's screen sources: replies with its current frame, then pushes screen_frame, screen_action, screen_holder and screen_ended notices. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. A source runs on the agent's own machine (a runner's agent's through the master, as its terminal is) and sends only while at least one connection watches it: the first attach starts it, the last detach or hang-up stops it. The reply waits up to 3 s for the source's first frame; `frame` is null when none came. A source sends a frame only when what it shows changes, and the next only once the daemon has passed the last one on, so a slow watcher slows the source and nothing queues. A connection has one attach per agent and source: attaching again answers afresh. An agent with no such source open is not_found (what: source). A source that could not be started is refused, gate state. An agent's browser that is the app's web tab (AgentView.screens' web_tab) is pictured by the desktop app (webtab_watch), only while watched and only when the page changed.

### `screen.detach`

Stop watching a source. Nothing to end is not an error. The holder's last watch ending gives the source back.

### `screen.take`

Become the one who drives the source; while you hold it the agent's own use of it is refused. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. Only a connection that watches the source takes it (else refused, gate state). Taking one you hold already is accepted. The hold is kept in the daemon's memory: a daemon that starts again holds nothing. It ends when its holder gives it back (screen.release) or no longer watches the source, or when the source goes away. An agent's browser that is the app's web tab is held as the tab: the same hold as the person pressing or typing in it in the app, shown to the app (webtab_holder), which pauses the agent there too; a hold taken in the app is given back by the same person here. With width and height the web tab is laid out at the holder's view while they hold it (webtab_holder carries it), and goes back to its own size when the hold ends, as it does when the holder's device goes away; a take again with another size follows it. Half a size or one out of bounds is refused, bad_request.

### `screen.release`

Give the source you hold back to its agent, which goes on using it. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. The caller's hold (screen.take, or a press in the app's web tab the agent drives) ends once the password fields they typed into are emptied; one that cannot be emptied stays held, refused, gate state. Watchers are told screen_holder, an agent turned away meanwhile hears it may go on, and agent.changed drops the holder from AgentView.screens. One nobody holds is accepted too. While another person or device holds it, it is refused, gate input_holder. It needs no watch.

### `screen.close`

Close one of an agent's screens: its browser, its devices or the window it captured. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. It answers once the screen is gone. browser: the agent's own browser closes, and the app's web tab it drives is let go of, closed when it was opened for it (webtab_close). sim: every device the agent booted shuts down, a device that was running before the agent's session began only let go of. window: it is forgotten; nothing shuts. A runner's agent's browser and devices close on the runner. Watchers are told screen_ended, a hold of it ends, and agent.changed drops it from AgentView.screens. One that is not open is accepted too. The agent's next hl browser or hl sim boot starts it again. While a person or device other than the caller holds it, it is refused, gate input_holder; one that could not be shut down is refused, gate state.

### `screen.stop`

Stop an agent's use of one of its sources, or undo that within a few seconds. Owner-side: an agent and the relay are refused, like screen.close. One place decides it for every source. The agent's screen.act on it is refused, gate stopped, "the owner stopped your use of this tab" (simulator, window), until undo, or its next task; a login it waited for (screen.need) is ended. An agent's browser that is the app's web tab: the tab stays open and becomes the person's (webtab_user with no agent), and its webtab.mine and webtab.use are refused, gate stopped; its own webtab.open of a new page ends the stop and shows a new source. A hold of the person's stays. Watchers are told screen_stopped and AgentView.screens carries stopped. Stopping what is stopped already is accepted. With undo: nothing stopped there, or past 10 s, is refused, gate state; otherwise the agent has it back as it was (a web tab is given again when nobody else took it). The stop is kept in the daemon's memory only.

### `screen.need`

An agent says its page needs a person's login and waits until they are done (hl browser login). The agent's own call on its own source. It marks the source as needing a login (AgentView.screens needs, the notice screen_needs) and, while it waits, the source counts as in use. It answers done once a person has held the page (screen.take, a press in the app's web tab) and given it back (screen.release, webtab.continue, their idle give-back); a hold already there when it is called counts. After 5 minutes it answers done false and keeps the mark, so the agent calls again. A stop (gate stopped) or a close (gate state) ends it. The agent is never given what the person typed: a password field's pause stays as it is. Refused, gate state, when the source is not open.

### `screen.input`

A mouse, wheel, key, text or nav event into the source, from its holder only. On another person's agent it acts on the caller's own seat of it (a person's own, or for an agent the seat of the person it acts for), which serves them on their accounts. Refused, gate input_holder, unless the caller holds the source (screen.take), and gate state unless it watches it. Coordinates are in the units of the frame's width and height (the page's CSS pixels for a browser, the screen's points for a device), from its top left. Its reply is never kept for a retry. On the app's web tab the event goes to the page through the app (webtab_input), as the person's own. A nav event into a device is refused, gate unsupported. A back or forward with nothing there, or an open on the app's web tab of an address that is not http or https, is refused, gate state.

### `screen.act`

An agent's own call before it uses its source (hl browser runs it before each verb, hl sim before each verb that acts): refused while a person holds it, otherwise shown to watchers. The caller is the agent itself. While a person or device holds the source every kind is refused, gate input_holder, with `<holder> has the page` (a device: `has the device`). Otherwise the source counts as open (close: no longer open) and as in use until 20 s after the agent's last call, which AgentView.screens carries. What the agent types is never sent, only the kind and the box. When the agent drives the app's web tab, every kind, the reading ones too, is also told to the app as webtab_look. Each call also reads again what the source shows (AgentView.screens' url, title, device and app) and sends agent.changed when it moved; hl sends a read after a verb that changes it without a page of its own telling (a tab switch, a boot, a launch). Refused, gate stopped, while the owner has stopped the agent's use of the source (screen.stop), the open of a new page of its own browser excepted.

### `screen.status`

An agent's own read of its source (hl browser list): who holds it, who watches it, and the machine it runs on. The caller is the agent itself. It acts on nothing: it is answered while a person holds the source, sends watchers nothing, and neither opens the source nor counts as its use.

