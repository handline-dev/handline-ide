// Input given to a web tab's page, wherever the person's focus is. The mouse goes through its debugger, to the frame under it
// (frame-mouse.ts); keys and text go to the frame with the page's own focus (web-frame.ts), as DevTools gives them to the window's
// focus. A page fires its event before or after the command's answer, so the input stays marked as given until then.
import type { KeyPage } from '#src/web-input.ts';
import { mouseTo } from '#src/web-paint/frame-mouse.ts';
import type { FramedPage } from '#src/web-paint/frames.ts';
import { focusedFrame, keyArrives, textArrives, type FocusedFrame } from '#src/web-frame.ts';

type InputListener = (e: unknown, input: { type: string }) => void;
/** The part of a page (Electron's WebContents) whose input events tell given input from the person's. */
export interface InputPage extends KeyPage, FramedPage {
  readonly id: number;
  isDestroyed(): boolean;
  on(event: 'input-event', listener: InputListener): unknown;
  removeListener(event: 'input-event', listener: InputListener): unknown;
}
export type Send = (method: string, params: Record<string, unknown>, sessionId?: string) => Promise<unknown>;
/** What the window's clipboard holds, for a paste. */
export type Clip = () => Promise<{ text: string; html: string }>;
type Given = Parameters<KeyPage['sendInputEvent']>[0];

/** How long a page's marks wait for its input events after the last input given: input that reaches a frame from another site fires
 * none. */
const MARK_MS = 1000;
type Waiting = { types: string[]; timer: ReturnType<typeof setTimeout>; end: () => void };

/** The pages whose input event is one given, not the person's. */
export class InputMarks {
  private pages = new Map<number, Waiting>();

  has(page: { id: number }): boolean {
    return this.pages.has(page.id);
  }

  /** Marks the page until it fires an input event of `type`. Its one listener is added after the page's others, which read the mark. */
  expect(page: InputPage, type: string): void {
    let w = this.pages.get(page.id);
    if (!w) {
      const onInput = (_e: unknown, input: { type: string }) => {
        if (!w!.types.includes(input.type)) return;
        setTimeout(() => {
          const at = w!.types.indexOf(input.type);
          if (at >= 0) w!.types.splice(at, 1);
          if (!w!.types.length) w!.end();
        }); // after the other listeners of this event
      };
      const end = () => {
        clearTimeout(w!.timer);
        page.removeListener('input-event', onInput);
        if (this.pages.get(page.id) === w) this.pages.delete(page.id);
      };
      w = { types: [], timer: setTimeout(() => undefined), end };
      this.pages.set(page.id, w);
      page.on('input-event', onInput);
    }
    w.types.push(type);
    clearTimeout(w.timer);
    w.timer = setTimeout(w.end, MARK_MS);
  }
}

/** Electron's key names as DevTools has them: its key, and the key code an editing key is known by. */
const KEYS: Record<string, [key: string, code: number]> = {
  Backspace: ['Backspace', 8],
  Tab: ['Tab', 9],
  Enter: ['Enter', 13],
  Shift: ['Shift', 16],
  Control: ['Control', 17],
  Alt: ['Alt', 18],
  Escape: ['Escape', 27],
  Space: [' ', 32],
  PageUp: ['PageUp', 33],
  PageDown: ['PageDown', 34],
  End: ['End', 35],
  Home: ['Home', 36],
  Left: ['ArrowLeft', 37],
  Up: ['ArrowUp', 38],
  Right: ['ArrowRight', 39],
  Down: ['ArrowDown', 40],
  Insert: ['Insert', 45],
  Delete: ['Delete', 46],
  Meta: ['Meta', 91],
  ...Object.fromEntries(Array.from({ length: 12 }, (_, i) => [`F${i + 1}`, [`F${i + 1}`, 112 + i]])),
};
/** The keys of a US keyboard that type a sign: its two signs, its place and its key code. */
const SIGNS: [signs: string, code: string, keyCode: number][] = [
  ['`~', 'Backquote', 192],
  ['-_', 'Minus', 189],
  ['=+', 'Equal', 187],
  ['[{', 'BracketLeft', 219],
  [']}', 'BracketRight', 221],
  ['\\|', 'Backslash', 220],
  [';:', 'Semicolon', 186],
  ['\'"', 'Quote', 222],
  [',<', 'Comma', 188],
  ['.>', 'Period', 190],
  ['/?', 'Slash', 191],
  ...[...')!@#$%^&*('].map((sign, n): [string, string, number] => [sign, `Digit${n}`, 48 + n]),
];
const BITS: Record<string, number> = { alt: 1, control: 2, meta: 4, shift: 8 };
const BUTTON_BITS: Record<string, number> = { leftbuttondown: 1, rightbuttondown: 2, middlebuttondown: 4 };
const HELD: Record<number, string> = { 1: 'left', 2: 'right', 4: 'middle' };
const MOUSE: Record<string, [cdp: string, event: string]> = {
  mouseDown: ['mousePressed', 'mouseDown'],
  mouseUp: ['mouseReleased', 'mouseUp'],
  mouseMove: ['mouseMoved', 'mouseMove'],
  mouseWheel: ['mouseWheel', 'mouseWheel'],
};

const bitsOf = (mods: string[] | undefined, table: Record<string, number>) => (mods ?? []).reduce((b, m) => b | (table[m] ?? 0), 0);

