// The application menu as plain data, so a test can read it; main.ts hands it to Electron's Menu.
import type { MenuItemConstructorOptions } from 'electron';
import type { WebAct } from '#src/web-chrome.ts';

/** The screens the Go menu opens, with the page route each one is. */
export const GO_SCREENS = [
  { label: 'Agents', screen: 'team', key: '1' },
  { label: 'Requests', screen: 'requests', key: '2' },
  { label: 'Tasks', screen: 'tasks', key: '3' },
  { label: 'Usage', screen: 'stats', key: '4' },
] as const;

export interface MenuActions {
  /** Opens the window if it is closed, then shows this screen. */
  go(screen: string): void;
  /** Closes the tab on show in the window (the page takes the key; this is the menu click). */
  closeTab(): void;
  /** Opens the last closed tab again, by the page's key like closeTab. */
  reopenTab(): void;
  /** A browser key on the web tab's page that has the focus; byKey: pressed, not clicked. */
  web(act: WebAct, how: { byKey: boolean }): void;
  /** Where the app is a Mac app: the name leads the menu bar. */
  mac: boolean;
  /** A dev run (not the packaged app): View has Toggle Developer Tools. */
  dev?: boolean;
}

export function appMenu(a: MenuActions): MenuItemConstructorOptions[] {
  const web = (label: string, accelerator: string, act: WebAct): MenuItemConstructorOptions => ({
    label,
    accelerator,
    click: (_item, _window, e) => a.web(act, { byKey: !!e.triggeredByAccelerator }),
  });
  const settings: MenuItemConstructorOptions = { label: 'Settings…', accelerator: 'CmdOrCtrl+,', click: () => a.go('settings') };
  const go: MenuItemConstructorOptions = {
    label: 'Go',
    submenu: [
      ...GO_SCREENS.map((s) => ({ label: s.label, accelerator: `CmdOrCtrl+${s.key}`, click: () => a.go(s.screen) })),
      { type: 'separator' },
      web('Back', a.mac ? 'Cmd+[' : 'Alt+Left', 'back'),
      web('Forward', a.mac ? 'Cmd+]' : 'Alt+Right', 'forward'),
      web('Open Location…', 'CmdOrCtrl+L', 'address'),
    ],
  };
  return [
    ...(a.mac
      ? [
          {
            label: 'Handline',
            submenu: [
              { role: 'about' },
              { type: 'separator' },
              settings,
              { type: 'separator' },
              { role: 'services' },
              { type: 'separator' },
              { role: 'hide' },
              { role: 'hideOthers' },
              { role: 'unhide' },
              { type: 'separator' },
              { role: 'quit' },
            ],
          } satisfies MenuItemConstructorOptions,
        ]
      : [{ label: 'File', submenu: [settings, { type: 'separator' }, { role: 'quit' }] } satisfies MenuItemConstructorOptions]),
    {
      label: 'Edit',
      submenu: [
        { role: 'undo' },
        { role: 'redo' },
        { type: 'separator' },
        { role: 'cut' },
        { role: 'copy' },
        { role: 'paste' },
        { role: 'selectAll' },
        { type: 'separator' },
        web('Find…', 'CmdOrCtrl+F', 'find'),
      ],
    },
    {
      label: 'View',
      submenu: [
        { role: 'reload' },
        { type: 'separator' },
        // The roles' keys and steps, on the web tab's page where it has the focus.
        web('Actual Size', 'CmdOrCtrl+0', 'zoom-reset'),
        web('Zoom In', 'CmdOrCtrl+Plus', 'zoom-in'),
        web('Zoom Out', 'CmdOrCtrl+-', 'zoom-out'),
        { type: 'separator' },
        { role: 'togglefullscreen' },
        ...(a.dev ? [{ type: 'separator' as const }, { role: 'toggleDevTools' as const }] : []),
      ],
    },
    go,
    {
      label: 'Window',
      submenu: [
        // The page owns the key (it also reaches a focused terminal); a click on the item sends the same key to it.
        { label: 'Close Tab', accelerator: 'CmdOrCtrl+W', registerAccelerator: false, click: () => a.closeTab() },
        { label: 'Reopen Closed Tab', accelerator: 'CmdOrCtrl+Shift+T', registerAccelerator: false, click: () => a.reopenTab() },
        // In Town the same key brings back a closed window, in its place and size.
        { label: 'Reopen Closed Window', click: () => a.reopenTab() },
        // Off a Mac Ctrl+Shift+W is the terminal's close-tab key; the window closes with Alt+F4 there (shown, left to the OS, so the role's own Ctrl+W is gone).
        {
          role: 'close',
          label: 'Close Window',
          ...(a.mac ? { accelerator: 'Shift+Cmd+W' } : { accelerator: 'Alt+F4', registerAccelerator: false }),
        },
        { type: 'separator' },
        { role: 'minimize' },
        { role: 'zoom' },
      ],
    },
  ];
}
