// The person's press or key on a page an agent drives holds it (webtab.held), so every other device shows them on it, until they press
// elsewhere in the app or leave it; a key in a password field marks it for the hold's end to empty, and ends the hold when the page
// navigates too. The agent's input is told apart by the endpoint's mark (web-endpoint.ts acting), held until the page fires its event.

/** Puts the focused field in the page's record of password fields a person typed into, which the hold's end empties (the daemon's
 * emptyTyped, go/internal/browser/cast.go, reads the same record); true when the focus is a password field. */
export const MARK_TYPED = `(() => {
	const el = document.activeElement;
	if (!el || el.tagName !== "INPUT" || el.type !== "password") return false;
	const s = window[Symbol.for("typedPasswords")] ||= new Set();
	if (s.has(el)) return true;
	s.add(el);
	if (el.form) el.form.addEventListener("submit", () => s.delete(el), {once: true});
	return true;
})()`;

export interface HoldPage {
  readonly id: number;
  isDestroyed(): boolean;
  executeJavaScript(code: string): Promise<unknown>;
  on(event: 'before-input-event' | 'before-mouse-event', listener: (e: unknown, input: { type: string }) => void): unknown;
  removeListener(event: 'before-input-event' | 'before-mouse-event', listener: (e: unknown, input: { type: string }) => void): unknown;
}

export interface HoldDeps {
  acting(page: { id: number }): boolean;
  /** Whether it is the input of a person holding the tab from a watch, whose hold the daemon has already. */
  remote(page: { id: number }): boolean;
  /** Whether an agent drives the tab now (webtab_user), and whether the person holds it already. */
  driven(tab: string): boolean;
  isHeld(tab: string): boolean;
  /** The person pressed or typed in the tab an agent drives: told once, until they go elsewhere in the app, the page navigates or the
   * agent leaves it. */
  held(tab: string): void;
  /** The person's key landed in a password field of the tab. */
  typed(tab: string): void;
  /** The person's press or key on this page: the agent's input on it waits for quiet, and their holds on every other page end. */
  pressed(page: { id: number }, by: 'press' | 'key'): void;
}

/** Follows the person's presses and keys on tab's page; answers what stops following, and what counts text they compose in the page,
 * which fires no key there, as a key of theirs. A key of theirs marks the password field it lands in, driven or not, so a tab an agent
 * takes later is emptied of it too (the main frame's fields only). */
export function followPerson(tab: string, page: HoldPage, d: HoldDeps): { off: () => void; composed: () => void } {
  const person = (key: boolean) => {
    d.pressed(page, key ? 'key' : 'press');
    if (d.driven(tab) && !d.isHeld(tab) && !d.remote(page)) d.held(tab);
    if (key)
      void page.executeJavaScript(MARK_TYPED).then(
        (password) => password === true && d.typed(tab),
        () => undefined,
      );
  };
  const onKey = (_e: unknown, input: { type: string }) => input.type === 'keyDown' && !d.acting(page) && person(true);
  const onMouse = (_e: unknown, input: { type: string }) => input.type === 'mouseDown' && !d.acting(page) && person(false);
  page.on('before-input-event', onKey);
  page.on('before-mouse-event', onMouse);
  const off = () => {
    if (page.isDestroyed()) return;
    page.removeListener('before-input-event', onKey);
    page.removeListener('before-mouse-event', onMouse);
  };
  return { off, composed: () => person(true) }; // never an agent's: it may not compose (web-endpoint.ts)
}

type InputListener = (e: unknown, input: { type: string }) => void;
/** The app window's own contents (the chat, the sidebar, a page's toolbar). */
export interface HostPage {
  on(event: 'before-input-event' | 'before-mouse-event', listener: InputListener): unknown;
  removeListener(event: 'before-input-event' | 'before-mouse-event', listener: InputListener): unknown;
}

/** The app window itself, which loses focus when the person goes to another app. */
export interface HostWindow {
  on(event: 'blur', listener: () => void): unknown;
  removeListener(event: 'blur', listener: () => void): unknown;
}

/** How the person went outside: a press or a key in the app window itself, or out of it. */
export type Outside = 'press' | 'key' | 'away';
/** Calls outside on the person's press or key in the app window itself, with its input event, and when the window loses focus: a hold
 * ends as soon as the person leaves the app, coming back to it holding nothing. */
export function followHost(host: HostPage, win: HostWindow | null, outside: (by: Outside, input?: { type: string }) => void): () => void {
  const onKey: InputListener = (_e, input) => input.type === 'keyDown' && outside('key', input);
  const onMouse: InputListener = (_e, input) => input.type === 'mouseDown' && outside('press', input);
  const onBlur = () => outside('away');
  host.on('before-input-event', onKey);
  host.on('before-mouse-event', onMouse);
  win?.on('blur', onBlur);
  return () => {
    win?.removeListener('blur', onBlur);
    host.removeListener('before-input-event', onKey);
    host.removeListener('before-mouse-event', onMouse);
  };
}

export interface FocusWindow {
  isFocused(): boolean;
  on(event: 'focus' | 'blur', listener: () => void): unknown;
}

/** Tells as the app window gains and loses the system's focus; answers what tells its focus now. */
export function followFocus(win: FocusWindow, tell: (said: { focused: boolean }) => void): () => void {
  win.on('focus', () => tell({ focused: true }));
  win.on('blur', () => tell({ focused: false }));
  return () => tell({ focused: win.isFocused() });
}
