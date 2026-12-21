import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { Follow, masterAsk, type MasterAsk } from '#src/pkg-follow.ts';
import { SelfUpdater, type PkgPorts, type VersionInstall } from '#src/pkg-update.ts';
import { RETRY_MS, UpdateFlow } from '#src/update-flow.ts';

const yml = (v: string) => `version: ${v}\npath: Handline-${v}-mac.zip\nsha512: S${v}\n`;
const tick = () => new Promise((res) => setTimeout(res, 5));

/** A release source with the channel's newest at 0.1.50 and each version's own release; `calls` records what it read and did. */
function updater(o: { idle?: boolean; following?: () => boolean; offline?: () => boolean; flow?: UpdateFlow } = {}) {
  const calls: string[] = [];
  const ports: PkgPorts = {
    current: () => '0.1.40',
    arch: () => 'arm64',
    text: async (url) => {
      calls.push(`text ${url}`);
      if (o.offline?.()) throw new Error('ENOTFOUND');
      return yml(/\/v(?<v>[\d.]+)\//.exec(url)?.groups?.v ?? '0.1.50');
    },
    download: async (url) => {
      calls.push(`download ${url}`);
      if (o.offline?.()) throw new Error('ENOTFOUND');
      return `/tmp/${/Handline-(?<v>[\d.]+)-mac/.exec(url)?.groups?.v}.zip`;
    },
    discard: () => undefined,
    sha512: async (zip) => `S${path.basename(zip, '.zip')}`,
    stage: async () => '/stage/Handline.app',
    idle: async () => o.idle ?? true,
    swapAndRestart: async (s) => void calls.push(`swap ${s}`),
    misplaced: () => false,
    move: () => true,
  };
  const flow = o.flow ?? new UpdateFlow();
  const u = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'canary', switched: false }),
    find: async () => ({ base: 'https://dl/canary', file: 'canary-mac.yml' }),
    findVersion: async (v) => (v === '0.1.99' ? null : { base: `https://dl/v${v}/`, file: 'canary-mac.yml' }),
    following: o.following,
  });
  return { u, flow, calls };
}

test('with no window to offer it in, the channel newer version is still known (the master Update); a following app reads no channel', async () => {
  const busy = updater({ idle: false });
  let told = 0;
  busy.u.onKnown(() => told++);
  await busy.u.check();
  assert.equal(busy.flow.view.phase, 'idle', 'not offered');
  assert.equal(busy.u.known, '0.1.50');
  assert.equal(told, 1);
  const following = updater({ following: () => true });
  await following.u.check();
  assert.equal(following.u.known, '');
  assert.deepEqual(following.calls, []);
});

test("a version asked by its number is installed from its own release, not the channel's newest; one with no release fails", async () => {
  const { u, calls } = updater();
  assert.equal(await u.installVersion('0.1.44'), 'installing');
  await tick();
  assert.deepEqual(calls, [
    'text https://dl/v0.1.44/canary-mac.yml',
    'download https://dl/v0.1.44/Handline-0.1.44-mac.zip',
    'swap /stage/Handline.app',
  ]);
  assert.deepEqual(await updater().u.installVersion('0.1.99'), {
    error: 'GitHub has no Mac update for version 0.1.99 on this architecture',
  });
  assert.deepEqual(await updater({ offline: () => true }).u.installVersion('0.1.44'), { error: 'ENOTFOUND' });
  assert.equal(await updater().u.installVersion('0.1.40'), 'none');
});

/** A Follow on an app at 0.1.40 whose master asks as `take` says; installs recorded. */
function follower({
  windowOpen = true,
  answer = 'installing',
  kept = { v: '' },
}: { windowOpen?: boolean; answer?: VersionInstall; kept?: { v: string } } = {}) {
  const flow = new UpdateFlow();
  const installs: string[] = [];
  const f = new Follow({
    current: '0.1.40',
    flow,
    install: async (v) => {
      installs.push(v);
      return answer;
    },
    windowOpen: () => windowOpen,
    page: (v) => `page of ${v}`,
    kept: { read: () => kept.v, write: (v) => void (kept.v = v) },
  });
  return { f, flow, installs, kept };
}
const ask = (version: string, install: MasterAsk['install'] = ''): MasterAsk => ({ version, install });

