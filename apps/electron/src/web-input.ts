// The agent's keys and text for a web tab's page, sent the way the page's own input comes. DevTools key input goes to whatever the app
// window has focused, so with the person in the chat composer the agent's typing would land there; the page's own input calls
// (sendInputEvent, insertText) reach the page's focused field and leave the window's focus alone.
import { attachable } from '#src/web-address.ts';

/** The part of a page (Electron's WebContents) the agent's keys use. */
export interface KeyPage {
  sendInputEvent(e: KeyEvent | MouseEvent | Pointer): void;
  insertText(text: string): Promise<void>;
  selectAll(): void;
  copy(): void;
  cut(): void;
  paste(): void;
  undo(): void;
  redo(): void;
}
type Modifier = 'alt' | 'control' | 'meta' | 'shift' | 'leftbuttondown' | 'middlebuttondown' | 'rightbuttondown';
type KeyEvent = { type: 'keyDown' | 'char' | 'keyUp'; keyCode: string; modifiers?: Modifier[] };
type Pointer = { type: 'mouseMove' | 'mouseWheel'; x: number; y: number; deltaX?: number; deltaY?: number; modifiers?: Modifier[] };
type MouseEvent = {
  type: 'mouseDown' | 'mouseUp';
  x: number;
  y: number;
  button: 'left' | 'middle' | 'right';
  clickCount: number;
  modifiers?: Modifier[];
};

/** DevTools' modifier bits. */
const BITS: [number, Modifier][] = [
  [1, 'alt'],
  [2, 'control'],
  [4, 'meta'],
  [8, 'shift'],
];
/** DevTools key names whose Electron key code differs. */
const NAMES: Record<string, string> = {
  ArrowUp: 'Up',
  ArrowDown: 'Down',
  ArrowLeft: 'Left',
  ArrowRight: 'Right',
  ' ': 'Space',
};
const COMMANDS = ['selectAll', 'copy', 'cut', 'paste', 'undo', 'redo'] as const;
type Command = (typeof COMMANDS)[number];

const modifiersOf = (bits: unknown): Modifier[] => (typeof bits === 'number' ? BITS.filter(([b]) => bits & b).map(([, m]) => m) : []);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');

/** Input.dispatchKeyEvent's params, carried out on the page; false when they are not a key this can send. */
export async function sendKey(page: KeyPage, p: Record<string, unknown>): Promise<boolean> {
  const key = str(p.key);
  const keyCode = NAMES[key] ?? key;
  const type = str(p.type);
  const text = str(p.text);
  const commands = Array.isArray(p.commands) ? p.commands.filter((c): c is Command => COMMANDS.includes(c as Command)) : [];
  if (!keyCode && !text) return false;
  const modifiers = modifiersOf(p.modifiers);
  const down = type === 'keyDown' || type === 'rawKeyDown';
  if (!down && type !== 'keyUp' && type !== 'char') return false;
  if (commands.length && down) {
    for (const c of commands) page[c]();
    return true;
  }
  // A char event types one key's character; more (an emoji, a composed sequence) is typed as text, and a key that is only such text
  // is no key Electron knows.
  const long = [...text].length > 1;
  if (long && key === text) {
    if (type !== 'keyUp') await page.insertText(text);
    return true;
  }
  if (type === 'char') {
    if (long) await page.insertText(text);
    else page.sendInputEvent({ type: 'char', keyCode: charCode(text, keyCode), modifiers });
    return true;
  }
  page.sendInputEvent({ type: down ? 'keyDown' : 'keyUp', keyCode: keyCode || text, modifiers });
  // DevTools types the text of a keyDown with it; Electron's keyDown types nothing on its own.
  if (type === 'keyDown' && long) await page.insertText(text);
  else if (type === 'keyDown' && text) page.sendInputEvent({ type: 'char', keyCode: charCode(text, keyCode), modifiers });
  return true;
}

const BUTTONS = ['left', 'middle', 'right'] as const;

/** Input.dispatchMouseEvent's press or release, carried out on the page as the person's own comes; false for any other mouse event,
 * which goes to DevTools: only a press tells the person's input from the agent's. A press it cannot send this way throws: over
 * DevTools it would read as the person's. */
export function sendPress(page: KeyPage, p: Record<string, unknown>): boolean {
  const type = p.type === 'mousePressed' ? 'mouseDown' : p.type === 'mouseReleased' ? 'mouseUp' : null;
  if (!type) return false;
  const button = BUTTONS.find((b) => b === p.button);
  if (!button || typeof p.x !== 'number' || typeof p.y !== 'number')
    throw new Error('a press is of the left, middle or right button at x, y');
  const clickCount = typeof p.clickCount === 'number' ? p.clickCount : 1;
  // the button held down, from which the page reads the event's buttons; a release holds none
  const down: Modifier[] = type === 'mouseDown' ? [`${button}buttondown` as Modifier] : [];
  page.sendInputEvent({
    type,
    x: Math.round(p.x),
    y: Math.round(p.y),
    button,
    clickCount,
    modifiers: [...modifiersOf(p.modifiers), ...down],
  });
  return true;
}

