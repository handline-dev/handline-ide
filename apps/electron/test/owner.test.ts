import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  commands,
  detachedSpawn,
  lockPid,
  oldGatewayPid,
  Owner,
  portHolder,
  resolveClaude,
  daemonPath,
  exitReason,
  markPathTimedOut,
  ANSWER_LIMIT_MS,
  pathTimedOut,
  KILL_WAIT_MS,
  RESTART_WINDOW_MS,
  STOP_LIMIT_MS,
  WATCH_MS,
  DATA_TOO_NEW_REASON,
  type Cmd,
} from '#src/owner.ts';

const DAEMON: Cmd = { file: 'daemon', args: ['-terminal-tick', '-listen', '127.0.0.1:7443'] };

/** A home on a fake clock (wait() moves it). Its daemon, when there is one, holds the lock with a pid, answers unless deaf, and says
 * its build; SIGTERM ends it after exitsAfter ms (null: never). A spawned daemon answers, on the app's build, on the next poll. */
interface World {
  pid: number | null;
  answers: boolean;
  build: string | null;
  exitsAfter: number | null;
  stoppedAt?: number;
}

function rig(
  w: World,
  over: {
    appBuild?: string | null;
    gatewayStays?: boolean;
    neverUp?: boolean;
    doorUp?: () => Promise<boolean>;
    attachOnly?: boolean;
    unkillable?: boolean;
    /** A spawned daemon exits at once with this reason, never answering. */
    exitsWith?: string;
    /** A spawned daemon answers only this long after it starts. */
    answersAfter?: number;
    joined?: boolean;
    runsBoard?: boolean;
  } = {},
) {
  const spawned: Cmd[] = [];
  const stopped: number[] = [];
  const killed: number[] = [];
  const clock = { now: 1_000_000 };
  const slow: (() => unknown)[] = [];
  const settle = () => {
    for (const f of slow) f();
    if (w.stoppedAt !== undefined && w.exitsAfter !== null && clock.now >= w.stoppedAt + w.exitsAfter) {
      w.pid = null;
      w.answers = false;
      w.stoppedAt = undefined;
    }
  };
  const owner = new Owner({
    socketUp: async () => {
      settle();
      return w.pid !== null && w.answers;
    },
    daemonBuild: async () => (w.answers ? w.build : null),
    holder: async () => {
      settle();
      return w.pid;
    },
    stopPid: (pid) => {
      stopped.push(pid);
      w.stoppedAt = clock.now;
      w.answers = false; // a stopping daemon closes its socket first
    },
    killPid: (pid) => {
      killed.push(pid);
      if (!over.unkillable) Object.assign(w, { pid: null, answers: false, stoppedAt: undefined });
    },
    stopLeftovers: async () => {
      if (over.gatewayStays) throw new Error('the old gateway (pid 7) on /h/gateway.sock would not stop');
    },
    spawn: (cmd) => {
      spawned.push(cmd);
      if (over.exitsWith) return () => over.exitsWith!;
      Object.assign(w, { pid: 500 + spawned.length, answers: !over.neverUp, build: over.appBuild ?? 'aaaa111', exitsAfter: 250 });
      if (over.answersAfter) {
        const at = clock.now + over.answersAfter;
        w.answers = false;
        const settleSlow = () => clock.now >= at && Object.assign(w, { answers: true });
        slow.push(settleSlow);
      }
      return () => null;
    },
    joined: over.joined ? () => true : undefined,
    runsBoard: async () => !!over.runsBoard,
    daemon: DAEMON,
    wait: async (ms) => {
      clock.now += ms;
      await new Promise((r) => setImmediate(r));
    },
    now: () => clock.now,
    build: over.appBuild === undefined ? 'aaaa111' : over.appBuild,
    doorUp: over.doorUp,
    attachOnly: over.attachOnly,
  });
  return { owner, spawned, stopped, killed, clock, w };
}

/** Lets the watch loop run until cond holds (each turn is one WATCH_MS on the fake clock). */
async function until(cond: () => boolean): Promise<void> {
  for (let i = 0; i < 500 && !cond(); i++) await new Promise((r) => setImmediate(r));
  assert.ok(cond(), 'the condition never held');
}

