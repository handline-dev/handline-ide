import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import type { UpdateLooked } from '@handline/app-core/shared';
import { Follow, masterAsk, type MasterAsk } from '#src/pkg-follow.ts';
import { SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
import { clusterPress } from '#src/cluster-press.ts';
import { RETRY_MS, UpdateFlow } from '#src/update-flow.ts';

const yml = (v: string) => `version: ${v}\npath: Handline-${v}-mac.zip\nsha512: S${v}\n`;
const tick = () => new Promise((res) => setTimeout(res, 5));

/** A release source with the channel's newest at 0.1.50 and each version's own release; `calls` records what it read and did. */
function updater(
  o: { idle?: boolean; following?: () => boolean; press?: () => Promise<boolean>; offline?: () => boolean; flow?: UpdateFlow } = {},
) {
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
    press: o.press,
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
  assert.equal(await updater().u.installVersion('0.1.99'), 'failed');
  assert.equal(await updater().u.installVersion('0.1.40'), 'none');
});

/** A Follow on an app at 0.1.40 whose master asks as `take` says; installs and asks of the master recorded. */
function follower({
  windowOpen = true,
  answer = 'installing',
  kept = { v: '' },
}: { windowOpen?: boolean; answer?: UpdateLooked; kept?: { v: string } } = {}) {
  const flow = new UpdateFlow();
  const installs: string[] = [];
  let masterAsked = 0;
  const clock = { now: 0 };
  const f = new Follow({
    current: '0.1.40',
    flow,
    install: async (v): Promise<UpdateLooked> => {
      installs.push(v);
      return answer;
    },
    askMaster: async () => void masterAsked++,
    windowOpen: () => windowOpen,
    page: (v) => `page of ${v}`,
    now: () => clock.now,
    kept: { read: () => kept.v, write: (v) => void (kept.v = v) },
  });
  return { f, flow, installs, asked: () => masterAsked, clock, kept };
}
const ask = (version: string, install: MasterAsk['install'] = '', newer = ''): MasterAsk => ({ version, install, newer, updating: '' });
/** The ask while a cluster update to `updating` is under way. */
const during = (a: MasterAsk, updating: string): MasterAsk => ({ ...a, updating });
/** The master on 0.1.40 with 0.1.48 to update to: before and while its cluster update to it. */
const before48 = ask('0.1.40', '', '0.1.48');
const toward48 = during(before48, '0.1.48');

test("a lent Mac's app offers the master's release, never its channel's newest, installs it when the master says, and follows when it moves", async () => {
  const { f, flow, installs } = follower();
  assert.equal(f.following(), false);
  f.take(ask('0.1.45'));
  assert.equal(f.following(), true);
  assert.equal(flow.view.phase, 'ready');
  assert.equal(flow.view.version, '0.1.45');
  assert.equal(flow.view.page, 'page of 0.1.45');
  assert.deepEqual(installs, []);
  f.take(ask('0.1.45', 'idle')); // Auto waits while a window is open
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
  assert.equal(same.flow.view.phase, 'idle', 'on the master release, with nothing newer there');
  same.f.take(ask('0.1.40', '', '0.1.48'));
  assert.equal(same.flow.view.version, '0.1.48', "the master's own update is offered here");
  same.f.take(null);
  assert.equal(same.f.following(), false);
  assert.equal(same.flow.view.phase, 'idle', 'no master asks: its own channel offers again');
});

test('an update that was never offered here names its version and page while it runs, however it began', async () => {
  const pressed = follower(); // Update all on another machine
  const master = ask('0.1.40');
  pressed.f.take(during(master, '0.1.48'));
  const shown = () => [pressed.flow.view.phase, pressed.flow.view.version, pressed.flow.view.page, pressed.flow.view.chain];
  assert.deepEqual(shown(), ['preparing', '0.1.48', 'page of 0.1.48', 'master']);
  pressed.f.take(during(master, '0.1.49'));
  assert.deepEqual(shown(), ['preparing', '0.1.49', 'page of 0.1.49', 'master']);
  const asked = updater(); // the master has this Mac install
  await asked.u.installVersion('0.1.44');
  await tick();
  assert.deepEqual([asked.flow.view.phase, asked.flow.view.version], ['preparing', '0.1.44']);
  const looked = updater(); // Settings, Updates
  await looked.u.lookNow();
  await tick();
  assert.deepEqual([looked.flow.view.phase, looked.flow.view.version], ['preparing', '0.1.50']);
});

