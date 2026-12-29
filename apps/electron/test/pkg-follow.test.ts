import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { Install } from '#src/pkg-install.ts';
import { Follow, masterAsk, type MasterAsk } from '#src/pkg-follow.ts';
import { SelfUpdater, type PkgPorts, type VersionInstall } from '#src/pkg-update.ts';
import { RETRY_MS, UpdateFlow } from '#src/update-flow.ts';

const yml = (v: string) => `version: ${v}\npath: Handline-${v}-mac.zip\nsha512: S${v}\n`;
const tick = () => new Promise((res) => setTimeout(res, 5));

/** A release source with the channel's newest at 0.50.0 and each version's own release; `calls` records what it read and did. */
function updater(o: { idle?: boolean; following?: () => boolean; offline?: () => boolean; flow?: UpdateFlow } = {}) {
  const calls: string[] = [];
  const ports: PkgPorts = {
    current: () => '0.40.0',
    arch: () => 'arm64',
    text: async (url) => {
      calls.push(`text ${url}`);
      if (o.offline?.()) throw new Error('ENOTFOUND');
      return yml(/\/v(?<v>[\d.]+)\//.exec(url)?.groups?.v ?? '0.50.0');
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
    findVersion: async (v) => (v === '0.99.0' ? null : { base: `https://dl/v${v}/`, file: 'canary-mac.yml' }),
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
  assert.equal(busy.u.known, '0.50.0');
  assert.equal(told, 1);
  const following = updater({ following: () => true });
  await following.u.check();
  assert.equal(following.u.known, '');
  assert.deepEqual(following.calls, []);
});

test("a version asked by its number is installed from its own release, not the channel's newest; one with no release fails", async () => {
  const { u, calls } = updater();
  assert.equal(await u.installVersion('0.44.0'), 'installing');
  await tick();
  assert.deepEqual(calls, [
    'text https://dl/v0.44.0/canary-mac.yml',
    'download https://dl/v0.44.0/Handline-0.44.0-mac.zip',
    'swap /stage/Handline.app',
  ]);
  assert.deepEqual(await updater().u.installVersion('0.99.0'), {
    error: 'GitHub has no Mac update for version 0.99.0 on this architecture',
  });
  assert.deepEqual(await updater({ offline: () => true }).u.installVersion('0.44.0'), { error: 'ENOTFOUND' });
  assert.equal(await updater().u.installVersion('0.40.0'), 'none');
});

/** The install a real updater owns, as a Follow takes it. */
const wired = (u: SelfUpdater) => ({
  install: (v: string) => u.installVersion(v),
  installing: { state: () => u.install.state, drop: () => u.install.drop(), pressed: () => u.install.pressed() },
});

/** A Follow on an app at 0.40.0 whose master asks as `take` says; installs recorded. */
function follower({
  windowOpen = true,
  answer = 'installing',
  kept = { v: '' },
}: { windowOpen?: boolean; answer?: VersionInstall; kept?: { v: string } } = {}) {
  const flow = new UpdateFlow();
  const installs: string[] = [];
  const install: Install = new Install(
    flow,
    () => undefined,
    () => undefined,
  );
  /** The install begun last fails, as the updater's own would after it began. */
  const fail = (reason: string) => {
    const { turn } = install as unknown as { turn: number };
    const state = install.state;
    if (state.at !== 'none') install.fail(turn, { reason, version: state.version, page: `page of ${state.version}` });
  };
  const f = new Follow({
    current: '0.40.0',
    flow,
    install: async (v) => {
      installs.push(v);
      install.begin({ from: 'master', version: v }, v);
      if (typeof answer === 'object') fail(answer.error);
      return answer;
    },
    installing: { state: () => install.state, drop: () => install.drop(), pressed: () => install.pressed() },
    mayInstall: () => !windowOpen,
    page: (v) => `page of ${v}`,
    kept: { read: () => kept.v, write: (v) => void (kept.v = v) },
  });
  return { f, flow, installs, kept, install, fail };
}
const ask = (version: string, install: MasterAsk['install'] = ''): MasterAsk => ({ version, install });

test("a lent Mac's app offers the master's release, never its channel's newest, installs it when the master says, and follows when it moves", async () => {
  const { f, flow, installs } = follower();
  assert.equal(f.following(), false);
  f.take(ask('0.45.0'));
  assert.equal(f.following(), true);
  assert.equal(flow.view.phase, 'ready');
  assert.equal(flow.view.version, '0.45.0');
  assert.equal(flow.view.page, 'page of 0.45.0');
  assert.deepEqual(installs, []);
  f.take(ask('0.45.0', 'idle')); // by itself, it waits while a window is open
  assert.deepEqual(installs, []);
  f.take(ask('0.45.0', 'now')); // its row's Update
  f.take(ask('0.45.0', 'now'));
  assert.deepEqual(installs, ['0.45.0'], 'installed once');
  const away = follower({ windowOpen: false });
  away.f.take(ask('0.46.0', 'idle'));
  away.f.take(ask('0.47.0', 'idle')); // the master moved on
  assert.deepEqual(away.installs, ['0.46.0'], 'one at a time');
  away.fail('the download does not match its checksum');
  away.f.take(ask('0.47.0', 'idle'));
  assert.deepEqual(away.installs, ['0.46.0', '0.47.0']);
  const same = follower();
  same.f.take(ask('0.40.0'));
  assert.equal(same.flow.view.phase, 'idle', 'on the master release: nothing newer is offered here');
  same.f.take(null);
  assert.equal(same.f.following(), false);
  assert.equal(same.flow.view.phase, 'idle', 'no master asks: its own channel offers again');
});

test('an update that was never offered here names its version while it runs, however it began', async () => {
  const asked = updater(); // the master has this Mac install
  await asked.u.installVersion('0.44.0');
  await tick();
  assert.deepEqual([asked.flow.view.phase, asked.flow.view.version], ['preparing', '0.44.0']);
  const looked = updater(); // Settings, Updates
  await looked.u.lookNow();
  await tick();
  assert.deepEqual([looked.flow.view.phase, looked.flow.view.version], ['preparing', '0.50.0']);
});

test("an Update on a lent Mac installs the master's release here alone; with this Mac on it there is none", async () => {
  const { f, flow, installs } = follower();
  f.take(ask('0.45.0'));
  flow.act('restart');
  await tick();
  assert.deepEqual(installs, ['0.45.0']);
  const current = follower();
  current.f.take(ask('0.40.0'));
  assert.equal(await current.f.press(), 'none');
  assert.deepEqual(current.installs, []);
});

test("app-update.json's ask: the master's release and when to install it; anything else none", () => {
  assert.deepEqual(masterAsk({ version: '0.4.0', install: 'due', newer: '0.5.0' }), { version: '0.4.0', install: 'idle' }); // an older master
  assert.deepEqual(masterAsk({ version: '0.4.0', install: 'later' }), { version: '0.4.0', install: '' });
  assert.equal(masterAsk({ version: '' }), null);
  assert.equal(masterAsk(null), null);
});

test("an Update here wired to the real updater installs the master's release", async () => {
  const { u, calls } = updater();
  const flow = new UpdateFlow();
  const f = new Follow({
    current: '0.40.0',
    flow,
    ...wired(u),
    mayInstall: () => false,
    page: (v) => `page of ${v}`,
  });
  f.take(ask('0.48.0'));
  assert.equal(await f.press(), 'installing');
  await tick();
  assert.ok(calls.includes('swap /stage/Handline.app'), calls.join('\n'));
});

test('a failed install is not asked at each beat', async () => {
  const gone = follower({ windowOpen: false, answer: { error: 'GitHub returned HTTP 403 for the update' } });
  gone.f.take(ask('0.45.0', 'now'));
  await tick();
  gone.f.take(ask('0.45.0', 'now'));
  await tick();
  assert.deepEqual(gone.installs, ['0.45.0']);
  assert.equal(gone.flow.view.phase, 'failed');
  assert.equal(gone.flow.view.reason, 'GitHub returned HTTP 403 for the update');
  assert.equal(await gone.f.press(), 'failed', 'a press waits for its retry');
  gone.f.take(null); // it stopped following: the failure's timer must not install the old release
  assert.equal(gone.flow.view.phase, 'idle');

  const later = follower({ windowOpen: false }); // the install began, then failed in the background
  later.f.take(ask('0.45.0', 'now'));
  await tick();
  later.fail('the download does not match its checksum');
  later.f.take(ask('0.45.0', 'now'));
  later.f.take(ask('0.45.0', 'idle'));
  await tick();
  assert.deepEqual(later.installs, ['0.45.0'], "left to the failure's timer");
  later.install.drop(); // put aside (a press here): a beat may install it again
  later.f.take(ask('0.45.0', 'now'));
  await tick();
  assert.deepEqual(later.installs, ['0.45.0', '0.45.0']);
  later.fail('the download does not match its checksum');
  later.f.take(ask('0.46.0', 'idle')); // the master moved on
  await tick();
  assert.deepEqual(later.installs, ['0.45.0', '0.45.0', '0.46.0']);
});

test('a lent Mac ahead of its master never goes back to its release', () => {
  const { f, flow, installs } = follower({ windowOpen: false });
  f.take(ask('0.38.0', 'now'));
  f.take(ask('0.38.0', 'idle'));
  assert.deepEqual(installs, []);
  assert.equal(flow.view.phase, 'idle');
});

test("the master's own Update installs alone, by the offer's own button", async () => {
  const offered = updater();
  await offered.u.check();
  assert.equal(offered.flow.view.phase, 'ready');
  offered.flow.act('restart'); // app.update of the offered version presses the offer's own button, whoever made the offer
  await tick();
  assert.ok(offered.calls.includes('swap /stage/Handline.app'));
});

test("an install of the master's release says updated after the restart, once", async () => {
  const { f, kept } = follower();
  f.take(ask('0.48.0'));
  await f.press();
  assert.equal(kept.v, '0.48.0');
  const restarted = new UpdateFlow();
  new Follow({
    current: '0.48.0',
    flow: restarted,
    install: async () => 'none',
    installing: { state: () => ({ at: 'none' }), drop: () => undefined, pressed: () => undefined },
    mayInstall: () => false,
    page: (v) => `page of ${v}`,
    kept: { read: () => kept.v, write: (v) => void (kept.v = v) },
  });
  assert.equal(restarted.view.updated, '0.48.0');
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
    current: '0.40.0',
    flow,
    ...wired(u),
    mayInstall: () => false,
    page: (v) => `page of ${v}`,
  });
  const ports = (u as unknown as { ports: PkgPorts }).ports;
  const text = ports.text;
  ports.text = async (url) => {
    const got = await text(url);
    if (calls.length === 1) offline = true; // the release was read, then the Mac went offline
    return got;
  };
  f.take(ask('0.45.0', 'now'));
  await tick();
  assert.deepEqual([flow.view.phase, flow.view.version], ['failed', '0.45.0']);
  await fire();
  f.take(ask('0.45.0', 'now'));
  await fire();
  assert.deepEqual([flow.view.phase, flow.view.version], ['failed', '0.45.0']);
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
  const { f, flow, installs, fail } = follower();
  f.take(ask('0.45.0', 'now'));
  fail('no');
  flow.act('retry');
  f.take(ask('0.46.0', 'now'));
  assert.deepEqual([flow.view.phase, flow.view.version, installs], ['preparing', '0.45.0', ['0.45.0']]);
  fail('no');
  f.take(ask('0.46.0', 'now'));
  assert.deepEqual(installs, ['0.45.0', '0.46.0']);
});

