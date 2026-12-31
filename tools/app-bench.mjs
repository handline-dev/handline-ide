// The bench of tools/app.mjs: named test instances side by side, each with its own browser, and one video of them all.
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { freePort, sleep } from './app-instance.mjs';
import { RECORD_MS, readLease, stopRecording } from './app-lease.mjs';

export const CHROME = process.env.HANDLINE_BENCH_CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
export const FFMPEG = process.env.HANDLINE_FFMPEG ?? '/opt/homebrew/bin/ffmpeg';
const STRIP = 28;

/** The state file of an instance: one per worktree, and one more per name, so two named instances of a worktree never meet. */
export function stateFileName(worktree, name) {
  if (name === undefined) return `${worktree}.json`;
  if (!/^[A-Za-z][A-Za-z0-9_-]{0,23}$/.test(name)) throw new Error(`--name takes letters, digits, - and _ (got "${name}")`);
  return `${worktree}--${name}.json`;
}

/** The name an instance state file is for, or undefined for the worktree's own. */
export function nameOfStateFile(worktree, file) {
  const m = file.startsWith(`${worktree}--`) && file.endsWith('.json') ? file.slice(worktree.length + 2, -5) : undefined;
  return m;
}

/** The usable screen as [x, y, width, height] under the menu bar. It asks AppKit, which needs no permission (asking Finder does). */
export function screenArea() {
  const script =
    'ObjC.import("AppKit"); const f = $.NSScreen.mainScreen.frame, v = $.NSScreen.mainScreen.visibleFrame; JSON.stringify([v.origin.x, f.size.height - v.origin.y - v.size.height, v.size.width, v.size.height])';
  const r = spawnSync('osascript', ['-l', 'JavaScript', '-e', script], { encoding: 'utf8', timeout: 10_000 });
  try {
    const [x, y, w, h] = JSON.parse(r.stdout);
    if (w > 0 && h > 0) return [x, y, w, h];
  } catch {
    /* no answer: the usual laptop screen */
  }
  return [0, 25, 1440, 875];
}

/** Where one person's windows go: a column of the screen, the app over its browser, each under a name strip. */
export function layout(area, slot, slots = 2) {
  const [ax, ay, aw, ah] = area;
  const width = Math.floor(aw / slots);
  const x = ax + slot * width;
  const room = ah - STRIP * 2;
  const appHeight = Math.round(room * 0.6);
  const browserY = ay + STRIP + appHeight + STRIP;
  return {
    app: [x, ay + STRIP, width, appHeight],
    browserStrip: [x, ay + STRIP + appHeight, width, STRIP],
    browser: [x, browserY, width, ay + ah - browserY],
  };
}

/** Starts the person's own Chrome (its own profile, so no shared cookies) and returns its pid and DevTools port. */
export async function startBrowser(root, rect) {
  const port = await freePort();
  const [x, y, w, h] = rect;
  const child = spawn(
    CHROME,
    [
      `--user-data-dir=${path.join(root, 'browser')}`,
      `--remote-debugging-port=${port}`,
      '--no-first-run',
      '--no-default-browser-check',
      `--window-position=${x},${y}`,
      `--window-size=${w},${h}`,
      'about:blank',
    ],
    { stdio: 'ignore', detached: true },
  );
  child.unref();
  return { pid: String(child.pid), port };
}

/** A DevTools socket: call(method, params). */
export async function connect(wsUrl, timeout = 15_000) {
  const ws = new WebSocket(wsUrl);
  await new Promise((res, rej) => {
    const timer = setTimeout(() => { ws.close(); rej(new Error('devtools socket timed out')); }, timeout);
    ws.onopen = () => { clearTimeout(timer); res(); };
    ws.onerror = () => { clearTimeout(timer); rej(new Error('devtools socket')); };
  });
  let id = 0;
  const waiting = new Map();
  ws.onmessage = (m) => {
    const r = JSON.parse(m.data);
    const w = waiting.get(r.id);
    if (!w) return;
    waiting.delete(r.id);
    r.error ? w.rej(new Error(r.error.message)) : w.res(r.result);
  };
  const call = (method, params = {}) =>
    new Promise((res, rej) => {
      const mine = ++id;
      waiting.set(mine, { res, rej });
      ws.send(JSON.stringify({ id: mine, method, params }));
      const timer = setTimeout(() => waiting.delete(mine) && rej(new Error(`${method} timed out`)), timeout);
      timer.unref();
    });
  return { call, close: () => ws.close() };
}