test('a daemon that answers with the app’s build is adopted: nothing is stopped or started', async () => {
  const r = rig({ pid: 42, answers: true, build: 'aaaa111fffffff', exitsAfter: 0 });
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.state, 'running');
  assert.equal(r.owner.came, 'adopted');
  assert.deepEqual(r.stopped, []);
  assert.deepEqual(r.spawned, []);
});

test('a daemon of another build (the app was updated) is stopped and started again once, on the app’s build', async () => {
  const r = rig({ pid: 42, answers: true, build: 'bbbb222', exitsAfter: 1000 });
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.state, 'running');
  assert.equal(r.owner.came, 'started');
  assert.deepEqual(r.stopped, [42]);
  assert.deepEqual(r.spawned, [DAEMON]);
  await r.owner.start(); // a second start meets the app's own build: nothing more
  assert.deepEqual(r.spawned, [DAEMON]);
});

test('a lock holder that does not answer within the stop limit is stopped and replaced; one that will not stop is killed and replaced', async () => {
  const r = rig({ pid: 42, answers: false, build: null, exitsAfter: 1000 });
  await r.owner.start();
  r.owner.close();
  assert.ok(r.clock.now - 1_000_000 >= STOP_LIMIT_MS, 'it waited the stop limit for an answer first');
  assert.deepEqual(r.stopped, [42]);
  assert.deepEqual(r.spawned, [DAEMON]);
  assert.equal(r.owner.state, 'running');

  const deaf = rig({ pid: 42, answers: false, build: null, exitsAfter: null });
  await deaf.owner.start();
  deaf.owner.close();
  assert.deepEqual(deaf.killed, [42]);
  assert.deepEqual(deaf.spawned, [DAEMON]);
  assert.equal(deaf.owner.state, 'running');

  const stuck = rig({ pid: 42, answers: false, build: null, exitsAfter: null }, { unkillable: true });
  await stuck.owner.start();
  stuck.owner.close();
  assert.equal(stuck.owner.state, 'failed');
  assert.match(stuck.owner.reason, /pid 42\) did not stop, even when killed/);
  assert.ok(stuck.clock.now - 1_000_000 >= 2 * STOP_LIMIT_MS + KILL_WAIT_MS);
  assert.deepEqual(stuck.spawned, []);
});

test('a running daemon that holds its lock but stops answering is replaced after the stop limit, with no one asked', async () => {
  const r = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: null });
  await r.owner.start();
  r.w.answers = false; // stuck: the lock is held, the socket is silent
  await until(() => r.spawned.length === 1 && r.owner.state === 'running');
  r.owner.close();
  assert.deepEqual(r.stopped, [42]);
  assert.deepEqual(r.killed, [42]);
  assert.ok(r.clock.now - 1_000_000 >= STOP_LIMIT_MS);
});

test('with nothing running the daemon is started on its own: detached, nothing on its stdin, no stdin pipe flag', async () => {
  const r = rig({ pid: null, answers: false, build: null, exitsAfter: 0 });
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.came, 'started');
  assert.deepEqual(r.spawned, [DAEMON]);
  assert.deepEqual(detachedSpawn(9), { stdio: ['ignore', 9, 9], detached: true });
  assert.ok(
    !commands({ env: () => undefined, root: '/repo', listen: ':1' }).args.includes('-exit-with-stdin'),
    'the daemon does not exit with the app',
  );
});

test('a daemon that exits on its own is started again once; a second exit within a minute leaves it stopped with the reason', async () => {
  const r = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 0 });
  await r.owner.start();
  Object.assign(r.w, { pid: null, answers: false }); // it exits
  await until(() => r.spawned.length === 1 && r.owner.state === 'running');
  Object.assign(r.w, { pid: null, answers: false }); // and again, within the minute
  await until(() => r.owner.state === 'stopped');
  assert.match(r.owner.reason, /stopped again within a minute/);
  assert.equal(r.spawned.length, 1);
  r.owner.close();

  const later = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 0 });
  await later.owner.start();
  Object.assign(later.w, { pid: null, answers: false });
  await until(() => later.spawned.length === 1 && later.owner.state === 'running');
  later.clock.now += RESTART_WINDOW_MS + WATCH_MS;
  Object.assign(later.w, { pid: null, answers: false }); // past the minute: started again
  await until(() => later.spawned.length === 2 && later.owner.state === 'running');
  later.owner.close();
});

