// Each web tab's page as its own DevTools endpoint for the agent's browser: loopback, a random token per page, /json/list showing only
// that page; never Electron's app-wide port. Commands go to the page's debugger (leased with the element pick); what reaches past the
// page is refused, and a few run the page's own way (web-input.ts; a reload, which over DevTools destroys a web tab's page).
import { randomBytes, timingSafeEqual } from 'node:crypto';
import http from 'node:http';
import type { Duplex } from 'node:stream';
import { WebSocketServer, type RawData, type WebSocket } from 'ws';
import { leases as appLeases, type DebugLeases, type Lease, type Leased } from '#src/debug-lease.ts';
import { sendKey, sendPress } from '#src/web-input.ts';
import { devtoolsInput, InputMarks, type Clip, type InputPage } from '#src/devtools-input.ts';
import { focusActs, type FocusActs } from '#src/web-act-focus.ts';
import { isMouse, mouseTo } from '#src/web-paint/frame-mouse.ts';
import type { FrameLike } from '#src/web-paint/frames.ts';
import { attachable } from '#src/web-address.ts';
import { sizeOf, type Size } from '#src/web-size.ts';
import { ownFiles } from '#src/web-agent-files.ts';

type OnMessage = (...message: [event: unknown, method: string, params: unknown, sessionId?: string]) => void;
/** The part of a page (Electron's WebContents) its endpoint uses. */
export interface EndpointPage extends InputPage {
  readonly id: number;
  isDestroyed(): boolean;
  getURL(): string;
  getTitle(): string;
  reload(): void;
  reloadIgnoringCache(): void;
  readonly mainFrame: { readonly framesInSubtree: readonly (FrameLike & { executeJavaScript(code: string): Promise<unknown> })[] };
  debugger: Leased['debugger'] & {
    sendCommand(method: string, params?: object, sessionId?: string): Promise<unknown>;
    on(event: 'message', listener: OnMessage): unknown;
    removeListener(event: 'message', listener: OnMessage): unknown;
  };
}

/** The domains an agent may use: the page's own document, scripts, input, look and log. Anything else (the browser, other targets,
 * storage of any site, request interception, tracing) reaches past the page. Within the page the agent has what the page has,
 * the signed-in sites it loads included: driving the person's own web tab is the point. */
const DOMAINS = new Set([
  'Page',
  'Runtime',
  'DOM',
  'DOMSnapshot',
  'CSS',
  'Input',
  'Emulation',
  'Accessibility',
  'Overlay',
  'Log',
  'Inspector',
  'Network',
]);
/** Methods of those domains that still reach past the page: cookies and kept sessions of any site, the shared cache, a fetch with the
 * session's credentials, request interception, downloads into any folder, closing or raising the tab, the person's file chooser, where
 * on this Mac a chosen file is; under their old names too. A file a command names is kept to the agent's own (web-agent-files.ts). */
const REFUSED_METHODS = new Set([
  'Network.getCookies',
  'Network.getAllCookies',
  'Network.setCookie',
  'Network.setCookies',
  'Network.deleteCookies',
  'Network.clearBrowserCookies',
  'Network.clearBrowserCache',
  'Network.loadNetworkResource',
  'Network.setCookieControls',
  'Network.setRequestInterception', // its events carry the raw Set-Cookie headers, as the held ones do
  'Network.enableDeviceBoundSessions',
  'Network.deleteDeviceBoundSession',
  'Page.getCookies',
  'Page.deleteCookie',
  'Page.close',
  'Page.crash',
  'Page.setDownloadBehavior',
  'Page.bringToFront',
  'Page.setInterceptFileChooserDialog', // the app's, for the person's own chooser (web-paint/app.ts)
  'Page.handleFileChooser',
  'Page.addScriptToEvaluateOnLoad', // the old name of ADD_SCRIPT: its scripts would stay when the agent lets the page go
  'DOM.getFileInfo',
  'Input.imeSetComposition', // would break off the letters the person composes in the page
]);
/** Events not passed on: the raw Cookie and Set-Cookie headers, HttpOnly ones included, and the frames web-frame.ts attaches to. */
const HELD_EVENTS = new Set([
  'Network.requestWillBeSentExtraInfo',
  'Network.responseReceivedExtraInfo',
  'Target.attachedToTarget',
  'Target.detachedFromTarget',
]);