const pagesOf = async (port) => (await (await fetch(`http://127.0.0.1:${port}/json`, { signal: AbortSignal.timeout(2000) })).json()).filter((p) => p.type === 'page' && !p.url.startsWith('chrome'));

/** Delivers a handline:// link to the named instance's open-link path. */
export async function deliverLink(state, link) {
  const r = await fetch(`http://127.0.0.1:${state.bench.linkPort}/open-url`, { method: 'POST', body: link });
  if (!r.ok) throw new Error(`the instance answered ${r.status}`);
}

/** The recording targets of an instance, in the order they stack: app strip, app, browser strip, browser. */
async function targetsOf(state) {
  const appPages = await pagesOf(state.debugPort);
  const strips = appPages.filter((p) => p.title.startsWith('bench-strip'));
  const app = appPages.find((p) => p.url.startsWith(`http://127.0.0.1:${state.webPort}/`));
  const browser = (await pagesOf(state.bench.browserPort))[0];
  const stripOf = (what) => strips.find((p) => p.title.endsWith(what));
  return [
    { key: 'appstrip', page: stripOf('Handline'), still: true },
    { key: 'app', page: app },
    { key: 'browserstrip', page: stripOf('browser'), still: true },
    { key: 'browser', page: browser },
  ];
}

/** The recorder process: a screenshot of every window of every state five times a second until it is told to stop, or for `limit` ms:
 *  then it writes what it has and ends the phones' recorders too. */
export async function recordRun(dir, states, limit = RECORD_MS) {
  let stopping = false;
  process.on('SIGTERM', () => (stopping = true));
  const columns = [];
  for (const state of states) {
    const targets = [];
    for (const t of await targetsOf(state)) {
      if (!t.page) throw new Error(`${state.name}: no ${t.key} window to record`);
      fs.mkdirSync(path.join(dir, state.name, t.key), { recursive: true });
      targets.push({ ...t, dir: path.join(dir, state.name, t.key), conn: await connect(t.page.webSocketDebuggerUrl, 2000), port: state.bench.browserPort });
    }
    columns.push({ name: state.name, targets });
  }
  const started = Date.now();
  setTimeout(() => {
    stopping = true;
    for (const phone of readLease(path.join(dir, 'phones.json')) ?? []) stopRecording(phone.pid);
  }, limit).unref();
  const frameFile = (t, n) => path.join(t.dir, `${String(n).padStart(5, '0')}.jpg`);
  const capture = async (t) => {
    if (t.key === 'browser') {
      // The person's front tab changes as they open and close tabs: follow it.
      const front = (await pagesOf(t.port))[0];
      if (front && front.id !== t.page.id) {
        t.conn.close();
        t.page = front;
        t.conn = await connect(front.webSocketDebuggerUrl, 2000);
      }
    }
    return Buffer.from((await t.conn.call('Page.captureScreenshot', { format: 'jpeg', quality: 80 })).data, 'base64');
  };
  const shoot = async (t) => {
    if (t.key === 'app' && t.last && fs.existsSync(path.join(t.state.home, 'bench-sleep'))) {
      const now = Date.now();
      const slot = Math.max(1, Math.floor((now - started) / 200) + 1);
      for (let n = t.written + 1; n <= slot; n++) fs.writeFileSync(frameFile(t, n), t.last);
      t.written = slot;
      t.freshAt = now;
      return;
    }
    try {
      const picture = await capture(t);
      const now = Date.now();
      if (now - t.freshAt > 3000) t.gaps.push({ name: t.name, window: t.key, at: (t.freshAt - started) / 1000, seconds: (now - t.freshAt) / 1000 });
      t.longest = Math.max(t.longest, now - t.freshAt);
      const slot = Math.max(1, Math.floor((now - started) / 200) + 1);
      for (let n = t.written + 1; n < slot; n++) fs.writeFileSync(frameFile(t, n), t.last ?? picture);
      fs.writeFileSync(frameFile(t, slot), picture);
      t.written = slot;
      t.last = picture;
      t.freshAt = now;
    } catch {
      try {
        t.conn.close();
        const pages = await targetsOf(t.state);
        const current = pages.find((target) => target.key === t.key)?.page;
        if (current) t.page = current;
        t.conn = await connect(t.page.webSocketDebuggerUrl, 2000);
      } catch {
        /* the next frame tries again */
      }
    }
  };
  for (const c of columns) for (const t of c.targets) if (t.still) fs.writeFileSync(frameFile(t, 0), await capture(t));
  const moving = columns.flatMap((c, index) => c.targets.filter((t) => !t.still).map((t) => ({ ...t, name: c.name, state: states[index], written: 0, freshAt: started, longest: 0, gaps: [] })));
  await Promise.all(moving.map(async (t) => {
    while (!stopping) {
      const tick = Date.now();
      await shoot(t);
      await sleep(Math.max(0, 200 - (Date.now() - tick)));
    }
  }));
  const ended = Date.now();
  const seconds = (ended - started) / 1000;
  const gaps = moving.flatMap((t) => {
    if (ended - t.freshAt > 3000) t.gaps.push({ name: t.name, window: t.key, at: (t.freshAt - started) / 1000, seconds: (ended - t.freshAt) / 1000 });
    t.longest = Math.max(t.longest, ended - t.freshAt);
    if (t.last) for (let n = t.written + 1; n <= Math.ceil(seconds * 5); n++) fs.writeFileSync(frameFile(t, n), t.last);
    console.log(`${t.name} ${t.key}: longest capture gap ${(t.longest / 1000).toFixed(2)}s`);
    t.conn.close();
    return t.gaps;
  });
  fs.writeFileSync(path.join(dir, 'meta.json'), JSON.stringify({ started, seconds, gaps, names: columns.map((c) => c.name) }));
  process.exit(0);
}

