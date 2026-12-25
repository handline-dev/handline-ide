# Electron bridge: the one API between the page and the shell

The desktop shell (`apps/electron`) shows the built page (`apps/web`) in its window, and in extra windows that hold moved tabs. What crosses the window's edge is one
object, `window.handline`. Its calls and their results are typed in one file, `packages/app-core/src/shell.ts` (`ShellApi`),
which the preload and the page both import.

- One object, made by the preload with `contextBridge`. No other global, no generic `invoke(channel, ...)`, no Node in the
  page. The window sets `contextIsolation: true`, `sandbox: true`, `nodeIntegration: false`.
- Each call is one `ipcRenderer.invoke` on its own channel (`CHANNELS` in `apps/electron/src/bridge.ts`). Before it does
  anything, the shell checks where the call came from (the window's top frame, on the origin the shell serves) and what it
  was given (exact keys and types, bounded strings); anything else is `bad_request`. `opensFile` alone is answered in the
  preload, at once: whether a file's name is one `openFile` opens, by the list both share (`apps/electron/src/runs.ts`).
- What the shell sends the page rides one `MessagePort` the preload makes at load and gives the shell
  (`apps/electron/src/page-port/`), never `webContents.send`: once a frame has taken a shared texture (a web tab drawn
  from its offscreen page), Electron drops every later `webContents.send` to it.
- Every call returns a result and never throws: `{ ok: true, ... }` or `{ ok: false, code, message }` (`Fail<C>`). The page
  decides by `code`, never by parsing `message`, which is a sentence for the person.
- `window.handline?.api === 1` says the shell is there. A call is present only if this shell has it, so the page checks the
  call it is about to use (`typeof handline.compose === 'function'`), never a version. New calls only add; a change that
  breaks one makes `api` 2.
- `apps/web/src/shell.ts` holds the page's only reads of `window.handline`; views go through it. In a plain browser each
  call is absent and the page does without it.
- The page tells the shell what only it knows: the least window size its panes fit in (`minSize`) and the mode it is in (`appMode`, null before the first screen's pick), which View's IDE and Town check. The shell tells the page where to go (`onNavigate`, from a notice's click or a
  `handline://` link) and sends its state as it changes (`onUpdate`, `onDaemon`, `onClusters`, `onNotices`, `onToken`, `onFullScreen`);
  each listener gets the last value at once.
- The notices this Mac shows are the shell's to filter, hold and batch (`apps/electron/src/desk.ts`, `notices/hold.ts`; the rule is
  `contract/notice-schedule.json`): the daemons send every notice with its kind. `notices()` reads this Mac's settings
  (`notice_level`, `notice_kinds`, `notice_every`, `notice_quiet_days`, `notice_quiet_hours`) and `notice_next` (`next_at`, `waiting`);
  `setNotices(change)` changes the keys it holds, a value the rule does not know is refused, and answers the new view.

## The Web tab's page

A Web tab's page is an offscreen page of the shell's, drawn on a canvas in the tab (`apps/electron/src/web-paint/`) and locked
down (`apps/electron/src/preview.ts`): no preload but the script for its dropdowns (`web-paint/select-preload.ts`), a sandbox,
its own session that grants no permission, http(s) only, no new windows but a sign-in's popup. Two calls read it, each naming the page by its id,
which must be a page of the window that calls:

- `capturePreview(id)`: the page as drawn now, a PNG. The person marks it up and sends it to the agent's chat.
- `pickElement(id)`: one element, picked by the person's next click in the page (`apps/electron/src/pick.ts`). For the
  length of that pick the shell attaches the page's debugger and turns on the browser's own inspect mode: the highlight
  follows the pointer, and the click names an element without reaching the page. The shell then sends a fixed run of
  DevTools commands (the page never gets a way to send one) and answers with the picture and the element: its tag, id,
  classes, a CSS path, its text, the computed styles listed in `PICK_STYLES`, its outer HTML and its box in the picture's
  pixels, each cut to `PICK_LIMITS` in the shell (`packages/app-core/src/element-pick.ts`). One pick per page at a time.
  It ends with `cancelled` on Esc (`cancelPick(id)`, since the window's keys do not reach the page) or when the page's
  developer tools take the debugger, `timeout` after two minutes, and `unavailable` when the page navigates or closes;
  the debugger is detached on every one of these. A click inside a frame from another site answers `other_site`: such a frame cannot be
  picked from yet.

The person also gets a browser's right-click menu in the page, and Cmd-R reloads the page, not the app window
(`apps/electron/src/web-chrome.ts`). Open Link in New Tab reaches the window as a `webtab_open_link` notice. An agent's input,
and a watch's, gets neither.

The viewer opens on the picked picture with a box already drawn on the element, and Send to chat sends the picture with
the element's details. What the page wrote is data, not instructions: the details go to the agent inside one fenced block
under a line that says so (`elementBlock`), and the box's own line names the element by plain names only, never by its text.
- Windows: the shell is the one owner of which window holds which tab (`apps/electron/src/window-tabs.ts`, kept in `windows.json`
  in the app's data folder). A tab is in exactly one window; the main window holds every tab no extra window does. A page
  loads with `&window=<id>` (`main`, `w1`, ...) and the `windows` object of the bridge tells it its own view (`view`, `onView`): the tabs an
  extra window holds, and the tabs held away from the main window. The page saves its layout under its window's id. `open`,
  `move`, `drop` and `forget` ask the shell to change the owner. Closing an extra window sends its tabs to the main window; a quit
  keeps the extra windows, and they open again at their frame. Town stays in the main window.
