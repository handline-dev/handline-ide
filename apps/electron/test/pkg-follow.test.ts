import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import type { UpdateLooked } from '@handline/app-core';
import { Follow, masterAsk, type MasterAsk } from '#src/pkg-follow.ts';
import { SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
import { UpdateFlow } from '#src/update-flow.ts';

const yml = (v: string) => `version: ${v}\npath: Handline-${v}-mac.zip\nsha512: S${v}\n`;
const tick = () => new Promise((res) => setTimeout(res, 5));

/** A release source with the channel's newest at 0.1.50 and each version's own release; `calls` records what it read and did. */
function updater(o: { idle?: boolean; following?: () => boolean } = {}) {
  const calls: string[] = [];
  const ports: PkgPorts = {
    current: () => '0.1.40',
    arch: () => 'arm64',
    text: async (url) => {
      calls.push(`text ${url}`);
      return yml(/\/v(?<v>[\d.]+)\//.exec(url)?.groups?.v ?? '0.1.50');
    },
    download: async (url) => {
      calls.push(`download ${url}`);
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
  const flow = new UpdateFlow();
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
  assert.equal(await updater().u.installVersion('0.1.99'), 'failed');
  assert.equal(await updater().u.installVersion('0.1.40'), 'none');
});

/** A Follow on an app at 0.1.40 whose master asks as `take` says; installs and asks of the master recorded. */
function follower({ windowOpen = true, answer = 'installing' }: { windowOpen?: boolean; answer?: UpdateLooked } = {}) {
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
    now: () => clock.now,
  });
  return { f, flow, installs, asked: () => masterAsked, clock };
}
const ask = (version: string, install: MasterAsk['install'] = '', newer = ''): MasterAsk => ({ version, install, newer });

test("a lent Mac's app offers the master's release, never its channel's newest, installs it when the master says, and follows when it moves", async () => {
  const { f, flow, installs } = follower();
  assert.equal(f.following(), false);
  f.take(ask('0.1.45'));
  assert.equal(f.following(), true);
  assert.equal(flow.view.phase, 'ready');
  assert.equal(flow.view.version, '0.1.45');
  assert.deepEqual(installs, []);
  f.take(ask('0.1.45', 'idle')); // Auto waits while a window is open
  assert.deepEqual(installs, []);
  f.take(ask('0.1.45', 'now')); // its row's Update
  f.take(ask('0.1.45', 'now'));
  assert.deepEqual(installs, ['0.1.45'], 'installed once');
  const away = follower({ windowOpen: false });
  away.f.take(ask('0.1.46', 'idle'));
  away.f.take(ask('0.1.47', 'idle')); // the master moved on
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
  assert.deepEqual(masterAsk({ version: '0.1.4', install: 'now', newer: '0.1.5' }), { version: '0.1.4', install: 'now', newer: '0.1.5' });
  assert.deepEqual(masterAsk({ version: '0.1.4', install: 'later' }), { version: '0.1.4', install: '', newer: '' });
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
  assert.equal(quiet.flow.view.phase, 'ready', 'given up after a while: Update can be pressed again');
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
