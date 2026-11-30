// The agent's keys and text for a web tab's page, sent the way the page's own input comes. DevTools key input goes to whatever the app
// window has focused, so with the person in the chat composer the agent's typing would land there; the page's own input calls
// (sendInputEvent, insertText) reach the page's focused field and leave the window's focus alone.

/** The part of a page (Electron's WebContents) the agent's keys use. */
export interface KeyPage {
  sendInputEvent(e: KeyEvent | MouseEvent): void;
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
