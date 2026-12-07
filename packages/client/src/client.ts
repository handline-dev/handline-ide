import {
  METHODS,
  PROTOCOL,
  type ErrorCode,
  type Event as WireEvent,
  type MethodName,
  type Methods,
  type Notifications,
  type Prompt,
  type Topic,
} from '#src/protocol.ts';
import { written, type Resumed, type Transport } from '#src/transport.ts';
import { RpcError } from '#src/errors.ts';
import { BytesChannel } from '#src/bytes-channel.ts';
import { toBase64 } from '#src/byte-terminal-view.ts';
import { applyNotice, TerminalView } from '#src/terminal-view.ts';
import { Listeners, Served } from '#src/listeners.ts';
import { emitKinded } from '#src/kinded.ts';
import { attachLater, prependRows, snapshotOf } from '#src/text-attach.ts';
import { belowFloor } from '#src/master.ts';
import type { CallParams, ClientOptions, ConnectionState, DocNotice, Handler, HelloResult, Pending } from '#src/client-options.ts';
import type { ScreenNotice, WebTabNotice } from '#src/client-options.ts';

export type { CallParams, ClientOptions, ConnectionState, HelloResult } from '#src/client-options.ts';

export class DaemonClient {
  state: ConnectionState = 'connecting';
  /** The methods a relay answers. */
  get relayed(): string[] {
    return Object.keys(this.opts.relay ?? {});
  }
  hello: HelloResult | null = null;
  /** Why the client stopped for good: the daemon's refusal that a retry would not change. */
  refusal: RpcError | null = null;

  private transport: Transport | null = null;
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
  private views = new Map<string, TerminalView>();
  /** The terminal channel in format `bytes`, for a pane that renders the host's own escape codes. */
  readonly bytes = new BytesChannel(
    (m, p) => this.call(m, p),
    (m, p) => this.callNow(m, p),
    (agent) => this.reattachText(agent),
  );
  private holders = new Map<string, number>(); // how many screens hold each agent's view
  private requestCounter = 0;
  private closing = false;
  private opening = false;

  private opts: ClientOptions;
  constructor(opts: ClientOptions) {
    this.opts = opts;
  }

  // ---- connection ----

  /** Connects and says hello. Rejects when the daemon speaks a protocol this client does not know. */
  async start(): Promise<HelloResult> {
    await this.open();
    return this.hello!;
  }

  close(): void {
    this.closing = true;
    this.setState('closed');
    this.transport?.close();
    this.failPending(new RpcError('transport', 'client closed'));
  }

  onState(fn: Handler<ConnectionState>): () => void {
    return this.stateHandlers.add(fn);
  }

  /** Each failed reconnect try, with why. */
  onRetry(fn: Handler<string>): () => void {
    return this.retryHandlers.add(fn);
  }

  private setState(s: ConnectionState): void {
    if (this.state === s) return;
    this.state = s;
    this.stateHandlers.emit(s);
  }

  /** Connects and shakes hands. A connection that fails part way is closed here, and its retry is the caller's. */
  private async open(): Promise<void> {
    const t = await this.opts.connect();
    if (this.closing) {
      t.close(); // closed while the connect was on its way
      throw new RpcError('transport', 'client closed');
    }
    this.transport = t;
    t.onmessage = (m) => this.receive(t, m);
    t.onclose = () => this.lost(t);
    this.opening = true;
    try {
      await this.handshake(t);
    } catch (e) {
      // Left open, it would stay connected to the daemon with no one reading it, one more for every retry.
      t.onclose = null;
      t.close();
      if (this.transport === t) this.transport = null;
      throw e;
    } finally {
      this.opening = false;
    }
    this.wasOpen = true;
    this.retryReason = null;
    this.setState('open');
    for (const w of this.waitingForOpen.splice(0)) w.ok();
  }

  private async handshake(t: Transport): Promise<void> {
    const hello = await this.callNow('hello', {
      client: this.opts.client,
      protocol: PROTOCOL,
      token: typeof this.opts.token === 'function' ? this.opts.token() : this.opts.token,
      key: this.opts.key?.() ?? undefined,
    });
    if (hello.min_client > PROTOCOL || hello.protocol < PROTOCOL) {
      t.onclose = null;
      t.close();
      this.setState('closed');
      this.closing = true;
      throw new RpcError(
        'protocol',
        `The daemon speaks protocol ${hello.protocol} (needs client ${hello.min_client}+); this client speaks ${PROTOCOL}.`,
        { reason: 'Open the Handline app.' },
      );
    }
    const founder = typeof this.opts.founder === 'function' ? this.opts.founder() : this.opts.founder;
    if (founder && hello.role !== 'owner')
      throw new RpcError('transport', `the daemon took this app as ${hello.role}: no founder key accepted`);
    belowFloor(this.opts.master, hello);
    this.hello = hello;
    // Pending writes go first with their old ids and request_ids: a daemon that already did one
    // answers from its stored reply instead of repeating it.
    for (const p of this.pending.values()) this.transmit(p);
    await this.establish();
  }

