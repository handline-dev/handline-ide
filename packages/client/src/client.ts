import {
  METHODS,
  PROTOCOL,
  type ErrorCode,
  type Event as WireEvent,
  type MethodName,
  type Methods,
  type Notifications,
  type Topic,
} from '#src/protocol.ts';
import { written, type Resumed, type Transport } from '#src/transport.ts';
import { RpcError } from '#src/errors.ts';
import { BytesChannel, paneKey } from '#src/bytes-channel.ts';
import type { TerminalView } from '#src/terminal-view.ts';
import { TextChannel } from '#src/text-channel.ts';
import { Listeners, Served } from '#src/listeners.ts';
import { emitKinded } from '#src/kinded.ts';
import { belowFloor } from '#src/master.ts';
import { OfflineDoor, type OfflineChat } from '#src/offline-door.ts';
import { SessionControl } from '#src/session-control.ts';
import { RECONNECT, Tries, tryMsOf, type Backoff } from '#src/tries.ts';
import type { CallParams, ClientOptions, ConnectionState, DocNotice, Handler, HelloResult, Pending } from '#src/client-options.ts';
import type { ScreenNotice, WebTabNotice } from '#src/client-options.ts';

export type { CallParams, ClientOptions, ConnectionState, HelloResult } from '#src/client-options.ts';

/** Neither changes on a retry: a daemon this client cannot speak to, and a device it no longer knows. */
const final = (e: unknown): e is RpcError => e instanceof RpcError && (e.code === 'protocol' || e.gate === 'unpaired');

export class DaemonClient extends SessionControl {
  state: ConnectionState = 'connecting';
  /** The methods a relay answers. */
  get relayed(): string[] {
    return Object.keys(this.opts.relay ?? {});
  }
  hello: HelloResult | null = null;
  /** Why the client stopped for good: the daemon's refusal that a retry would not change. */
  refusal: RpcError | null = null;

  private transport: Transport | null = null;
  private door: OfflineDoor | null = null;
  private nextId = 1;
  private pending = new Map<number, Pending>();
  private waitingForOpen: { ok: () => void; fail: (e: Error) => void }[] = [];
  private topics = new Set<Topic>();
  private cursor: number | undefined;
  private eventHandlers = new Listeners<WireEvent>();
  private docHandlers = new Listeners<DocNotice>();
  /** Notices of the screen sources this connection watches (screen.attach). */
  readonly screen = new Listeners<ScreenNotice>();
  /** Notices to the app that serves web tabs (webtab.serve on this connection). */
  readonly webTab = new Listeners<WebTabNotice>();
  /** The calls the daemon makes to this client (Served.set). */
  readonly served = new Served();
  private gapHandlers = new Listeners<Notifications['gap']>();
  private resumeHandlers = new Listeners<Resumed>();
  private wasOpen = false; // the next connection is a reconnect
  private stateHandlers = new Listeners<ConnectionState>();
  private retryHandlers = new Listeners<string>();
  /** Why the newest reconnect try failed; null once a connection opens. */
  retryReason: string | null = null;
  private readonly text: TextChannel = new TextChannel({
    call: (method, params) => this.call(method, params),
    callNow: (method, params) => this.callNow(method, params),
    connected: () => !this.closing && this.transport !== null,
    open: () => !this.closing && this.state === 'open',
    styled: () => !!this.hello?.capabilities.terminal_format?.includes('styled'),
    reattachBytes: (key) => this.bytes.reattach(key),
  });
  /** The terminal channel in format `bytes`, for a pane that renders the host's own escape codes. */
  readonly bytes = new BytesChannel(
    (m, p) => this.call(m, p),
    (m, p) => this.callNow(m, p),
    (key) => this.text.reattach(key),
  );
  private requestCounter = 0;
  private closing = false;
  private tries = 0; // each open counts one
  private dropped = 0; // the newest try given up on
  private opening = 0; // the try shaking hands, 0 when none
  private giveUp: AbortController | null = null; // the connect in flight's
  private readonly retry = new Tries();

