#!/usr/bin/env node
// Measures a watched screen (browser, web tab, iOS simulator, a Mac app's window): change-to-picture delay and pictures a second,
// median and p95.
//   screen-delay.mjs page [--port N]   serves the page to open on that screen; ?anim=1 changes all the time, ?flip=1 changes on /flip
//   screen-delay.mjs press|rate --agent A --source browser|sim|window [--count 30] [--seconds 10] [--page URL]
// press takes the screen, so its agent waits. A window takes no input: press asks the server at --page to change its ?flip=1 page,
// open in a window the agent controls (the figure includes that request). Connects by --socket or --ws, with --token-file or --key-file.
import { readFileSync } from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

/** A picture this many times larger or smaller than the one before the press is the other look of the page, not a repaint of the same. */
const CHANGED = 2;

// The page is white until pressed, then full of small coloured squares: the two pictures differ many times over in size, so the change
// is told without decoding them.
const PAGE = `<!doctype html><meta name=viewport content="width=device-width,initial-scale=1">
<body style="margin:0;background:#fff;touch-action:manipulation"><canvas id=c style="display:block;width:100vw;height:100vh"></canvas>
<script>
const g = c.getContext('2d'); let on = false, i = 0;
const draw = (noisy) => {
  c.width = innerWidth; c.height = innerHeight;
  g.fillStyle = '#fff'; g.fillRect(0, 0, c.width, c.height);
  if (!noisy) return;
  for (let y = 0; y < c.height; y += 12) for (let x = 0; x < c.width; x += 12) {
    g.fillStyle = 'hsl(' + ((x * 7 + y * 13 + i) % 360) + ',80%,50%)'; g.fillRect(x, y, 9, 9);
  }
};
addEventListener('pointerdown', () => draw((on = !on)));
if (location.search.includes('flip')) new EventSource('/events').onmessage = () => draw((on = !on));
if (location.search.includes('anim')) (function f() { i += 7; draw(true); requestAnimationFrame(f); })();
else draw(false);
</script>`;

/** The value below which share p of the numbers fall (nearest rank). */
export function percentile(numbers, p) {
  const sorted = [...numbers].sort((a, b) => a - b);
  return sorted[Math.max(0, Math.ceil(p * sorted.length) - 1)];
}

export const summary = (numbers) =>
  `median ${percentile(numbers, 0.5).toFixed(0)} ms, p95 ${percentile(numbers, 0.95).toFixed(0)} ms, n=${numbers.length}`;

/** Whether a picture of size bytes shows the page's other look than one of was bytes. */
export const changed = (was, size) => size > was * CHANGED || size * CHANGED < was;

/** Serves PAGE; a request for /flip changes each open ?flip=1 page. */
export function pageServer() {
  const open = new Set();
  return http.createServer((req, res) => {
    if (req.url === '/events') {
      res.writeHead(200, { 'content-type': 'text/event-stream' }).flushHeaders();
      open.add(res);
      res.on('close', () => open.delete(res));
    } else if (req.url === '/flip') {
      for (const page of open) page.write('data: flip\n\n');
      res.writeHead(open.size ? 204 : 409).end();
    } else res.writeHead(200, { 'content-type': 'text/html' }).end(PAGE);
  });
}

/** JSON-RPC over the daemon's unix socket (a message a line) or a WebSocket (a message a frame). */
async function connect({ socket, url, token, key }) {
  let send;
  const waiting = new Map();
  let notice = () => {};
  const read = (text) => {
    const m = JSON.parse(text);
    if (m.id === undefined) return notice(m.method, m.params);
    const w = waiting.get(m.id);
    waiting.delete(m.id);
    if (m.error) w?.reject(new Error(m.error.message));
    else w?.resolve(m.result);
  };
  if (url) {
    const ws = new WebSocket(url);
    await new Promise((resolve, reject) => ((ws.onopen = resolve), (ws.onerror = () => reject(new Error(`cannot reach ${url}`)))));
    ws.onmessage = (e) => read(e.data);
    ws.onclose = () => die('the daemon closed the connection');
    send = (m) => ws.send(m);
  } else {
    const s = net.connect(socket);
    await new Promise((resolve, reject) => s.once('connect', resolve).once('error', reject));
    let rest = '';
    s.setEncoding('utf8').on('data', (chunk) => {
      const lines = (rest + chunk).split('\n');
      rest = lines.pop();
      lines.filter(Boolean).forEach(read);
    });
    s.once('close', () => die('the daemon closed the connection'));
    send = (m) => s.write(m + '\n');
  }
  let id = 0;
  const call = (method, params = {}) =>
    new Promise((resolve, reject) => {
      waiting.set(++id, { resolve, reject });
      send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
    });
  await call('hello', { client: 'screen-delay', protocol: 1, ...(token ? { token } : {}), ...(key ? { key } : {}) });
  return { call, onNotice: (f) => (notice = f) };
}