/** Joins the frames in dir into one video: a column per person (name strip, app, name strip, browser), columns side by side. */
export function joinVideo(dir, out) {
  const meta = JSON.parse(fs.readFileSync(path.join(dir, 'meta.json'), 'utf8'));
  const fps = 5;
  const w = 720;
  const heights = { appstrip: 28, app: 420, browserstrip: 28, browser: 380 };
  const inputs = [];
  const filters = [];
  const columns = meta.names.map((name, c) => {
    const parts = Object.keys(heights).map((key, k) => {
      const i = c * 4 + k;
      const still = key.endsWith('strip');
      const base = path.join(dir, name, key);
      inputs.push(
        ...(still
          ? ['-loop', '1', '-framerate', String(fps), '-i', `${base}/00000.jpg`]
          : ['-framerate', String(fps), '-start_number', '1', '-i', `${base}/%05d.jpg`]),
      );
      filters.push(
        `[${i}:v]scale=${w}:${heights[key]}:force_original_aspect_ratio=decrease,pad=${w}:${heights[key]}:0:0:#1c1c1e,setsar=1[v${i}]`,
      );
      return `[v${i}]`;
    });
    filters.push(`${parts.join('')}vstack=inputs=4[c${c}]`);
    return `[c${c}]`;
  });
  filters.push(
    columns.length === 1 ? `${columns[0]}format=yuv420p[out]` : `${columns.join('')}hstack=inputs=${columns.length},format=yuv420p[out]`,
  );
  const r = spawnSync(
    FFMPEG,
    ['-y', '-v', 'error', ...inputs, '-filter_complex', filters.join(';'), '-map', '[out]', '-t', String(meta.seconds), '-r', '10', out],
    { encoding: 'utf8' },
  );
  if (r.status !== 0) throw new Error(`ffmpeg failed: ${r.stderr}`);
}

/** The environment that makes a named instance run the daemon built by tools/build-bench.sh in `binDir`. */
export function benchDaemonEnv(binDir, userHome, home) {
  const handlined = path.resolve(binDir, 'handlined');
  const hl = path.resolve(binDir, 'hl');
  if (!fs.existsSync(handlined)) throw new Error(`--bench-bin ${binDir} holds no handlined: tools/build-bench.sh builds one`);
  if (!fs.existsSync(hl)) throw new Error(`--bench-bin ${binDir} holds no hl: tools/build-bench.sh builds one`);
  return {
    HANDLINE_HANDLINED: handlined, HANDLINE_HL: hl,
    HANDLINE_BENCH_NET: path.join(home, 'bench-net.json'),
    CLAUDE_CONFIG_DIR: path.join(userHome, '.claude'), CODEX_HOME: path.join(userHome, '.codex'),
    XDG_DATA_HOME: path.join(userHome, '.local', 'share'), HANDLINE_FAKE_CONFIG_DIR: path.join(userHome, '.fake'), BENCH_FAKE_PROOF: '1',
    HANDLINE_LIVE_ACCOUNTS: '', HANDLINE_ACCOUNTS_HOME: '', HANDLINE_ACCOUNTS_LENDER: '', HANDLINE_PROMOTED_ACCOUNTS_HOME: '',
    GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null',
  };
}

/** The machine id of a named instance's daemon: its own, so two named apps on one Mac never join as one machine (as each node of a dev cluster does). */
export const benchMachineId = (worktree, name) => `bench-${worktree}-${name}`;
