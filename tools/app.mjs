#!/usr/bin/env node
// Runs a separate test app with its own scratch home, ports and DevTools connection.
// Commands include start, stop, shot, click, type, text, eval, open-url and record start|stop.
// --name starts a bench instance with its own browser; record films all named instances.
// --bench-bin supplies a tagged daemon and --bench-addresses controls advertised addresses.
// --attach HOME ADDR adopts an existing daemon without stopping it. A run nobody stops goes by its lease (app-lease.mjs).
//   | phone build | phone start --name PERSON [--app Handline.app] | phone stop --name PERSON (an iPhone simulator as that person's device)
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { dispose, freePort, listening, scratch, sleep, startApp, until } from './app-instance.mjs';
import { captureShot } from './app-shot.mjs';
import {
  benchDaemonEnv,
  benchMachineId,
  connect,
  deliverLink,
  joinVideo,
  layout,
  nameOfStateFile,
  recordRun,
  screenArea,
  startBrowser,
  stateFileName,
} from './app-bench.mjs';
import { buildPhoneApp, joinPhones, phoneEnd, phoneRecordStart, phoneRecordStop, phoneStart, phoneStateFile } from './app-phone.mjs';
import { LEASE, lease, readLease, touch, watch } from './app-lease.mjs';
import { endRecording, sweep } from './app-reap.mjs';
import { saveRun } from './bench/run-state.mjs';

const top = path.resolve(import.meta.dirname, '..');
const home = process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline');
const agent = process.env.HANDLINE_AGENT ?? '';
/** One state file per instance: what `status` and `stop --all` read. */
const stateDir = path.join(home, 'app-instances');

const die = (msg) => {
  console.error(`app.mjs: ${msg}`);
  process.exit(1);
};
const readState = () => {
  try {
    return JSON.parse(fs.readFileSync(stateFile, 'utf8'));
  } catch {
    return null;
  }
};
const alive = (s) => s && listening(s.debugPort).length > 0;
const need = () => {
  const s = readState();
  if (!alive(s)) die('no test app is running for this worktree: node tools/app.mjs start' + (name ? ` --name ${name}` : ''));
  touch(path.join(s.root, LEASE));
  return s;
};

/** Ends an instance and forgets it. */
function end(s, file, keep = false) {
  dispose({ ...s, pids: [...(s.pids ?? [])] }, { keepFiles: keep });
  if (keep) {
    touch(path.join(s.root, LEASE));
    fs.writeFileSync(file, JSON.stringify({ ...s, pids: [], kept: true }, null, 2));
    return;
  }
  fs.rmSync(file, { force: true });
}

// ---- over the DevTools port ----------------------------------------------------------------------------------------------------------

/** One DevTools socket on the app's page, for the calls `use` makes on it: what a call sets up (an emulated width) lasts as long as its
 *  socket. These helpers throw, never exit: start's catch must end the instance. */
