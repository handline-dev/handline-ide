// Keeps the person's focus where it is while a press is given to a web tab's page. Chromium moves the window's focus into the page with
// every press, before the page sees it, and has no press that does not. So the focus goes back in the same turn, before a key of the
// person's can follow it: a press on the app window itself takes it back, one the window's preload swallows (keepTyping).
import { sendKey, type KeyPage } from '#src/web-input.ts';

type InputListener = (e: unknown, input: { type: string }) => void;
/** The part of Electron's before-input-event input this reads. */
type Pointer = { type: string; button?: string; modifiers?: string[] };
type Key = { type: string; key: string; alt: boolean; control: boolean; meta: boolean; shift: boolean };
type KeyListener = (e: { preventDefault(): void }, input: Key) => void;
type Modifier = 'alt' | 'meta' | 'shift';
type Press = { type: 'mouseDown' | 'mouseUp'; x: number; y: number; button: 'left'; clickCount: number; modifiers: Modifier[] };
/** The app window's contents, which holds the web tabs' pages. */
export interface FocusHost {
  readonly id: number;
  isDestroyed(): boolean;
  sendInputEvent(e: Press): void;
  executeJavaScript(code: string): Promise<unknown>;
  on(event: 'before-input-event', listener: KeyListener): unknown;
  removeListener(event: 'before-input-event', listener: KeyListener): unknown;
}
/** The part of a page (Electron's WebContents) that says whether it has the window's focus. */
export interface FocusPage extends KeyPage {
  readonly id: number;
  isDestroyed(): boolean;
  /** Null or undefined unless the window's focus is in the page. */
  readonly focusedFrame: unknown;
  readonly hostWebContents: unknown;
  executeJavaScriptInIsolatedWorld(world: number, scripts: { code: string }[]): Promise<unknown>;
  on(event: 'input-event', listener: InputListener): unknown;
  removeListener(event: 'input-event', listener: InputListener): unknown;
}

interface DrivenPage {
  isDestroyed(): boolean;
  debugger: { sendCommand(method: string, params?: object): Promise<unknown> };
}

/** The press that takes the focus back: at the window's very corner with three keys held, which no hand does. */
const BACK = { x: 0, y: 0, button: 'left', clickCount: 1, modifiers: ['alt', 'meta', 'shift'] } satisfies Omit<Press, 'type'>;
const isBack = (e: MouseEvent) => {
  const corner = e.clientX === BACK.x && e.clientY === BACK.y;
  return corner && e.altKey && e.metaKey && e.shiftKey;
};
/** How long a press waits on a letter being composed (한 from ㅎ, ㅏ, ㄴ) after its last key, or on a button the person holds after its
 * last move: a press ends the letter, or the drag, where it is. */
export const LETTER_MS = 2000;

/** The window's word to the shell that the person composes a letter in it, or no more. */
export const COMPOSING = 'handline:composing';

let giving = false;
/** Whether the app window's input event now is the press that takes the focus back, not the person's. */
export const givingPress = (): boolean => giving;
/** How many other web tabs are getting the person back now. */
let returning = 0;
/** Whether the app window's input event now is of the focus on its way back, not the person using the window. */
export const givingBack = (): boolean => giving || returning > 0;

/** When the person last typed at a letter still being composed in each app window. */
const composing = new Map<number, number>();
export function hostComposes(host: { id: number }, { on }: { on: boolean }): void {
  if (on) composing.set(host.id, Date.now());
  else composing.delete(host.id);
}

/** When the person last moved with a button held in each app window: a selection, a splitter. */
const holding = new Map<number, number>();
export function hostPointer(host: { id: number }, { type, button = '', modifiers = [] }: Pointer): void {
  // a system says a drag's button in one or the other
  const drags = ['left', 'middle', 'right'].includes(button) || modifiers.some((m) => /buttondown$/i.test(m));
  const held = type === 'mouseDown' || (type === 'mouseMove' && drags);
  if (held) holding.set(host.id, Date.now());
  else if (type === 'mouseUp' || type === 'mouseMove') holding.delete(host.id); // the system takes the release of a dragged item
}

