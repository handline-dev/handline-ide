// The fake daemon's side of the app's web tabs (webtab.serve, set, held, continue): with a demo agent set by a seed, it asks the
// app that serves web tabs for one at a sign-up page and, once given it, tells where the agent looks, types and clicks in turn.
import type { Conn } from '#src/conn.ts';

type Notify = (c: Conn, method: string, params: unknown) => void;
const STEP_MS = 2500;

/** A sign-up page: HANDLINE_FAKE_WEBTAB_URL serves it over http (the app's webview loads no data: page). */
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

export class FakeWebTabs {
  /** The agent that asks for a web tab once the app serves them. */
  demo: string | null = null;
  private server: Conn | null = null;
  private timer: ReturnType<typeof setInterval> | undefined;
  private notify: Notify;
  constructor(notify: Notify) {
    this.notify = notify;
  }

  owns = (method: string) => method.startsWith('webtab.');

  call(method: string, p: Record<string, unknown>, c: Conn): unknown {
    if (method === 'webtab.serve') {
      this.server = p.stop ? null : c;
      if (this.server && this.demo) this.notify(c, 'webtab_open', { open: 'demo', agent: this.demo, url: PAGE });
    }
    if (method === 'webtab.set' && p.open === 'demo' && this.demo) this.play(String(p.tab));
    return { accepted: true, said: 'ok' };
  }

  private play(tab: string) {
    const c = this.server;
    if (!c) return;
    this.notify(c, 'webtab_user', { tab, agent: this.demo });
    clearInterval(this.timer);
    let i = 0;
    const step = () => this.server && this.notify(this.server, 'webtab_look', { tab, ...STEPS[i++ % STEPS.length] });
    step();
    this.timer = setInterval(step, STEP_MS);
    this.timer.unref?.();
  }
}
