// The person's press or key on a page an agent drives holds it (webtab.held), so every other device shows them on it, until they press
// elsewhere in the app or leave it; a key in a password field marks it for the hold's end to empty, and ends the hold when the page
// navigates too. The agent's input is told apart by the endpoint's mark (web-endpoint.ts acting), held until the page fires its event.
import type { ShellWebTabNotice } from '@handline/app-core/shared';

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

export interface HoldsDeps {
  /** Tells the daemon of tab's hold: webtab.held, or webtab.continue, which answers once the typed password fields are emptied. */
  call(method: 'webtab.held' | 'webtab.continue', tab: string): Promise<unknown>;
  forward(notice: ShellWebTabNotice): void;
  /** Whether an agent drives the tab now. */
  driven(tab: string): boolean;
}

/** The tabs the person holds, here or from a watch: what ends each hold, and what the app window is told of it. */
export class TabHolds {
  private holds = new Set<string>();
  /** Of those, the ones held by a press here, not a watch's take. */
  private mine = new Set<string>();
  /** The tabs being given back, each with the newer pause made meanwhile, which the give-back leaves: a press here, one the person has
   * left again (given back next), or a watch's take. */
  private ending = new Map<string, 'press' | 'left' | 'take' | null>();
  /** The held tabs with a password field the person typed into: their page navigating ends the hold, the form gone with it. */
  private typed = new Set<string>();
  private d: HoldsDeps;
  constructor(d: HoldsDeps) {
    this.d = d;
  }

  /** Held, by a press here or a watch's take. */
  has(tab: string): boolean {
    return this.holds.has(tab);
  }

  /** Held by a press here. */
  byPress(tab: string): boolean {
    return this.mine.has(tab);
  }

  /** Whether a press on the tab has nothing to tell the daemon. Of a hold being given back only a press made meanwhile counts. */
  told(tab: string): boolean {
    return this.holds.has(tab) && (!this.ending.has(tab) || this.ending.get(tab) === 'press');
  }

  /** The person pressed or typed in the tab an agent drives. */
  press(tab: string): void {
    if (this.ending.has(tab)) {
      this.ending.set(tab, 'press');
      this.typed.delete(tab); // emptied by the give-back: typing there marks it again
    }
    this.holds.add(tab);
    this.mine.add(tab);
    this.d.forward({ kind: 'webtab_held', tab });
    // not told: the person's next press or key tells it
    void this.d.call('webtab.held', tab).catch(() => {
      if (this.ending.has(tab)) this.ending.set(tab, null);
      this.end(tab);
    });
  }

  typedPassword(tab: string): void {
    if (!this.mine.has(tab) || this.typed.has(tab)) return;
    this.typed.add(tab);
    this.d.forward({ kind: 'webtab_password', tab });
  }

  navigated(tab: string): void {
    if (this.typed.has(tab)) void this.giveBack(tab);
  }

  /** Every tab a press here holds goes back to its agent, but the one `kept` answers true for. */
  leave(kept: (tab: string) => boolean): void {
    for (const tab of this.mine) if (!kept(tab)) void this.giveBack(tab);
  }

  /** The daemon's word of who holds the tab, null for nobody: true when this pauses it. */
  holder(tab: string, name: string | null | undefined): boolean {
    if (!name) {
      this.end(tab);
      return false;
    }
    // Not over a press here: a holder named after it may be the daemon's word of that press.
    if (this.ending.get(tab) === null) this.ending.set(tab, 'take');
    if (!this.d.driven(tab) || this.holds.has(tab)) return false;
    this.holds.add(tab); // taken in a watch: paused here as by the person's own click
    return true;
  }

  /** The agent driving the tab changed: its hold ends, and a newer pause was of the agent that left. */
  agentChanged(tab: string): void {
    if (this.ending.has(tab)) this.ending.set(tab, null);
    this.end(tab);
  }

  /** The hold ends, by any road: the window stops treating the tab as held. */
  end(tab: string): void {
    this.mine.delete(tab);
    this.typed.delete(tab);
    if (this.holds.delete(tab)) this.d.forward({ kind: 'webtab_resumed', tab });
  }

  /** A window loaded anew knows no hold: the ones that last are told again. */
  retell(): void {
    for (const tab of this.holds) this.d.forward({ kind: 'webtab_held', tab });
    for (const tab of this.typed) this.d.forward({ kind: 'webtab_password', tab });
  }

  /** The daemon is gone, and every hold with it. */
  clear(): void {
    for (const tab of [...this.holds]) this.end(tab);
  }

  private async giveBack(tab: string): Promise<void> {
    if (this.ending.has(tab)) {
      if (this.ending.get(tab) === 'press') this.ending.set(tab, 'left');
      return;
    }
    this.ending.set(tab, null);
    try {
      await this.d.call('webtab.continue', tab);
      const newer = this.ending.get(tab);
      this.ending.delete(tab);
      // The daemon takes the calls in order: this one ends the hold the press made.
      if (newer === 'left') return this.giveBack(tab);
      this.givenBack(tab, newer);
    } catch (err) {
      this.ending.delete(tab);
      this.d.forward({ kind: 'webtab_resume_failed', tab, message: err instanceof Error ? err.message : String(err) });
    }
  }

  private givenBack(tab: string, newer?: 'press' | 'take' | null): void {
    if (!newer) return this.end(tab);
    if (newer === 'take') {
      this.mine.delete(tab); // the watch's to end now
      this.typed.delete(tab);
      return;
    }
    // Said again: a press that came after the daemon let go was followed by its word of that.
    if (!this.d.driven(tab)) return;
    this.holds.add(tab);
    this.mine.add(tab);
    this.d.forward({ kind: 'webtab_held', tab });
  }
}
