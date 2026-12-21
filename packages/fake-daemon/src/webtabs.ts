// The fake daemon's side of the app's web tabs (webtab.serve, set, held, continue): with a demo agent set by a seed, it asks the
// app that serves web tabs for one at a sign-up page and, once given it, tells where the agent looks, types and clicks in turn, and
// types and clicks through the page's endpoint as an agent's browser does.
import type { Conn } from '#src/conn.ts';

type Notify = (c: Conn, method: string, params: unknown) => void;
const STEP_MS = 2500;

/** A sign-up page: HANDLINE_FAKE_WEBTAB_URL serves it over http (a web tab loads no data: page). */
const PAGE =
  process.env.HANDLINE_FAKE_WEBTAB_URL ??
  'data:text/html,' +
    encodeURIComponent(`<body style="margin:0;font:14px system-ui">
<h2 style="position:absolute;left:40px;top:20px;margin:0">Create your account</h2>
<input placeholder="you@example.com" style="position:absolute;left:40px;top:90px;width:320px;height:34px;box-sizing:border-box">
<input placeholder="Password" type="password" style="position:absolute;left:40px;top:134px;width:320px;height:34px;box-sizing:border-box">
<button style="position:absolute;left:40px;top:180px;width:80px;height:32px">Sign up</button></body>`);

/** What the agent does in turn: reads the whole page, looks at the button, types in the email, clicks Sign up. */
const STEPS = [
  { act: 'read', box: null },
  { act: 'hover', box: { x: 40, y: 180, width: 80, height: 32 } },
  { act: 'type', box: { x: 40, y: 90, width: 320, height: 34 } },
  { act: 'click', box: { x: 40, y: 180, width: 80, height: 32 } },
];

/** The agent's input for a step, as DevTools calls on the page's endpoint. */
export function stepCalls(act: string): [string, Record<string, unknown>][] {
  if (act === 'type')
    return [
      ['Runtime.evaluate', { expression: 'document.querySelector("input").value = ""; document.querySelector("input").focus()' }],
      ['Input.insertText', { text: 'ann@example.com' }],
    ];
  if (act === 'click')
    return ['mousePressed', 'mouseReleased'].map((type) => [
      'Input.dispatchMouseEvent',
      { type, x: 80, y: 196, button: 'left', clickCount: 1 },
    ]);
  return [];
}

/** Sends calls in turn over the endpoint's one page socket; any failure (the page held, gone) is dropped. */
export async function drive(endpoint: string, calls: [string, Record<string, unknown>][]): Promise<void> {
  if (!calls.length) return;
  try {
    const [page] = (await (await fetch(`${endpoint}/json/list`)).json()) as { webSocketDebuggerUrl: string }[];
    const ws = new WebSocket(page.webSocketDebuggerUrl);
    await new Promise((resolve, reject) => {
      ws.onopen = resolve;
      ws.onerror = reject;
    });
    let id = 0;
    for (const [method, params] of calls)
      await new Promise((resolve) => {
        const n = ++id;
        ws.onmessage = (m) => String(m.data).includes(`"id":${n},`) && resolve(null);
        ws.onclose = () => resolve(null);
        ws.send(JSON.stringify({ id: n, method, params }));
      });
    ws.close();
  } catch {
    /* the agent's next step tries again */
  }
}

export class FakeWebTabs {
  /** The agent that asks for a web tab once the app serves them. */
  demo: string | null = null;
  /** Told the tab the app opened for the demo agent, so its screen names it. */
  onTab: ((tab: string) => void) | null = null;
  private server: Conn | null = null;
  /** Whether the app was asked for the demo agent's tab. */
  private asked = false;
  private timer: ReturnType<typeof setInterval> | undefined;
  private notify: Notify;
  /** The endpoint the app serves the demo tab on, the latest webtab.set's: a hold serves it anew. */
  private endpoint: string | null = null;
  /** The agent using each tab. */
  private users = new Map<string, string>();
  constructor(notify: Notify) {
    this.notify = notify;
  }

  owns = (method: string) => method.startsWith('webtab.');

  call(method: string, p: Record<string, unknown>, c: Conn): unknown {
    if (method === 'webtab.serve') {
      this.server = p.stop ? null : c;
      // Asked for once until the app stops serving: it serves again on the person's presses and after a drop, its tab still there.
      if (!this.server) this.asked = false;
      else if (this.demo && !this.asked) {
        this.asked = true;
        this.notify(c, 'webtab_open', { open: 'demo', agent: this.demo, url: PAGE });
      }
    }
    if (method === 'webtab.set' && typeof p.endpoint === 'string') this.endpoint = p.endpoint;
    // An app back after a drop names the user it last heard of: told the one this daemon knows, or none.
    if (method === 'webtab.drop') this.users.delete(String(p.tab));
    const user = method === 'webtab.set' ? (this.users.get(String(p.tab)) ?? null) : null;
    if (method === 'webtab.set' && typeof p.user === 'string') this.notify(c, 'webtab_user', { tab: p.tab, agent: user });
    // Given the tab, its page blank, the agent goes to its address.
    const toAgent = method === 'webtab.set' && !p.open && !!this.timer;
    if (toAgent && p.url === 'about:blank' && this.endpoint) void drive(this.endpoint, [['Page.navigate', { url: PAGE }]]);
    if (method === 'webtab.set' && p.open === 'demo' && this.demo) this.play(String(p.tab));
    return { accepted: true, said: 'ok' };
  }

  private play(tab: string) {
    const c = this.server;
    if (!c) return;
    if (this.demo) this.users.set(tab, this.demo);
    this.notify(c, 'webtab_user', { tab, agent: this.demo });
    this.onTab?.(tab);
    clearInterval(this.timer);
    let i = 0;
    const step = () => {
      if (!this.server) return;
      const s = STEPS[i++ % STEPS.length];
      this.notify(this.server, 'webtab_look', { tab, ...s });
      if (this.endpoint) void drive(this.endpoint, stepCalls(s.act));
    };
    step();
    this.timer = setInterval(step, STEP_MS);
    this.timer.unref?.();
  }
}