/** Why the method is refused, or null. */
export function refusal(method: string, params: Record<string, unknown>): string | null {
  if (!DOMAINS.has(method.split('.')[0]) || REFUSED_METHODS.has(method)) return `${method} reaches past this page`;
  if (method === 'Page.createIsolatedWorld' && params.grantUniveralAccess) return `${method} with universal access reaches past this page`; // copy-ok: read by the agent
  if (method === 'Page.navigate' && !(typeof params.url === 'string' && attachable(params.url)))
    return 'a web tab opens http(s) addresses only'; // copy-ok: read by the agent
  return null;
}

/** The address a command takes the page to: named by it, or a history entry's. */
async function goesTo(page: EndpointPage, method: string, params: Record<string, unknown>): Promise<string | undefined> {
  if (method === 'Page.navigate') return typeof params.url === 'string' ? params.url : undefined;
  if (method !== 'Page.navigateToHistoryEntry') return;
  const h = (await page.debugger.sendCommand('Page.getNavigationHistory')) as { entries: { id: number; url: string }[] };
  return h.entries.find((e) => e.id === params.entryId)?.url;
}

/** What a console read turns on. Left on, Runtime is a known sign of an automated browser while the person browses on, and neither tells
 * the next read what it kept: each does so only as it is turned on. */
const CONSOLE_ON = new Set(['Runtime.enable', 'Log.enable']);

const ADD_SCRIPT = 'Page.addScriptToEvaluateOnNewDocument';
/** Gives a page back its own alert, confirm and prompt (dialogScript in go/internal/browser/dialog.go). */
export const OWN_DIALOGS = 'window[Symbol.for("hlDialogs")]?.off?.()';

const SIZE_METHODS = new Set(['Emulation.setDeviceMetricsOverride', 'Emulation.clearDeviceMetricsOverride']);

/** The tab size an agent's command asks for: a width and height of 0 clears it, as DevTools has it. */
export function agentSize(method: string, params: Record<string, unknown>): Size | null {
  if (method === 'Emulation.clearDeviceMetricsOverride' || (params.width === 0 && params.height === 0)) return null;
  const size = sizeOf({ width: params.width, height: params.height });
  if (size === undefined) throw new Error('a size is whole pixels from 1 to 10000');
  return size;
}

/** How long the agent's input waits after the person's last press or key: past the pauses inside a person's own typing. */
const QUIET_MS = 2000;

type Served = {
  token: Buffer;
  target: string;
  page: EndpointPage;
  socket: WebSocket | null;
  onDetach: () => void;
  /** The scripts its agent's commands gave every new document of the page, by what they were given as: each one's identifier. */
  scripts: Map<string, string>;
  quieting?: boolean;
};

/** One message of a page's connection, with what it came over. */
type Command = { s: Served; ws: WebSocket; lease: Lease; acts: FocusActs; data: RawData };

/** A command to carry out; `check` throws once the page is no longer the agent's. */
type Asked = { method: string; params: Record<string, unknown>; check: () => void };

const isInput = (data: RawData) => /"method"\s*:\s*"Input\./.test(data.toString());

export class PageEndpoints {
  private server: http.Server | null = null;
  private starting: Promise<void> | null = null;
  private port = 0;
  private served = new Map<EndpointPage, Served>();
  private wss = new WebSocketServer({ noServer: true, maxPayload: 16 << 20 });
  private leases: DebugLeases;
  /** The agent's input, marked until its page fires its event. */
  private marks = new InputMarks();
  /** Sizes the page's tab (web-size.ts): an agent's size is the tab's, the one the person picks. */
  private sized?: (page: EndpointPage, size: Size | null) => Promise<void>;
  /** When the person last pressed or typed on each page: the agent's input waits until that is quiet() ms old. */
  private person = new Map<number, number>();
  private quiet: () => number;
  /** Why the agent driving the page may not go to this address in it, or null (web-tabs.ts). */
  private astray?: (page: EndpointPage, url: string) => Promise<string | null>;
  private clip: Clip;
  /** What agents turned on in each page to read its console, off again once their connection ends. */
  private turnedOn = new WeakMap<EndpointPage, Set<string>>();
  /** What the page was refused, for its log (web-own.ts): told to the agent alone, never to the page. */
  private refusals?: (page: EndpointPage) => string[];
  /** The folder the agent driving the page may give it files from; throws why it may give none (web-agent-files.ts). */
  private files: (page: EndpointPage) => Promise<string>;
  constructor(
    d: {
      leases?: DebugLeases;
      sized?: (page: EndpointPage, size: Size | null) => Promise<void>;
      quiet?: () => number;
      astray?: (page: EndpointPage, url: string) => Promise<string | null>;
      clip?: Clip;
      refusals?: (page: EndpointPage) => string[];
      files?: (page: EndpointPage) => Promise<string>;
    } = {},
  ) {
    this.refusals = d.refusals;
    this.files = d.files ?? (() => Promise.reject(new Error('this page takes no files')));
    this.astray = d.astray;
    this.leases = d.leases ?? appLeases;
    this.sized = d.sized;
    this.quiet = d.quiet ?? (() => QUIET_MS);
    this.clip = d.clip ?? (async () => ({ text: '', html: '' }));
  }