async function session(s, use) {
  const pages = await (await fetch(`http://127.0.0.1:${s.debugPort}/json`)).json();
  const page = pages.find((p) => p.type === 'page' && p.url.startsWith(`http://127.0.0.1:${s.webPort}/`));
  if (!page) throw new Error('the app has no page yet (still starting?)');
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((res, rej) => ((ws.onopen = res), (ws.onerror = () => rej(new Error('devtools socket')))));
  let id = 0;
  const call = (method, params = {}) =>
    new Promise((res, rej) => {
      const mine = ++id;
      const t = setTimeout(() => rej(new Error('the app did not answer in 15s')), 15_000);
      const on = (m) => {
        const r = JSON.parse(m.data);
        if (r.id !== mine) return;
        clearTimeout(t);
        ws.removeEventListener('message', on);
        r.error ? rej(new Error(r.error.message)) : res(r.result);
      };
      ws.addEventListener('message', on);
      ws.send(JSON.stringify({ id: mine, method, params }));
    });
  try {
    return await use(call);
  } finally {
    ws.close();
  }
}
/** One DevTools call on the app's page; returns its result. */
const cdp = (s, method, params = {}) => session(s, (call) => call(method, params));
async function evaluate(s, expression) {
  const r = await cdp(s, 'Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text);
  return r.result.value;
}

/** The point to press for a selector or "x,y". */
async function pointOf(s, target) {
  const xy = /^(-?\d+(?:\.\d+)?),(-?\d+(?:\.\d+)?)$/.exec(target);
  if (xy) return { x: Number(xy[1]), y: Number(xy[2]) };
  const p = await evaluate(
    s,
    `(() => { const e = document.querySelector(${JSON.stringify(target)}); if (!e) return null; e.scrollIntoView({ block: 'center', inline: 'center' });
      const r = e.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2, w: r.width, h: r.height }; })()`,
  );
  if (!p) throw new Error(`nothing matches ${target}`);
  if (!p.w && !p.h) throw new Error(`${target} has no size on screen`);
  return p;
}

/** The outermost elements whose box runs past the window's right edge: content a narrow window hides instead of wrapping or cutting. */
const OVERFLOW_CHECK = `(() => {
  const w = document.documentElement.clientWidth;
  const over = new Set([...document.querySelectorAll('body *')].filter((e) => {
    const r = e.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && r.right > w + 1;
  }));
  const inner = (e) => {
    for (let p = e.parentElement; p; p = p.parentElement) if (over.has(p)) return true;
    return false;
  };
  return [...over].filter((e) => !inner(e)).map((e) => ({
    what: e.tagName.toLowerCase() + (e.className && typeof e.className === 'string' ? '.' + e.className.trim().split(/\\s+/).slice(0, 4).join('.') : ''),
    right: Math.round(e.getBoundingClientRect().right),
    text: (e.textContent ?? '').trim().replace(/\\s+/g, ' ').slice(0, 50),
  }));
})()`;

/** The clickable things whose middle point a window-drag area covers. Chromium builds the drag area from the elements in document order: a
 *  `drag` one adds its box, a `no-drag` one takes its box away, and the last box over a point decides. The same rule, run in the page. */
const DRAG_CHECK = `(() => {
  const region = (e) => getComputedStyle(e).getPropertyValue('-webkit-app-region').trim();
  const boxes = [];
  for (const e of document.querySelectorAll('*')) {
    const v = region(e);
    if (v !== 'drag' && v !== 'no-drag') continue;
    const r = e.getBoundingClientRect();
    if (r.width && r.height) boxes.push({ e, v, r });
  }
  const name = (e) => {
    const t = e.tagName.toLowerCase();
    const id = e.id ? '#' + e.id : '';
    const cls = typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\\s+/).slice(0, 2).join('.') : '';
    return t + id + cls;
  };
  const dragAt = (x, y) => {
    let hit = null;
    for (const b of boxes)
      if (x >= b.r.left && x < b.r.right && y >= b.r.top && y < b.r.bottom) hit = b.v === 'drag' ? b.e : null;
    return hit;
  };
  const out = [];
  const sel = 'button, a[href], [role=button], [role=tab], [role=link], [role=menuitem], input, select, textarea, summary, [onclick]';
  for (const e of document.querySelectorAll(sel)) {
    const r = e.getBoundingClientRect();
    const cs = getComputedStyle(e);
    if (!r.width || !r.height || cs.visibility === 'hidden' || cs.pointerEvents === 'none') continue;
    const x = r.left + r.width / 2;
    const y = r.top + r.height / 2;
    if (x < 0 || y < 0 || x >= innerWidth || y >= innerHeight) continue;
    const top = document.elementFromPoint(x, y);
    if (top && top !== e && !e.contains(top)) continue; // covered by something else
    const d = dragAt(x, y);
    if (!d) continue;
    out.push({
      what: name(e), label: (e.getAttribute('aria-label') || e.textContent || e.title || '').trim().replace(/\\s+/g, ' ').slice(0, 40),
      at: Math.round(x) + ',' + Math.round(y), underDrag: name(d),
    });
  }
  return out;
})()`;

// ---- commands ------------------------------------------------------------------------------------------------------------------------

const [verb, ...rest] = process.argv.slice(2);
const flag = (n) => rest.includes(n);
const opt = (n) => (rest.includes(n) ? rest[rest.indexOf(n) + 1] : undefined);
const VALUED = [
  '--out',
  '--width',
  '--update',
  '--daemon-state',
  '--name',
  '--account-server',
  '--slot',
  '--slots',
  '--home',
  '--bench-bin',
  '--bench-addresses',
  '--app',
];
/** The instance this call is for: the worktree's own, or the one `--name` names (every command takes it). */
const name = opt('--name');
let stateFile;
try {
  stateFile = path.join(stateDir, stateFileName(path.basename(top), name));
} catch (e) {
  die(e.message);
}
// Only the flags this tool knows are dropped, so an argument like "--foo" reaches click, type and eval.
const positional = () => rest.filter((a, i) => !['--fake', '--no-build', '--all', ...VALUED].includes(a) && !VALUED.includes(rest[i - 1]));
if (os.platform() !== 'darwin') die('the desktop app is run on a Mac');

/** The column for a new named instance: the first not held by a running one of this worktree. */
function benchSlot() {
  const held = new Set();
  for (const f of fs.existsSync(stateDir) ? fs.readdirSync(stateDir) : []) {
    if (nameOfStateFile(path.basename(top), f) === undefined) continue;
    try {
      const s = JSON.parse(fs.readFileSync(path.join(stateDir, f), 'utf8'));
      if (alive(s) && s.bench) held.add(s.bench.bounds[0]);
    } catch {
      /* a half-written file */
    }
  }
  const [x, , w] = screenArea();
  let slot = 0;
  while (held.has(x + slot * Math.floor(w / 2))) slot++;
  return slot;
}
/** The state files of the phones of this worktree. */
function phoneFiles() {
  const dir = path.join(stateDir, 'phones');
  return (fs.existsSync(dir) ? fs.readdirSync(dir) : [])
    .filter((f) => f.startsWith(`${path.basename(top)}--`))
    .map((f) => path.join(dir, f));
}
function endPhones(files) {
  for (const f of files) {
    try {
      phoneEnd(JSON.parse(fs.readFileSync(f, 'utf8')));
    } catch {
      /* a half-written file: only the file goes */
    }
    fs.rmSync(f, { force: true });
  }
}
/** The running named instances of this worktree. */
function benchStates() {
  return (fs.existsSync(stateDir) ? fs.readdirSync(stateDir) : [])
    .filter((f) => nameOfStateFile(path.basename(top), f) !== undefined)
    .map((f) => JSON.parse(fs.readFileSync(path.join(stateDir, f), 'utf8')))
    .filter(alive)
    .sort((a, b) => a.bench.bounds[0] - b.bench.bounds[0]);
}
const recordFile = path.join(stateDir, `${path.basename(top)}.record.json`);

const commands = {
  /** Hands a handline:// link to the named instance, as its browser's navigation does. */
  async 'open-url'() {
    const s = need();
    const [link] = positional();
    if (!s.bench || !link?.startsWith('handline://')) die('usage: node tools/app.mjs open-url --name <person> <handline://link>');
    await deliverLink(s, link);
    console.log('delivered');
  },
  /** phone build | start | stop: an iPhone simulator of its own for the person --name names, with this checkout's phone app. */
  async phone() {
    const [what] = positional();
    const derived = path.join(os.tmpdir(), `hl-bench-phone-${path.basename(top)}`);
    const built = path.join(derived, 'Build/Products/Release-iphonesimulator/Handline.app');
    if (what === 'build') {
      sweep();
      lease(path.join(derived, LEASE), { kind: 'build', top });
      console.log(buildPhoneApp(top, derived));
      touch(path.join(derived, LEASE));
    } else if (what === 'start') {
      if (!name) die('usage: node tools/app.mjs phone start --name <person> [--app Handline.app]');
      const file = phoneStateFile(stateDir, path.basename(top), name);
      if (fs.existsSync(file)) die(`${name}'s phone is running; node tools/app.mjs phone stop --name ${name} first`);
      const app = opt('--app') ?? built;
      if (!fs.existsSync(app)) die(`no phone app at ${app}: node tools/app.mjs phone build`);
      touch(path.join(derived, LEASE));
      const created = (phone) => lease(file, { ...phone, kind: 'phone', top });
      let state;
      try {
        state = await phoneStart({ name, app, owner: agent, created });
      } catch (e) {
        fs.rmSync(file, { force: true });
        throw e;
      }
      fs.writeFileSync(file, JSON.stringify({ ...state, kind: 'phone', top }, null, 2));
      console.log(`${name}'s phone: simulator ${state.udid}`);
    } else if (what === 'stop') {
      if (!name) die('usage: node tools/app.mjs phone stop --name <person>');
      endPhones([phoneStateFile(stateDir, path.basename(top), name)]);
    } else die('usage: node tools/app.mjs phone build | phone start --name <person> | phone stop --name <person>');
  },
  /** record start|stop --out FILE.mp4: one video of every named instance's windows and browsers, side by side. */
  async record() {
    const [what] = positional();
    if (what === 'discard') {
      if (!fs.existsSync(recordFile)) return;
      const rec = JSON.parse(fs.readFileSync(recordFile, 'utf8'));
      try {
        process.kill(rec.pid, 0);
        throw new Error('the recorder is still running');
      } catch (error) {
        if (error.code !== 'ESRCH') throw error;
      }
      const dir = fs.realpathSync(rec.dir);
      if (path.dirname(dir) !== fs.realpathSync(os.tmpdir()) || !path.basename(dir).startsWith('hl-rec-'))
        throw new Error('recording directory is not a scratch recording');
      endRecording(dir);
      fs.rmSync(recordFile, { force: true });
    } else if (what === 'start') {
      const states = benchStates();
      if (!states.length) die('no named instance is running: node tools/app.mjs start --name <person>');
      const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-rec-'));
      fs.writeFileSync(path.join(dir, 'states.json'), JSON.stringify(states));
      for (const state of states) touch(path.join(state.root, LEASE));
      const out = fs.openSync(path.join(dir, 'record.log'), 'a');
      const child = spawn('node', [import.meta.filename, 'record-run', dir], { detached: true, stdio: ['ignore', out, out] });
      child.unref();
      lease(path.join(dir, LEASE), { kind: 'record', top, pid: child.pid, recordFile });
      const phones = [];
      for (const file of phoneFiles()) {
        const phone = JSON.parse(fs.readFileSync(file, 'utf8'));
        const recorder = await phoneRecordStart(phone, dir);
        phones.push({ name: phone.name, ...recorder });
        fs.writeFileSync(path.join(dir, 'phones.json'), JSON.stringify(phones));
        fs.writeFileSync(file, JSON.stringify({ ...phone, recorder: recorder.pid }, null, 2));
      }
      fs.writeFileSync(recordFile, JSON.stringify({ dir, pid: child.pid, phones }));
      if (flag('--bench-run')) {
        const manifest = path.join(top, '.bench', 'run.json');
        const state = JSON.parse(fs.readFileSync(manifest, 'utf8'));
        state.recordingPid = child.pid;
        saveRun(manifest, state);
      }
      await sleep(1500);
      try {
        process.kill(child.pid, 0);
      } catch {
        die(`the recorder stopped: ${fs.readFileSync(path.join(dir, 'record.log'), 'utf8')}`);
      }
      console.log(`recording ${states.map((s) => s.name).join(', ')}`);
    } else if (what === 'stop') {
      const out = opt('--out');
      if (!out) die('usage: node tools/app.mjs record stop --out FILE.mp4');
      let rec;
      try {
        rec = JSON.parse(fs.readFileSync(recordFile, 'utf8'));
      } catch {
        die('no recording is running');
      }
      touch(path.join(rec.dir, LEASE));
      try {
        process.kill(rec.pid, 'SIGTERM');
      } catch (error) {
        if (error.code !== 'ESRCH') throw error; // it reached its time limit and wrote what it had
      }
      for (const state of benchStates()) touch(path.join(state.root, LEASE));
      await until('the recorder to finish', 30_000, () => fs.existsSync(path.join(rec.dir, 'meta.json')));
      for (const phone of rec.phones ?? []) await phoneRecordStop(phone.pid, phone.name);
      for (const file of phoneFiles()) fs.writeFileSync(file, JSON.stringify({ ...readLease(file), recorder: null }, null, 2));
      const meta = JSON.parse(fs.readFileSync(path.join(rec.dir, 'meta.json'), 'utf8'));
      const gaps = meta.gaps.filter((gap) => gap.seconds > 3);
      if (gaps.length) {
        fs.rmSync(recordFile, { force: true });
        die(
          `recording has capture gaps: ${gaps.map((gap) => `${gap.name} ${gap.window} ${gap.seconds.toFixed(2)}s`).join(', ')}; frames and record.log kept at ${rec.dir} for 2 hours`,
        );
      }
      const macOut = rec.phones?.length ? path.join(rec.dir, 'mac.mp4') : path.resolve(out);
      joinVideo(rec.dir, macOut);
      if (rec.phones?.length) joinPhones(rec.dir, macOut, rec.phones, path.resolve(out), 856);
      console.log(`recorded ${meta.seconds.toFixed(2)} seconds`);
      fs.rmSync(rec.dir, { recursive: true, force: true });
      fs.rmSync(recordFile, { force: true });
      console.log(path.resolve(out));
    } else die('usage: node tools/app.mjs record start | record stop --out FILE.mp4');
  },
  async 'record-run'() {
    const dir = rest[0];
    await recordRun(dir, JSON.parse(fs.readFileSync(path.join(dir, 'states.json'), 'utf8')));
  },

  async start() {
    const old = readState();
    if (alive(old)) die(`already running (app ${listening(old.debugPort)[0]}); node tools/app.mjs stop first`);
    const keptHome = opt('--home');
    if (keptHome && (!name || !old?.kept || path.resolve(keptHome) !== old.home))
      die('--home requires the kept home of this named instance');
    if (old && !keptHome) end(old, stateFile); // what a crash left
    if (keptHome) touch(path.join(old.root, LEASE)); // in use again, before the sweep can judge it
    sweep();
    const sh = (file, args) => execFileSync(file, args, { cwd: top, stdio: ['ignore', 2, 2] });
    if (!flag('--no-build')) {
      console.error('building the web app and the shell');
      sh('pnpm', ['--filter', '@handline/web', 'build']);
      sh('pnpm', ['--filter', '@handline/electron', 'build']);
      if (!flag('--fake') && !flag('--attach') && !opt('--bench-bin')) sh('bash', ['tools/build-go.sh']);
    }
    if ((opt('--bench-bin') || opt('--bench-addresses') !== undefined) && !(name && opt('--bench-bin')))
      die('--bench-bin DIR and --bench-addresses A,B go with --name');
    const s = keptHome ? old : await scratch('hl-app-', name ? '/tmp' : undefined);
    if (keptHome && [s.listenPort, s.webPort, s.debugPort].some((port) => listening(port).length))
      die('a kept instance port is already in use');
    fs.mkdirSync(stateDir, { recursive: true });
    const state = { ...s, top, owner: agent, pids: [], fake: flag('--fake') };
    delete state.kept;
    fs.writeFileSync(stateFile, JSON.stringify(state, null, 2)); // before anything runs, so a failure below still finds it
    const leaseFile = path.join(s.root, LEASE);
    fs.writeFileSync(leaseFile, JSON.stringify({ ...readLease(leaseFile), top, stateFile }, null, 2));
    if (keptHome) watch(leaseFile); // a restart of the Mac may have taken the first watcher
    if (flag('--bench-run')) {
      const manifest = path.join(top, '.bench', 'run.json');
      const run = JSON.parse(fs.readFileSync(manifest, 'utf8'));
      run.devices.push({ name, home: state.home });
      saveRun(manifest, run);
    }
    try {
      // HOME is the daemon's stand-in user home, where its founder key is kept: the app reads the key there to pair itself.
      const env = { ...s.env, HOME: s.env.HANDLINE_TEST_ROOT };
      const appArgs = [];
      if (flag('--fake')) {
        const seeds = process.env.HANDLINE_FAKE_SEEDS ?? 'all';
        const names = seeds.split(',').map((seed) => seed.trim());
        const ownerAway = names.includes('owner-update');
        // The seeds whose page is on a Mac away from the main one: the node id it opens as.
        const away = ownerAway ? 'n-d-pro' : names.some((name) => name.startsWith('limit-')) ? 'n-d-air' : null;
        const wsPort = await freePort();
        const fake = spawn(
          'node',
          ['packages/fake-daemon/src/serve.ts', '--seed', seeds, '--ws', String(wsPort), '--socket', path.join(s.root, 'fake.sock')],
          {
            cwd: top,
            stdio: 'ignore',
            detached: true,
          },
        );
        fake.unref();
        state.pids.push(String(fake.pid));
        const host = away ? 'fake-main.ts.net' : '127.0.0.1';
        // Give the renderer a remote address while keeping the fake daemon on loopback.
        if (away) appArgs.push(`--host-resolver-rules=MAP ${host} 127.0.0.1`);
        env.HANDLINE_WS = `ws://${host}:${wsPort}`;
        env.HANDLINE_SOCKET = path.join(s.root, 'fake.sock'); // the shell's own calls (web tabs) reach the fake too
        delete env.HANDLINE_LISTEN;
        fs.mkdirSync(env.HANDLINE_HOME, { recursive: true });
        fs.writeFileSync(path.join(env.HANDLINE_HOME, 'node_id'), away ?? 'm-fake');
        // --cluster: a second fake daemon (seed second-cluster) the shell lists as a joined cluster; --cluster=offline lists it not
        // answering, with no daemon behind it.
        const cluster = rest.find((r) => r.startsWith('--cluster'));
        if (cluster) {
          let port = await freePort();
          while (port === wsPort) port = await freePort(); // the first fake may not be listening yet
          if (cluster !== '--cluster=offline') {
            const second = spawn(
              'node',
              [
                'packages/fake-daemon/src/serve.ts',
                '--seed',
                'second-cluster,people',
                '--ws',
                String(port),
                '--socket',
                path.join(s.root, 'fake2.sock'),
              ],
              {
                cwd: top,
                stdio: 'ignore',
                detached: true,
              },
            );
            second.unref();
            state.pids.push(String(second.pid));
          }
          const reachable = cluster !== '--cluster=offline';
          env.HANDLINE_FAKE_CLUSTERS = JSON.stringify([
            { id: 'a1b2c3d4', name: 'Amber Fox', daemon: `ws://127.0.0.1:${port}`, token: '', reachable },
          ]);
        }
        fs.writeFileSync(stateFile, JSON.stringify(state, null, 2));
      }
      const attach = opt('--attach');
      if (attach) {
        const listen = rest[rest.indexOf('--attach') + 2];
        if (!listen) die('usage: node tools/app.mjs start --attach HOME ADDR');
        // hl dev cluster keeps the nodes' stand-in user home beside their homes.
        const user = path.join(path.dirname(attach), 'user');
        Object.assign(env, { HANDLINE_HOME: attach, HANDLINE_ATTACH: '1', HANDLINE_LISTEN: listen, HANDLINE_TEST_ROOT: user, HOME: user });
      }
      // --update VERSION: the shell says an update to VERSION is downloaded and ready, so the Update popover can be looked at.
      if (opt('--update')) env.HANDLINE_TEST_UPDATE = opt('--update');
      if (opt('--daemon-state')) env.HANDLINE_TEST_DAEMON_STATE = opt('--daemon-state');
      if (opt('--account-server')) env.HANDLINE_ACCOUNT_SERVER = opt('--account-server');
      if (name) {
        // A named instance is one person on the bench: windows in their own column, their own browser, their own link path.
        const slot = Number(opt('--slot') ?? benchSlot());
        const place = layout(screenArea(), slot, Number(opt('--slots') ?? 2));
        const browser = await startBrowser(s.root, place.browser);
        state.pids.push(browser.pid);
        state.name = name;
        state.bench = { name, browserPort: browser.port, bounds: place.app, linkPort: await freePort(), browserStrip: place.browserStrip };
        fs.writeFileSync(stateFile, JSON.stringify(state, null, 2));
        env.HANDLINE_TEST_BENCH = JSON.stringify(state.bench);
        env.HANDLINE_MACHINE_ID = benchMachineId(path.basename(top), name);
        // Seed the network state only for a new home; a restart must retain its faults.
        if (opt('--bench-bin')) {
          Object.assign(env, benchDaemonEnv(opt('--bench-bin'), s.env.HANDLINE_TEST_ROOT, s.home));
          if (!keptHome) {
            fs.mkdirSync(s.home, { recursive: true });
            const addresses = (opt('--bench-addresses') ?? '')
              .split(',')
              .map((address) => address.trim())
              .filter(Boolean);
            fs.writeFileSync(path.join(s.home, 'bench-net.json'), JSON.stringify({ addresses, mode: 'online' }), { flag: 'wx' });
          }
        }
        env.HANDLINE_BACKGROUND = '0';
        await until('the browser', 30_000, async () => (await fetch(`http://127.0.0.1:${browser.port}/json`)).ok);
      }
      startApp(path.join(top, 'apps', 'electron'), env, s.log, appArgs);
      await until('the app window', 120_000, async () => {
        const pages = await (await fetch(`http://127.0.0.1:${s.debugPort}/json`)).json();
        return pages.some((p) => p.type === 'page' && p.url.startsWith(`http://127.0.0.1:${s.webPort}/`));
      });
      await until('the page loaded', 60_000, async () => (await evaluate(state, 'document.readyState')) === 'complete');
    } catch (e) {
      const keep = !!keptHome || flag('--keep-on-error');
      end(state, stateFile, keep);
      die(`${e.message} (the app's output was ${s.log}${keep ? ', kept with the instance' : ', now removed with the instance'})`);
    }
    console.log(
      `test app up: app ${listening(s.debugPort)[0]}, debug port ${s.debugPort}, page http://127.0.0.1:${s.webPort}/, files ${s.root}`,
    );
  },
  async shot() {
    const s = need();
    const out = path.resolve(opt('--out') ?? path.join(s.root, `shot-${Date.now()}.png`));
    // --width W: the page as a window that wide shows it (a phone's, say), back to the window's own after.
    const width = Number(opt('--width') ?? 0);
    const r = await session(s, async (call) => {
      if (width) await call('Emulation.setDeviceMetricsOverride', { width, height: 844, deviceScaleFactor: 0, mobile: false });
      try {
        if (width) await new Promise((done) => setTimeout(done, 800));
        return await captureShot(call, flag('--full'));
      } finally {
        if (width) await call('Emulation.clearDeviceMetricsOverride');
      }
    });
    fs.writeFileSync(out, Buffer.from(r.data, 'base64'));
    console.log(out);
  },
  async click() {
    const s = need();
    const [target] = positional();
    if (!target) die('usage: node tools/app.mjs click <css | x,y>');
    const { x, y } = await pointOf(s, target);
    for (const type of ['mouseMoved', 'mousePressed', 'mouseReleased'])
      await cdp(s, 'Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: type === 'mouseMoved' ? 0 : 1 });
    console.log(`clicked ${Math.round(x)},${Math.round(y)}`);
  },
  async hover() {
    const s = need();
    const [target] = positional();
    if (!target) die('usage: node tools/app.mjs hover <css | x,y>');
    const { x, y } = await pointOf(s, target);
    await cdp(s, 'Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
    console.log(`over ${Math.round(x)},${Math.round(y)}`);
  },
  /** A key with its modifiers, as `Meta+Shift+t`: down and up, as the keyboard sends it. */
  async key() {
    const s = need();
    const [chord] = positional();
    if (!chord) die('usage: node tools/app.mjs key "<Meta+Shift+t>"');
    const parts = chord.split('+');
    const key = parts.pop();
    const bits = { Alt: 1, Control: 2, Meta: 4, Shift: 8 };
    const modifiers = parts.reduce((n, m) => n | (bits[m] ?? 0), 0);
    const letter = /^[a-z]$/i.test(key);
    const code = letter ? `Key${key.toUpperCase()}` : /^\d$/.test(key) ? `Digit${key}` : key;
    const shown = letter && parts.includes('Shift') ? key.toUpperCase() : key;
    const keyCode = letter ? key.toUpperCase().charCodeAt(0) : undefined;
    for (const type of ['rawKeyDown', 'keyUp'])
      await cdp(s, 'Input.dispatchKeyEvent', { type, modifiers, key: shown, code, windowsVirtualKeyCode: keyCode });
    console.log(`pressed ${chord}`);
  },
  async drag() {
    const s = need();
    const [from, to] = positional();
    if (!from || !to) die('usage: node tools/app.mjs drag <css | x,y> <css | x,y>');
    const [a, b] = [await pointOf(s, from), await pointOf(s, to)];
    const mouse = (type, { x, y }, buttons) => cdp(s, 'Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons, clickCount: 1 });
    await mouse('mouseMoved', a, 0);
    await mouse('mousePressed', a, 1);
    const STEPS = 12;
    for (let i = 1; i <= STEPS; i++)
      await mouse('mouseMoved', { x: a.x + ((b.x - a.x) * i) / STEPS, y: a.y + ((b.y - a.y) * i) / STEPS }, 1);
    await mouse('mouseReleased', b, 0);
    console.log(`dragged ${Math.round(a.x)},${Math.round(a.y)} to ${Math.round(b.x)},${Math.round(b.y)}`);
  },
  async type() {
    const s = need();
    const [text] = positional();
    if (text === undefined) die('usage: node tools/app.mjs type "<text>"');
    await cdp(s, 'Input.insertText', { text });
  },
  async text() {
    const s = need();
    const [css] = positional();
    if (!css) die('usage: node tools/app.mjs text <css>');
    const t = await evaluate(s, `document.querySelector(${JSON.stringify(css)})?.innerText ?? null`);
    if (t === null) die(`nothing matches ${css}`);
    console.log(t);
  },
  async eval() {
    const s = need();
    const [js] = positional();
    if (!js) die('usage: node tools/app.mjs eval "<js>"');
    const v = await evaluate(s, js);
    console.log(typeof v === 'string' ? v : JSON.stringify(v));
  },
  async 'drag-check'() {
    const s = need();
    const found = await evaluate(s, DRAG_CHECK);
    if (!found.length) return console.log('no clickable thing sits under a window-drag area');
    for (const f of found) console.log(`${f.what}${f.label ? ` "${f.label}"` : ''} at ${f.at} is under the drag area of ${f.underDrag}`);
    console.log(
      `${found.length} found: a click there starts a window drag, not the button. Release it with -webkit-app-region: no-drag on an element that comes after the drag area in the document: the last one over a point decides.`,
    );
    process.exitCode = 1;
  },
  async overflow() {
    const s = need();
    const widths = positional().map(Number);
    if (widths.some((w) => !Number.isInteger(w) || w <= 0)) die('usage: node tools/app.mjs overflow [width ...] (whole pixels)');
    let bad = 0;
    await session(s, async (call) => {
      for (const width of widths.length ? widths : [480, 768, 1280]) {
        await call('Emulation.setDeviceMetricsOverride', { width, height: 900, deviceScaleFactor: 0, mobile: false });
        await new Promise((r) => setTimeout(r, 500));
        const r = await call('Runtime.evaluate', { expression: OVERFLOW_CHECK, returnByValue: true });
        if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text);
        const found = r.result.value;
        bad += found.length;
        console.log(found.length ? `${width}px: ${found.length} past the right edge` : `${width}px: nothing past the right edge`);
        for (const f of found) console.log(`  ${f.what} reaches ${f.right}px: "${f.text}"`);
      }
    });
    if (bad) process.exitCode = 1;
  },
  status() {
    const s = readState();
    if (s) touch(path.join(s.root, LEASE));
    console.log(
      alive(s) ? `running: app ${listening(s.debugPort)[0]}, page http://127.0.0.1:${s.webPort}/, files ${s.root}` : 'not running',
    );
  },
  stop() {
    if (flag('--all') && !agent) die('stop --all needs HANDLINE_AGENT: without it every instance with no owner would match');
    const files = flag('--all')
      ? fs.existsSync(stateDir)
        ? fs.readdirSync(stateDir).map((f) => path.join(stateDir, f))
        : []
      : [stateFile];
    if (flag('--all')) {
      const rec = readLease(recordFile);
      if (rec) endRecording(rec.dir);
      fs.rmSync(recordFile, { force: true });
      endPhones(
        phoneFiles().filter((file) => {
          try {
            return JSON.parse(fs.readFileSync(file, 'utf8')).owner === agent;
          } catch {
            return false;
          }
        }),
      );
    }
    let n = 0;
    for (const f of files) {
      let s;
      try {
        s = JSON.parse(fs.readFileSync(f, 'utf8'));
      } catch {
        continue;
      }
      if (!s.root || (flag('--all') && s.owner !== agent)) continue;
      end(s, f, flag('--keep-home'));
      n++;
    }
    console.log(n ? `stopped ${n} test app(s)` : 'none was running');
  },
};

if (!commands[verb]) die(`usage: node tools/app.mjs <${Object.keys(commands).join('|')}> ...`);
try {
  await commands[verb]();
} catch (e) {
  die(e.message); // a helper's failure: say it and exit non-zero, after the command's own cleanup
}
process.exit(process.exitCode ?? 0);