/** A key's DevTools params, for Electron's key code. */
function keyParams(keyCode: string): Record<string, unknown> {
  const named = KEYS[keyCode];
  if (named) return { key: named[0], code: named[0] === ' ' ? 'Space' : named[0], windowsVirtualKeyCode: named[1] };
  if (/^[a-z]$/i.test(keyCode))
    return { key: keyCode, code: `Key${keyCode.toUpperCase()}`, windowsVirtualKeyCode: keyCode.toUpperCase().charCodeAt(0) };
  if (/^[0-9]$/.test(keyCode)) return { key: keyCode, code: `Digit${keyCode}`, windowsVirtualKeyCode: keyCode.charCodeAt(0) };
  const sign = SIGNS.find(([signs]) => keyCode.length === 1 && signs.includes(keyCode));
  return sign ? { key: keyCode, code: sign[1], windowsVirtualKeyCode: sign[2] } : { key: keyCode };
}

/** One input event of Electron's shape as its DevTools command, with the input event the page fires for it. */
export function devtoolsEvent(e: Given): { method: string; params: Record<string, unknown>; fires: string } {
  const modifiers = bitsOf(e.modifiers, BITS);
  if ('keyCode' in e) {
    if (e.type === 'char')
      return {
        method: 'Input.dispatchKeyEvent',
        params: { type: 'char', modifiers, text: e.keyCode === 'Enter' ? '\r' : e.keyCode },
        fires: 'char',
      };
    const type = e.type === 'keyDown' ? 'rawKeyDown' : 'keyUp';
    return { method: 'Input.dispatchKeyEvent', params: { type, modifiers, ...keyParams(e.keyCode) }, fires: type };
  }
  const [type, fires] = MOUSE[e.type];
  const buttons = bitsOf(e.modifiers, BUTTON_BITS);
  const params: Record<string, unknown> = { type, x: e.x, y: e.y, modifiers, buttons };
  if ('button' in e) Object.assign(params, { button: e.button, clickCount: e.clickCount });
  else if (e.type === 'mouseMove') params.button = HELD[buttons & -buttons] ?? 'none';
  // Electron's wheel delta is the wheel's turn; DevTools' is how far the page scrolls, the other way
  else Object.assign(params, { deltaX: -(e.deltaX ?? 0), deltaY: -(e.deltaY ?? 0) });
  return { method: 'Input.dispatchMouseEvent', params, fires };
}

/** Pastes as the browser does: the page's own paste first, which gets the markup too, else the text put in. The markup is never put in
 * here: unlike the browser's own paste, that would run what it carries. A page may not read the clipboard itself. */
const pasteScript = (clip: { text: string; html: string }) => `(() => {
  const { text, html } = ${JSON.stringify(clip)};
  let el = document.activeElement ?? document.body;
  while (el.shadowRoot?.activeElement) el = el.shadowRoot.activeElement;
  const clipboardData = new DataTransfer();
  clipboardData.setData('text/plain', text);
  if (html) clipboardData.setData('text/html', html);
  const free = el.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true, composed: true }));
  return !free || document.execCommand('insertText', false, text);
})()`;

export interface InputDeps {
  send: Send;
  marks: InputMarks;
  clip: Clip;
  /** Throws once the input is given up: what waited on the page is not given after the next. */
  check?: () => void;
}

/** The page's input calls, each marked until the page fires its event. A key or text the page did not take is an error. */
export function devtoolsInput(page: InputPage, { send, marks, clip, check = () => undefined }: InputDeps): KeyPage {
  let gone = false; // a key moved the page on, or opened a dialog: the rest of it has nowhere to go
  const inFrame = async (give: (frame: FocusedFrame) => Promise<void>) => {
    const frame = await focusedFrame(send);
    try {
      check();
      await give(frame);
    } finally {
      await frame.end();
    }
  };
  const key = (e: Extract<Given, { keyCode: string }>) => {
    if (gone) return;
    const given = inFrame(async (frame) => {
      const { method, params, fires } = devtoolsEvent(e);
      const give = async () => {
        marks.expect(page, fires);
        if (frame.session) await send(method, params, frame.session);
        else await page.sendInputEvent(e);
      };
      // only a keydown always fires its event: the page that took it may stop the rest
      if (e.type !== 'keyDown') return give();
      const arrived = await keyArrives(frame, give);
      if (arrived === 'lost') throw new Error('the key did not reach the page');
      gone = arrived === 'gone';
    });
    return e.type === 'keyUp' ? given.catch(() => undefined) : given; // its key may have moved the page on
  };
  const command = (c: string) =>
    inFrame(async (frame) => {
      if (c === 'paste') {
        if (!(await frame.run(pasteScript(await clip())))) throw new Error('nothing in the page took the paste');
      } else if (frame.session) {
        marks.expect(page, 'rawKeyDown');
        await send('Input.dispatchKeyEvent', { type: 'rawKeyDown', commands: [c] }, frame.session);
      } else await frame.run(`document.execCommand(${JSON.stringify(c)})`);
    });
  return {
    async sendInputEvent(e) {
      if ('keyCode' in e) return key(e);
      const { method, params, fires } = devtoolsEvent(e);
      const give = await mouseTo(page, method, params);
      check();
      marks.expect(page, fires);
      await give();
    },
    insertText: (text) =>
      inFrame(async (frame) => {
        if (!text) return;
        const give = async () => {
          if (frame.session) await send('Input.insertText', { text }, frame.session);
          else await page.insertText(text);
        };
        if ((await textArrives(frame, give)) === 'lost')
          throw new Error('the text did not reach the page: nothing that takes text has the focus in it');
      }),
    selectAll: () => command('selectAll'),
    copy: () => command('copy'),
    cut: () => command('cut'),
    paste: () => command('paste'),
    undo: () => command('undo'),
    redo: () => command('redo'),
  };
}