test("a lent Mac's app offers the master's release, never its channel's newest, installs it when the master says, and follows when it moves", async () => {
  const { f, flow, installs } = follower();
  assert.equal(f.following(), false);
  f.take(ask('0.1.45'));
  assert.equal(f.following(), true);
  assert.equal(flow.view.phase, 'ready');
  assert.equal(flow.view.version, '0.1.45');
  assert.equal(flow.view.page, 'page of 0.1.45');
  assert.deepEqual(installs, []);
  f.take(ask('0.1.45', 'idle')); // by itself, it waits while a window is open
  assert.deepEqual(installs, []);
  f.take(ask('0.1.45', 'now')); // its row's Update
  f.take(ask('0.1.45', 'now'));
  assert.deepEqual(installs, ['0.1.45'], 'installed once');
  const away = follower({ windowOpen: false });
  away.f.take(ask('0.1.46', 'idle'));
  away.f.take(ask('0.1.47', 'idle')); // the master moved on
  assert.deepEqual(away.installs, ['0.1.46'], 'one at a time');
  away.flow.failed({ reason: 'the download does not match its checksum', retry: () => undefined });
  away.f.take(ask('0.1.47', 'idle'));
  assert.deepEqual(away.installs, ['0.1.46', '0.1.47']);
  const same = follower();
  same.f.take(ask('0.1.40'));
  assert.equal(same.flow.view.phase, 'idle', 'on the master release: nothing newer is offered here');
  const due = follower();
  due.f.take(ask('0.1.45', 'due')); // too old for the master: a window open does not hold it
  assert.deepEqual(due.installs, ['0.1.45']);
  same.f.take(null);
  assert.equal(same.f.following(), false);
  assert.equal(same.flow.view.phase, 'idle', 'no master asks: its own channel offers again');
});

test('an update that was never offered here names its version while it runs, however it began', async () => {
  const asked = updater(); // the master has this Mac install
  await asked.u.installVersion('0.1.44');
  await tick();
  assert.deepEqual([asked.flow.view.phase, asked.flow.view.version], ['preparing', '0.1.44']);
  const looked = updater(); // Settings, Updates
  await looked.u.lookNow();
  await tick();
  assert.deepEqual([looked.flow.view.phase, looked.flow.view.version], ['preparing', '0.1.50']);
});

test("an Update on a lent Mac installs the master's release here alone; with this Mac on it there is none", async () => {
  const { f, flow, installs } = follower();
  f.take(ask('0.1.45'));
  flow.act('restart');
  await tick();
  assert.deepEqual(installs, ['0.1.45']);
  const current = follower();
  current.f.take(ask('0.1.40'));
  assert.equal(await current.f.press(), 'none');
  assert.deepEqual(current.installs, []);
});

test("app-update.json's ask: the master's release and when to install it; anything else none", () => {
  assert.deepEqual(masterAsk({ version: '0.1.4', install: 'due', newer: '0.1.5' }), { version: '0.1.4', install: 'due' });
  assert.deepEqual(masterAsk({ version: '0.1.4', install: 'later' }), { version: '0.1.4', install: '' });
  assert.equal(masterAsk({ version: '' }), null);
  assert.equal(masterAsk(null), null);
});

test("an Update here wired to the real updater installs the master's release", async () => {
  const { u, calls } = updater();
  const flow = new UpdateFlow();
  const f = new Follow({
    current: '0.1.40',
    flow,
    install: (v) => u.installVersion(v),
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
  });
  f.take(ask('0.1.48'));
  assert.equal(await f.press(), 'installing');
  await tick();
  assert.ok(calls.includes('swap /stage/Handline.app'), calls.join('\n'));
});