  private opts: ClientOptions;
  constructor(opts: ClientOptions) {
    super();
    this.opts = opts;
  }

  // ---- connection ----

  /** Connects and says hello, within the deadline a reconnect try has; a failure is told on `onRetry` as a reconnect's is, and retrying it
   *  is the caller's. Rejects when the daemon speaks a protocol this client does not know. */
  async start(): Promise<HelloResult> {
    this.retry.takeWake();
    try {
      const ms = tryMsOf(this.opts.reconnect || undefined);
      await this.retry.once({ open: () => this.open(), drop: () => this.dropTry() }, ms);
    } catch (e) {
      if (!this.closing && !final(e) && this.retry.takeWake()) return this.start();
      if (this.closing && !final(e)) throw new RpcError('transport', 'client closed');
      if (!final(e)) this.retryHandlers.emit((this.retryReason = e instanceof Error ? e.message : String(e)));
      throw e;
    }
    return this.hello!;
  }

  close(): void {
    this.closing = true;
    this.retry.wake(); // a try or a wait in flight ends now, not at its deadline
    this.giveUp?.abort();
    this.setState('closed');
    this.transport?.close();
    this.failPending(new RpcError('transport', 'client closed'));
  }

  /** Whether the newest tries reached this Mac's offline door instead of the daemon: only offlineChat is answered. */
  get offline(): boolean {
    return this.door !== null;
  }

  /** An agent's chat as this Mac's copy of the person's store holds it; refused `store offline` when this Mac may not answer. */
  offlineChat(agent: string): Promise<OfflineChat> {
    return this.door?.chat(agent) ?? Promise.reject(new RpcError('transport', 'not connected'));
  }

  onState(fn: Handler<ConnectionState>): () => void {
    return this.stateHandlers.add(fn);
  }

  /** The machine woke or came back online: a reconnect in progress drops its try or its wait and tries now, from the shortest wait; so
   *  does a first connect once a try of it failed (the one at launch is left alone). */
  retryNow(): void {
    if (this.state === 'reconnecting' || (this.state === 'connecting' && this.retryReason !== null)) this.retry.wake();
  }

  /** Each failed reconnect try, with why. */
  onRetry(fn: Handler<string>): () => void {
    return this.retryHandlers.add(fn);
  }

  private setState(s: ConnectionState): void {
    if (this.state === s) return;
    this.state = s;
    if (s === 'closed') this.door?.close(); // a client stopped for good reads no copy
    this.stateHandlers.emit(s);
  }

  /** Connects and shakes hands. A connection that fails part way is closed here, and its retry is the caller's. */
  private async open(): Promise<void> {
    if (this.closing) throw new RpcError('transport', 'client closed');
    const n = ++this.tries;
    const giveUp = new AbortController();
    this.giveUp = giveUp;
    let t: Transport;
    try {
      t = await this.opts.connect(giveUp.signal);
    } finally {
      if (this.giveUp === giveUp) this.giveUp = null;
    }
    if (this.closing || this.dropped >= n) {
      t.close(); // closed, or given up on, while the connect was on its way
      throw new RpcError('transport', this.closing ? 'client closed' : 'try given up');
    }
    this.transport = t;
    t.onmessage = (m) => this.receive(t, m);
    t.onclose = () => this.lost(t);
    this.opening = n;
    try {
      await this.handshake(t);
      if (this.dropped >= n) throw new RpcError('transport', 'try given up');
    } catch (e) {
      // Left open, it would stay connected to the daemon with no one reading it, one more for every retry. The offline door is kept.
      if (this.door?.transport !== t) {
        t.onclose = null;
        t.close();
      }
      if (this.transport === t) this.transport = null;
      throw e;
    } finally {
      if (this.opening === n) this.opening = 0;
    }
    this.wasOpen = true;
    this.retryReason = null;
    this.door?.close();
    this.setState('open');
    for (const w of this.waitingForOpen.splice(0)) w.ok();
    this.text.reattachAll();
    void this.bytes.reattachAll();
  }