/** The key code a char event types: Enter's carriage return is the Enter key. */
const charCode = (text: string, keyCode: string): string => (text === '\r' ? 'Enter' : text || keyCode);

/** A person's input from a watch of the page (screen.input's ScreenInput, sent on as webtab_input). */
export type ScreenInput = {
  kind: 'mouse' | 'wheel' | 'key' | 'text' | 'nav';
  action?: string;
  x?: number;
  y?: number;
  dx?: number;
  dy?: number;
  button?: string;
  clicks?: number;
  key?: string;
  code?: string;
  text?: string;
  modifiers?: number;
  go?: string;
  url?: string;
};

/** The part of a page (Electron's WebContents) a browser bar's move uses. */
export interface NavPage {
  navigationHistory: { canGoBack(): boolean; canGoForward(): boolean; goBack(): void; goForward(): void };
  reload(): void;
  stop(): void;
  loadURL(url: string): Promise<void>;
}

/** Moves the page as a browser's bar does, without waiting for it to load: a Stop pressed meanwhile is not held behind it. */
export function movePage(page: NavPage, ev: ScreenInput): void {
  const h = page.navigationHistory;
  if (ev.go === 'back' && h.canGoBack()) h.goBack();
  else if (ev.go === 'forward' && h.canGoForward()) h.goForward();
  else if (ev.go === 'reload') page.reload();
  else if (ev.go === 'stop') page.stop();
  // loadURL fires no will-navigate, which keeps the page's own moves to these addresses; a failed load shows as the page's own failure
  else if (ev.go === 'open' && ev.url && attachable(ev.url)) void page.loadURL(ev.url).catch(() => undefined);
}

/** The editing command a shortcut runs (Cmd on a Mac, else Ctrl): a key sent into a page does not reach the app's Edit menu, which
 * runs them in the person's own window. */
export function shortcut(key: string, bits: number, mac = process.platform === 'darwin'): Command | null {
  const own = mac ? 4 : 2;
  if ((bits & 15 & ~8) !== own) return null;
  const k = key.toLowerCase();
  if (k === 'z') return bits & 8 ? 'redo' : 'undo';
  if (bits & 8) return null;
  return ({ a: 'selectAll', c: 'copy', x: 'cut', y: mac ? null : 'redo' } as Record<string, Command | null>)[k] ?? null;
}

/** Gives a person's input from a watch to the page the way its own comes; false for one it cannot give. held is the button a move
 * drags with. */
export async function sendScreenInput(page: KeyPage, ev: ScreenInput, held?: string): Promise<boolean> {
  const x = Math.round(ev.x ?? 0);
  const y = Math.round(ev.y ?? 0);
  const modifiers = modifiersOf(ev.modifiers);
  switch (ev.kind) {
    case 'mouse':
      if (ev.action === 'move') {
        const drag = BUTTONS.find((b) => b === held);
        page.sendInputEvent({ type: 'mouseMove', x, y, modifiers: drag ? [...modifiers, `${drag}buttondown`] : modifiers });
        return true;
      }
      return sendPress(page, {
        type: ev.action === 'down' ? 'mousePressed' : ev.action === 'up' ? 'mouseReleased' : '',
        x,
        y,
        button: ev.button,
        clickCount: ev.clicks || 1,
        modifiers: ev.modifiers,
      });
    case 'wheel': // DevTools' wheel delta is how far the page scrolls; Electron's is the wheel's turn, the other way
      page.sendInputEvent({ type: 'mouseWheel', x, y, deltaX: -(ev.dx ?? 0), deltaY: -(ev.dy ?? 0), modifiers });
      return true;
    case 'key': {
      const down = ev.action === 'down';
      const type = !down ? 'keyUp' : ev.text ? 'keyDown' : 'rawKeyDown';
      // a paste comes as its text (the watcher's clipboard), never as Cmd or Ctrl+V, which pastes this machine's
      if ((ev.modifiers ?? 0) & 6 && ev.key?.toLowerCase() === 'v') return true;
      const command = shortcut(ev.key ?? '', ev.modifiers ?? 0);
      const commands = command ? [command] : [];
      return sendKey(page, { type, key: ev.key, code: ev.code, text: down ? ev.text : '', modifiers: ev.modifiers, commands });
    }
    case 'text':
      if (!ev.text) return false;
      await page.insertText(ev.text);
      return true;
  }
  return false;
}
