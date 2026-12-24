# Town

Town is a unit of its own inside the web app, so it can grow without touching the work screens. `unit` in
`packages/config/eslint/boundaries.js` enforces both directions, with the list in `apps/web/eslint.config.js`, for `import` and `import()` alike.

- **Into Town:** the rest of the app imports only `src/town/mode.tsx`. It gives Town mode and the light pieces other screens draw: an
  agent's face (`Face`, `looksOf`), the look editor (`editLook`, `lookOf`, `lookKey`), the still of where a thing will hang (`PlaceStill`) and the help page's marks (`SWATCH`, `MAIL_BUBBLE`). Tests may import any Town file.
- **Out of Town:** Town imports, from the rest of `src`, only:
  - the shared layers, whole: `ui/`, `layout/`, `persist/`, `format/`;
  - the work screens' tab bars it floats (`Workspace.tsx`) and the panels and actions it embeds, file by file: new workspace and its
    taken names, new agent, the agent menu, an agent's start button, the requests rows and data, the palette, opening settings, the setup card,
    clusters and a cluster's word, the sidebar's row, a new chat's focus ask, a chat's attachments, the parts of the sidebar's agent card (tasks beside, device, jobs) and an agent's Open page.

  A new need is a new line in that list, so the review sees it. Packages (`@handline/*`) are open to Town as to any app file.

- **Loading:** `mode.tsx` loads the rest of Town (`Town.tsx` and all it imports, `three` among them) as its own chunk the first time
  Town mode shows, so the IDE never fetches it. Only `history.ts` and `whereabouts.ts`, which it writes, load with the app, so Town's place in the browser's history keeps
  step while Town is not shown.
- **A folder, not a package:** Town draws the app's tab bars, panels and layout, and a package may not import an app. A package
  would first need those moved into packages of their own, which is more than the seam saves.

- **The phone page:** `phoneMain.tsx` is a second entry, built apart by `pnpm build:phone` (`vite.phone.config.ts`) into `dist-phone/phone.html`, with its script, styles, worker and
  Town's pictures written into it, so that one file is the page. The phone app's web view loads it; it draws one office, look only (`PhoneOffice.tsx`), from the scene the host posts
  (`phoneScene.ts`), and posts back `ready` and a tap on a person. It imports no work screen, so a Town file it reaches must not either.
