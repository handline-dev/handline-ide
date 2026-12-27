// The pieces tools/app-smoke.mjs and tools/app.mjs share to run a separate test instance of the desktop app: a scratch home, free
// ports (never a fixed one), the app started from a checkout on them, and the processes it leaves found and ended.
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/** Calls f until it returns something true, for at most ms; `what` names the wait in the error. */
export const until = async (what, ms, f) => {
  const end = Date.now() + ms;
  let last = null;
  while (Date.now() < end) {
    try {
      const v = await f();
      if (v) return v;
    } catch (e) {
      last = e;
    }
    await sleep(500);
  }
  throw new Error(`timed out waiting for ${what}${last ? `: ${last.message}` : ''}`);
};

/** A port nothing listens on now, chosen by the system. */
export const freePort = () =>
  new Promise((resolve) => {
    const s = net.createServer().listen(0, '127.0.0.1', () => {
      const { port } = s.address();
      s.close(() => resolve(port));
    });
  });

/** The pids listening on a TCP port. */
export const listening = (port) => {
  const r = spawnSync('lsof', ['-nP', `-iTCP:${port}`, '-sTCP:LISTEN', '-t'], { encoding: 'utf8' });
  return [...new Set(r.stdout.split('\n').filter(Boolean))];
};

/** The handlined processes of a scratch root: those whose command line names it. */
export const daemonsOf = (root) =>
  spawnSync('ps', ['-axo', 'pid=,command='], { encoding: 'utf8' })
    .stdout.split('\n')
    .filter((l) => /\/handlined( |$)/.test(l) && l.includes(root))
    .map((l) => l.trim().split(/\s+/)[0]);

/** A fresh scratch root with the three ports the app uses, and the environment that keeps the app off everything of the user's. */
export async function scratch(prefix, directory = os.tmpdir()) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(directory, prefix)));
  const [listenPort, webPort, debugPort] = [await freePort(), await freePort(), await freePort()];
  const home = path.join(root, 'home');
  const env = {
    HANDLINE_HOME: home,
    HANDLINE_TEST_ROOT: path.join(root, 'user'), // the daemon's stand-in for the user's home: its protected store is kept here, not in the real one
    HANDLINE_DATA: path.join(root, 'data'),
    HANDLINE_BUNDLE_DIR: path.join(root, 'bundles'),
    HANDLINE_LISTEN: `127.0.0.1:${listenPort}`,
    HANDLINE_WEB_PORT: String(webPort),
    HANDLINE_DEBUG_PORT: String(debugPort),
    // No window to the front, no dock icon; HANDLINE_BACKGROUND=0 from the caller shows it, for a person to try a build.
    HANDLINE_BACKGROUND: process.env.HANDLINE_BACKGROUND === '0' ? '0' : '1',
    HANDLINE_AGENT: '',
    // The agent that starts the instance and its home: the daemon lists the instance's servers as that agent's, though the instance has a home
    // of its own and, once its starter has exited, no agent above it.
    HANDLINE_OWNER_AGENT: process.env.HANDLINE_AGENT ?? '',
    HANDLINE_OWNER_HOME: process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'),
    TMPDIR: path.join(root, 'tmp') + '/',
  };
  fs.mkdirSync(env.TMPDIR, { recursive: true });
  return { root, home, env, listenPort, webPort, debugPort, log: path.join(root, 'app.log') };
}

/** Starts the app of `appDir` (apps/electron) with env added to ours, its output to log; returns the child, which outlives this process. */
export function startApp(appDir, env, log, args = []) {
  const out = fs.openSync(log, 'a');
  // An agent's shell names the installed app's daemon binary (HANDLINE_HANDLINED): a test app must run the daemon of the checkout it is built from.
  const { HANDLINE_HANDLINED: _installed, ...inherited } = process.env;
  const ours = env.HANDLINE_BENCH_NET
    ? Object.fromEntries(Object.entries(inherited).filter(([key]) => !key.startsWith('GIT_')))
    : inherited;
  const child = spawn('node', ['launch.ts', ...args], {
    cwd: appDir,
    env: { ...ours, ...env },
    stdio: ['ignore', out, out],
    detached: true,
  });
  child.unref();
  return child;
}

/** Ends the scratch root's processes on SIGINT, SIGTERM or SIGHUP, which skip every finally and never reach the detached app and daemon. `what` returns the dispose arguments; `then` runs after. */
export function disposeOnSignal(what, then = () => {}) {
  for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
    process.once(sig, () => {
      try {
        dispose(what(), { keepFiles: true });
        then();
      } finally {
        process.exit(128 + os.constants.signals[sig]);
      }
    });
  }
}

/** Ends the scratch root's processes (the app, its daemon, any more in pids) and takes its files and the daemon's protected store away. */
export function dispose({ root, home, debugPort, pids = [] }, { keepFiles = false } = {}) {
  for (const p of [...listening(debugPort), ...pids, ...daemonsOf(root)]) {
    try {
      process.kill(Number(p), 'SIGKILL');
    } catch {
      /* gone */
    }
  }
  if (keepFiles) return;
  // The daemon keeps its protected store outside the home, named for it: the one of this scratch home goes with it.
  fs.rmSync(path.join(os.homedir(), '.config', 'handline', 'protected', home.replaceAll('/', '-')), { recursive: true, force: true });
  // Go writes its module cache read-only: made writable first, or rm stops on it.
  try {
    execFileSync('chmod', ['-R', 'u+w', root], { stdio: 'ignore' });
  } catch {
    /* gone already */
  }
  fs.rmSync(root, { recursive: true, force: true });
}