test('Stop daemon stops it and it stays stopped: the watch does not start it again', async () => {
  const r = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 250 });
  await r.owner.start();
  await r.owner.stop();
  assert.equal(r.owner.state, 'stopped');
  assert.deepEqual(r.stopped, [42]);
  for (let i = 0; i < 20; i++) await new Promise((res) => setImmediate(res));
  assert.deepEqual(r.spawned, []);
  r.owner.close();
});

test('Restart daemon stops the one running and starts it again, also with another command (a listener that moves)', async () => {
  const r = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 250 });
  await r.owner.start();
  const LOOPBACK: Cmd = { file: 'daemon', args: ['-listen', '127.0.0.1:7443'] };
  await r.owner.restart(LOOPBACK);
  r.owner.close();
  assert.deepEqual(r.stopped, [42]);
  assert.deepEqual(r.spawned, [LOOPBACK]);
  assert.equal(r.owner.state, 'running');
});

test('a daemon that never answers, or an old gateway that would not stop, is a failure with a reason', async () => {
  const silent = rig({ pid: null, answers: false, build: null, exitsAfter: 0 }, { neverUp: true });
  await silent.owner.start();
  silent.owner.close();
  assert.equal(silent.owner.state, 'failed');
  assert.match(silent.owner.reason, /silent for 2 minutes/);
  assert.ok(silent.clock.now - 1_000_000 >= ANSWER_LIMIT_MS);
  const stuck = rig({ pid: null, answers: false, build: null, exitsAfter: 0 }, { gatewayStays: true });
  await stuck.owner.start();
  stuck.owner.close();
  assert.match(stuck.owner.reason, /old gateway .* would not stop/);
  assert.deepEqual(stuck.spawned, []);
});

test('a daemon that exits before it answers fails at once, with its own reason', async () => {
  const why = 'schema: the board is at schema version 133, newer than the 131 this code knows';
  const r = rig({ pid: null, answers: false, build: null, exitsAfter: 0 }, { exitsWith: why });
  let failedAt = 0;
  r.owner.onChange(() => r.owner.state === 'failed' && (failedAt = r.clock.now));
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.state, 'failed');
  assert.equal(r.owner.reason, why);
  assert.equal(failedAt, 1_000_000, 'no wait for an answer');
});

test('a daemon slow to answer, past 30 s, still ends running with no failure on the way', async () => {
  const r = rig({ pid: null, answers: false, build: null, exitsAfter: 0 }, { answersAfter: 45_000 });
  const states: string[] = [];
  r.owner.onChange(() => states.push(r.owner.state));
  await r.owner.start();
  r.owner.close();
  assert.deepEqual(states, ['starting', 'running']);
  assert.equal(r.owner.came, 'started');
});

test('a failed daemon that answers later is running by itself, and watched', async () => {
  const r = rig({ pid: null, answers: false, build: null, exitsAfter: 0 }, { answersAfter: ANSWER_LIMIT_MS + 30_000 });
  await r.owner.start();
  assert.equal(r.owner.state, 'failed');
  await until(() => r.owner.state === 'running');
  assert.equal(r.owner.came, 'started');
  Object.assign(r.w, { pid: null, answers: false }); // it exits: the watch starts it again
  await until(() => r.spawned.length === 2);
  r.owner.close();
});

test('a failed replace does not keep the daemon it meant to replace, however it answers', async () => {
  const r = rig({ pid: 42, answers: true, build: 'bbbb222', exitsAfter: null }, { unkillable: true });
  r.owner.onChange(() => r.owner.state === 'failed' && Object.assign(r.w, { answers: true })); // the old one answers again
  await r.owner.start();
  assert.equal(r.owner.state, 'failed');
  for (let i = 0; i < 50; i++) await new Promise((res) => setImmediate(res));
  r.owner.close();
  assert.equal(r.owner.state, 'failed');
});