  /** Ends the try in flight: its transport closed and its handshake calls failed. */
  private dropTry(): void {
    this.dropped = this.tries;
    this.giveUp?.abort();
    const t = this.transport;
    if (this.opening !== this.tries || !t) return;
    t.onclose = null;
    t.close();
    this.transport = null;
    this.failInflightInternal();
  }

  private async handshake(t: Transport): Promise<void> {
    const hello = await this.callNow('hello', {
      client: this.opts.client,
      protocol: PROTOCOL,
      token: typeof this.opts.token === 'function' ? this.opts.token() : this.opts.token,
      key: this.opts.key?.() ?? undefined,
    });
    // Not a connection: nothing waiting is sent to it, so no write is refused and lost.
    if ((hello as { offline?: boolean }).offline) {
      this.door ??= new OfflineDoor(t, () => (this.door = null));
      throw new RpcError('transport', 'main computer offline');
    }
    if (hello.min_client > PROTOCOL || hello.protocol < PROTOCOL) {
      t.onclose = null;
      t.close();
      this.setState('closed');
      this.closing = true;
      throw new RpcError(
        'protocol',
        `Handline service speaks protocol ${hello.protocol} (needs client ${hello.min_client}+); this client speaks ${PROTOCOL}`,
        { reason: 'Open the Handline app' },
      );
    }
    const founder = typeof this.opts.founder === 'function' ? this.opts.founder() : this.opts.founder;
    if (founder && hello.role !== 'owner')
      throw new RpcError('transport', `Handline service took this app as ${hello.role}: your key was not accepted`);
    belowFloor(this.opts.master, hello);
    this.hello = hello;
    // Pending writes go first with their old ids and request_ids: a daemon that already did one
    // answers from its stored reply instead of repeating it.
    for (const p of this.pending.values()) this.transmit(p);
    await this.resubscribe();
  }

  private async resubscribe(): Promise<void> {
    // A reconnect resumes from the last event seen: the daemon replays what was missed, or sends a gap when it keeps no longer that far
    // back. With no event seen yet it resumes at the newest, and the screens read again.
    const back = this.wasOpen;
    const from = this.cursor;
    const since = back && from === undefined ? { resume: 'latest' as const } : { since: from };
    const r = this.topics.size && (await this.callNow('subscribe', { topics: [...this.topics], ...since }));
    // A newest cursor below the last one seen is another log (a master restored from a copy that lost its tail): nothing is replayed, its
    // new events reuse the ids, and the screens read again.
    const behind = Boolean(r) && from !== undefined && r !== 0 && r.cursor < from;
    if (r && (this.cursor === undefined || behind)) this.cursor = r.cursor;
    if (back) this.resumeHandlers.emit({ from, replayed: Boolean(r) && from !== undefined && !behind });
  }

  private lost(t: Transport): void {
    if (t !== this.transport || this.closing) return;
    this.transport = null;
    this.bytes.markStale();
    this.failInflightInternal();
    // Lost while opening: `open` fails and whoever called it retries. A second loop here would double on every failure.
    if (this.opening) return;
    const r = this.opts.reconnect;
    if (r === false) {
      this.setState('closed');
      this.failPending(new RpcError('transport', 'connection lost'));
      return;
    }
    this.setState('reconnecting');
    void this.reconnect(r ?? RECONNECT);
  }

  private reconnect(r: Backoff): Promise<void> {
    return this.retry.loop(r, {
      stopped: () => this.closing,
      open: () => this.open(),
      drop: () => this.dropTry(),
      failed: (e) => {
        if (!final(e)) return void this.retryHandlers.emit((this.retryReason = e instanceof Error ? e.message : String(e)));
        this.refusal = e;
        this.closing = true;
        this.setState('closed');
        this.failPending(e);
      },
    });
  }

  // ---- calls ----

  /** Set by an app that keeps the person's writes on the device until the daemon answered: told of each at its press, before it waits its
   *  turn, it returns the params to send. */
  pressed?: <M extends MethodName>(method: M, params: CallParams<M>) => CallParams<M>;
  /** Stops a discarded unanswered write from being replayed by the app on its next launch. */
  abandon?: (requestId: string) => void;

