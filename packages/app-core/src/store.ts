// What the apps keep of the daemon outside the query cache (`@handline/app-data`): the connection, who the caller is and what it may call, the
// error line, and the one open agent page (phone). Screens subscribe to it.
import type { DaemonClient } from '@handline/client';
import { RpcError, type ConnectionState, type Event as WireEvent, type TerminalView } from '@handline/client';

export type PageTab = 'chat' | 'terminal';
/** The agent a one-page app has open: which tab shows, and its attached terminal, null for a structured agent, which has none (its row and detail are `useAgentDetail(agent)`). */
export interface Page {
  agent: string;
  tab: PageTab;
  view: TerminalView | null;
}

/** What is a command for a terminal, not words for a person: a flag, a backtick or an `hl` command. */
const COMMAND_LINE = /--\w|`|\bhl [a-z]/;
export const isCommandLine = (s: string): boolean => COMMAND_LINE.test(s);
const firstSentence = (s: string) => s.split(/(?<=[.!?])\s/, 1)[0] ?? s;

/** A daemon starting or started again is back within this. */
const LOST_MS = 5_000;

export interface KeptCaller {
  me: string;
  author: string;
  device: string | undefined;
  name: string;
  served: string[];
  /** When the daemon was last heard, as of the keeping; absent in a copy kept before this was. */
  at?: number | null;
}

/** What the store tells the person, for the screen to draw: a failure (with `retry` behind Try again) stays until closed, `ok` goes by
 * itself. */
export interface StoreNotice {
  level: 'ok' | 'fail';
  text: string;
  /** The whole reason, for a place with room for it; `text` carries its first sentence only. */
  reason?: string;
  retry?: () => void;
}

export class Store {
  client: DaemonClient;
  conn: ConnectionState = 'connecting';
  /** The last try to reach the daemon failed and another is coming: a screen with one connection bar says so there instead of raising a notice. */
  unreachable = false;
  /** Not connected for LOST_MS, at a first connect or after one: what waits for the daemon says it cannot load. */
  lost = false;
  /** Until when what was restored from the device is true. */
  private keptAt: number | null = null;
  me = '';
  /** The name the daemon records on this caller's writes: an agent's own name, else human (a device writes as the founder). */
  author = '';
  /** This browser's device id, when it connects as a paired device (hello's caller). */
  device: string | undefined = undefined;
  /** The caller's name (hello's caller): what the daemon records as the input holder, a device's name for a device. */
  callerName = '';
  /** The methods this caller may use, from hello; a screen shows only what the daemon serves. */
  served = new Set<string>();
  /** A hello answered on this connection; `served` may be a kept copy before that. */
  greeted = false;
  page: Page | null = null;
  /** Counts changes; a UI binding reads it as the snapshot that tells it to draw again. */
  version = 0;
  private wired = false;
  /** The newest failure not yet cleared, for a screen that shows one line (the connection screen). */
  error: string | null = null;
  private told = new Set<(n: StoreNotice) => void>();
  private listeners = new Set<() => void>();
  private openSeq = 0; // the latest openAgent call: an earlier one that finishes late undoes itself
  private offs: (() => void)[] = [];
  private unwatchView: (() => void) | null = null;
  private losing: ReturnType<typeof setTimeout> | undefined;

  constructor(client: DaemonClient) {
    this.client = client;
  }

  subscribe(fn: () => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }
  private emit() {
    this.version++;
    for (const fn of this.listeners) fn();
  }

  /** Whether the daemon lets this caller use the method; false for a daemon that does not serve it. */
  can(method: string): boolean {
    return this.served.has(method);
  }

  /** Connects and learns who the caller is and what it may call; safe to call again after a failure to reach the daemon. */
  async start(): Promise<void> {
    if (!this.wired) {
      this.wired = true;
      this.offs.push(
        this.client.onState((s) => {
          this.conn = s;
          this.watchLost();
          this.emit();
        }),
      );
      this.offs.push(this.client.onEvent((e) => this.onEvent(e)));
      // A failed try may have met the offline door (client.offline).
      this.offs.push(this.client.onRetry(() => this.emit()));
      this.watchLost();
    }
    const hello = await this.client.start();
    this.conn = this.client.state;
    this.me = hello.caller.key;
    this.author = hello.caller.key;
    this.device = hello.caller.device;
    this.callerName = hello.caller.name;
    this.greeted = true;
    this.served = new Set([...hello.methods.filter((m) => m.allowed).map((m) => m.name), ...this.client.relayed]);
    this.emit();
    await this.client.subscribe(['agents']);
  }

  /** Counts the time without a connection, from its first moment; a client closed for good tries no more. */
  private watchLost(): void {
    const { state } = this.client;
    if (state === 'open' || state === 'closed') {
      clearTimeout(this.losing);
      this.losing = undefined;
      if (state === 'open') this.lost = false;
    } else
      this.losing ??= setTimeout(() => {
        this.lost = true;
        this.emit();
      }, LOST_MS);
  }

  /** The app returns to the front: time spent suspended does not count toward losing the connection, so the grace starts again. A connection
   * already said lost stays so until it opens. */
  resumeConnection(): void {
    const { state } = this.client;
    if (!this.wired || this.lost || state === 'open' || state === 'closed') return;
    clearTimeout(this.losing);
    this.losing = undefined;
    this.watchLost();
  }

  /** When the daemon was last heard, in this run or in the one whose kept copy shows; null when that is not known. */
  get heardAt(): number | null {
    return this.client.heardAt ?? this.keptAt;
  }

  /** Who the caller was and what it could call at the last hello, to open the app from before the daemon answers. */
  caller(): KeptCaller | null {
    if (!this.served.size) return null;
    return { me: this.me, author: this.author, device: this.device, name: this.callerName, served: [...this.served], at: this.heardAt };
  }
  /** Takes a kept caller until a hello says otherwise. */
  restore(k: KeptCaller): void {
    if (this.served.size) return;
    this.me = k.me;
    this.author = k.author;
    this.device = k.device;
    this.callerName = k.name;
    this.served = new Set(k.served);
    this.keptAt = k.at ?? null;
    this.emit();
  }

  /** Detaches from the daemon and closes the connection. */
  stop(): void {
    for (const off of this.offs) off();
    this.offs = [];
    this.wired = false;
    clearTimeout(this.losing);
    this.losing = undefined;
    this.lost = false;
    this.unwatchView?.();
    this.unwatchView = null;
    this.page = null;
    this.client.close(); // a restart begins clean; the client is closing, so nothing is detached
  }

  private onEvent(e: WireEvent): void {
    if (e.type === 'agent.removed' && e.agent && this.page?.agent === e.agent) {
      this.tell({ level: 'fail', text: 'This agent was removed' });
      void this.closeAgent();
    }
    this.emit();
  }

  /** Says why a call the person asked for failed: "Couldn't <what>: <first sentence of the reason>", `retry` behind "Try again". A lost connection says nothing here: the banner does, and the reconnect refetches. */
  reportError(what: string, e: unknown, retry?: () => void): void {
    if (e instanceof RpcError && e.code === 'transport') return;
    const rpc = e instanceof RpcError ? e : null;
    const reason = rpc ? (rpc.reason ?? rpc.message) : (e as Error).message;
    const hint = rpc?.hint && !isCommandLine(rpc.hint) ? ` (${rpc.hint})` : '';
    const said = `${firstSentence(reason)}${hint}`;
    // A refusal that says to update the app is one short line for the toast (the Mac cuts a longer one); the whole reason stays behind Details.
    const update = rpc?.gate === 'update';
    this.tell({
      level: 'fail',
      text: update ? 'Update the app to use this' : `Couldn't ${what.charAt(0).toLowerCase()}${what.slice(1)}: ${said}`,
      reason: `${reason}${hint}`,
      retry,
    });
  }

  setUnreachable(v: boolean): void {
    if (this.unreachable === v) return;
    this.unreachable = v;
    this.emit();
  }

  /** Hears each notice the store tells; returns the way to stop. */
  onNotice(fn: (n: StoreNotice) => void): () => void {
    this.told.add(fn);
    return () => this.told.delete(fn);
  }
  private tell(n: StoreNotice): void {
    if (n.level === 'fail') this.error = n.text;
    for (const fn of this.told) fn(n);
    this.emit();
  }

  dismissError(): void {
    if (this.error === null) return;
    this.error = null;
    this.emit();
  }
  /** Says what a call the person asked for did, as a toast that goes by itself. */
  say(message: string): void {
    this.tell({ level: 'ok', text: message });
  }
  /** Shows a sentence the store itself did not produce, such as an unreachable daemon. */
  fail(message: string): void {
    this.tell({ level: 'fail', text: message });
  }

  // ---- the open agent page (one-page apps) ----

  /** Opens the agent's page: attaches its terminal (a structured agent has none) and sets the page. Two quick calls end with the later one open; the earlier one lets go of what it took. */
  async openAgent(agent: string): Promise<void> {
    const seq = ++this.openSeq;
    await this.closeAgent();
    if (seq !== this.openSeq) return;
    let attached = false;
    try {
      // The daemon refuses a terminal to a structured agent, and an agent with no terminal has none to attach: both pages open without
      // one (chat, tasks and actions work; the terminal tab offers to start one). A failed read is left to the attach to report.
      const { structured, bare } = await this.client.call('agent.get', { agent }).then(
        (d) => ({ structured: d.structured === true, bare: d.terminal === null }),
        () => ({ structured: false, bare: false }),
      );
      if (seq !== this.openSeq) throw new Superseded();
      if (structured || bare) {
        this.dismissError();
        this.page = { agent, tab: 'chat', view: null };
        this.emit();
        return;
      }
      const view = await this.client.attachTerminal(agent);
      attached = true;
      if (seq !== this.openSeq) throw new Superseded();
      this.dismissError();
      this.unwatchView = view.subscribe(() => this.emit());
      this.page = { agent, tab: 'chat', view };
      this.emit();
    } catch (e) {
      if (attached) await this.client.detachTerminal(agent).catch(() => {});
      if (!(e instanceof Superseded)) this.reportError('open', e);
    }
  }
  /** Attaches the open page's terminal once the agent has one (it was started from the page); a refusal leaves the page as it is. */
  async attachView(): Promise<void> {
    const p = this.page;
    if (!p || p.view) return;
    const view = await this.client.attachTerminal(p.agent).catch(() => null);
    if (!view) return;
    if (this.page !== p) return void this.client.detachTerminal(p.agent).catch(() => {});
    this.unwatchView = view.subscribe(() => this.emit());
    this.page = { ...p, view };
    this.emit();
  }
  async closeAgent(): Promise<void> {
    const p = this.page;
    if (!p) return;
    this.unwatchView?.();
    this.unwatchView = null;
    this.page = null;
    this.emit();
    if (p.view) await this.client.detachTerminal(p.agent).catch(() => {});
  }
  setTab(tab: PageTab): void {
    if (this.page) {
      this.page = { ...this.page, tab };
      this.emit();
    }
  }
  loadOlder(): Promise<void> {
    const v = this.page?.view;
    if (!v) return Promise.resolve();
    return this.client.loadOlder(v).then(
      () => {},
      (e) => this.reportError('load older', e),
    );
  }
}

/** A later openAgent took over while this one was attaching. */
class Superseded extends Error {}
