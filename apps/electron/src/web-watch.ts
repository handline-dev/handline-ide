// The daemon's asks about a web tab watched as pictures (the agent's browser in a watch): picture it while watched (webtab_watch), and
// give the holder's input from the watch to its page (webtab_input) as the person's own.
import type { WebTabNotice } from '@handline/client';
import { PageCast, within, type CastPage, type Frame } from '#src/web-cast.ts';
import { MARK_TYPED } from '#src/web-hold.ts';
import { followPasskeys, type PasskeyPage } from '#src/web-passkey.ts';
import { movePage, sendScreenInput, type KeyPage, type NavPage, type ScreenInput } from '#src/web-input.ts';

export type WatchPage = CastPage &
  KeyPage &
  NavPage &
  PasskeyPage & { readonly id: number; executeJavaScript(code: string): Promise<unknown> };
type Ask = Extract<WebTabNotice, { kind: 'webtab_watch' | 'webtab_input' }>;
type InputAsk = Extract<Ask, { kind: 'webtab_input' }>;
export interface WatchDeps {
  send(tab: string, frame: Frame): Promise<unknown>;
  scale(page: WatchPage): number;
  /** Whether the watched page waits on a passkey request (web-passkey.ts). */
  passkey(tab: string, pending: boolean): void;
}
/** How long one input may wait on its page (a dialog open on it never answers) before the next goes on. */
const INPUT_MS = 2000;

export class TabWatches {
  private watched = new Set<string>();
  private casts = new Map<string, { page: WatchPage; cast: PageCast; passkeys: () => void }>();
  /** The pages whose input is a watch's right now: set only around the page's own input calls, whose events fire inside the call. */
  private input = new Set<number>();
  /** Each tab's inputs, given in the order they came. */
  private queues = new Map<string, Promise<void>>();
  /** The button each page has pressed from a watch, which a move carries until it is let go of (a drag). */
  private pressed = new Map<number, string>();
  private d: WatchDeps;
  constructor(d: WatchDeps) {
    this.d = d;
  }

  /** Whether an input event the page fires now came from a watch, whose holder the daemon knows already. */
  remote(page: { id: number }): boolean {
    return this.input.has(page.id);
  }

  ask(n: Ask, page: WatchPage | undefined): Promise<void> {
    if (n.kind === 'webtab_watch') {
      if (n.on) this.watched.add(n.tab);
      else this.watched.delete(n.tab);
      if (n.on) this.casts.get(n.tab)?.cast.refresh(); // a new watcher waits for a first picture
      return Promise.resolve(this.shows(n.tab, page));
    }
    const next = (this.queues.get(n.tab) ?? Promise.resolve()).then(() => this.give(n, page));
    this.queues.set(n.tab, next);
    void next.then(() => this.queues.get(n.tab) === next && this.queues.delete(n.tab));
    return next;
  }

  private async give(n: InputAsk, page: WatchPage | undefined): Promise<void> {
    if (!page || page.isDestroyed()) return;
    const ev = n.event as ScreenInput;
    try {
      if (ev.kind === 'nav') return movePage(page, ev);
      // pasted text fires no input event, which marks the password field a key lands in (web-hold.ts)
      if (ev.kind === 'text') {
        await within(page.executeJavaScript(MARK_TYPED), INPUT_MS).catch(() => undefined);
        await within(sendScreenInput(page, ev), INPUT_MS);
        return;
      }
      if (ev.kind === 'mouse' && ev.button && ev.action === 'down') this.pressed.set(page.id, ev.button);
      const held = ev.kind === 'mouse' && ev.action === 'move' ? this.pressed.get(page.id) : undefined;
      if (ev.kind === 'mouse' && ev.action === 'up') this.pressed.delete(page.id);
      this.input.add(page.id);
      try {
        await within(sendScreenInput(page, ev, held), INPUT_MS);
      } finally {
        this.input.delete(page.id);
      }
    } catch {
      // an input the page could not be given: the next one goes on
    }
  }

  /** The tab shows page now (undefined: none): its pictures follow it while it is watched. */
  shows(tab: string, page: WatchPage | undefined): void {
    const had = this.casts.get(tab);
    const want = this.watched.has(tab) && page && !page.isDestroyed() ? page : undefined;
    if (had?.page === want) return;
    had?.cast.stop();
    had?.passkeys();
    this.casts.delete(tab);
    if (!want) return;
    const cast = new PageCast(want, { send: (f) => this.d.send(tab, f), scale: () => this.d.scale(want) });
    const passkeys = followPasskeys(want, (pending) => this.d.passkey(tab, pending));
    this.casts.set(tab, { page: want, cast, passkeys });
    cast.start();
  }

  /** The daemon is gone: nothing is watched until it asks again. */
  clear(): void {
    for (const { cast, passkeys } of this.casts.values()) {
      cast.stop();
      passkeys();
    }
    this.casts.clear();
    this.watched.clear();
    this.pressed.clear();
  }
}