  /** Calls a method. Writes get a request_id here unless the caller gave one. */
  async call<M extends MethodName>(method: M, params: CallParams<M>): Promise<Methods[M]['result']> {
    const relayed = this.opts.relay?.[method];
    if (relayed) return relayed(params);
    if (this.closing) throw new RpcError('transport', 'client closed');
    if (this.state !== 'open') await new Promise<void>((ok, fail) => this.waitingForOpen.push({ ok, fail }));
    let p: Record<string, unknown> = params;
    if (METHODS[method].write && p.request_id === undefined) {
      p = { ...p, request_id: this.newRequestId() };
    }
    return new Promise((resolve, reject) => {
      const entry: Pending = { id: this.nextId++, method, params: p, resolve: resolve as Pending['resolve'], reject };
      this.pending.set(entry.id, entry);
      this.transmit(entry);
    });
  }

  private newRequestId(): string {
    return this.opts.newRequestId?.() ?? `${this.opts.client}-${Date.now().toString(36)}-${++this.requestCounter}`;
  }

  private callNow<M extends MethodName>(method: M, params: CallParams<M>): Promise<Methods[M]['result']> {
    return new Promise((resolve, reject) => {
      const entry: Pending = { id: this.nextId++, method, params, resolve: resolve as Pending['resolve'], reject };
      this.inflightInternal.add(entry.id);
      this.pending.set(entry.id, entry);
      this.transmit(entry);
    });
  }
  // Handshake and re-establish calls belong to one connection: they fail with it instead of being resent.
  private inflightInternal = new Set<number>();
  private failInflightInternal(): void {
    for (const id of this.inflightInternal) {
      this.pending.get(id)?.reject(new RpcError('transport', 'connection lost'));
      this.pending.delete(id);
    }
    this.inflightInternal.clear();
  }

  private transmit(p: Pending): void {
    this.transport?.send(JSON.stringify({ jsonrpc: '2.0', id: p.id, method: p.method, params: p.params }));
  }

  private failPending(e: Error): void {
    const waiters = this.waitingForOpen;
    this.waitingForOpen = [];
    for (const w of waiters) w.fail(e);
    for (const p of this.pending.values()) p.reject(e);
    this.pending.clear();
    this.inflightInternal.clear();
  }

  private receive(t: Transport, line: string): void {
    if (t !== this.transport) return;
    if (this.state === 'open') this.heardAt = Date.now();
    let msg: {
      id?: unknown;
      result?: unknown;
      error?: { message: string; data?: Record<string, unknown> };
      method?: string;
      params?: unknown;
    };
    try {
      msg = JSON.parse(line);
    } catch {
      return;
    } // a line that is not JSON is not ours to act on
    if (msg.method && msg.id === undefined) {
      this.notice(msg.method, msg.params);
      return;
    }
    if (msg.method) return void this.served.answer({ id: msg.id, method: msg.method, params: msg.params }, (l) => written(t, l));
    if (typeof msg.id !== 'number') return;
    const p = this.pending.get(msg.id);
    if (!p) return; // a reply to a resent call that already finished
    this.pending.delete(msg.id);
    this.inflightInternal.delete(msg.id);
    if (msg.error) {
      const e = msg.error;
      p.reject(Object.assign(new RpcError((e.data?.code as ErrorCode | undefined) ?? 'internal', e.message, e.data), { method: p.method }));
    } else p.resolve(msg.result);
  }

  // ---- event stream ----

