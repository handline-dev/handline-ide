// Input given to a web tab's page through its debugger: Electron's own input calls reach only the top frame, so a field in a frame
// from another site (a sign-in form) took no key, press or drag. A page fires DevTools input's event before or after the command's
// answer, so the input stays marked as given until that event.
import type { KeyPage } from '#src/web-input.ts';

/** The part of a page (Electron's WebContents) whose input events tell given input from the person's. */
export interface InputPage {
  readonly id: number;
  on(event: 'input-event', listener: (e: unknown, input: { type: string }) => void): unknown;
  removeListener(event: 'input-event', listener: (e: unknown, input: { type: string }) => void): unknown;
}
export type Send = (method: string, params: Record<string, unknown>) => Promise<unknown>;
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
  Delete: ['Delete', 46],
  Meta: ['Meta', 91],
  ...Object.fromEntries(Array.from({ length: 12 }, (_, i) => [`F${i + 1}`, [`F${i + 1}`, 112 + i]])),
};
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
  return { key: keyCode };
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

/** The page's input calls carried out through its debugger, each marked until the page fires its event. */
export function devtoolsInput(page: InputPage, send: Send, marks: InputMarks): KeyPage {
  const give = (e: Given) => {
    const { method, params, fires } = devtoolsEvent(e);
    marks.expect(page, fires);
    return send(method, params).then(() => undefined);
  };
  const command = (c: string) => {
    marks.expect(page, 'rawKeyDown');
    return send('Input.dispatchKeyEvent', { type: 'rawKeyDown', commands: [c] }).then(() => undefined);
  };
  return {
    sendInputEvent: give,
    insertText: async (text) => void (await send('Input.insertText', { text })),
    selectAll: () => command('selectAll'),
    copy: () => command('copy'),
    cut: () => command('cut'),
    paste: () => command('paste'),
    undo: () => command('undo'),
    redo: () => command('redo'),
  };
}