const soon = <T>(v: T) => new Promise<T>((r) => setTimeout(() => r(v), NEAR_MS));

/** An id of our own among the page's isolated worlds. */
const LETTER_WORLD = 741;
const LETTER = `(() => {
  const l = (globalThis.letter ??= { at: 0 });
  if (!l.on) {
    l.on = true;
    for (const t of ['compositionstart', 'compositionupdate']) addEventListener(t, () => (l.at = Date.now()), { capture: true });
    addEventListener('compositionend', () => (l.at = 0), { capture: true });
  }
  return Date.now() - l.at < ${LETTER_MS};
})()`;
/** Whether the person composes a letter in the page's main frame now. The page tells from the first ask on, so each is asked as it opens. */
export function pageComposes(page: FocusPage): Promise<boolean> {
  if (page.isDestroyed()) return Promise.resolve(false);
  const asked = page.executeJavaScriptInIsolatedWorld(LETTER_WORLD, [{ code: LETTER }]).then(
    (v) => v === true,
    () => false,
  );
  return Promise.race([asked, soon(false)]); // a page that hangs
}

const otherIn = (host: unknown, pages: () => Iterable<FocusPage>) =>
  [...pages()].find((p) => !p.isDestroyed() && p.hostWebContents === host && p.focusedFrame);

/** Waits until a press on the page would break off nothing the person does in the window or in another web tab. */
export async function handsFree(page: FocusPage, pages: () => Iterable<FocusPage>): Promise<void> {
  const recent = (at: number | undefined) => at !== undefined && Date.now() - at < LETTER_MS;
  for (;;) {
    const host = page.isDestroyed() ? null : (page.hostWebContents as FocusHost | null | undefined);
    if (!host || page.focusedFrame) return;
    const other = otherIn(host, pages);
    if (!recent(composing.get(host.id)) && !recent(holding.get(host.id)) && !(other && (await pageComposes(other)))) return;
    await new Promise((r) => setTimeout(r, 20));
  }
}

function giveBack(host: FocusHost): void {
  giving = true;
  try {
    for (const type of ['mouseDown', 'mouseUp'] as const) host.sendInputEvent({ type, ...BACK });
  } finally {
    giving = false;
  }
}

/** Puts the focus back into another web tab's page the person was in: from the window, whose own word that the focus left may come after
 * and take it out again. What they type meanwhile goes on to the page. */
async function backInto(host: FocusHost, page: FocusPage): Promise<void> {
  const onKey: KeyListener = (e, k) => {
    e.preventDefault();
    const modifiers = (k.alt ? 1 : 0) | (k.control ? 2 : 0) | (k.meta ? 4 : 0) | (k.shift ? 8 : 0);
    const typed = [...k.key].length === 1 && !(modifiers & 6) ? k.key : '';
    const text = k.key === 'Enter' ? '\r' : typed;
    if (!page.isDestroyed()) void sendKey(page, { type: k.type, key: k.key, text, modifiers }).catch(() => undefined);
  };
  returning++;
  host.on('before-input-event', onKey);
  const focus = `(() => { for (const w of document.querySelectorAll('webview')) try { if (w.getWebContentsId() === ${page.id}) { w.blur(); w.focus(); } } catch { /* not loaded yet */ } })()`;
  // the person's own press in the window ends it: they are there now
  const there = () => host.isDestroyed() || page.isDestroyed() || page.focusedFrame || holding.has(host.id);
  try {
    for (const until = Date.now() + NEAR_MS; !there() && Date.now() < until;) {
      await Promise.race([host.executeJavaScript(focus).catch(() => undefined), soon(undefined)]); // a window reloading never answers
      await new Promise((r) => setTimeout(r, 20));
    }
  } finally {
    returning--;
    if (!host.isDestroyed()) host.removeListener('before-input-event', onKey);
  }
}

