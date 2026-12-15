// The app window's web tabs, told to the daemon so an agent can drive one: each tab's address, title and the endpoint its page is
// served on (web-endpoint.ts). The endpoint's token goes to the daemon only, which keeps it in memory; it is logged nowhere. The page
// is served under a new token whenever the agent driving it changes, so an endpoint goes with the agent it was given to.
import { randomUUID } from 'node:crypto';
import type { Fail, ShellWebTabNotice } from '@handline/app-core/shared';
import { isLoopbackUrl, type WebTabNotice } from '@handline/client';
import type { WebSocket } from 'ws';
import { fromWindow, type Sender } from '#src/bridge.ts';
import type { EndpointPage } from '#src/web-endpoint.ts';
import { followPerson, type HoldPage } from '#src/web-hold.ts';
import { carried } from '#src/web-own.ts';
import { Remakes, type Go } from '#src/web-remake.ts';
import { TabWatches, type WatchPage } from '#src/web-watch.ts';

type PageEvent = 'destroyed' | 'did-navigate' | 'did-navigate-in-page' | 'page-title-updated' | 'did-start-loading' | 'did-stop-loading';
/** The part of a web tab's page this follows. */
export interface TabPage extends EndpointPage, HoldPage, WatchPage {
  readonly id: number;
  hostWebContents: unknown;
  getType(): string;
  isLoading(): boolean;
  on(event: PageEvent, listener: () => void): unknown;
  on(event: 'before-input-event' | 'before-mouse-event' | 'input-event', listener: (e: unknown, input: { type: string }) => void): unknown;
  removeListener(event: PageEvent, listener: () => void): unknown;
  removeListener(
    event: 'before-input-event' | 'before-mouse-event' | 'input-event',
    listener: (e: unknown, input: { type: string }) => void,
  ): unknown;
}
type Method =
  'webtab.set' | 'webtab.drop' | 'webtab.serve' | 'webtab.held' | 'webtab.continue' | 'webtab.frame' | 'webtab.passkey' | 'webtab.here';
export interface WebTabsDeps {
  page(id: number): TabPage | null | undefined;
  endpoints: {
    serve(page: TabPage): Promise<string>;
    drop(page: TabPage): void;
    acting(page: { id: number }): boolean;
    personActed(page: { id: number }): void;
    /** Gives the page a socket dialled to the master (webtab_dial); false when it is not served or has its connection already. */
    join(page: TabPage, ws: WebSocket): boolean;
  };
  /** Opens the master's door for a page's socket an agent opened there (webtab_dial's dial id). */
  dial(id: string): Promise<WebSocket>;
  /** The node of the master this connection reaches, '' before its hello: an agent's localhost is there. */
  node(): string;
  /** Whether the page is in the session `url` loads in for an agent on `node`: that machine's for a loopback address, else this
   * Mac's own. */
  inSession(page: TabPage, url: string, node: string): Promise<boolean>;
  /** Whether `node` of this Mac's own cluster is another machine. */
  away(node: string): boolean;
  /** The machine the page's localhost is on, null for this Mac, as the window said it. */
  told(page: TabPage, on: On | null): void;
  /** A write on the daemon. */
  call(method: Method, params: Record<string, unknown>): Promise<unknown>;
  /** Hands a daemon notice on to the app window (it opens, closes and marks its tabs). */
  forward(notice: ShellWebTabNotice): void;
  /** The page that shows a tab now, or null once the tab has none. */
  shown?(tab: string, page: TabPage | null): void;
  /** Device pixels per unit of the page's input: the scale factor of the display its window is on. */
  scale(page: TabPage): number;
}
type Caller = Sender & { sender: unknown };
type Held = { page: TabPage; endpoint: string; off: () => void; open?: string; here?: string };

const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });
const rid = () => randomUUID();
type On = { cluster: string; node: string };
const isOn = (v: unknown): v is On => {
  const on = (v ?? {}) as { cluster?: unknown; node?: unknown };
  return typeof on.cluster === 'string' && typeof on.node === 'string';
};
/** The person's use is told at most this often: the daemon only needs which app was used last. */
export const USED_MS = 30_000;