  /** The person pressed or typed on the page: the agent's next input waits for quiet. */
  personActed(page: { id: number }): void {
    this.person.set(page.id, Date.now());
  }

  /** Waits for the person's quiet; the page held, taken or moved on meanwhile refuses the input. */
  private async waitQuiet(s: Served, check: () => void): Promise<void> {
    const url = s.page.getURL();
    s.quieting = true;
    try {
      await this.untilQuiet(s.page);
    } finally {
      s.quieting = false;
    }
    check();
    if (s.page.isDestroyed()) throw new Error('the page is gone');
    if (s.page.getURL() !== url) throw new Error('the page moved on while the person used it');
  }

  private async untilQuiet(page: EndpointPage): Promise<void> {
    for (;;) {
      const left = (this.person.get(page.id) ?? 0) + this.quiet() - Date.now();
      if (left <= 0) return;
      await new Promise((r) => setTimeout(r, left));
    }
  }

  /** Serves the page and answers its endpoint, the token in its path; the same one while the page is served. */
  async serve(page: EndpointPage): Promise<string> {
    await this.start();
    let s = this.served.get(page);
    if (!s) {
      const onDetach = () => this.closeSockets(page);
      s = { token: randomBytes(32), target: `page-${page.id}`, page, socket: null, onDetach, scripts: new Map() };
      page.debugger.on('detach', onDetach);
      this.served.set(page, s);
    }
    return `http://127.0.0.1:${this.port}/${s.token.toString('hex')}`;
  }

  /** Whether an input event the page fires now is the agent's, not the person's. */
  acting(page: { id: number }): boolean {
    return this.marks.has(page);
  }

  /** Stops serving the page: its token no longer answers and its connections close. */
  drop(page: EndpointPage): void {
    const s = this.served.get(page);
    if (!s) return;
    this.served.delete(page);
    this.person.delete(page.id);
    s.socket?.terminate(); // a close would wait on the agent's end; its queued commands end with command's own check
    s.socket = null;
    if (page.isDestroyed()) return;
    page.debugger.removeListener('detach', s.onDetach);
    void this.takeScripts(s);
  }

  stop(): void {
    for (const page of [...this.served.keys()]) this.drop(page);
    this.wss.close();
    this.server?.close();
    this.server = null;
    this.starting = null;
  }

  private start(): Promise<void> {
    this.starting ??= new Promise((resolve, reject) => {
      const server = http.createServer((req, res) => this.http(req, res));
      server.on('upgrade', (req, socket, head) => this.upgrade(req, socket, head));
      server.once('error', reject);
      server.listen(0, '127.0.0.1', () => {
        this.port = (server.address() as { port: number }).port;
        this.server = server;
        resolve();
      });
    });
    return this.starting;
  }

  /** A browser page's request carries an Origin, and a DNS-rebound one a foreign Host: both are refused. */
  private refused(req: http.IncomingMessage): boolean {
    const host = req.headers.host;
    return req.headers.origin !== undefined || (host !== `127.0.0.1:${this.port}` && host !== `localhost:${this.port}`);
  }

  /** The served page whose token starts the path, and the rest of the path. */
  private find(url: string | undefined): { s: Served; rest: string } | null {
    const m = /^\/(?<token>[0-9a-f]{64})(?<rest>\/[^?]*)?/.exec(url ?? '')?.groups;
    if (!m) return null;
    const given = Buffer.from(m.token ?? '', 'hex');
    for (const s of this.served.values()) if (timingSafeEqual(s.token, given)) return { s, rest: m.rest ?? '' };
    return null;
  }

  private http(req: http.IncomingMessage, res: http.ServerResponse): void {
    const send = (status: number, body: unknown) => {
      res.writeHead(status, { 'content-type': 'application/json' });
      res.end(JSON.stringify(body));
    };
    if (this.refused(req)) return send(403, { error: 'refused' });
    const found = this.find(req.url);
    if (!found || found.s.page.isDestroyed()) return send(404, { error: 'no such page' });
    const { s, rest } = found;
    if (rest === '/json' || rest === '/json/list') return send(200, [this.target(s)]);
    if (rest === '/json/version') return send(200, { Browser: 'Handline', 'Protocol-Version': '1.3' });
    if (rest === `/json/activate/${s.target}`) return send(200, 'Target activated');
    send(404, { error: 'not served' });
  }