test('a failed install is not asked at each beat', async () => {
  const gone = follower({ windowOpen: false, answer: { error: 'GitHub returned HTTP 403 for the update' } });
  gone.f.take(ask('0.1.45', 'now'));
  await tick();
  gone.f.take(ask('0.1.45', 'now'));
  await tick();
  assert.deepEqual(gone.installs, ['0.1.45']);
  assert.equal(gone.flow.view.phase, 'failed');
  assert.equal(gone.flow.view.reason, 'GitHub returned HTTP 403 for the update');
  assert.equal(await gone.f.press(), 'failed', 'a press waits for its retry');
  gone.f.take(null); // it stopped following: the failure's timer must not install the old release
  assert.equal(gone.flow.view.phase, 'idle');

  const later = follower({ windowOpen: false }); // the install began, then failed in the background
  later.f.take(ask('0.1.45', 'now'));
  await tick();
  later.flow.failed({ reason: 'the download does not match its checksum', retry: () => undefined });
  later.f.take(ask('0.1.45', 'now'));
  later.f.take(ask('0.1.45', 'idle'));
  await tick();
  assert.deepEqual(later.installs, ['0.1.45'], "left to the failure's timer");
  later.flow.idle(); // put aside (a press here): a beat may install it again
  later.f.take(ask('0.1.45', 'now'));
  await tick();
  assert.deepEqual(later.installs, ['0.1.45', '0.1.45']);
  later.flow.failed({ reason: 'the download does not match its checksum', retry: () => undefined });
  later.f.take(ask('0.1.46', 'idle')); // the master moved on
  await tick();
  assert.deepEqual(later.installs, ['0.1.45', '0.1.45', '0.1.46']);
});

test('a lent Mac ahead of its master never goes back to its release', () => {
  const { f, flow, installs } = follower({ windowOpen: false });
  f.take(ask('0.1.38', 'now'));
  f.take(ask('0.1.38', 'idle'));
  f.take(ask('0.1.38', 'due'));
  assert.deepEqual(installs, []);
  assert.equal(flow.view.phase, 'idle');
});

test("the master's own Update installs alone; app.update installs only the offered version", async () => {
  const offered = updater();
  await offered.u.check();
  assert.equal(offered.flow.view.phase, 'ready');
  assert.equal(offered.u.installOffered('0.1.49'), false, 'only the offered version');
  assert.equal(offered.u.installOffered('0.1.50'), true);
  await tick();
  assert.ok(offered.calls.includes('swap /stage/Handline.app'));
  const alone = updater();
  await alone.u.check();
  alone.flow.act('restart');
  await tick();
  assert.ok(alone.calls.includes('swap /stage/Handline.app'));
});

test("an install of the master's release says updated after the restart, once", async () => {
  const { f, kept } = follower();
  f.take(ask('0.1.48'));
  await f.press();
  assert.equal(kept.v, '0.1.48');
  const restarted = new UpdateFlow();
  new Follow({
    current: '0.1.48',
    flow: restarted,
    install: async () => 'none',
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
    kept: { read: () => kept.v, write: (v) => void (kept.v = v) },
  });
  assert.equal(restarted.view.updated, '0.1.48');
  assert.equal(kept.v, '', 'said once');
});

test("the master's release that went offline mid-install is tried again until it installs, each wait longer", async () => {
  const timers: { fn: () => void; ms: number; live: boolean }[] = [];
  const flow = new UpdateFlow(Date.now, (fn, ms) => {
    const t = { fn, ms, live: true };
    timers.push(t);
    return () => (t.live = false);
  });
  const fire = async () => {
    const t = timers.at(-1)!;
    assert.ok(t.live, 'a retry is set');
    t.live = false;
    t.fn();
    await tick();
  };
  let offline = false;
  const { u, calls } = updater({ flow, offline: () => offline });
  const f = new Follow({
    current: '0.1.40',
    flow,
    install: (v) => u.installVersion(v),
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
  });
  const ports = (u as unknown as { ports: PkgPorts }).ports;
  const text = ports.text;
  ports.text = async (url) => {
    const got = await text(url);
    if (calls.length === 1) offline = true; // the release was read, then the Mac went offline
    return got;
  };
  f.take(ask('0.1.45', 'now'));
  await tick();
  assert.deepEqual([flow.view.phase, flow.view.version], ['failed', '0.1.45']);
  await fire();
  f.take(ask('0.1.45', 'now'));
  await fire();
  assert.deepEqual([flow.view.phase, flow.view.version], ['failed', '0.1.45']);
  flow.act('retry'); // by hand, offline too
  await tick();
  assert.deepEqual(
    timers.map((t) => t.ms / RETRY_MS),
    [1, 2, 4, 6],
  );
  offline = false;
  await fire();
  assert.equal(calls.at(-1), 'swap /stage/Handline.app');
});

