// The application menu as plain data, so a test can read it; main.ts hands it to Electron's Menu.
// The accelerators come from the app's shortcut table (app-core shortcuts.ts), so the menu, the page and Help show the same keys; only
// off a Mac Close Window shows the system's Alt+F4.
import { type Fail, keysOf, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';
import type { MenuItemConstructorOptions } from 'electron';
import { bad, fromWindow, type Sender } from '#src/bridge.ts';
import type { WebAct } from '#src/web-chrome.ts';

/** Gives `apply` the web tab the page said has the keys (null for none), when it came from the app window. */
export function webTabSaid({
  e,
  origin,
  arg,
  apply,
}: {
  e: Sender;
  origin: string;
  arg: unknown;
  apply: (tab: string | null) => void;
}): { ok: true } | Fail<'bad_request'> {
  if (!fromWindow(e, origin)) return bad('not from the app window');
  if (typeof arg !== 'string' && arg !== null) return bad('webTabFocus takes a tab or null');
  apply(arg);
  return { ok: true };
}

/** The app's two modes, as View lists them: the IDE and the town over the whole window. */
export type AppMode = 'ide' | 'town';
const MODES = { 'mode.ide': 'ide', 'mode.town': 'town' } as const;

/** Gives `apply` the mode the page said it is in (null before the first screen's pick), when it came from the app window. */
export function modeSaid({
  e,
  origin,
  arg,
  apply,
}: {
  e: Sender;
  origin: string;
  arg: unknown;
  apply: (mode: AppMode | null) => void;
}): { ok: true } | Fail<'bad_request'> {
  if (!fromWindow(e, origin)) return bad('not from the app window');
  if (arg !== 'ide' && arg !== 'town' && arg !== null) return bad("appMode takes 'ide', 'town' or null");
  apply(arg);
  return { ok: true };
}

/** The screens the Go menu opens, by their shortcut, with the page route each one is. */
export const GO_ROUTES = { 'go.agents': 'team', 'go.requests': 'requests', 'go.tasks': 'tasks', 'go.usage': 'stats' } as const;

/** The app keys the menu carries out itself; the page has no handler for them, so a web tab's page leaves them to the menu. */
export const MENU_KEYS: readonly ShortcutId[] = [
  ...(Object.keys(MODES) as ShortcutId[]),
  ...(Object.keys(GO_ROUTES) as ShortcutId[]),
  'app.settings',
  'app.closeWindow',
];

const ELECTRON: Record<string, string> = { ArrowUp: 'Up', ArrowDown: 'Down', ArrowLeft: 'Left', ArrowRight: 'Right', '+': 'Plus' };

/** A shortcut's first key on this keyboard as an Electron accelerator; none where the table gives it no key here. */
export function accelerator(id: ShortcutId, { mac }: { mac: boolean }): string | undefined {
  const [written] = keysOf(id, { mac });
  if (!written) return undefined;
  // A written key is its modifiers then its key, joined by +; a key that is + itself ends the text with it.
  const main = written.endsWith('+') ? '+' : written.slice(written.lastIndexOf('+') + 1);
  const mods = written
    .slice(0, written.length - main.length)
    .split('+')
    .filter(Boolean);
  const meta = mac ? 'Cmd' : 'Super';
  return [...mods.map((m) => (m === 'Meta' ? meta : m)), ELECTRON[main] ?? main].join('+');
}

export interface MenuActions {
  /** Opens the window if it is closed, then shows this screen. */
  go(screen: string): void;
  /** Closes the tab on show in the window (the page takes the key; this is the menu click). */
  closeTab(): void;
  /** Opens the last closed tab again, by the page's key like closeTab. */
  reopenTab(): void;
  /** A browser key on the web tab's page that has the focus; byKey: pressed, not clicked. */
  web(act: WebAct, how: { byKey: boolean }): void;
  /** Loads the whole app window again. */
  reloadWindow(): void;
  /** A web tab has the keys: Find, Open Location and Reload act on it, and are greyed out without one. */
  webTab?: boolean;
  /** Opens the window if it is closed, then switches the page to this mode. */
  switchMode(mode: AppMode): void;
  /** The mode the page said it is in, checked in View; null before the first screen's pick. */
  mode?: AppMode | null;
  /** Where the app is a Mac app: the name leads the menu bar. */
  mac: boolean;
  /** A dev run (not the packaged app): View has Toggle Developer Tools. */
  dev?: boolean;
}

export function appMenu(a: MenuActions): MenuItemConstructorOptions[] {
  const key = (id: ShortcutId) => accelerator(id, a);
  const web = (label: string, id: ShortcutId, act: WebAct): MenuItemConstructorOptions => ({
    label,
    accelerator: key(id),
    click: (_item, _window, e) => a.web(act, { byKey: !!e.triggeredByAccelerator }),
  });
  const tabOnly = (label: string, id: ShortcutId, act: WebAct) => ({ ...web(label, id, act), enabled: !!a.webTab });
  const settings: MenuItemConstructorOptions = { label: 'Settings…', accelerator: key('app.settings'), click: () => a.go('settings') };
  const go: MenuItemConstructorOptions = {
    label: 'Go',
    submenu: [
      ...Object.entries(GO_ROUTES).map(([id, screen]) => ({
        label: SHORTCUTS[id as ShortcutId].label,
        accelerator: key(id as ShortcutId),
        click: () => a.go(screen),
      })),
      { type: 'separator' },
      web('Back', 'web.back', 'back'),
      web('Forward', 'web.forward', 'forward'),
      tabOnly('Open Location…', 'web.address', 'address'),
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
        tabOnly('Find…', 'web.find', 'find'),
      ],
    },
    {
      label: 'View',
      submenu: [
        ...Object.entries(MODES).map(([id, mode]): MenuItemConstructorOptions => ({
          label: SHORTCUTS[id as ShortcutId].label,
          type: 'checkbox',
          checked: a.mode === mode,
          // Before the first screen's pick the page has no mode to switch: the pick is made there.
          enabled: !!a.mode,
          accelerator: key(id as ShortcutId),
          click: () => a.switchMode(mode),
        })),
        { type: 'separator' },
        tabOnly('Reload', 'web.reload', 'reload'),
        // No key, and not the role, which brings Cmd+R: that key never loads the app again.
        { label: 'Reload Window', click: () => a.reloadWindow() },
        { type: 'separator' },
        // The roles' keys and steps, on the web tab's page where it has the focus.
        web('Actual Size', 'web.zoomReset', 'zoom-reset'),
        web('Zoom In', 'web.zoomIn', 'zoom-in'),
        web('Zoom Out', 'web.zoomOut', 'zoom-out'),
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
        { label: 'Close Tab', accelerator: key('app.close'), registerAccelerator: false, click: () => a.closeTab() },
        { label: 'Reopen Closed Tab', accelerator: key('app.reopen'), registerAccelerator: false, click: () => a.reopenTab() },
        // In Town the same key brings back a closed window, in its place and size.
        { label: 'Reopen Closed Window', click: () => a.reopenTab() },
        // Off a Mac Ctrl+Shift+W is the terminal's close-tab key; the window closes with Alt+F4 there (shown, left to the OS, so the role's own Ctrl+W is gone).
        {
          role: 'close',
          label: 'Close Window',
          ...(a.mac ? { accelerator: key('app.closeWindow') } : { accelerator: 'Alt+F4', registerAccelerator: false }),
        },
        { type: 'separator' },
        { role: 'minimize' },
        { role: 'zoom' },
      ],
    },
  ];
}