  private target(s: Served) {
    const ws = `ws://127.0.0.1:${this.port}/${s.token.toString('hex')}/devtools/page/${s.target}`;
    return { id: s.target, type: 'page', title: s.page.getTitle(), url: s.page.getURL(), webSocketDebuggerUrl: ws };
  }

  /** One connection per page at a time: two agents' clients would share the page's one session and its enables. */
  private upgrade(req: http.IncomingMessage, socket: Duplex, head: Buffer): void {
    const found = this.refused(req) ? null : this.find(req.url);
    if (!found || found.rest !== `/devtools/page/${found.s.target}` || found.s.page.isDestroyed()) {
      socket.end('HTTP/1.1 403 Forbidden\r\nConnection: close\r\n\r\n');
      return;
    }
    if (found.s.socket) {
      socket.end('HTTP/1.1 409 Conflict\r\nConnection: close\r\n\r\n');
      return;
    }
    this.wss.handleUpgrade(req, socket, head, (ws) => this.connect(found.s, ws));
  }

  /** A socket the app dialled to its master for this page (webtab_dial), taken as a connection to its endpoint is: one at a time, that
   * page alone, under the same refusals. False, the socket closed, when the page is not served or has its connection already. */
  join(page: EndpointPage, ws: WebSocket): boolean {
    ws.resume(); // openDoor's socket comes paused; the listeners below are added before it reads again, and a refusal's close completes
    const s = this.served.get(page);
    if (!s || s.socket || page.isDestroyed()) {
      ws.close(1013, 'the page is taken');
      return false;
    }
    this.connect(s, ws);
    return s.socket === ws;
  }

  /** The lease is taken once the handshake is done, so a handshake that fails holds nothing. */
  private connect(s: Served, ws: WebSocket): void {
    const { page } = s;
    if (s.socket || page.isDestroyed()) return ws.close(1013, 'the page is taken');
    let lease: Lease;
    try {
      lease = this.leases.take(page);
    } catch {
      return ws.close(1013, "the page's developer tools are open");
    }
    s.socket = ws;
    const onEvent: OnMessage = (...[, method, params, sessionId]) => {
      if (!sessionId && !HELD_EVENTS.has(method) && s.socket === ws && ws.readyState === ws.OPEN)
        ws.send(JSON.stringify({ method, params }));
    };
    page.debugger.on('message', onEvent);
    const acts = focusActs(page, lease);
    // Commands are carried out in the order they came: a key sent the page's own way would otherwise pass a command still running.
    // An input waiting for the person's quiet holds the queue; a read meanwhile goes past it.
    let queue = Promise.resolve();
    ws.on('message', (data: RawData) => {
      if (s.quieting && !isInput(data)) return void this.command({ s, ws, lease, acts, data });
      queue = queue.then(() => this.command({ s, ws, lease, acts, data }));
    });
    ws.once('close', () => {
      if (s.socket === ws) s.socket = null;
      if (!page.isDestroyed()) page.debugger.removeListener('message', onEvent);
      acts.end();
      this.turnOff(page, lease);
      lease.give();
    });
  }

  /** Turns off what agents turned on in a page none is connected to; one connected since does it as its own connection ends. */
  private turnOff(page: EndpointPage, lease: Lease): void {
    if (this.served.get(page)?.socket || !lease.held() || page.isDestroyed()) return;
    for (const domain of this.turnedOn.get(page) ?? []) void page.debugger.sendCommand(`${domain}.disable`).catch(() => undefined);
    this.turnedOn.delete(page);
  }

  private async command({ s, ws, lease, acts, data }: Command): Promise<void> {
    let m: { id?: unknown; method?: unknown; params?: unknown; sessionId?: unknown };
    try {
      m = JSON.parse(data.toString()) as typeof m;
    } catch {
      return;
    }
    if (typeof m.id !== 'number' || typeof m.method !== 'string') return;
    const params = (m.params && typeof m.params === 'object' ? m.params : {}) as Record<string, unknown>;
    let reply: object;
    const check = () => {
      if (this.served.get(s.page) !== s || s.socket !== ws) throw new Error('the page is no longer served here');
      if (!lease.held()) throw new Error("the page's developer tools took the page");
    };
    try {
      if (m.sessionId !== undefined) throw new Error('this endpoint has the page only');
      check();
      if (m.method.startsWith('Input.')) await this.waitQuiet(s, check);
      await this.keepOn(s.page, m.method, params);
      check(); // a person may have taken the page in either wait
      const method = m.method;
      const did = await acts.run(method.startsWith('Input.') ? 'input' : 'other', () => this.run(s, { method, params, check }));
      reply = { id: m.id, result: did ?? {} };
      if (m.method === 'Log.enable') this.logRefused(s.page, ws); // before the reply, as the page's own kept entries come
    } catch (e) {
      reply = { id: m.id, error: { code: -32000, message: e instanceof Error ? e.message : String(e) } };
    }
    if (ws.readyState === ws.OPEN) ws.send(JSON.stringify(reply));
  }