test('a retry still reading when its failure was put aside neither installs nor brings the failure back', async () => {
  let offline = false;
  const { u, flow, calls } = updater({ offline: () => offline });
  const ports = (u as unknown as { ports: PkgPorts }).ports;
  ports.swapAndRestart = async () => {
    throw new Error('no');
  };
  for (const retryOffline of [true, false]) {
    offline = false;
    await u.installVersion('0.44.0');
    await tick();
    assert.equal(flow.view.phase, 'failed');
    offline = retryOffline;
    const before = calls.length;
    flow.act('retry');
    u.install.drop(); // the master moved on
    await tick();
    assert.deepEqual([calls.length - before, flow.view.phase], [1, 'idle'], 'only the release was read');
  }
});

test('a failure names the version that failed, not the one shown before it', async () => {
  const unreadable = follower({ answer: { error: 'could not connect to GitHub for the update' } });
  unreadable.f.take(ask('0.45.0'));
  unreadable.f.take(ask('0.46.0', 'now'));
  await tick();
  const shown = ({ flow }: { flow: UpdateFlow }) => [flow.view.phase, flow.view.version, flow.view.page];
  assert.deepEqual(shown(unreadable), ['failed', '0.46.0', 'page of 0.46.0']);
});

test("the channel's own install under way when the first ask comes is left to end; when it fails the master's version goes in", async () => {
  for (const asked of ['0.45.0', '0.50.0']) {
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
      current: '0.40.0',
      flow,
      ...wired(u),
      mayInstall: () => false,
      page: (v) => `page of ${v}`,
    });
    await u.lookNow();
    await tick();
    following = true;
    f.take(ask(asked, 'now'));
    await tick();
    assert.deepEqual([flow.view.phase, flow.view.version], ['preparing', '0.50.0'], 'no failure shown over it');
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

test("Try again after the master's release could not be read leaves the failure at once, and shows a failure again only if it fails again", async () => {
  let offline = true;
  const { u, flow } = updater({ offline: () => offline });
  assert.deepEqual(await u.installVersion('0.44.0'), { error: 'ENOTFOUND' });
  assert.deepEqual([flow.view.phase, flow.view.version], ['failed', '0.44.0']);
  flow.act('retry');
  assert.equal(flow.view.phase, 'preparing', 'not left on the failure while it is asked again');
  await tick();
  assert.equal(flow.view.phase, 'failed');
  offline = false;
  flow.act('retry');
  await tick();
  assert.equal(u.install.state.at, 'installing');
  assert.notEqual(flow.view.phase, 'failed');
});

test('a press on the offer while an install nobody asked for runs makes it theirs: it is not held at the restart', async () => {
  const { u, flow, calls } = updater();
  await u.check();
  let open = false;
  const asked = u.installVersion('0.50.0', () => !open);
  open = true;
  flow.act('restart');
  await asked;
  await tick();
  assert.equal(calls.filter((c) => c.startsWith('swap')).length, 1);
});