test('a slow daemon that exits after the 2-minute failure says its own reason then', async () => {
  const why = { now: null as string | null };
  const r = rig({ pid: null, answers: false, build: null, exitsAfter: 0 }, { neverUp: true });
  const d = (r.owner as unknown as { d: { spawn: (c: Cmd) => () => string | null } }).d;
  const spawn = d.spawn;
  d.spawn = (c) => {
    spawn(c);
    return () => why.now;
  };
  await r.owner.start();
  assert.match(r.owner.reason, /silent for 2 minutes/);
  why.now = 'store: disk full';
  Object.assign(r.w, { pid: null });
  await until(() => r.owner.reason === 'store: disk full');
  r.owner.close();
  assert.equal(r.owner.state, 'failed');
});

test('a joined home’s runner is adopted whatever its build, with no loopback door', async () => {
  const r = rig({ pid: 42, answers: true, build: 'bbbb222', exitsAfter: 0 }, { joined: true, doorUp: async () => false });
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.came, 'adopted');
  assert.deepEqual([r.stopped, r.spawned], [[], []]);
});

test('a joined home’s daemon still on its own board is replaced by a runner', async () => {
  const r = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 0 }, { joined: true, runsBoard: true });
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.came, 'started');
  assert.deepEqual([r.stopped, r.spawned.length], [[42], 1]);
});

test('exitReason: the daemon’s own last line, its time dropped and the app’s lines skipped; else its code or signal', () => {
  const logged = [
    '2026/11/25 15:40:19 handlined: schema: newer than this code knows',
    '2026-11-25T06:40:20.000Z app: the daemon is starting',
    '',
  ].join('\n');
  assert.equal(exitReason(logged, 1, null), 'schema: newer than this code knows');
  assert.equal(exitReason('', 2, null), 'Handline service exited (code 2)');
  assert.equal(exitReason('2026-11-25T06:40:20.000Z app: x\n', null, 'SIGKILL'), 'Handline service exited (SIGKILL)');
  assert.equal(exitReason('2026/01/01 00:00:00 handlined: listening\n', null, 'SIGKILL'), 'Handline service exited (SIGKILL)');
  assert.equal(exitReason('2026/11/25 15:40:19 handlined: anything\n', 75, null), DATA_TOO_NEW_REASON);
  const panic = 'panic: nil map\n\ngoroutine 1 [running]:\nmain.main()\n\t/src/main.go:12 +0x1d\nexit status 2\n';
  assert.equal(exitReason(panic, 2, null), 'panic: nil map');
});

test('a run with no build stamp adopts whatever answers', async () => {
  const r = rig({ pid: 42, answers: true, build: 'cccc333', exitsAfter: 0 }, { appBuild: null });
  await r.owner.start();
  r.owner.close();
  assert.equal(r.owner.came, 'adopted');
});

test('commands: a checkout runs go/handlined with its listener; the home, the binary, the name and the page can be named', () => {
  assert.deepEqual(commands({ env: () => undefined, root: '/repo', listen: '127.0.0.1:7443' }), {
    file: '/repo/go/handlined',
    args: ['-allow-real-home', '-claude', 'claude', '-terminal-tick', '-listen', '127.0.0.1:7443'],
  });
  const named = commands({ env: (k) => ({ HOME: '/h', CLAUDE: '/x/claude', HANDLINED: '/x/h' })[k], root: '/repo', listen: ':1' });
  assert.deepEqual(named, {
    file: '/x/h',
    args: ['-home', '/h', '-allow-real-home', '-claude', '/x/claude', '-terminal-tick', '-listen', ':1'],
  });
  const ts = commands({ env: () => undefined, root: '/repo', listen: '100.101.2.3:7443', advertise: 'mac.tail1.ts.net:7443' });
  assert.deepEqual(ts.args.slice(-4), ['-listen', '100.101.2.3:7443', '-advertise', 'mac.tail1.ts.net:7443']);
  assert.deepEqual(
    commands({ env: () => undefined, root: '/repo', listen: ':1', advertise: null, claude: 'claude', web: '/app/web' }).args.slice(-2),
    ['-web', '/app/web'],
  );
});

test('resolveClaude: the override wins; else the first executable claude on the login PATH, then the app PATH; none is a bare claude', () => {
  const have = new Set(['/home/u/.local/bin/claude', '/usr/bin/claude']);
  const isExec = (f: string) => have.has(f);
  assert.equal(resolveClaude('/x/claude', ['/usr/bin'], isExec), '/x/claude');
  assert.equal(resolveClaude(undefined, ['/home/u/.local/bin:/usr/bin', '/usr/bin'], isExec), '/home/u/.local/bin/claude');
  assert.equal(resolveClaude(undefined, [undefined, '/usr/bin'], isExec), '/usr/bin/claude');
  assert.equal(resolveClaude(undefined, ['/nowhere', undefined], isExec), 'claude');
});