export class WebTabs {
  private tabs = new Map<string, Held>();
  /** Each tab's latest word from the window: a show waiting on its endpoint is dropped if a later word came meanwhile. */
  private said = new Map<string, { word: number; page: TabPage; on?: On | null }>();
  private words = 0;
  /** The agent driving each tab and the node it runs on, as the daemon said (webtab_user). */
  private users = new Map<string, { agent: string; node: string }>();
  /** The tabs whose page the window makes anew: the daemon keeps the tab, its agent and its hold while it has no page. */
  private remaking = new Remakes();
  /** The tabs the person holds: told to the daemon once, until they go elsewhere in the app or the agent leaves the tab. */
  private holds = new Set<string>();
  /** Of those, the ones held by a press here, not a watch's take. */
  private mine = new Set<string>();
  private ending = new Set<string>();
  /** The held tabs with a password field the person typed into: their page navigating ends the hold, the form gone with it. */
  private typed = new Set<string>();
  private serving = false;
  /** When the person last pressed or typed in this app (0: not yet), and when that was last told. */
  private usedAt = 0;
  private toldUsed = 0;
  private usedTimer: ReturnType<typeof setTimeout> | undefined;
  private origin: string;
  private d: WebTabsDeps;
  private watches: TabWatches;
  constructor(origin: string, d: WebTabsDeps) {
    this.origin = origin;
    this.d = d;
    this.watches = new TabWatches({
      send: (tab, f) => d.call('webtab.frame', { tab, ...f, request_id: rid() }),
      scale: (page) => d.scale(page as TabPage),
      passkey: (tab, pending) => void d.call('webtab.passkey', { tab, pending, request_id: rid() }).catch(() => undefined),
    });
  }

