// Every key the app reads, in one table: the handlers match by it, Help and the hints show it, and the desktop menu builds its
// accelerators from it. A key is written as its modifiers then its key, joined by +: Meta, Ctrl, Alt, Shift, then a letter, a digit, a
// named key (ArrowUp, Tab, PageDown, Enter) or a symbol.
const MAC = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform ?? '');

/** Where a key acts: in a text field, on the focused window's content, or anywhere in the app. */
export type Scope = 'field' | 'window' | 'app';

type Entry = {
  mac: readonly string[];
  /** Off a Mac; none means the key does not exist there. */
  other: readonly string[];
  scope: Scope;
  /** The window a window key belongs to: only keys of the same window can be active together. */
  window?: string;
  label: string;
};

const both = (keys: string[], other = keys.map((k) => k.replace('Meta', 'Ctrl'))) => ({ mac: keys, other });

const tabs = Object.fromEntries(
  [1, 2, 3, 4, 5, 6, 7, 8].map((n) => [`tab.${n}`, { ...both([`Meta+${n}`]), scope: 'app', label: `Tab ${n}` } satisfies Entry]),
) as unknown as Record<`tab.${1 | 2 | 3 | 4 | 5 | 6 | 7 | 8}`, Entry>;

const go = (n: number, label: string): Entry => ({ mac: [`Ctrl+Meta+${n}`], other: [`Ctrl+Alt+${n}`], scope: 'app', label });

// Off a Mac Ctrl+Alt+digit is a Go screen's, so a window's number is Alt+digit there.
const windows = Object.fromEntries(
  [0, 1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => [
    `window.${n}`,
    { mac: [`Alt+Meta+${n}`], other: [`Alt+${n}`], scope: 'app', label: n ? `Window ${n}` : 'Sidebar or town' } satisfies Entry,
  ]),
) as unknown as Record<`window.${0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9}`, Entry>;
const toward = (arrow: string, label: string): Entry => ({ ...both([`Alt+Meta+${arrow}`]), scope: 'app', label });
const task = (key: string, label: string): Entry => ({ mac: [key], other: [key], scope: 'window', window: 'task', label });

