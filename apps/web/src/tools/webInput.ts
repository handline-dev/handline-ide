// What a person's key, press or wheel on a web tab's canvas is to the page behind it (webPaint.ts): the shell's input event, or one of
// the acts a browser does itself (Edit's copy and paste, Reload). An app key (the tab keys, Search) stays the app's, as in a browser.
import { isShortcut, type ShellApi, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';

/** An input event as the shell takes it for a page, read off ShellApi, as are its modifiers and the edits a page is asked for. */
export type PaintInput = Parameters<NonNullable<ShellApi['webPaintInput']>>[1];
type PaintModifier = NonNullable<Extract<PaintInput, { type: 'mouseWheel' }>['modifiers']>[number];
type PaintKeyAct = NonNullable<Extract<PaintInput, { type: 'keyDown' }>['act']>;
type PaintEdit = Extract<Parameters<NonNullable<ShellApi['webPaint']>>[0], { act: 'edit' }>['edit'];

type Key = { key: string; code: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean; repeat?: boolean };
type Mods = { metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean };

const MAC = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform ?? '');

/** The DOM's names of keys whose Electron name differs. */
const NAMED: Record<string, string> = {
  ArrowUp: 'Up',
  ArrowDown: 'Down',
  ArrowLeft: 'Left',
  ArrowRight: 'Right',
  ' ': 'Space',
};
/** Keys Electron knows by the DOM's own name; a modifier pressed alone goes too, as pages watch for it. */
const SAME = new Set([
  'Enter',
  'Backspace',
  'Delete',
  'Tab',
  'Escape',
  'Home',
  'End',
  'PageUp',
  'PageDown',
  'Insert',
  'Shift',
  'Control',
  'Alt',
  'Meta',
]);

/** The key as Electron names it for the page, or null for one the page is not given (a dead key, one Electron has no name for). */
export function keyCodeOf(key: string): string | null {
  if (NAMED[key]) return NAMED[key];
  if (SAME.has(key) || /^F([1-9]|1\d|2[0-4])$/.test(key)) return key;
  return [...key].length === 1 ? key : null;
}

export function modifiersOf(e: Mods & { repeat?: boolean; capsLock?: boolean }): PaintModifier[] {
  const m: PaintModifier[] = [];
  if (e.shiftKey) m.push('shift');
  if (e.ctrlKey) m.push('control');
  if (e.altKey) m.push('alt');
  if (e.metaKey) m.push('meta');
  if (e.repeat) m.push('isAutoRepeat');
  if (e.capsLock) m.push('capsLock');
  return m;
}

/** The text a key types, sent after its keyDown: a printable key with no Cmd or Ctrl, and Enter. */
export function charOf(e: Pick<Key, 'key' | 'metaKey' | 'ctrlKey'>): string | null {
  if (e.metaKey || e.ctrlKey) return null;
  if (e.key === 'Enter') return '\r';
  return [...e.key].length === 1 ? e.key : null;
}

/** The Latin letter of a key, by its place where it types another (Korean, Cyrillic), or ''. */
function letterOf(e: Pick<Key, 'key' | 'code'>): string {
  const k = e.key.toLowerCase();
  return /^[a-z]$/.test(k) ? k : /^Key[A-Z]$/.test(e.code) ? e.code.slice(3).toLowerCase() : '';
}

/** The browser's own keys, which act on the tab only when its page leaves them alone. */
const BROWSER_KEYS = {
  'web.find': 'find',
  'web.address': 'address',
  'web.back': 'back',
  'web.forward': 'forward',
  'web.zoomIn': 'zoom-in',
  'web.zoomOut': 'zoom-out',
  'web.zoomReset': 'zoom-reset',
} satisfies Partial<Record<ShortcutId, PaintKeyAct>>;

/** The browser act a key is, with the key as the page knows it (its letter, whatever the layout types), or null. */
export function browserKey(e: Key, { mac = MAC } = {}): { act: PaintKeyAct; key: string } | null {
  const act = Object.entries(BROWSER_KEYS).find(([id]) => isShortcut(id as ShortcutId, e, { mac }))?.[1];
  return act ? { act, key: letterOf(e) || e.key } : null;
}

const APP_KEYS = (Object.keys(SHORTCUTS) as ShortcutId[]).filter((id) => SHORTCUTS[id].scope === 'app');

/** Where a key pressed on the page goes: an edit or a reload the page is asked for, the app (its own key, never the page's), or the
 * page. A letter goes by its place where it types no Latin letter (Cyrillic, say). */
export function keyRoute(e: Key, mac = MAC): { edit: PaintEdit } | 'reload' | 'app' | 'page' {
  const mod = mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
  const letter = letterOf(e);
  if (mod && !e.altKey) {
    // With Shift only Z is an edit (redo): Cmd-Shift-X and the like are the page's own keys.
    const edit = letter === 'z' || !e.shiftKey ? EDITS[letter] : undefined;
    if (edit) return { edit: letter === 'z' && e.shiftKey ? 'redo' : edit };
    if (letter === 'y' && !mac) return { edit: 'redo' };
    if (letter === 'r') return 'reload';
  }
  if (e.key === 'F5' && !e.altKey && !e.metaKey && !e.ctrlKey) return 'reload';
  if (APP_KEYS.some((id) => isShortcut(id, e, { mac }))) return 'app';
  return 'page';
}
const EDITS: Record<string, PaintEdit> = { c: 'copy', x: 'cut', v: 'paste', a: 'selectAll', z: 'undo' };

/** The button of a pointer event, as the page takes it. */
export const buttonOf = (b: number): 'left' | 'middle' | 'right' => (b === 1 ? 'middle' : b === 2 ? 'right' : 'left');

/** A wheel's move in CSS pixels, from the DOM's lines or pages; Electron's wheel scrolls the other way round. */
export function wheelOf(e: { deltaX: number; deltaY: number; deltaMode: number }, page: { width: number; height: number }) {
  const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? page.height : 1;
  return { deltaX: -e.deltaX * unit, deltaY: -e.deltaY * unit };
}