  /** The app window says it opens, closes and marks tabs for agents: the daemon is told this connection serves them. */
  ready(e: Caller): { ok: true } | Fail<'bad_request'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    this.serving = true;
    this.serve();
    return { ok: true };
  }

  /** The person pressed or typed in the app's window: the daemon opens an agent's new page in the app used last. */
  used(): void {
    this.usedAt = Date.now();
    if (this.usedTimer) return;
    const wait = this.toldUsed + USED_MS - this.usedAt;
    if (wait <= 0) return this.tellUsed();
    this.usedTimer = setTimeout(() => {
      this.usedTimer = undefined;
      this.tellUsed();
    }, wait);
    this.usedTimer.unref?.(); // a later word, not a reason to keep the app up
  }

  private tellUsed(): void {
    this.toldUsed = Date.now();
    if (this.serving) this.serve();
  }

  private serve(): void {
    void this.d
      .call('webtab.serve', { request_id: rid(), readies: true, ...(this.usedAt ? { used: this.usedAt } : {}) })
      .catch(() => undefined);
  }

  /** The window is gone: no more tabs are opened for agents until a window is ready again. */
  unready(): void {
    this.serving = false;
    this.watches.clear(); // the daemon ends their watches with the window
    void this.d.call('webtab.serve', { stop: true, request_id: rid() }).catch(() => undefined);
  }

  /** The daemon connection dropped: who drives which tab is said again on the next serve. */
  forget(): void {
    const driven = [...this.users.keys()];
    this.users.clear();
    this.remaking.clear();
    this.holds.clear();
    this.mine.clear();
    this.typed.clear();
    this.watches.clear();
    for (const tab of driven) void this.rotate(tab); // the agent's endpoint ends with the daemon's word that it has the tab
  }

  /** Whether the tab's input comes from elsewhere: an agent drives it and the person here has not taken it with a press here (a
   * watch's take is a person on another device). */
  elsewhere(tab: string): boolean {
    return this.users.has(tab) && !this.mine.has(tab);
  }

  /** Whether the input event the page fires now is a watch's. */
  watchInput(page: { id: number }): boolean {
    return this.watches.remote(page);
  }

  /** The person pressed or typed somewhere in the app other than `page` (null: the app window itself): every tab their own press
   * holds elsewhere goes back to its agent, its typed password fields emptied by the daemon. A refusal is told to the window, and the
   * hold stays until the next press outside. A watch's hold is the watch's to end. */
  outside(page: { id: number } | null): void {
    for (const tab of this.mine) if (this.tabs.get(tab)?.page.id !== page?.id) void this.giveBack(tab);
  }

  private async giveBack(tab: string): Promise<void> {
    if (this.ending.has(tab)) return;
    this.ending.add(tab);
    try {
      await this.d.call('webtab.continue', { tab, request_id: rid() });
      this.unhold(tab);
    } catch (err) {
      this.d.forward({ kind: 'webtab_resume_failed', tab, message: err instanceof Error ? err.message : String(err) });
    } finally {
      this.ending.delete(tab);
    }
  }

  /** A daemon notice: the driving agent is kept (a change serves the page anew), and every notice goes on to the window. */
  notice(n: WebTabNotice): void {
    if (n.kind === 'webtab_dial') return void this.dialBack(n.tab, n.dial);
    if (n.kind === 'webtab_open') return this.d.forward({ ...n, node: n.node ?? this.d.node() });
    if (n.kind === 'webtab_go') return void this.go({ ...n, node: n.node ?? this.d.node() });
    if (n.kind === 'webtab_close') this.endRemake(n.tab);
    if (n.kind === 'webtab_watch' || n.kind === 'webtab_input') return void this.watches.ask(n, this.tabs.get(n.tab)?.page);
    if (n.kind === 'webtab_holder' && !n.name) this.unhold(n.tab);
    if (n.kind === 'webtab_holder' && n.name && this.users.has(n.tab) && !this.holds.has(n.tab)) {
      this.holds.add(n.tab); // taken in a watch: paused here as by the person's own click
      void this.rotate(n.tab);
    }
    if (n.kind === 'webtab_user') {
      const was = this.users.get(n.tab)?.agent ?? null;
      if (n.agent) this.users.set(n.tab, { agent: n.agent, node: n.node ?? this.d.node() });
      else this.users.delete(n.tab);
      if (!n.agent) this.endRemake(n.tab);
      if (was !== n.agent) {
        this.unhold(n.tab);
        void this.rotate(n.tab);
      }
    }
    this.d.forward(n);
  }

  /** The agent driving the tab goes to n.url: the page stays where that loads in its session, else the window makes it anew. */
  private async go(n: Go): Promise<void> {
    const user = this.users.get(n.tab);
    if (user) user.node = n.node; // an agent moved to another machine keeps its tab
    if (this.remaking.wait(n)) return;
    const h = this.tabs.get(n.tab);
    if (!h) {
      this.remaking.end(n.tab);
      return this.dropped(n.tab); // no page came of the last one: the agent's next open makes a tab
    }
    let stays: boolean;
    try {
      stays = await this.d.inSession(h.page, n.url, n.node);
    } catch {
      return; // the machine's session could not be readied: the agent's open ends in time, and says so
    }
    if (this.remaking.wait(n)) return; // it went on by itself meanwhile
    if (this.tabs.get(n.tab) !== h || this.holds.has(n.tab)) return; // the person's now: what they do in it is not lost to a blank page
    if (stays) {
      h.open = n.open;
      const s = this.said.get(n.tab);
      if (s) s.on = n.node ? { cluster: '', node: n.node } : null;
      this.tellMachine(n.tab);
      this.d.forward({ ...n, stays });
      return this.tell(n.tab);
    }
    this.remaking.ask(n.tab, n.open);
    this.d.forward(n);
  }

  /** The page went to an own address of its tab's machine by itself: the window makes it anew in that machine's session, on `url`. */
  move(id: number, url: string): void {
    const [tab, s] = [...this.said].find(([, x]) => x.page.id === id) ?? [];
    if (tab === undefined || !s?.on || this.remaking.has(tab)) return;
    this.remaking.move(tab, (next) => {
      this.endRemake(tab);
      if (next) void this.go(next);
    });
    this.d.forward({ kind: 'webtab_move', tab, url, on: s.on });
  }

  /** Nobody waits for the tab's page to be made anew: a tab left with none goes. */
  private endRemake(tab: string): void {
    if (this.remaking.end(tab) && !this.tabs.has(tab)) this.dropped(tab);
  }

  /** Why the agent driving the page may not go to `url` in it: a loopback address is its own machine's, never another's in its place. */
  async astray(page: { id: number }, url: string): Promise<string | null> {
    if (!isLoopbackUrl(url)) return null;
    const [tab, h] = [...this.tabs].find(([, x]) => x.page.id === page.id) ?? [];
    const user = tab && this.users.get(tab);
    if (!h || !user) return null;
    const use = this.d.away(user.node) ? carried(url) : null;
    if (use) return `${new URL(url).host} in this page does not reach the machine you run on: hl browser open ${use} does`; // copy-ok: read by the agent
    if (await this.d.inSession(h.page, url, user.node)) return null;
    return `${new URL(url).host} in this page is not on the machine you run on: hl browser open ${url} opens it from there`; // copy-ok: read by the agent
  }

  /** An agent on the master opened the tab's page there: the socket dialled back carries its DevTools messages. */
  private async dialBack(tab: string, id: string): Promise<void> {
    const h = this.tabs.get(tab);
    if (!h || h.page.isDestroyed()) return;
    let ws: WebSocket;
    try {
      ws = await this.d.dial(id);
    } catch {
      return; // the agent's own connection fails at the master, which says why
    }
    if (this.tabs.get(tab) !== h) return ws.terminate(); // paused (openDoor): a close would wait out its timeout
    this.d.endpoints.join(h.page, ws);
  }

  /** The app window says which page shows a tab, or (id null) that the tab is gone; open names the agent's ask it answers, here the
   * agent whose page the tab takes (Open here). */
  async show(e: Caller, arg: unknown): Promise<{ ok: true } | Fail<'bad_request'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const { tab, id, open, here, closed, on } = (arg ?? {}) as {
      tab?: unknown;
      id?: unknown;
      open?: unknown;
      here?: unknown;
      closed?: unknown;
      on?: unknown;
    };
    if (typeof tab !== 'string' || !tab) return bad('tab is a name');
    if (id === null) {
      this.said.delete(tab);
      this.drop(tab, { closed: closed === true });
      return { ok: true };
    }
    if (typeof id !== 'number' || !Number.isInteger(id)) return bad('id is a number or null');
    const page = this.d.page(id);
    if (!page || !page.hostWebContents || page.hostWebContents !== e.sender || page.getType() !== 'webview')
      return bad('not a page of this window');
    const known = on === null || isOn(on) ? on : undefined;
    const had = this.said.get(tab);
    if (had?.page === page) {
      // Shown, or being shown: only its machine is news.
      if (known !== undefined) had.on = known;
      if (this.tabs.has(tab)) this.tellMachine(tab);
      return { ok: true };
    }
    const word = ++this.words;
    this.said.set(tab, { word, page, on: known });
    this.drop(tab);
    const endpoint = await this.d.endpoints.serve(page);
    const latest = this.said.get(tab);
    if (latest?.word !== word || page.isDestroyed()) {
      const kept = latest?.page === page || [...this.tabs.values()].some((h) => h.page === page);
      if (!kept || page.isDestroyed()) this.d.endpoints.drop(page);
      return { ok: true };
    }
    const remake = this.remaking.end(tab);
    const ask = open ?? remake?.open;
    this.tabs.set(tab, {
      page,
      endpoint,
      off: this.follow(tab, page),
      ...(typeof ask === 'string' && ask ? { open: ask } : {}),
      ...(typeof here === 'string' && here ? { here } : {}),
    });
    this.d.shown?.(tab, page);
    this.watches.shows(tab, page);
    this.tell(tab);
    this.tellMachine(tab);
    if (remake?.next) void this.go(remake.next);
    return { ok: true };
  }

  /** Only of a tab that has its page: what the page asked for meanwhile may move it (move). */
  private tellMachine(tab: string): void {
    const s = this.said.get(tab);
    if (s && s.on !== undefined) this.d.told(s.page, s.on);
  }

  /** Tells the daemon every tab again, and that this connection serves them: on each connect, a restarted daemon knowing none. */
  tellAll(): void {
    if (this.serving) this.serve();
    for (const tab of this.tabs.keys()) this.tell(tab);
  }

  private follow(tab: string, page: TabPage): () => void {
    const tell = () => this.tell(tab);
    const navigated = () => {
      if (this.typed.has(tab)) void this.giveBack(tab);
      tell();
    };
    const gone = () => {
      this.said.delete(tab);
      this.drop(tab);
    };
    const events: PageEvent[] = ['did-navigate-in-page', 'page-title-updated', 'did-start-loading', 'did-stop-loading'];
    for (const ev of events) page.on(ev, tell);
    page.on('did-navigate', navigated);
    page.on('destroyed', gone);
    const person = followPerson(tab, page, {
      acting: (p) => this.d.endpoints.acting(p),
      remote: (p) => this.watches.remote(p),
      driven: (t) => this.users.has(t),
      isHeld: (t) => this.holds.has(t),
      pressed: (p) => {
        if (!this.watches.remote(p)) this.used();
        this.d.endpoints.personActed(p);
        if (this.users.has(tab)) this.d.forward({ kind: 'webtab_person', tab });
        this.outside(p);
      },
      held: (t) => {
        this.holds.add(t);
        this.mine.add(t);
        this.d.forward({ kind: 'webtab_held', tab: t });
        // not told: the person's next press or key tells it
        void this.d.call('webtab.held', { tab: t, request_id: rid() }).catch(() => this.unhold(t));
        void this.rotate(t); // the agent's connection to the page ends: nothing of it runs while the person has it
      },
      typed: (t) => {
        if (this.mine.has(t)) this.typed.add(t);
      },
    });
    return () => {
      person();
      if (page.isDestroyed()) return;
      for (const ev of events) page.removeListener(ev, tell);
      page.removeListener('did-navigate', navigated);
      page.removeListener('destroyed', gone);
    };
  }

  /** Serves the tab's page under a new token and tells it: the old endpoint answers no more. */
  private async rotate(tab: string): Promise<void> {
    const h = this.tabs.get(tab);
    if (!h || h.page.isDestroyed()) return;
    this.d.endpoints.drop(h.page);
    const endpoint = await this.d.endpoints.serve(h.page);
    if (this.tabs.get(tab) !== h || h.page.isDestroyed()) {
      if (!h.page.isDestroyed() && ![...this.tabs.values()].some((x) => x.page === h.page)) this.d.endpoints.drop(h.page);
      return;
    }
    h.endpoint = endpoint;
    this.tell(tab);
  }

  private tell(tab: string): void {
    const h = this.tabs.get(tab);
    if (!h || h.page.isDestroyed()) return;
    const { open, here } = h;
    delete h.open;
    delete h.here;
    const params = {
      tab,
      url: h.page.getURL(),
      title: h.page.getTitle(),
      can_back: h.page.navigationHistory.canGoBack(),
      can_forward: h.page.navigationHistory.canGoForward(),
      loading: h.page.isLoading(),
      endpoint: h.endpoint,
      request_id: rid(),
      ...(open ? { open } : {}),
    };
    const set = this.d.call('webtab.set', params);
    if (!here) return void set.catch(() => undefined);
    // The daemon gives the agent's page to a tab it knows: told first.
    void set
      .then(() => this.d.call('webtab.here', { agent: here, tab, request_id: rid() }))
      .catch((err: unknown) =>
        this.d.forward({ kind: 'webtab_here_failed', tab, message: err instanceof Error ? err.message : String(err) }),
      );
  }

  /** The hold ends, by any road: the window stops treating the tab as held. */
  private unhold(tab: string): void {
    this.mine.delete(tab);
    this.typed.delete(tab);
    if (this.holds.delete(tab)) this.d.forward({ kind: 'webtab_resumed', tab });
  }

  /** `closed`: the person closed the tab, which its agent is told. A page being made anew goes alone, its tab kept. */
  private drop(tab: string, { closed }: { closed: boolean } = { closed: false }): void {
    const h = this.tabs.get(tab);
    const kept = this.remaking.has(tab) && !closed;
    if (!h && (kept || !this.remaking.has(tab))) return;
    this.tabs.delete(tab);
    if (h) {
      this.watches.shows(tab, undefined);
      h.off();
      this.d.shown?.(tab, null);
      this.d.endpoints.drop(h.page);
    }
    if (kept) return;
    this.remaking.end(tab);
    this.dropped(tab, { closed });
  }

  /** The daemon is told the tab is gone. */
  private dropped(tab: string, { closed }: { closed: boolean } = { closed: false }): void {
    this.users.delete(tab);
    this.unhold(tab);
    void this.d.call('webtab.drop', { tab, request_id: rid(), ...(closed ? { closed } : {}) }).catch(() => undefined);
  }
}
