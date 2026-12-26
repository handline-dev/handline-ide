// A test instance of the bench (tools/app.mjs start --name): off unless HANDLINE_TEST_BENCH is set, and never in an installed app's life.
// It gives the instance its own browser (a Chrome with its own profile, reached on a DevTools port) so two people on one Mac never share
// cookies or the system browser, and a way in for a handline:// link that does not go through the system's handler.
import http from 'node:http';
import { app, BrowserWindow, shell } from 'electron';

export type Bench = {
  /** The person's name, shown on the strips. */
  name: string;
  /** The DevTools port of this person's browser. */
  browserPort: number;
  /** Where the Handline window goes: x,y,width,height. */
  bounds: [number, number, number, number];
  /** A small port where tools/app.mjs hands this instance a link: POST /open-url, the link as the body. */
  linkPort: number;
  /** The strip for the browser's window: x,y,width,height. */
  browserStrip: [number, number, number, number];
};

const stripPage = (text: string) =>
  `data:text/html;charset=utf-8,${encodeURIComponent(
    `<title>bench-strip ${text.replace(/[<&]/g, '')}</title><body style="margin:0;display:flex;align-items:center;padding:0 12px;height:100vh;background:#1c1c1e;color:#fff;font:600 15px -apple-system,sans-serif">${text.replace(/[<&]/g, '')}`,
  )}`;

/** Set while a strip is being made: its creation event is not the Handline window's. */
let making = false;

function strip(rect: [number, number, number, number], text: string): BrowserWindow {
  making = true;
  const w = new BrowserWindow({
    x: rect[0],
    y: rect[1],
    width: rect[2],
    height: rect[3],
    frame: false,
    resizable: false,
    focusable: false,
    alwaysOnTop: true,
    show: false,
    title: `bench-strip ${text}`,
  });
  making = false;
  void w.loadURL(stripPage(text)).then(() => w.showInactive());
  return w;
}

/** Hands a person's http(s) address to their own browser: a new tab over its DevTools port. */
export async function inBrowser(port: number, url: string): Promise<void> {
  const r = await fetch(`http://127.0.0.1:${port}/json/new?${encodeURIComponent(url)}`, { method: 'PUT' });
  if (!r.ok) throw new Error(`the browser answered ${r.status}`);
}

/** Watches the person's browser for a navigation to handline:// and gives each one to `deliver`, since the system would hand it to the installed app. */
function watchBrowser(port: number, deliver: (link: string) => void): void {
  const tabs = new Set<string>();
  const seen = new Set<string>();
  const attach = (wsUrl: string) => {
    const ws = new WebSocket(wsUrl);
    ws.onopen = () => ws.send(JSON.stringify({ id: 1, method: 'Page.enable' }));
    ws.onmessage = (m) => {
      const msg = JSON.parse(String(m.data)) as { method?: string; params?: { url?: string } };
      const url = msg.params?.url;
      if (msg.method !== 'Page.frameRequestedNavigation' || !url?.startsWith('handline://')) return;
      deliver(url);
    };
    ws.onclose = () => tabs.delete(wsUrl);
  };
  const poll = async () => {
    try {
      const pages = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()) as {
        type: string;
        webSocketDebuggerUrl: string;
        url: string;
      }[];
      for (const p of pages) {
        if (p.type !== 'page') continue;
        if (p.url.startsWith('handline://') && !seen.has(p.url)) {
          seen.add(p.url);
          deliver(p.url);
        }
        if (!tabs.has(p.webSocketDebuggerUrl)) {
          tabs.add(p.webSocketDebuggerUrl);
          attach(p.webSocketDebuggerUrl);
        }
      }
    } catch {
      /* the browser is not up yet */
    }
  };
  setInterval(() => void poll(), 400);
}

/** Sets the bench up: openExternal of an http(s) address goes to the person's browser, handline:// links come in on the link port and from the browser. */
export function installBench(bench: Bench, deliver: (link: string) => void): void {
  const open = shell.openExternal.bind(shell);
  shell.openExternal = async (url: string, options?: Electron.OpenExternalOptions) => {
    if (/^https?:\/\//i.test(url)) return inBrowser(bench.browserPort, url);
    if (url.startsWith('handline://')) return deliver(url);
    return open(url, options);
  };
  http
    .createServer((req, res) => {
      let body = '';
      req.on('data', (c) => (body += c));
      req.on('end', () => {
        if (req.method === 'POST' && req.url === '/open-url' && body.startsWith('handline://')) deliver(body);
        res.end(req.method === 'POST' ? 'ok' : 'bench');
      });
    })
    .listen(bench.linkPort, '127.0.0.1');
  watchBrowser(bench.browserPort, deliver);
  const [x, y, width, height] = bench.bounds;
  let placed = false;
  app.on('browser-window-created', (_e, w) => {
    if (placed || making) return;
    placed = true;
    w.setBounds({ x, y, width, height });
    const [sx, sy, sw, sh] = [x, y - 28, width, 28];
    strip([sx, sy, sw, sh], `${bench.name} · Handline`);
  });
  void app.whenReady().then(() => strip(bench.browserStrip, `${bench.name} · browser`));
}

/** Installs the bench a launch asks for (HANDLINE_TEST_BENCH), if any. */
export function benchFromEnv(env: NodeJS.ProcessEnv, add: (link: string) => void): void {
  if (!env.HANDLINE_TEST_BENCH) return;
  let last = { link: '', at: 0 };
  installBench(JSON.parse(env.HANDLINE_TEST_BENCH) as Bench, (link) => {
    if (link === last.link && Date.now() - last.at < 3000) return; // the browser says one navigation twice
    last = { link, at: Date.now() };
    add(link);
  });
}