export const SHORTCUTS = {
  // Off a Mac Ctrl+K is a terminal's kill-line, so the palette has no key there.
  'app.palette': { mac: ['Meta+K'], other: [], scope: 'app', label: 'Search' },
  'settings.find': { ...both(['Meta+F']), scope: 'window', window: 'settings', label: 'Search settings' },
  'app.sidebar': { ...both(['Meta+B']), scope: 'app', label: 'Sidebar' },
  'app.settings': { ...both(['Meta+,']), scope: 'app', label: 'Settings' },
  'app.close': { ...both(['Meta+W']), scope: 'app', label: 'Close' },
  // In a terminal off a Mac, Ctrl+W deletes a word, so Close is Ctrl+Shift+W there.
  'terminal.close': { mac: [], other: ['Ctrl+Shift+W'], scope: 'field', label: 'Close' },
  'app.reopen': { ...both(['Meta+Shift+T']), scope: 'app', label: 'Reopen closed' },
  'app.closeWindow': { ...both(['Meta+Shift+W']), scope: 'app', label: 'Close window' },
  // One row of Ctrl+Cmd digits for where you look: the modes first, then the Go screens.
  'mode.ide': go(1, 'IDE'),
  'mode.town': go(2, 'Town'),
  'go.agents': go(3, 'Agents'),
  'go.requests': go(4, 'Requests'),
  'go.tasks': go(5, 'Tasks'),
  'go.usage': go(6, 'Usage'),
  'tab.next': { mac: ['Ctrl+Tab', 'Ctrl+PageDown', 'Meta+Shift+]'], other: ['Ctrl+Tab', 'Ctrl+PageDown'], scope: 'app', label: 'Next tab' },
  'tab.prev': {
    mac: ['Ctrl+Shift+Tab', 'Ctrl+PageUp', 'Meta+Shift+['],
    other: ['Ctrl+Shift+Tab', 'Ctrl+PageUp'],
    scope: 'app',
    label: 'Previous tab',
  },
  ...tabs,
  'tab.last': { ...both(['Meta+9']), scope: 'app', label: 'Last tab' },
  // Off a Mac a browser goes back and forward with Alt and the arrows.
  'web.back': { mac: ['Meta+['], other: ['Alt+ArrowLeft', 'Ctrl+['], scope: 'window', window: 'web', label: 'Back' },
  'web.forward': { mac: ['Meta+]'], other: ['Alt+ArrowRight', 'Ctrl+]'], scope: 'window', window: 'web', label: 'Forward' },
  'web.address': { ...both(['Meta+L']), scope: 'window', window: 'web', label: 'Address' },
  'web.find': { ...both(['Meta+F']), scope: 'window', window: 'web', label: 'Find' },
  'web.reload': { ...both(['Meta+R']), scope: 'window', window: 'web', label: 'Reload' },
  'web.zoomReset': { ...both(['Meta+0']), scope: 'window', window: 'web', label: 'Actual size' },
  'web.zoomIn': { ...both(['Meta+=']), scope: 'window', window: 'web', label: 'Zoom in' },
  'web.zoomOut': { ...both(['Meta+-']), scope: 'window', window: 'web', label: 'Zoom out' },
  'file.find': { ...both(['Meta+F']), scope: 'window', window: 'file', label: 'Find' },
  ...windows,
  'window.left': toward('ArrowLeft', 'Window on the left'),
  'window.right': toward('ArrowRight', 'Window on the right'),
  'window.up': toward('ArrowUp', 'Window above'),
  'window.down': toward('ArrowDown', 'Window below'),
  'task.approve': task('A', 'Approve'),
  'task.approveMain': { ...both(['Meta+Enter']), scope: 'window', window: 'task', label: 'Approve' },
  'task.sendBack': task('S', 'Send back'),
  'task.reply': task('R', 'Reply'),
  'task.assign': task('@', 'Assign'),
  'task.giveBack': task('G', 'Give back'),
  'requests.next': { mac: ['J'], other: ['J'], scope: 'window', window: 'requests', label: 'Next request' },
  'requests.prev': { mac: ['K'], other: ['K'], scope: 'window', window: 'requests', label: 'Previous request' },
  'town.up': { mac: ['ArrowUp', 'W'], other: ['ArrowUp', 'W'], scope: 'window', window: 'town', label: 'Walk up' },
  'town.down': { mac: ['ArrowDown', 'S'], other: ['ArrowDown', 'S'], scope: 'window', window: 'town', label: 'Walk down' },
  'town.left': { mac: ['ArrowLeft', 'A'], other: ['ArrowLeft', 'A'], scope: 'window', window: 'town', label: 'Walk left' },
  'town.right': { mac: ['ArrowRight', 'D'], other: ['ArrowRight', 'D'], scope: 'window', window: 'town', label: 'Walk right' },
  'town.overview': { mac: ['M'], other: ['M'], scope: 'window', window: 'town', label: 'Zoom all the way out' },
  'town.find': { mac: ['/'], other: ['/'], scope: 'window', window: 'town', label: 'Find a workspace or person' },
  'town.zoomIn': { mac: ['+', '='], other: ['+', '='], scope: 'window', window: 'town', label: 'Zoom in' },
  'town.zoomOut': { mac: ['-'], other: ['-'], scope: 'window', window: 'town', label: 'Zoom out' },
  'town.pin': { mac: ['P'], other: ['P'], scope: 'window', window: 'town', label: 'Pin Nearby' },
  'town.next': { mac: ['N'], other: ['N'], scope: 'window', window: 'town', label: 'Next Your turn' },
} as const satisfies Record<string, Entry>;

export type ShortcutId = keyof typeof SHORTCUTS;

type Key = { key: string; code?: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean };

const MODS = ['Meta', 'Ctrl', 'Alt', 'Shift'] as const;
const CODES: Record<string, string> = { '[': 'BracketLeft', ']': 'BracketRight', ',': 'Comma', '/': 'Slash', '-': 'Minus', '=': 'Equal' };

/** A written key as its modifiers and its main key. */
export function parseKey(written: string): { mods: Set<(typeof MODS)[number]>; main: string } {
  const parts = written.split('+');
  // A lone '+' (or a chord ending in it) splits into empty parts: the main key is '+' then.
  const main = written.endsWith('+') ? '+' : parts.pop()!;
  return { mods: new Set(parts.filter((p): p is (typeof MODS)[number] => (MODS as readonly string[]).includes(p))), main };
}