  private logRefused(page: EndpointPage, ws: WebSocket): void {
    if (ws.readyState !== ws.OPEN) return;
    for (const text of this.refusals?.(page) ?? [])
      ws.send(
        JSON.stringify({
          method: 'Log.entryAdded',
          params: { entry: { source: 'security', level: 'error', text, timestamp: Date.now() } },
        }),
      );
  }

  /** Refuses a command that takes the page where its agent may not go in it. */
  private async keepOn(page: EndpointPage, method: string, params: Record<string, unknown>): Promise<void> {
    const to = this.astray && !page.isDestroyed() ? await goesTo(page, method, params) : undefined;
    const stray = to === undefined ? null : await this.astray?.(page, to);
    if (stray) throw new Error(stray);
  }

  private async run(s: Served, { method, params: asked, check }: Asked): Promise<unknown> {
    const { page } = s;
    const why = refusal(method, asked);
    if (why) throw new Error(why);
    if (page.isDestroyed()) throw new Error('the page is gone');
    const params = await ownFiles(method, asked, () => this.files(page));
    if (params !== asked) check(); // the page may have changed hands while its files were looked at
    if (this.sized && SIZE_METHODS.has(method)) return this.sized(page, agentSize(method, params));
    if (CONSOLE_ON.has(method)) this.turnedOn.set(page, (this.turnedOn.get(page) ?? new Set()).add(method.split('.')[0]));
    if (method === ADD_SCRIPT) return this.addScript(s, params);
    if (method === 'Page.reload') return void (params.ignoreCache ? page.reloadIgnoringCache() : page.reload());
    const send = (m: string, p: Record<string, unknown>, session?: string) => page.debugger.sendCommand(m, p, session);
    const own = devtoolsInput(page, { send, marks: this.marks, clip: this.clip, check });
    if (method === 'Input.insertText') return own.insertText(typeof params.text === 'string' ? params.text : '');
    if (method === 'Input.dispatchKeyEvent') {
      if (!(await sendKey(own, params))) throw new Error('not a key this page can be sent');
      return;
    }
    if (method === 'Input.dispatchMouseEvent' && (await sendPress(own, params))) return;
    if (isMouse(method)) {
      const give = await mouseTo(page, method, params);
      check();
      return give();
    }
    return send(method, params);
  }

  /** Gives every new document of the page a script, in place of the same one a command before gave: the app keeps the debugger, which
   * would keep them all. It stays between commands, as the agent's page answers its dialogs then too. */
  private async addScript(s: Served, params: Record<string, unknown>): Promise<unknown> {
    const did = (await s.page.debugger.sendCommand(ADD_SCRIPT, params)) as { identifier: string };
    const given = JSON.stringify(params);
    const before = s.scripts.get(given);
    s.scripts.set(given, did.identifier);
    if (before !== undefined && before !== did.identifier) void this.removeScript(s.page, before);
    if (this.served.get(s.page) !== s && !s.page.isDestroyed()) void this.takeScripts(s); // taken away meanwhile
    return did;
  }

  private removeScript(page: EndpointPage, identifier: string): Promise<unknown> {
    return page.debugger.sendCommand('Page.removeScriptToEvaluateOnNewDocument', { identifier }).catch(() => undefined);
  }

  /** The agent let the page go, or the person took it: its next documents get none of the agent's scripts, and this one its own dialogs. */
  private async takeScripts({ page, scripts }: Served): Promise<void> {
    if (!scripts.size) return;
    const gone = [...scripts.values()].map((identifier) => this.removeScript(page, identifier));
    scripts.clear();
    await Promise.all(gone); // a document loading now may still have got them
    if (page.isDestroyed() || this.served.get(page)?.scripts.size) return; // or its next agent has given its own
    for (const frame of page.mainFrame.framesInSubtree) void frame.executeJavaScript(OWN_DIALOGS).catch(() => undefined);
  }

  private closeSockets(page: EndpointPage): void {
    this.served.get(page)?.socket?.close(1001, 'the page went away');
  }
}
