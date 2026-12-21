// The daemon's asks about a web tab watched as pictures (the agent's browser in a watch): picture it while watched (webtab_watch), and
// give the holder's input from the watch to its page (webtab_input) as the person's own.
import type { WebTabNotice } from '@handline/client';
import { PageCast, within, type CastPage, type Frame } from '#src/web-cast.ts';
import { MARK_TYPED } from '#src/web-hold.ts';
// import { followPasskeys } from '#src/web-passkey.ts';
import type { PasskeyPage } from '#src/web-passkey.ts';
import { movePage, sendScreenInput, type KeyPage, type NavPage, type ScreenInput } from '#src/web-input.ts';
import { leases as appLeases, type DebugLeases, type Lease } from '#src/debug-lease.ts';
import type { EndpointPage } from '#src/web-endpoint.ts';
import { devtoolsInput, InputMarks, type Clip, type InputPage } from '#src/devtools-input.ts';
import { focusActs, type FocusActs } from '#src/web-act-focus.ts';
import { handsFree, type FocusPage } from '#src/web-focus.ts';

export type WatchPage = CastPage &
  KeyPage &
  NavPage &
  PasskeyPage &
  InputPage &
  Pick<EndpointPage, 'debugger' | 'getURL'> & { readonly id: number; executeJavaScript(code: string): Promise<unknown> };
type Ask = Extract<WebTabNotice, { kind: 'webtab_watch' | 'webtab_input' }>;
type InputAsk = Extract<Ask, { kind: 'webtab_input' }>;
export interface WatchDeps {
  send(tab: string, frame: Frame): Promise<unknown>;
  scale(page: WatchPage): number;
  /** Whether the watched page waits on a passkey request (web-passkey.ts). */
  passkey(tab: string, pending: boolean): void;
  /** Every web tab's page. */
  pages(): Iterable<FocusPage>;
  clip: Clip;
  leases?: DebugLeases;
}
type ActingLease = Lease & { acts: FocusActs };
/** How long one input may wait on its page (a dialog open on it never answers) before the next goes on. */
const INPUT_MS = 2000;

export class TabWatches {
  private watched = new Set<string>();
  /** Each watched tab's page, with a lease on its debugger to give its input through, unless its developer tools have it. */
  private casts = new Map<string, { page: WatchPage; cast: PageCast; passkeys: () => void; lease: ActingLease | null }>();
  /** The pages whose input is a watch's right now: set around the page's own input calls, whose events fire inside the call. */
  private input = new Set<number>();
  /** Input given through the debugger, marked until its page fires its event. */
  private marks = new InputMarks();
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
    return this.input.has(page.id) || this.marks.has(page);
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
    const at = { over: false };
    const given = (send: () => Promise<unknown>) => {
      const acts = [...this.casts.values()].find((c) => c.page === page)?.lease?.acts;
      const sent = () => within(send(), INPUT_MS).finally(() => (at.over = true));
      return acts ? acts.run('input', sent) : sent();
    };
    try {
      if (ev.kind === 'nav') return movePage(page, ev);
      // pasted text fires no input event, which marks the password field a key lands in (web-hold.ts)
      const keys = this.keys(page, at);
      if (ev.kind === 'text') {
        await within(page.executeJavaScript(MARK_TYPED), INPUT_MS).catch(() => undefined);
        await given(() => sendScreenInput(keys, ev));
        return;
      }
      if (ev.kind === 'mouse' && ev.action === 'down') {
        const [url, cast] = [page.getURL(), this.casts.get(n.tab)];
        await handsFree(page, this.d.pages);
        if (page.isDestroyed() || page.getURL() !== url || this.casts.get(n.tab) !== cast) return;
        if (ev.button) this.pressed.set(page.id, ev.button);
      }
      const held = ev.kind === 'mouse' && ev.action === 'move' ? this.pressed.get(page.id) : undefined;
      if (ev.kind === 'mouse' && ev.action === 'up') this.pressed.delete(page.id);
      this.input.add(page.id);
      try {
        await given(() => sendScreenInput(keys, ev, held));
      } finally {
        this.input.delete(page.id);
      }
    } catch {
      // an input the page could not be given: the next one goes on
    }
  }

  /** Where the page's input goes: its debugger, which reaches a frame from another site too, while the watch holds a lease on it. */
  private keys(page: WatchPage, at: { over: boolean }): KeyPage {
    const cast = [...this.casts.values()].find((c) => c.page === page);
    if (cast && !cast.lease?.held()) {
      cast.lease?.give();
      cast.lease = this.lease(page); // its developer tools closed since
    }
    if (!cast?.lease) return page;
    const send = (method: string, params: object, session?: string) => page.debugger.sendCommand(method, params, session);
    const check = () => {
      if (at.over) throw new Error('the page was too slow to take it');
    };
    return devtoolsInput(page, { send, marks: this.marks, pages: this.d.pages, clip: this.d.clip, check });
  }

  /** The tab shows page now (undefined: none): its pictures follow it while it is watched. */
  shows(tab: string, page: WatchPage | undefined): void {
    const had = this.casts.get(tab);
    const want = this.watched.has(tab) && page && !page.isDestroyed() ? page : undefined;
    if (had?.page === want) return;
    had?.cast.stop();
    had?.passkeys();
    had?.lease?.give();
    this.casts.delete(tab);
    if (!want) return;
    const cast = new PageCast(want, { send: (f) => this.d.send(tab, f), scale: () => this.d.scale(want) });
    // Passkey notes are off by the founder's choice; to turn them back on, restore this call and its import,
    // and have followPasskeys send Runtime.enable, without which its binding is lost at the next page:
    // const passkeys = followPasskeys(want, (pending) => this.d.passkey(tab, pending));
    const passkeys = (): void => undefined;
    this.casts.set(tab, { page: want, cast, passkeys, lease: this.lease(want) });
    cast.start();
  }

  private lease(page: WatchPage): ActingLease | null {
    try {
      const lease = (this.d.leases ?? appLeases).take(page);
      const acts = focusActs(page, lease);
      const give = () => {
        acts.end();
        lease.give();
      };
      return { held: lease.held, give, acts };
    } catch {
      return null; // the page's developer tools have it: input goes the page's own way, to its top frame
    }
  }

  /** The daemon is gone: nothing is watched until it asks again. */
  clear(): void {
    for (const { cast, passkeys, lease } of this.casts.values()) {
      cast.stop();
      passkeys();
      lease?.give();
    }
    this.casts.clear();
    this.watched.clear();
    this.pressed.clear();
  }
}