/** Whether `e` presses the written key: a letter or a digit by its place on the keyboard (a Korean input still types KeyM), a symbol
 *  by its key or place, a named key by name. A symbol with no modifier ignores Shift, which some layouts need to type it, and does
 *  not go by place where the layout types another of these symbols there (a German - is where / is). */
export function pressed(written: string, e: Key): boolean {
  const { mods, main } = parseKey(written);
  const bare = mods.size === 0 && !/^[A-Z0-9]$/.test(main) && main.length === 1;
  const exact =
    e.metaKey === mods.has('Meta') && e.ctrlKey === mods.has('Ctrl') && e.altKey === mods.has('Alt') && e.shiftKey === mods.has('Shift');
  if (bare ? e.metaKey || e.ctrlKey || e.altKey : !exact) return false;
  if (/^[A-Z]$/.test(main)) return e.code === `Key${main}` || (!e.code && e.key.toUpperCase() === main);
  if (/^[0-9]$/.test(main)) return e.code === `Digit${main}` || e.key === main;
  if (CODES[main] && e.code === CODES[main]) return !bare || e.key === main || (!e.shiftKey && !CODES[e.key]);
  return e.key === main;
}

/** The keys of a shortcut on this keyboard. */
export const keysOf = (id: ShortcutId, { mac = MAC } = {}): readonly string[] => (mac ? SHORTCUTS[id].mac : SHORTCUTS[id].other);

/** Whether `e` is one of the shortcut's keys. */
export const isShortcut = (id: ShortcutId, e: Key, { mac = MAC } = {}): boolean => keysOf(id, { mac }).some((k) => pressed(k, e));

const SIGN: Record<string, string> = {
  Meta: '⌘',
  Ctrl: '⌃',
  Alt: '⌥',
  Shift: '⇧',
  ArrowUp: '↑',
  ArrowDown: '↓',
  ArrowLeft: '←',
  ArrowRight: '→',
  // Drawn as text, not the emoji a Mac draws for a bare ↩.
  Enter: '↩\uFE0E',
};
/** The order a Mac draws modifiers in. */
const MAC_ORDER = ['Ctrl', 'Alt', 'Shift', 'Meta'] as const;
const WORD: Record<string, string> = { Meta: 'Ctrl', Ctrl: 'Ctrl', Alt: 'Alt', Shift: 'Shift' };

/** A written key as it is shown: its signs on a Mac (⇧⌘T), words elsewhere (Ctrl+Shift+T). */
export function keyLabel(written: string, { mac = MAC } = {}): string {
  const { mods, main } = parseKey(written);
  if (mac)
    return `${MAC_ORDER.filter((m) => mods.has(m))
      .map((m) => SIGN[m])
      .join('')}${SIGN[main] ?? main}`;
  return [...MODS.filter((m) => mods.has(m)).map((m) => WORD[m]), main.startsWith('Arrow') ? SIGN[main] : main].join('+');
}

/** Two written keys that the same press can match. */
const sameKey = (a: string, b: string) => {
  const [x, y] = [parseKey(a), parseKey(b)];
  return x.main.toUpperCase() === y.main.toUpperCase() && x.mods.size === y.mods.size && [...x.mods].every((m) => y.mods.has(m));
};

/** Pairs of shortcuts that can be active together and share a key: app keys with every other, window keys within their window. */
export function clashes(table: Record<string, Entry> = SHORTCUTS): [string, string, string][] {
  const ids = Object.keys(table);
  const out: [string, string, string][] = [];
  ids.forEach((a, i) =>
    ids.slice(i + 1).forEach((b) => {
      const [x, y] = [table[a], table[b]];
      const together = x.scope === 'app' || y.scope === 'app' || (x.window ?? '') === (y.window ?? '');
      if (!together || x.scope === 'field' || y.scope === 'field') return;
      for (const keys of [
        [x.mac, y.mac],
        [x.other, y.other],
      ] as const)
        for (const k of keys[0]) if (keys[1].some((l) => sameKey(k, l))) out.push([a, b, k]);
    }),
  );
  return out;
}