  /** Streams events for these topics, replacing none already asked for. A reconnect resumes from the last event seen. */
  async subscribe(topics: Topic[]): Promise<void> {
    const added = topics.filter((t) => !this.topics.has(t));
    for (const t of added) this.topics.add(t);
    if (!added.length && this.cursor !== undefined) return;
    let refusal: RpcError | undefined;
    // Each round drops a topic the daemon named, so the rounds are bounded by the topics followed.
    for (let rounds = this.topics.size; ; rounds--) {
      try {
        const r = await this.call('subscribe', { topics: [...this.topics], since: this.cursor });
        this.cursor ??= r.cursor;
        break;
      } catch (e) {
        // A refused topic must not ride along on every reconnect. The daemon names the one it refused: only that one goes, and the
        // rest (this call's and another call's added meanwhile) are asked again. A refusal naming none drops everything this call added.
        const named = e instanceof RpcError && typeof e.data?.topic === 'string' ? e.data.topic : undefined;
        if (named === undefined || rounds < 0) {
          for (const t of added) this.topics.delete(t);
          throw e;
        }
        this.topics.delete(named as Topic);
        if (added.includes(named as Topic)) refusal ??= e as RpcError;
        if (!this.topics.size) break;
      }
    }
    if (refusal) throw refusal;
  }
  onEvent(fn: Handler<WireEvent>): () => void {
    return this.eventHandlers.add(fn);
  }
  /** The connection is back: what was missed is replayed (`replayed`), else read again what is shown. */
  onResume(fn: Handler<Resumed>): () => void {
    return this.resumeHandlers.add(fn);
  }
  /** A shared document this connection has open changed (doc_changed) or was let go (doc_closed). */
  onDoc(fn: Handler<DocNotice>): () => void {
    return this.docHandlers.add(fn);
  }
  /** The daemon dropped history this client needed: refetch what the events described. */
  onGap(fn: Handler<Notifications['gap']>): () => void {
    return this.gapHandlers.add(fn);
  }

  private notice(method: string, params: unknown): void {
    switch (method) {
      case 'event': {
        const e = params as WireEvent;
        if (e.cursor > 0) {
          // cursor 0 is a live-only event (devices): no replay sends it twice, and it moves no cursor
          if (this.cursor !== undefined && e.cursor <= this.cursor) return; // replayed twice
          this.cursor = e.cursor;
        }
        this.eventHandlers.emit(e);
        break;
      }
      case 'gap': {
        const g = params as Notifications['gap'];
        this.cursor = g.cursor;
        this.gapHandlers.emit(g);
        break;
      }
      case 'frame':
      case 'resize':
      case 'holder':
      case 'marker': {
        if ((method === 'marker' || method === 'holder') && this.bytes.notice(method, params)) return; // the bytes attach owns this terminal, not the text one
        this.text.notice(method, params);
        break;
      }
      default: // a bytes attach's notices (output, snapshot, run, closed) go to its view
        if (!this.bytes.notice(method, params))
          emitKinded(method, params, { doc_: this.docHandlers, screen_: this.screen, webtab_: this.webTab });
    }
  }

  // ---- terminal channel ----

  /** Attaches a view that stays current, through reconnects, until every holder has detached. Holders share one view per agent. */
  attachTerminal(agent: string): Promise<TerminalView> {
    return this.text.open(agent);
  }

  /** Watches a run or other pane by its terminal handle, with styled rows where supported. */
  attachTerminalPane(handle: string): Promise<TerminalView> {
    return this.text.open(paneKey(handle), handle);
  }

  /** Lets go of one hold; the daemon is told to stop only when the last holder does. */
  detachTerminal(agent: string): Promise<void> {
    return this.text.close(agent);
  }
  detachTerminalPane(handle: string): Promise<void> {
    return this.text.close(paneKey(handle));
  }

  /** Sends input on the current connection only. A lost connection must never replay the person's keystrokes. */
  async sendTerminalInput(terminal: string, text: string): Promise<Methods['terminal.input']['result']> {
    if (this.state !== 'open' || !this.transport) throw new RpcError('transport', 'connection lost');
    return this.callNow('terminal.input', { ...this.typedBytes(terminal, text, { enter: false }), request_id: this.newRequestId() });
  }
  /** Fetches older scrollback into the view. Lines that scrolled off while attached arrive on a fresh attach. */
  async loadOlder(v: TerminalView, limit = 100): Promise<void> {
    await this.text.loadOlder(v, limit);
  }
}