/** A run that lost its screen has no true figure to print. */
function die(why) {
  console.error(`screen-delay: ${why}`);
  process.exit(1);
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** Attaches and keeps the latest picture; next(test) settles with the arrival time of the first picture that passes. */
async function watch(daemon, target) {
  let last = 0;
  let count = 0;
  let waiter = null;
  const got = (data) => {
    const at = performance.now();
    last = data.length;
    count++;
    if (waiter?.test(data.length)) waiter.resolve(at);
  };
  daemon.onNotice((method, p) => {
    if (method === 'screen_frame') got(p.data);
    if (method === 'screen_ended') die('the screen closed');
  });
  const first = await daemon.call('screen.attach', target);
  if (first.frame && !last) got(first.frame.data);
  if (!last) await sleep(3000);
  if (!last) throw new Error('no picture came: is the screen open?');
  return {
    size: () => last,
    count: () => count,
    width: () => first.frame?.width,
    height: () => first.frame?.height,
    next: (test, within = 5000) =>
      new Promise((resolve, reject) => {
        const late = setTimeout(() => reject(new Error(`no changed picture within ${within} ms`)), within);
        waiter = { test, resolve: (at) => (clearTimeout(late), (waiter = null), resolve(at)) };
      }),
  };
}

async function press(daemon, target, { count, page }) {
  const screen = await watch(daemon, target);
  const rid = () => `screen-delay-${process.pid}-${Math.random().toString(36).slice(2)}`;
  const flip = target.source === 'window';
  if (!flip) await daemon.call('screen.take', { ...target, request_id: rid() });
  const x = Math.round((screen.width() ?? 400) / 2);
  const y = Math.round((screen.height() ?? 400) / 2);
  const tap = async () => {
    if (flip) return void (await fetch(new URL('/flip', page)));
    for (const action of ['down', 'up'])
      await daemon.call('screen.input', { ...target, event: { kind: 'mouse', action, x, y, button: 'left' }, request_id: rid() });
  };
  const times = [];
  try {
    for (let i = 0; i < count; i++) {
      await sleep(500 + Math.random() * 100); // still again, at no fixed beat against the source's own
      const was = screen.size();
      const seen = screen.next((size) => changed(was, size));
      const from = performance.now();
      const [at] = await Promise.all([seen, tap()]);
      times.push(at - from);
    }
  } finally {
    if (!flip) await daemon.call('screen.release', { ...target, request_id: rid() }).catch((e) => console.error(e.message));
  }
  console.log(`${flip ? 'change' : 'press'} to picture: ${summary(times)}`);
}

async function rate(daemon, target, { seconds }) {
  const screen = await watch(daemon, target);
  await sleep(1000);
  const from = screen.count();
  const started = performance.now();
  await sleep(seconds * 1000);
  const per = (screen.count() - from) / ((performance.now() - started) / 1000);
  console.log(`pictures a second: ${per.toFixed(1)} over ${seconds} s, latest ${((screen.size() * 3) / 4 / 1024).toFixed(0)} KB`);
}

async function main([verb, ...args]) {
  const option = (name, fallback) => {
    const i = args.indexOf(`--${name}`);
    return i < 0 ? fallback : args[i + 1];
  };
  if (verb === 'page') {
    const port = Number(option('port', 8765));
    pageServer().listen(port);
    return console.log(`http://127.0.0.1:${port}/ (still until pressed) and http://127.0.0.1:${port}/?anim=1`);
  }
  if (verb !== 'press' && verb !== 'rate') throw new Error('usage: screen-delay.mjs page|press|rate (see the head of this file)');
  const target = { agent: option('agent'), source: option('source', 'browser') };
  if (!target.agent) throw new Error('--agent says whose screen');
  const secret = (name) => (option(name) ? readFileSync(option(name), 'utf8').trim() : undefined);
  const daemon = await connect({
    socket: option('socket', path.join(process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'), 'daemon.sock')),
    url: option('ws'),
    token: secret('token-file'),
    key: secret('key-file'),
  });
  const page = option('page', 'http://127.0.0.1:8765');
  if (verb === 'press') await press(daemon, target, { count: Number(option('count', 30)), page });
  else await rate(daemon, target, { seconds: Number(option('seconds', 10)) });
  process.exit(0);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href)
  main(process.argv.slice(2)).catch((e) => {
    console.error(`screen-delay: ${e.message}`);
    process.exit(1);
  });