test("an Update on a lent Mac asks the master first, and installs the master's version once the master runs it", async () => {
  const { f, flow, installs, asked } = follower();
  f.take(ask('0.1.40', '', '0.1.48'));
  flow.act('restart');
  await tick();
  assert.equal(asked(), 1, 'the master is asked first');
  assert.deepEqual(installs, [], 'nothing installed here before the master moves');
  f.take(ask('0.1.48')); // the master runs it now; Manual, a window open
  assert.deepEqual(installs, ['0.1.48'], 'the press already asked for it');
  const behind = follower();
  behind.f.take(ask('0.1.45'));
  assert.equal(await behind.f.press(), 'installing');
  assert.equal(behind.asked(), 1);
  assert.deepEqual(behind.installs, ['0.1.45']);
});

test("app-update.json's ask: the master's release, when to install it and its newer; anything else none", () => {
  assert.deepEqual(masterAsk({ version: '0.1.4', install: 'now', newer: '0.1.5', updating: '0.1.5' }), {
    version: '0.1.4',
    install: 'now',
    newer: '0.1.5',
    updating: '0.1.5',
  });
  assert.deepEqual(masterAsk({ version: '0.1.4', install: 'later' }), { version: '0.1.4', install: '', newer: '', updating: '' });
  assert.equal(masterAsk({ version: '' }), null);
  assert.equal(masterAsk(null), null);
});

test('an Update here wired to the real updater installs the master version once the master runs it', async () => {
  const { u, calls } = updater();
  const flow = new UpdateFlow();
  const f = new Follow({
    current: '0.1.40',
    flow,
    install: (v) => u.installVersion(v),
    askMaster: async () => undefined,
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
  });
  f.take(ask('0.1.40', '', '0.1.48'));
  await f.press();
  assert.equal(flow.view.phase, 'preparing');
  f.take(ask('0.1.48'));
  await tick();
  assert.ok(calls.includes('swap /stage/Handline.app'), calls.join('\n'));
});

test('a press waits through the master restarting and is given up only after a while; a failed install is not asked at each beat', async () => {
  const quiet = follower();
  quiet.f.take(ask('0.1.40', '', '0.1.48'));
  await quiet.f.press();
  assert.equal(await quiet.f.press(), 'installing', 'a second press while one waits asks nothing');
  assert.equal(quiet.asked(), 1);
  quiet.f.take(ask('0.1.40')); // the master quit to swap: nothing newer for a while
  assert.equal(quiet.flow.view.phase, 'preparing', 'still waiting for the master');
  quiet.clock.now = 16 * 60_000;
  quiet.f.take(ask('0.1.40', '', '0.1.48'));
  assert.equal(quiet.flow.view.phase, 'failed', 'given up after a while: Try again presses again');
  const current = follower();
  current.f.take(ask('0.1.40'));
  assert.equal(await current.f.press(), 'none', 'nothing for this Mac to take');
  assert.equal(current.asked(), 0, 'the master is not asked for nothing');
  assert.equal(current.flow.view.phase, 'idle');

  const gone = follower({ windowOpen: false, answer: 'failed' });
  gone.f.take(ask('0.1.45', 'now'));
  await tick();
  gone.f.take(ask('0.1.45', 'now'));
  await tick();
  assert.deepEqual(gone.installs, ['0.1.45']);
  assert.equal(gone.flow.view.phase, 'failed');
  assert.match(gone.flow.view.reason, /did not finish/);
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
  assert.deepEqual(installs, []);
  assert.equal(flow.view.phase, 'idle');
});

test('a cluster update shows here until this app runs its version: through the master restarting, then installing it once the master runs it', () => {
  const { f, flow, installs } = follower();
  f.take(toward48);
  assert.equal(flow.view.phase, 'preparing');
  assert.equal(flow.view.step, 'Updating the main computer');
  f.take(null); // the master is starting again
  assert.equal(flow.view.phase, 'preparing');
  const there48 = ask('0.1.48', 'now');
  f.take(during(there48, '0.1.48'));
  assert.deepEqual(installs, ['0.1.48']);

  const ended = follower();
  ended.f.take(toward48);
  ended.f.take(ask('0.1.40', '', '0.1.48')); // the master gave up
  assert.equal(ended.flow.view.phase, 'ready', 'Update can be pressed again');
  const there = follower();
  const behind = ask('0.1.38');
  there.f.take(during(behind, '0.1.40'));
  assert.equal(there.flow.view.phase, 'idle', 'this Mac runs it: the others are what is left');
});

test("a press shows until the master's word that the update ended, not before it heard of the press", async () => {
  const { f, flow, asked } = follower();
  f.take(ask('0.1.40', '', '0.1.48'));
  assert.equal(await f.press(), 'installing');
  assert.equal(asked(), 1);
  f.take(ask('0.1.40', '', '0.1.48')); // a word from before the press
  assert.equal(flow.view.phase, 'preparing');
  f.take(toward48);
  f.take(ask('0.1.40', '', '0.1.48'));
  assert.equal(flow.view.phase, 'ready');
});

