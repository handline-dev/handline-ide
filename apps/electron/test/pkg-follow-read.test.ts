// The first ask of a master coming while this app's own channel is being read (pkg-update.ts following).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { Follow, type MasterAsk } from '#src/pkg-follow.ts';
import { SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
import { UpdateFlow } from '#src/update-flow.ts';

const tick = () => new Promise((res) => setTimeout(res, 5));
const ask = (version: string): MasterAsk => ({ version, install: '', newer: '', updating: '' });

/** A real updater and Follow whose channel reads are held until `open` or `shut`; the app is at 0.1.40, its channel at 0.1.50. */
function heldReads(o: { auto?: boolean; ahead?: boolean; press?: () => Promise<boolean> } = {}) {
  const calls: string[] = [];
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  let gate: { open: () => void; shut: () => void } | null = null;
  const ports: PkgPorts = {
    current: () => '0.1.40',
    arch: () => 'arm64',
    text: async () => {
      await new Promise<void>((res, rej) => (gate = { open: res, shut: () => rej(new Error('ENOTFOUND')) }));
      return 'version: 0.1.50\npath: Handline-0.1.50-mac.zip\nsha512: S0.1.50\n';
    },
    download: async (url) => {
      calls.push(`download ${url}`);
      return `/tmp/${path.basename(url)}`;
    },
    discard: () => undefined,
    sha512: async () => 'S0.1.50',
    stage: async () => '/stage/Handline.app',
    idle: async () => true,
    swapAndRestart: async () => undefined,
    misplaced: () => false,
    move: () => true,
  };
  const u: SelfUpdater = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'canary', switched: false }),
    find: async () => ({ base: 'https://dl/canary', file: 'canary-mac.yml' }),
    following: () => f.following(),
    auto: o.auto,
    aheadOn: () => o.ahead ?? false,
    press: o.press,
  });
  const f = new Follow({
    current: '0.1.40',
    flow,
    install: (v) => u.installVersion(v),
    askMaster: async () => void calls.push('ask master'),
    windowOpen: () => true,
    page: (v) => `page of ${v}`,
  });
  return {
    u,
    f,
    flow,
    ports,
    calls,
    shown: () => [flow.view.phase, flow.view.version],
    open: () => gate!.open(),
    shut: () => gate!.shut(),
  };
}

test("a channel Try again still reading when the master first asks leaves the master's offer alone, read or not", async () => {
  for (const end of ['open', 'shut'] as const) {
    const r = heldReads();
    const download = r.ports.download;
    r.ports.download = () => Promise.reject(new Error('ENOTFOUND'));
    const looked = r.u.lookNow();
    await tick();
    r.open();
    await looked;
    await tick();
    assert.deepEqual(r.shown(), ['failed', '0.1.50']);
    r.ports.download = download;
    r.flow.act('retry');
    await tick();
    r.f.take(ask('0.1.45'));
    r[end]();
    await tick();
    assert.deepEqual([r.calls, r.shown()], [[], ['ready', '0.1.45']], end);
  }
});

test('a look in Settings still reading when the master first asks finds nothing', async () => {
  for (const end of ['open', 'shut'] as const) {
    const r = heldReads();
    const looked = r.u.lookNow();
    await tick();
    r.f.take(ask('0.1.45'));
    r[end]();
    assert.equal(await looked, 'none', end);
    await tick();
    assert.deepEqual([r.calls, r.shown()], [[], ['ready', '0.1.45']]);
  }
});

test('a check still reading, or asking whether the app is idle, when the master first asks acts on nothing', async () => {
  for (const o of [{ auto: true }, { ahead: true }, {}]) {
    const r = heldReads(o);
    const checked = r.u.check();
    await tick();
    r.f.take(ask('0.1.45'));
    r.open();
    await checked;
    await tick();
    assert.deepEqual([r.calls, r.shown(), r.u.known], [[], ['ready', '0.1.45'], ''], JSON.stringify(o));
  }
  const r = heldReads();
  r.ports.idle = async () => {
    r.f.take(ask('0.1.45'));
    return true;
  };
  const checked = r.u.check();
  await tick();
  r.open();
  await checked;
  assert.deepEqual([r.shown(), r.u.known], [['ready', '0.1.45'], '']);
});

test("the channel offer's press still asking its daemon when the master first asks installs nothing", async () => {
  const r = heldReads({
    press: async () => {
      r.f.take(ask('0.1.45'));
      return false;
    },
  });
  const checked = r.u.check();
  await tick();
  r.open();
  await checked;
  r.flow.act('restart');
  await tick();
  assert.deepEqual([r.calls, r.shown()], [[], ['ready', '0.1.45']]);
});

test("a channel offer of the version the master asks for becomes the master's: its press asks the master, and one put off stays so", async () => {
  for (const act of ['restart', 'later'] as const) {
    const r = heldReads({ press: async () => false });
    const checked = r.u.check();
    await tick();
    r.open();
    await checked;
    if (act === 'later') r.flow.act('later');
    r.f.take(ask('0.1.50'));
    assert.deepEqual(r.shown(), [act === 'later' ? 'later' : 'ready', '0.1.50']);
    r.flow.act('restart');
    assert.deepEqual(r.calls, ['ask master']);
  }
});

test('a check that fails while this app follows a master knows no channel version', async () => {
  const r = heldReads();
  const first = r.u.check();
  await tick();
  r.open();
  await first;
  assert.equal(r.u.known, '0.1.50');
  const second = r.u.check();
  await tick();
  r.f.take(ask('0.1.45'));
  r.shut();
  await second;
  assert.equal(r.u.known, '');
});