  private async establish(): Promise<void> {
    // A reconnect resumes at the newest event, not the last seen: the screens read again, and what follows is the changes since.
    const back = this.wasOpen;
    const r =
      this.topics.size &&
      (await this.callNow('subscribe', { topics: [...this.topics], ...(back ? { resume: 'latest' as const } : { since: this.cursor }) }));
    const from = this.cursor;
    if (back && r) this.cursor = r.cursor;
    if (back) this.resumeHandlers.emit({ from });
    // A view that cannot attach now (its agent's session is not up yet after a restart) is tried again on its own: it must not take
    // the whole connection down, which would retry every view and topic in a loop until that one agent is back.
    for (const v of this.views.values())
      await this.attach(v).catch((e) => {
        if (e instanceof RpcError && e.code === 'transport') throw e; // the connection itself went: open fails and is tried again
        attachLater(
          () => this.attach(v),
          () => !this.closing && this.views.get(v.agent) === v && this.state === 'open',
          1000,
        );
      });
    await this.bytes.reattachAll();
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
    void this.reconnect(r ?? { minMs: 250, maxMs: 5000 });
  }

  private async reconnect(r: { minMs: number; maxMs: number }): Promise<void> {
    let delay = r.minMs;
    while (!this.closing) {
      try {
        await this.open();
        return;
      } catch (e) {
        // Neither changes on a retry: a daemon this client cannot speak to, and a device it no longer knows.
        if (e instanceof RpcError && (e.code === 'protocol' || e.gate === 'unpaired')) {
          this.refusal = e;
          this.closing = true;
          this.setState('closed');
          this.failPending(e);
          return;
        }
        this.retryHandlers.emit((this.retryReason = e instanceof Error ? e.message : String(e)));
        await new Promise((res) => setTimeout(res, delay));
        delay = Math.min(delay * 2, r.maxMs);
      }
    }
  }

  // ---- calls ----