test("the master's own Update is its daemon's cluster update first, which installs the offered release through app.update; with none taken it installs alone", async () => {
  let presses = 0;
  const taken = updater({
    press: async () => {
      presses++;
      return true;
    },
  });
  await taken.u.check();
  assert.equal(taken.flow.view.phase, 'ready');
  taken.flow.act('restart');
  await tick();
  assert.equal(presses, 1);
  assert.ok(!taken.calls.some((c) => c.startsWith('download')), 'nothing installed before the daemon asks');
  assert.equal(taken.u.installOffered('0.1.49'), false, 'only the offered version');
  assert.equal(taken.u.installOffered('0.1.50'), true);
  await tick();
  assert.ok(taken.calls.includes('swap /stage/Handline.app'));
  assert.equal(await taken.u.lookNow(), 'installing');
  const alone = updater({ press: async () => false });
  await alone.u.check();
  alone.flow.act('restart');
  await tick();
  assert.ok(alone.calls.includes('swap /stage/Handline.app'));
});

test('a cluster update given up here by the clock is not taken again from the master', () => {
  const { f, flow, clock } = follower();
  f.take(toward48);
  clock.now = 16 * 60_000;
  f.take(toward48);
  assert.equal(flow.view.phase, 'failed');
  f.take(toward48);
  assert.equal(flow.view.phase, 'failed', 'no flip back to updating');
});

test("the master's own press counts as taken only when its daemon asked this Mac's app", async () => {
  const answer = (updated: { master: boolean }[]) => ({ call: async () => ({ updated, refused: [] }) }) as never;
  assert.equal(await clusterPress(answer([{ master: true }])), true);
  assert.equal(await clusterPress(answer([{ master: false }])), false, 'only the others: this app updates alone');
  assert.equal(await clusterPress({ call: () => Promise.reject(new Error('unknown method')) } as never), false);
});

test("an Update through the master is one update in steps: the master's, through its restart, then this Mac's, then updated after the restart", async () => {
  const { f, flow, kept } = follower();
  f.take(before48);
  await f.press();
  assert.equal(flow.view.chain, 'master');
  f.take(null); // the master restarting: a step of the update, not a lost master
  assert.equal(flow.view.phase, 'preparing');
  assert.equal(flow.view.chain, 'master');
  const there = ask('0.1.48');
  f.take(during(there, '0.1.48'));
  assert.equal(flow.view.chain, 'mac');
  flow.preparing('Downloading', 0.5);
  assert.equal(flow.view.chain, 'mac', 'kept through the download');
  assert.equal(kept.v, '0.1.48');
  const restarted = new UpdateFlow();
  new Follow({
    current: '0.1.48',
    flow: restarted,
    install: async () => 'none',
    askMaster: async () => undefined,
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
    kept: { read: () => kept.v, write: (v) => void (kept.v = v) },
  });
  assert.equal(restarted.view.updated, '0.1.48');
  assert.equal(kept.v, '', 'said once');
  flow.idle();
  assert.equal(flow.view.chain, undefined);
});

test('a Mac behind a master that has an update of its own is offered the version its press goes to', async () => {
  const { f, flow } = follower();
  f.take(ask('0.1.45', '', '0.1.48'));
  assert.deepEqual([flow.view.version, flow.view.page], ['0.1.48', 'page of 0.1.48']);
  await f.press();
  assert.deepEqual([flow.view.phase, flow.view.version], ['preparing', '0.1.48']);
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
    askMaster: async () => undefined,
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
  const unreadable = follower({ answer: 'failed' });
  unreadable.f.take(ask('0.1.45'));
  unreadable.f.take(ask('0.1.46', 'now'));
  await tick();
  const shown = ({ flow }: { flow: UpdateFlow }) => [flow.view.phase, flow.view.version, flow.view.page];
  assert.deepEqual(shown(unreadable), ['failed', '0.1.46', 'page of 0.1.46']);

  const flow = new UpdateFlow();
  const refused = new Follow({
    current: '0.1.40',
    flow,
    install: async () => 'installing',
    askMaster: async () => Promise.reject(new Error('ECONNREFUSED')),
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
  });
  refused.take(before48);
  await refused.press();
  refused.take(ask('0.1.40', '', '0.1.49'));
  flow.act('retry');
  await tick();
  assert.deepEqual(shown({ flow }), ['failed', '0.1.49', 'page of 0.1.49']);

  const late = follower();
  late.f.take(toward48);
  late.clock.now = 16 * 60_000;
  late.f.take(toward48);
  assert.deepEqual(shown(late), ['failed', '0.1.48', 'page of 0.1.48'], 'given up by the clock');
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
      askMaster: async () => undefined,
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