/** How many drive each page now: an agent, a watch. */
const drivers = new WeakMap<object, number>();
/** Has the page act as if it had the focus while it is driven: a field or menu that closes as the focus leaves stays open. Answers what
 * ends it. */
export function actFocused(page: DrivenPage, lease: { held(): boolean }): () => void {
  const focus = (enabled: boolean) =>
    void page.debugger.sendCommand('Emulation.setFocusEmulationEnabled', { enabled }).catch(() => undefined);
  drivers.set(page, (drivers.get(page) ?? 0) + 1);
  focus(true);
  return () => {
    const left = (drivers.get(page) ?? 1) - 1;
    drivers.set(page, left);
    if (!left && lease.held() && !page.isDestroyed()) focus(false);
  };
}

/** Whether a DevTools input command may move the focus into the page. */
export const movesFocus = (method: string, params: Record<string, unknown>): boolean =>
  method === 'Input.dispatchMouseEvent'
    ? params.type === 'mousePressed'
    : ['Input.dispatchTouchEvent', 'Input.synthesizeTapGesture', 'Input.emulateTouchFromMouseEvent'].includes(method);

/** Gives a press to the page, the person's focus staying where it is. `pages`: every page open, one of which may have the focus. */
export async function keepFocus<T>(page: FocusPage, pages: () => Iterable<FocusPage>, press: () => Promise<T>): Promise<T> {
  const host = page.hostWebContents as FocusHost | null | undefined;
  if (!host || page.focusedFrame) return press();
  const other = otherIn(host, pages);
  let gave = false;
  let done = false;
  const back = () => {
    if (gave || page.isDestroyed() || !page.focusedFrame) return;
    gave = true;
    if (host.isDestroyed()) return;
    giveBack(host);
    if (other) void backInto(host, other);
  };
  page.on('input-event', back); // fires as the press goes in, the focus just moved
  try {
    const given = press().finally(() => (done = true));
    given.catch(() => undefined); // read below
    // a press in a frame from another site fires no event here
    for (const until = Date.now() + MOVED_MS; !gave && !done && Date.now() < until;) {
      await new Promise((r) => setImmediate(r));
      back();
    }
    return await given;
  } finally {
    if (!page.isDestroyed()) page.removeListener('input-event', back);
  }
}

/** How long after a press was given the focus may still move: the press itself may wait on a dialog it opened. */
const MOVED_MS = 1000;
/** How close together the window's word that its focus left and the press that takes it back come, in either order. */
const NEAR_MS = 200;

/** In the app window, before its page: swallows the press that takes the focus back, so nothing in the window feels it, gives the
 * focus back to the field that had it, which loses it as the focus leaves, and tells when the person is composing a letter. */
export function keepTyping(win: Window, tell: (composing: { on: boolean }) => void): void {
  let left: { el: HTMLElement; at: number } | null = null;
  let backAt = -Infinity;
  const refocus = () => {
    const { el, at } = left ?? { el: null, at: 0 };
    const near = Math.max(performance.now() - at, performance.now() - backAt) < NEAR_MS;
    if (near && el?.isConnected && win.document.activeElement !== el) el.focus({ preventScroll: true });
  };
  win.addEventListener(
    'blur',
    (e) => {
      if (!(e.target as Partial<Node>).nodeType) return; // the window's own
      left = e.relatedTarget ? null : { el: e.target as HTMLElement, at: performance.now() };
      refocus();
    },
    { capture: true },
  );
  const swallow = (e: Event) => {
    if (!isBack(e as MouseEvent)) return;
    if (e.type !== 'pointerdown') e.preventDefault(); // prevented, it would send no mousedown, whose default moves the focus
    e.stopImmediatePropagation();
    if (e.type !== 'mousedown') return;
    backAt = performance.now();
    refocus();
  };
  for (const type of ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click']) win.addEventListener(type, swallow, { capture: true });
  for (const type of ['compositionstart', 'compositionupdate']) win.addEventListener(type, () => tell({ on: true }), { capture: true });
  win.addEventListener('compositionend', () => tell({ on: false }), { capture: true });
}