test('a retry that installs is the install under way: another version waits for it, and follows when it fails', async () => {
  const { f, flow, installs } = follower();
  f.take(ask('0.1.45', 'now'));
  const retry = () => flow.preparing('Downloading', 0, { version: '0.1.45' });
  flow.failed({ reason: 'no', retry });
  flow.act('retry');
  f.take(ask('0.1.46', 'now'));
  assert.deepEqual([flow.view.phase, flow.view.version, installs], ['preparing', '0.1.45', ['0.1.45']]);
  flow.failed({ reason: 'no', retry });
  f.take(ask('0.1.46', 'now'));
  assert.deepEqual(installs, ['0.1.45', '0.1.46']);
});

test('a retry still reading when its failure was put aside neither installs nor brings the failure back', async () => {
  let offline = false;
  const { u, flow, calls } = updater({ offline: () => offline });
  const ports = (u as unknown as { ports: PkgPorts }).ports;
  ports.swapAndRestart = async () => {
    throw new Error('no');
  };
  await u.installVersion('0.1.44');
  await tick();
  assert.equal(flow.view.phase, 'failed');
  for (offline of [true, false]) {
    flow.failed({ reason: 'no', retry: () => undefined, version: '0.1.44' });
    const retry = u as unknown as { installAgain: (version: string) => Promise<void> };
    const before = calls.length;
    const read = retry.installAgain('0.1.44');
    flow.idle(); // the master moved on
    await read;
    await tick();
    assert.deepEqual([calls.length - before, flow.view.phase], [1, 'idle'], 'only the release was read');
  }
});

test('a failure names the version that failed, not the one shown before it', async () => {
  const unreadable = follower({ answer: { error: 'could not connect to GitHub for the update' } });
  unreadable.f.take(ask('0.1.45'));
  unreadable.f.take(ask('0.1.46', 'now'));
  await tick();
  const shown = ({ flow }: { flow: UpdateFlow }) => [flow.view.phase, flow.view.version, flow.view.page];
  assert.deepEqual(shown(unreadable), ['failed', '0.1.46', 'page of 0.1.46']);
});

test("the channel's own install under way when the first ask comes is left to end; when it fails the master's version goes in", async () => {
  for (const asked of ['0.1.45', '0.1.50']) {
    const flow = new UpdateFlow();
    let following = false;
    const { u, calls } = updater({ flow, following: () => following });
    const ports = (u as unknown as { ports: PkgPorts }).ports;
    const download = ports.download;
    let fail = () => undefined as void;
    ports.download = (_, progress) =>
      new Promise((_res, rej) => {
        fail = () => {
          progress(0.5);
          rej(new Error('ENOTFOUND'));
        };
      });
    const f = new Follow({
      current: '0.1.40',
      flow,
      install: (v) => u.installVersion(v),
      windowOpen: () => true,
      page: (v) => `page of ${v}`,
    });
    await u.lookNow();
    await tick();
    following = true;
    f.take(ask(asked, 'now'));
    await tick();
    assert.deepEqual([flow.view.phase, flow.view.version], ['preparing', '0.1.50'], 'no failure shown over it');
    ports.download = download;
    fail();
    await tick();
    f.take(ask(asked, 'now'));
    await tick();
    assert.ok(calls.includes(`download https://dl/v${asked}/Handline-${asked}-mac.zip`), calls.join('\n'));
  }
});

test("a channel failure's timer puts it aside once this Mac follows a master", async () => {
  const timers: (() => void)[] = [];
  const flow = new UpdateFlow(Date.now, (fn) => {
    timers.push(fn);
    return () => undefined;
  });
  let following = false;
  const { u } = updater({ flow, following: () => following });
  (u as unknown as { ports: PkgPorts }).ports.swapAndRestart = () => Promise.reject(new Error('no'));
  await u.lookNow();
  await tick();
  assert.equal(flow.view.phase, 'failed');
  following = true;
  timers.at(-1)!();
  assert.equal(flow.view.phase, 'idle');
});