test('daemonPath: the login PATH first, then the app PATH, each only when there is one', () => {
  assert.equal(daemonPath('/opt/homebrew/bin:/usr/bin', '/usr/bin:/bin'), '/opt/homebrew/bin:/usr/bin:/usr/bin:/bin');
  assert.equal(daemonPath(undefined, '/usr/bin:/bin'), '/usr/bin:/bin');
  assert.equal(daemonPath('/opt/homebrew/bin', undefined), '/opt/homebrew/bin');
});

test('a timed-out PATH is kept with the daemon: a later read, as a relaunch that adopts it makes, sees it until a start on the login PATH', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-owner-'));
  try {
    assert.equal(pathTimedOut(home), false);
    markPathTimedOut(home, { timedOut: true });
    assert.equal(pathTimedOut(home), true);
    markPathTimedOut(home, { timedOut: true });
    assert.equal(pathTimedOut(home), true);
    markPathTimedOut(home, { timedOut: false });
    assert.equal(pathTimedOut(home), false);
    markPathTimedOut(home, { timedOut: false });
    assert.equal(pathTimedOut(home), false);
  } finally {
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('lockPid reads the pid the daemon wrote in its lock file, and null when there is none', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-owner-'));
  try {
    assert.equal(lockPid(home), null);
    fs.mkdirSync(path.join(home, 'locks'));
    fs.writeFileSync(path.join(home, 'locks', 'daemon.lock'), '4242            \n');
    assert.equal(lockPid(home), 4242);
  } finally {
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('oldGatewayPid reads the pid an old gateway wrote in the protected store', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-gw-'));
  try {
    assert.equal(oldGatewayPid(dir), null);
    fs.mkdirSync(path.join(dir, 'gateway'));
    fs.writeFileSync(path.join(dir, 'gateway', 'pid'), '87157\n');
    assert.equal(oldGatewayPid(dir), 87157);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('portHolder reads the listening process from lsof', () => {
  assert.deepEqual(portHolder('p87157\nchandlined\n'), { pid: 87157, command: 'handlined' });
  assert.equal(portHolder(''), null);
});

test('attach only (a dev run): whatever answers is adopted, whatever its build; nothing is started, stopped or replaced', async () => {
  const r = rig({ pid: 42, answers: true, build: 'bbbb222', exitsAfter: 0 });
  const attach = new Owner({ ...(r.owner as unknown as { d: ConstructorParameters<typeof Owner>[0] }).d, attachOnly: true });
  await attach.start();
  assert.equal(attach.came, 'adopted');
  assert.deepEqual([r.stopped, r.spawned], [[], []]);
  Object.assign(r.w, { pid: null, answers: false }); // it exits: not started again
  await until(() => attach.state === 'stopped');
  assert.deepEqual(r.spawned, []);
  attach.close();
  const none = new Owner({
    ...(rig({ pid: null, answers: false, build: null, exitsAfter: 0 }).owner as unknown as { d: ConstructorParameters<typeof Owner>[0] }).d,
    attachOnly: true,
  });
  await none.start();
  none.close();
  assert.equal(none.state, 'failed');
  assert.match(none.reason, /only attaches/);
});

test('a daemon whose loopback door does not answer is replaced; one attached to only fails with that reason', async () => {
  // The adopted daemon's door is dead; the one started in its place answers.
  const box: { spawned: Cmd[] } = { spawned: [] };
  const r = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 0 }, { doorUp: async () => box.spawned.length > 0 });
  box.spawned = r.spawned;
  await r.owner.start();
  assert.deepEqual([r.stopped, r.owner.came], [[42], 'started']);
  r.owner.close();
  const attach = rig({ pid: 42, answers: true, build: 'aaaa111', exitsAfter: 0 }, { doorUp: async () => false, attachOnly: true }).owner;
  await attach.start();
  assert.equal(attach.state, 'failed');
  assert.match(attach.reason, /loopback door/);
  attach.close();
});