  /** Calls a method. Writes get a request_id here unless the caller gave one. */
  async call<M extends MethodName>(method: M, params: CallParams<M>): Promise<Methods[M]['result']> {
    const relayed = this.opts.relay?.[method];
    if (relayed) return relayed(params);
    if (this.closing) throw new RpcError('transport', 'client closed');
    if (this.state !== 'open') await new Promise<void>((ok, fail) => this.waitingForOpen.push({ ok, fail }));
    let p: Record<string, unknown> = params;
    if (METHODS[method].write && p.request_id === undefined) {
      p = { ...p, request_id: this.opts.newRequestId?.() ?? `${this.opts.client}-${Date.now().toString(36)}-${++this.requestCounter}` };
    }
    return new Promise((resolve, reject) => {
      const entry: Pending = { id: this.nextId++, method, params: p, resolve: resolve as Pending['resolve'], reject };
      this.pending.set(entry.id, entry);
      this.transmit(entry);
    });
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

  /** Streams events for these topics, replacing none already asked for. A reconnect resumes at the newest event. */
  async subscribe(topics: Topic[]): Promise<void> {
    const added = topics.filter((t) => !this.topics.has(t));
    for (const t of added) this.topics.add(t);
    if (!added.length && this.cursor !== undefined) return;
    try {
      const r = await this.call('subscribe', { topics: [...this.topics], since: this.cursor });
      this.cursor ??= r.cursor;
    } catch (e) {
      // A refused topic must not ride along on every reconnect.
      for (const t of added) this.topics.delete(t);
      throw e;
    }
  }
  onEvent(fn: Handler<WireEvent>): () => void {
    return this.eventHandlers.add(fn);
  }
  /** The connection is back and the stream restarts at the newest event: read again what is shown. */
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
      case 'output':
      case 'snapshot':
        this.bytes.notice(method, params);
        break;
      case 'frame':
      case 'resize':
      case 'holder':
      case 'marker': {
        if ((method === 'marker' || method === 'holder') && this.bytes.notice(method, params)) return; // the bytes attach owns this terminal, not the text one
        const n = params as { terminal: string; seq: number };
        const v = [...this.views.values()].find((x) => x.terminal === n.terminal);
        if (v?.fits(n.seq)) applyNotice(v, method, params);
        else if (v) void this.attach(v).catch(() => {}); // missed one: take a fresh frame
        break;
      }
      default:
        emitKinded(method, params, { doc_: this.docHandlers, screen_: this.screen, webtab_: this.webTab });
    }
  }

  // ---- terminal channel ----

  /** Attaches a view that stays current, through reconnects, until every holder has detached. Holders share one view per agent. */
  async attachTerminal(agent: string): Promise<TerminalView> {
    const v = this.views.get(agent) ?? new TerminalView(agent);
    this.views.set(agent, v);
    this.holders.set(agent, (this.holders.get(agent) ?? 0) + 1);
    try {
      await this.attach(v);
    } catch (e) {
      this.release(agent);
      throw e;
    }
    return v;
  }
  /** Lets go of one hold; the daemon is told to stop only when the last holder does. */
  async detachTerminal(agent: string): Promise<void> {
    const v = this.views.get(agent);
    if (!v || !this.release(agent)) return;
    await this.call('terminal.detach', { terminal: v.terminal });
    await this.bytes.reattach(agent); // the daemon's detach drops every attach of the terminal, the bytes one too
  }
  /** After a bytes detach: the text view, if one is still held, attaches again. */
  private async reattachText(agent: string): Promise<void> {
    const v = this.views.get(agent);
    if (v) await this.attach(v).catch(() => {});
  }
  /** Drops one hold; true when it was the last, and the view is gone. */
  private release(agent: string): boolean {
    const n = (this.holders.get(agent) ?? 1) - 1;
    if (n > 0) {
      this.holders.set(agent, n);
      return false;
    }
    this.holders.delete(agent);
    this.views.delete(agent);
    return true;
  }
  private async attach(v: TerminalView): Promise<void> {
    const ask = (format: 'text' | 'styled') => {
      const params = { agent: v.agent, format, history: 100 };
      return this.state === 'open' ? this.call('terminal.attach', params) : this.callNow('terminal.attach', params);
    };
    v.setSnapshot(await snapshotOf(ask, !!this.hello?.capabilities.terminal_format?.includes('styled')));
  }

  /** Fetches older scrollback into the view. Lines that scrolled off while attached arrive on a fresh attach. */
  async loadOlder(v: TerminalView, limit = 100): Promise<void> {
    prependRows(v, await this.call('terminal.history', { terminal: v.terminal, before: v.historyFirst, limit, format: v.format }));
  }

  // ---- session control ----

  startSession(agent: string, account?: string) {
    return this.call('session.start', { agent, account });
  }
  restartSession(agent: string, { fresh = false } = {}) {
    return this.call('session.restart', { agent, fresh });
  }
  parkSession(agent: string) {
    return this.call('session.park', { agent });
  }
  stopSession(agent: string, mode: 'exit' | 'close' | 'kill') {
    return this.call('session.stop', { agent, mode });
  }
  /** `enter: false` types without pressing Enter; Enter is its own keystroke. */
  sendInput(agent: string, text: string, enter = true) {
    return this.call('session.input', { agent, text, enter });
  }
  /** True when the daemon serves the bytes format: typing then goes through `terminal.input`, which `screen_blocker` does not refuse. */
  get typesBytes(): boolean {
    return !!this.hello?.capabilities.terminal_format?.includes('bytes');
  }
  /** The `terminal.input` params for typed text; Enter is a carriage return. */
  typedBytes(terminal: string, text: string, { enter }: { enter: boolean }) {
    return { terminal, data: toBase64(new TextEncoder().encode(enter ? `${text}\r` : text)) };
  }
  sendKeys(agent: string, ...keys: string[]) {
    return this.call('session.keys', { agent, keys });
  }
  interrupt(agent: string) {
    return this.call('session.interrupt', { agent });
  }
  async openPrompts(agent: string): Promise<Prompt[]> {
    return (await this.call('prompt.list', { agent })).prompts;
  }
  /** Names the prompt answered: a changed prompt is refused as `stale_prompt` (data.current is the open one) and nothing is sent. */
  answerPrompt(agent: string, prompt: string, choice: string | { text: string }) {
    return this.call('prompt.answer', { agent, prompt, choice });
  }
  /** `force` replaces a person or device that holds the input; the holder is told. */
  takeInput(agent: string, force = false) {
    return this.call('input.take', force ? { agent, force } : { agent });
  }
  releaseInput(agent: string) {
    return this.call('input.release', { agent });
  }
}
