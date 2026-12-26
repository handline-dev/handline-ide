import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
import { UpdateFlow } from '#src/update-flow.ts';

const tick = () => new Promise((res) => setTimeout(res, 5));
const count = (calls: string[], what: string) => calls.filter((c) => c.startsWith(what)).length;

/** A release the test can move on, whose downloads wait for `open` when `held`. */
function rig(o: { on?: boolean; idle?: boolean; held?: boolean; misplaced?: boolean } = {}) {
  const s = {
    on: true,
    idle: true,
    held: false,
    misplaced: false,
    v: '0.42.0',
    base: 'https://e.org/a',
    badSum: false,
    swapFails: false,
    ...o,
  };
  const calls: string[] = [];
  const opens: (() => void)[] = [];
  const ports: PkgPorts = {
    current: () => '0.41.0',
    arch: () => 'arm64',
    text: async (url) => {
      const v = /\/v(?<v>[\d.]+)\//.exec(url)?.groups?.v ?? s.v;
      return `version: ${v}\npath: ${v}.zip\nsha512: sum\n`;
    },
    download: async (url, progress) => {
      calls.push(`download ${url}`);
      progress(0.5);
      if (s.held) await new Promise<void>((res) => opens.push(res));
      return `/tmp/${url.slice(url.lastIndexOf('/') + 1)}`;
    },
    sha512: async () => (s.badSum ? 'other' : 'sum'),
    discard: (zip) => void calls.push(`discard ${zip}`),
    stage: async (zip) => {
      calls.push(`stage ${zip}`);
      return `staged ${zip}`;
    },
    idle: async () => s.idle,
    misplaced: () => s.misplaced,
    move: () => {
      calls.push('move');
      return true;
    },
    swapAndRestart: async (staged) => {
      calls.push(`swap ${staged}`);
      if (s.swapFails) throw new Error('no');
    },
  };
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  const u = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: s.base, switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
    findVersion: async (v) => ({ base: `https://e.org/v${v}`, file: 'latest-mac.yml' }),
    aheadOn: () => s.on,
  });
  return { s, calls, flow, u, open: () => opens.splice(0).forEach((f) => f()) };
}

test('off, a found update is only offered', async () => {
  const r = rig({ on: false });
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded, r.calls], ['ready', false, []]);
});

test('on, a found update is downloaded while it stays offered, and the press only swaps it in', async () => {
  const r = rig();
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded], ['ready', true]);
  assert.deepEqual(r.calls, ['download https://e.org/a/0.42.0.zip', 'stage /tmp/0.42.0.zip']);
  await r.u.check();
  r.flow.act('restart');
  await tick();
  assert.deepEqual(r.calls.slice(2), ['swap staged /tmp/0.42.0.zip']);
});

test('turned on after the offer, the offered update is downloaded at the next check', async () => {
  const r = rig({ on: false });
  await r.u.check();
  r.s.on = true;
  await r.u.check();
  await tick();
  assert.equal(r.flow.view.downloaded, true);
});

test('a busy app is not asked, but its update is downloaded', async () => {
  const r = rig({ idle: false });
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.phase, count(r.calls, 'stage')], ['idle', 1]);
  r.s.idle = true;
  await r.u.check();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded], ['ready', true]);
});

test('a press during the download joins it: one download, its progress shown', async () => {
  const r = rig({ held: true });
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded], ['ready', false]);
  r.flow.act('restart');
  assert.deepEqual([r.flow.view.phase, r.flow.view.step, r.flow.view.fraction], ['preparing', 'Downloading', 0.5]);
  r.open();
  await tick();
  assert.deepEqual([count(r.calls, 'download'), count(r.calls, 'stage'), count(r.calls, 'swap')], [1, 1, 1]);
});

test('a failed download in advance is silent, removes its file and is tried at the next check; a press downloads by itself', async () => {
  const r = rig();
  r.s.badSum = true;
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded, count(r.calls, 'discard')], ['ready', false, 1]);
  await r.u.check();
  await tick();
  assert.equal(count(r.calls, 'download'), 2);
  r.s.badSum = false;
  r.flow.act('restart');
  await tick();
  assert.deepEqual([count(r.calls, 'download'), count(r.calls, 'swap')], [3, 1]);
});

test('a newer release replaces the one downloaded', async () => {
  const r = rig();
  await r.u.check();
  await tick();
  r.s.v = '0.43.0';
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.version, r.flow.view.downloaded], ['0.43.0', true]);
  r.flow.act('restart');
  await tick();
  assert.equal(r.calls.at(-1), 'swap staged /tmp/0.43.0.zip');
});

test('what was downloaded from another channel is not installed, one still coming included', async () => {
  for (const held of [false, true]) {
    const r = rig({ held });
    await r.u.check();
    await tick();
    r.s.base = 'https://e.org/b';
    r.s.held = false;
    r.s.on = false;
    r.flow.act('restart');
    await tick();
    r.open();
    await tick();
    assert.ok(r.calls.includes('download https://e.org/b/0.42.0.zip'), `held ${held}`);
    assert.equal(count(r.calls, 'stage'), held ? 1 : 2, 'a late one is dropped, not unpacked over the other');
    assert.equal(count(r.calls, 'swap'), 1);
  }
});

test('a swap that fails spends what was downloaded: Try again downloads it anew', async () => {
  const r = rig();
  r.s.swapFails = true;
  await r.u.check();
  await tick();
  r.flow.act('restart');
  await tick();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded], ['failed', false]);
  r.flow.act('retry');
  await tick();
  assert.equal(count(r.calls, 'download'), 2);
});

test('outside /Applications nothing is downloaded in advance', async () => {
  const r = rig({ misplaced: true });
  await r.u.check();
  await tick();
  assert.deepEqual([r.flow.view.phase, r.calls], ['ready', []]);
});

test('a press never installs an older release than the offered one: turned off since, or still downloading the older', async () => {
  for (const held of [false, true]) {
    const r = rig({ held });
    await r.u.check();
    await tick();
    r.s.v = '0.43.0';
    r.s.held = false;
    if (!held) r.s.on = false;
    await r.u.check();
    assert.deepEqual([r.flow.view.version, r.flow.view.downloaded], ['0.43.0', false]);
    r.flow.act('restart');
    await tick();
    r.open();
    await tick();
    assert.deepEqual(
      r.calls.filter((c) => c.startsWith('swap')),
      ['swap staged /tmp/0.43.0.zip'],
    );
  }
});

test('a put-off update of another channel is not told as downloaded', async () => {
  const r = rig();
  await r.u.check();
  await tick();
  r.flow.act('later');
  r.s.base = 'https://e.org/b';
  await r.u.check();
  assert.deepEqual([r.flow.view.phase, r.flow.view.downloaded], ['later', false]);
});

test('a 404 in advance prepares the newer release, which the press installs', async () => {
  const r = rig();
  const ports = (r.u as unknown as { ports: PkgPorts }).ports;
  const download = ports.download;
  ports.download = async (url, p) => {
    if (!url.endsWith('0.42.0.zip')) return download(url, p);
    r.s.v = '0.43.0';
    throw new Error('HTTP 404');
  };
  await r.u.check();
  await tick();
  r.flow.act('restart');
  await tick();
  assert.deepEqual([count(r.calls, 'download'), r.calls.at(-1)], [1, 'swap staged /tmp/0.43.0.zip']);
});

test('turning it off lets a prepared update go: its zip is removed and the press downloads again', async () => {
  const r = rig();
  await r.u.check();
  await tick();
  r.s.on = false;
  r.u.aheadOff();
  await tick();
  assert.equal(r.flow.view.downloaded, false);
  assert.equal(count(r.calls, 'discard /tmp/0.42.0.zip'), 1);
});

test('turning it off mid-download removes what comes and stages nothing', async () => {
  const r = rig({ held: true });
  await r.u.check();
  await tick();
  r.s.on = false;
  r.u.aheadOff();
  r.open();
  await tick();
  assert.equal(count(r.calls, 'stage'), 0);
  assert.equal(count(r.calls, 'discard /tmp/0.42.0.zip'), 1);
  assert.equal(r.flow.view.downloaded, false);
});

/** The channel moves on from 0.42.0 to 0.43.0: its zip of 0.42.0 answers 404, once `gone` is called when `held`. */
function movedOn({ held = false } = {}) {
  const r = rig();
  const ports = (r.u as unknown as { ports: PkgPorts }).ports;
  const download = ports.download;
  let gone = () => undefined as void;
  ports.download = async (url, p) => {
    if (url !== 'https://e.org/a/0.42.0.zip') return download(url, p);
    if (held) await new Promise<void>((res) => (gone = res));
    r.s.v = '0.43.0';
    throw new Error('HTTP 404');
  };
  return { ...r, gone: () => gone() };
}

test('a version asked for by its number never takes a newer one the download in advance got instead, done or under way', async () => {
  for (const held of [false, true]) {
    const r = movedOn({ held });
    await r.u.check();
    await tick();
    const shown = new Set<string>();
    r.flow.onChange(() => r.flow.view.phase === 'preparing' && shown.add(r.flow.view.version));
    assert.equal(await r.u.installVersion('0.42.0'), 'installing');
    r.gone();
    await tick();
    assert.equal(r.calls.at(-1), 'swap staged /tmp/0.42.0.zip', `held ${held}`);
    assert.equal(count(r.calls, 'discard /tmp/0.43.0.zip'), 1, 'what it got is removed');
    assert.deepEqual([...shown], ['0.42.0']);
  }
});

test('a press that takes the newer release the download in advance got names that one', async () => {
  for (const held of [false, true]) {
    const r = movedOn({ held });
    await r.u.check();
    await tick();
    r.flow.act('restart');
    r.gone();
    await tick();
    assert.deepEqual([r.flow.view.phase, r.flow.view.version], ['preparing', '0.43.0'], `held ${held}`);
    assert.equal(await r.u.installVersion('0.43.0'), 'installing');
  }
});
