import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { isNewer, misplaced, moveAtStart, notesBetween, parseLatest, releasePage, SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
import { leftovers, STAGING, swapBundle } from '#src/swap.ts';
import { UpdateFlow } from '#src/update-flow.ts';

const YML = `version: 0.1.42
files:
  - url: Handline-0.1.42-universal-mac.zip
    sha512: AAA==
    size: 1
path: Handline-0.1.42-universal-mac.zip
sha512: 'ZZZ=='
releaseDate: '2026-10-31T13:44:34.790Z'
`;

test('latest-mac.yml: the version, the zip and its checksum from the top level', () => {
  assert.deepEqual(parseLatest(YML), { version: '0.1.42', path: 'Handline-0.1.42-universal-mac.zip', sha512: 'ZZZ==' });
  assert.equal(parseLatest('version: 1.0.0\n'), null);
});

test('a later version is newer; a dev build is older than any release', () => {
  assert.ok(isNewer('0.1.43', '0.1.42'));
  assert.ok(isNewer('0.1.100', '0.1.99'));
  assert.ok(!isNewer('0.1.42', '0.1.42'));
  assert.ok(!isNewer('0.1.41', '0.1.42'));
  assert.ok(isNewer('0.1.42', '0.0.0-dev'));
  assert.ok(isNewer('0.0.0', '0.0.0-dev'));
});

type Rig = { current?: string; idle?: boolean; sum?: string; arch?: 'arm64' | 'x64'; misplaced?: boolean; moves?: boolean };
function rigPorts(o: Rig = {}, calls: string[] = []): PkgPorts {
  return {
    current: () => o.current ?? '0.1.41',
    arch: () => o.arch ?? 'arm64',
    text: async (url) => {
      calls.push(`text ${url}`);
      return YML;
    },
    download: async (url, progress) => {
      calls.push(`download ${url}`);
      progress(0.5);
      return '/tmp/x.zip';
    },
    discard: (zip) => void calls.push(`discard ${zip}`),
    sha512: async () => o.sum ?? 'ZZZ==',
    stage: async () => {
      calls.push('stage');
      return '/stage/Handline.app';
    },
    idle: async () => o.idle ?? true,
    swapAndRestart: async (s) => void calls.push(`swap ${s}`),
    misplaced: () => o.misplaced ?? false,
    move: () => {
      calls.push('move');
      return o.moves ?? true;
    },
  };
}

function rig(o: Rig = {}, { auto = false } = {}) {
  const calls: string[] = [];
  const flow = new UpdateFlow();
  const ports = rigPorts(o, calls);
  return {
    flow,
    calls,
    u: new SelfUpdater({
      ports,
      flow,
      where: () => ({ channel: 'https://example.org/dl/', switched: false }),
      find: async (base) => ({ base, file: 'latest-mac.yml' }),
      auto,
    }),
  };
}

const tick = () => new Promise((res) => setTimeout(res, 5));

test('an app outside /Applications, translocated or not, is misplaced; one inside is not', () => {
  assert.ok(misplaced({ inApplications: false, appPath: '/Users/me/Downloads/Handline.app/Contents/Resources/app.asar' }));
  assert.ok(
    misplaced({ inApplications: false, appPath: '/private/var/folders/x/AppTranslocation/ABC/d/Handline.app/Contents/Resources/app.asar' }),
  );
  assert.ok(
    misplaced({ inApplications: true, appPath: '/private/var/folders/x/AppTranslocation/ABC/d/Handline.app/Contents/Resources/app.asar' }),
  );
  assert.ok(!misplaced({ inApplications: true, appPath: '/Applications/Handline.app/Contents/Resources/app.asar' }));
});

test('outside /Applications the update is offered without a download, and its press moves the app', async () => {
  const r = rig({ misplaced: true });
  await r.u.check();
  assert.equal(r.flow.view.phase, 'ready');
  assert.ok(!r.calls.some((c) => c.startsWith('download')));
  r.flow.act('restart');
  assert.deepEqual(r.calls.slice(-1), ['move']);
});

test('a move that fails says to move the app, and its button tries the move again', async () => {
  const r = rig({ misplaced: true, moves: false });
  await r.u.check();
  r.flow.act('restart');
  assert.equal(r.flow.view.phase, 'failed');
  assert.equal(r.flow.view.fix, 'move');
  assert.equal(r.flow.view.reason, 'Move Handline to Applications first');
  r.flow.act('retry');
  assert.equal(r.calls.filter((c) => c === 'move').length, 2);
});

test('right after a move the update goes in at once, with no second press', async () => {
  const r = rig({}, { auto: true });
  await r.u.check();
  await tick();
  assert.deepEqual(r.calls.slice(-1), ['swap /stage/Handline.app']);
});

test('the check reads only the yml and the notes; the button downloads, checks, unpacks, swaps and restarts', async () => {
  const r = rig();
  const phases: string[] = [];
  r.flow.onChange(() => phases.push(`${r.flow.view.phase}:${r.flow.view.step}`));
  await r.u.check();
  assert.deepEqual(r.calls, ['text https://example.org/dl/latest-mac.yml', 'text https://example.org/dl/release-notes.json']);
  assert.equal(r.flow.view.phase, 'ready');
  assert.equal(r.flow.view.version, '0.1.42');
  await r.u.check(); // offered already: nothing is downloaded
  assert.ok(!r.calls.some((c) => c.startsWith('download')));
  r.flow.act('restart');
  await tick();
  assert.deepEqual(r.calls.slice(-3), [
    'download https://example.org/dl/Handline-0.1.42-universal-mac.zip',
    'stage',
    'swap /stage/Handline.app',
  ]);
  assert.ok(phases.includes('preparing:Downloading') && phases.includes('preparing:Checking'));
});

test('the notes of every build after the running one up to the offered one are told, newest first', async () => {
  const notes = JSON.stringify({
    builds: [
      { version: '0.1.43', notes: ['too new'] },
      { version: '0.1.42', notes: ['Chat scrolls to the end'] },
      { version: '0.1.41', notes: ['Fixes a crash'] },
      { version: '0.1.40', notes: ['already running'] },
    ],
  });
  const calls: string[] = [];
  const ports = { ...rigPorts({ current: '0.1.40' }, calls), text: async (url: string) => (url.endsWith('.json') ? notes : YML) };
  const flow = new UpdateFlow();
  await new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'https://e.org', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  }).check();
  assert.deepEqual(flow.view.notes, ['Chat scrolls to the end', 'Fixes a crash']);
  flow.act('restart');
  flow.preparing('Downloading', 0.5);
  assert.deepEqual(flow.view.notes, ['Chat scrolls to the end', 'Fixes a crash'], 'the notes stay while it installs');
});

test('notes a release does not have, or cannot be read, still offer the update with none', async () => {
  for (const notes of ['', 'not json', '{"builds":3}']) {
    const ports = { ...rigPorts(), text: async (url: string) => (url.endsWith('.json') ? notes : YML) };
    const flow = new UpdateFlow();
    await new SelfUpdater({
      ports,
      flow,
      where: () => ({ channel: 'https://e.org', switched: false }),
      find: async (base) => ({ base, file: 'latest-mac.yml' }),
    }).check();
    assert.deepEqual([flow.view.phase, flow.view.notes], ['ready', []]);
  }
  const gone = { ...rigPorts(), text: async (url: string) => (url.endsWith('.json') ? Promise.reject(new Error('404')) : YML) };
  const flow = new UpdateFlow();
  await new SelfUpdater({
    ports: gone,
    flow,
    where: () => ({ channel: 'https://e.org', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  }).check();
  assert.equal(flow.view.phase, 'ready');
});

test('notes on a switched channel are the offered build’s own', () => {
  const json = JSON.stringify({
    builds: [
      { version: '0.1.30', notes: ['own'] },
      { version: '0.1.29', notes: ['older'] },
    ],
  });
  assert.deepEqual(notesBetween(json, { current: '0.1.50', next: '0.1.30', switched: true }), ['own']);
  assert.deepEqual(notesBetween(json, { current: '0.1.50', next: '0.1.30', switched: false }), []);
});

test('the button pressed twice installs once; after a failure Try again installs again, and the timer only offers again', async () => {
  const swaps: string[] = [];
  let release: () => void = () => undefined;
  let fail = true;
  const timers: (() => void)[] = [];
  const flow = new UpdateFlow(Date.now, (fn) => {
    timers.push(fn);
    return () => undefined;
  });
  const downloads: string[] = [];
  const ports = {
    ...rigPorts(),
    download: async (url: string) => {
      downloads.push(url);
      return '/tmp/x.zip';
    },
    swapAndRestart: (s: string) => {
      swaps.push(s);
      return new Promise<void>((res, rej) => (release = fail ? () => rej(new Error('no')) : res));
    },
  };
  const u = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'https://example.org/dl', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  });
  await u.check();
  flow.act('restart');
  flow.act('restart');
  await tick();
  assert.equal(swaps.length, 1);
  release();
  await tick();
  assert.equal(flow.view.phase, 'failed');
  timers.at(-1)?.();
  await tick();
  assert.deepEqual([flow.view.phase, downloads.length], ['ready', 1], 'the timer offers again without downloading');
  flow.act('restart');
  await tick();
  release();
  await tick();
  assert.equal(flow.view.phase, 'failed');
  fail = false;
  flow.act('retry');
  await tick();
  release();
  await tick();
  assert.deepEqual([swaps.length, downloads.length], [3, 3]);
});

test('a press while a check reads the release is not covered by that check’s offer', async () => {
  let gate: Promise<void> | null = null;
  let open: () => void = () => undefined;
  const swaps: string[] = [];
  let version = '0.1.42';
  const ports: PkgPorts = {
    ...rigPorts(),
    text: async () => `version: ${version}\npath: Handline-${version}-mac.zip\nsha512: ZZZ==\n`,
    idle: async () => {
      await gate;
      return true;
    },
    swapAndRestart: () => {
      swaps.push('swap');
      return new Promise<void>(() => undefined);
    },
  };
  const flow = new UpdateFlow();
  const u = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'https://e.org', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  });
  await u.check();
  version = '0.1.43';
  gate = new Promise((res) => (open = res));
  const second = u.check(); // a newer release: waits on idle()
  await tick();
  flow.act('restart');
  await tick();
  open();
  await second;
  assert.equal(flow.view.phase, 'preparing');
  assert.deepEqual(swaps, ['swap']);
});

test('the same version, a busy app or a failed fetch offers nothing, and nothing is downloaded', async () => {
  const same = rig({ current: '0.1.42' });
  await same.u.check();
  assert.equal(same.flow.view.phase, 'idle');
  const busy = rig({ idle: false });
  await busy.u.check();
  assert.equal(busy.flow.view.phase, 'idle');
  assert.ok(!busy.calls.some((c) => c.startsWith('download')));
});

test('a look a person asks for installs at once, busy app or skipped version; none at the same version; failed on a failed fetch', async () => {
  const busy = rig({ idle: false });
  busy.flow.ready({ restart: () => undefined, version: '0.1.42' });
  busy.flow.act('skip');
  assert.equal(await busy.u.lookNow(), 'installing');
  assert.equal(await busy.u.lookNow(), 'installing');
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(busy.calls.filter((c) => c.startsWith('swap')).length, 1);
  assert.equal(await rig({ current: '0.1.42' }).u.lookNow(), 'none');
  const down = new SelfUpdater({
    ports: rigPorts(),
    flow: new UpdateFlow(),
    where: () => ({ channel: 'https://example.org/dl/', switched: false }),
    find: async () => {
      throw new Error('offline');
    },
  });
  assert.equal(await down.lookNow(), 'failed');
  const torn = new SelfUpdater({
    ports: { ...rigPorts(), text: async () => 'version: 0.1.42\n' },
    flow: new UpdateFlow(),
    where: () => ({ channel: 'https://example.org/dl/', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  });
  assert.equal(await torn.lookNow(), 'failed');
});

test('a download that does not match its checksum fails the update and says so; nothing is unpacked', async () => {
  const r = rig({ sum: 'WRONG' });
  await r.u.check();
  r.flow.act('restart');
  await tick();
  assert.equal(r.flow.view.phase, 'failed');
  assert.match(r.flow.log, /checksum/);
  assert.ok(!r.calls.includes('stage'));
  r.flow.act('retry');
  await tick();
  assert.equal(r.calls.filter((c) => c.startsWith('download')).length, 2);
});

test('the swap moves the old app aside and the new one into its place, and puts the old one back if that fails', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'swap-'));
  const installed = path.join(dir, 'Handline.app');
  const staged = path.join(dir, STAGING, 'Handline.app');
  fs.mkdirSync(installed);
  fs.writeFileSync(path.join(installed, 'v'), 'old');
  fs.mkdirSync(staged, { recursive: true });
  fs.writeFileSync(path.join(staged, 'v'), 'new');
  const aside = swapBundle(installed, staged);
  assert.equal(fs.readFileSync(path.join(installed, 'v'), 'utf8'), 'new');
  assert.equal(fs.readFileSync(path.join(aside, 'v'), 'utf8'), 'old');
  assert.deepEqual(leftovers(dir, fs.readdirSync(dir)).sort(), [aside, path.join(dir, STAGING)].sort());
  // A staged app that is not there: the old one stays.
  fs.rmSync(aside, { recursive: true });
  assert.throws(() => swapBundle(installed, path.join(dir, 'missing.app')));
  assert.equal(fs.readFileSync(path.join(installed, 'v'), 'utf8'), 'new');
  fs.rmSync(dir, { recursive: true, force: true });
});

test(
  'a release served over http is downloaded, checked and unpacked to a Handline.app, for real',
  { skip: process.platform !== 'darwin' },
  async () => {
    const { execFileSync } = await import('node:child_process');
    const http = await import('node:http');
    const { downloadTo, sha512Of, unpackApp } = await import('#src/pkg-files.ts');
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pkgfiles-'));
    const app = path.join(dir, 'src', 'Handline.app', 'Contents', 'MacOS');
    fs.mkdirSync(app, { recursive: true });
    fs.writeFileSync(path.join(app, 'Electron'), 'x');
    const zip = path.join(dir, 'Handline-0.1.1-universal-mac.zip');
    execFileSync('ditto', ['-ck', '--keepParent', path.join(dir, 'src', 'Handline.app'), zip]);
    const server = http.createServer((req, res) => {
      if (req.url === '/stall') {
        res.writeHead(200, { 'content-length': 100 });
        res.write('x');
        return;
      }
      if (req.url !== '/z.zip') return void res.writeHead(404).end();
      res.writeHead(200, { 'content-length': fs.statSync(zip).size });
      fs.createReadStream(zip).pipe(res);
    });
    await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
    const base = `http://127.0.0.1:${(server.address() as { port: number }).port}`;
    try {
      const seen: number[] = [];
      const got = await downloadTo(dir, `${base}/z.zip`, { progress: (f) => seen.push(f) });
      assert.equal(await sha512Of(got), await sha512Of(zip));
      assert.equal(seen.at(-1), 1);
      const staged = await unpackApp(got, path.join(dir, '.Handline-update'), 'Handline.app');
      assert.ok(fs.existsSync(path.join(staged, 'Contents', 'MacOS', 'Electron')));
      assert.ok(!fs.existsSync(got), 'the download is removed once unpacked');
      await assert.rejects(downloadTo(dir, `${base}/missing`, { progress: () => undefined }), /404/);
      await assert.rejects(downloadTo(dir, `${base}/stall`, { progress: () => undefined, stallMs: 200 }), /ETIMEDOUT/);
      assert.deepEqual(
        fs.readdirSync(dir).filter((f) => f.startsWith('handline-update-')),
        [],
        'a stalled download leaves no file',
      );
    } finally {
      server.closeAllConnections();
      server.close();
      fs.rmSync(dir, { recursive: true, force: true });
    }
  },
);

test('on a channel the person switched to, any other version is offered, even a lower one; on the build’s own channel only a newer one', async () => {
  for (const [switched, current, offered] of [
    [true, '0.1.50', true],
    [true, '0.1.42', false],
    [false, '0.1.50', false],
  ] as const) {
    const flow = new UpdateFlow();
    await new SelfUpdater({
      ports: rigPorts({ current }),
      flow,
      where: () => ({ channel: 'https://example.org/dl', switched }),
      find: async (base) => ({ base, file: 'latest-mac.yml' }),
    }).check();
    assert.equal(flow.view.phase === 'ready', offered, `${switched} ${current}`);
  }
});

const yml = (v: string) => `version: ${v}\npath: Handline-${v}-mac.zip\nsha512: S${v}\n`;

/** A release that can move on: `gone` holds the zips deleted from it. */
function moving(first: string) {
  const s = { v: first, gone: new Set<string>(), calls: [] as string[] };
  const ports: PkgPorts = {
    ...rigPorts(),
    text: async () => yml(s.v),
    download: async (url) => {
      s.calls.push(url);
      if ([...s.gone].some((z) => url.endsWith(z))) throw new Error(`HTTP 404 for ${url}`);
      return url.slice(url.lastIndexOf('/') + 1);
    },
    sha512: async (zip) => `S${/Handline-(?<v>.+)-mac\.zip/.exec(zip)?.groups?.v}`,
  };
  return { s, ports };
}

test('a zip gone at Try again: the retry reads the release again and installs the newer version', async () => {
  const { s, ports } = moving('0.1.42');
  const swaps: string[] = [];
  ports.swapAndRestart = async (st) => void swaps.push(st);
  ports.sha512 = async () => 'bad';
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  const u = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'https://e.org', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  });
  await u.check();
  flow.act('restart');
  await tick();
  assert.equal(flow.view.phase, 'failed');
  ports.sha512 = async (zip) => `S${/Handline-(?<v>.+)-mac\.zip/.exec(zip)?.groups?.v}`;
  s.v = '0.1.43';
  s.gone.add('Handline-0.1.42-mac.zip');
  flow.act('retry');
  await tick();
  assert.deepEqual(s.calls.at(-1), 'https://e.org/Handline-0.1.43-mac.zip');
  assert.equal(swaps.length, 1);
});

test('a 404 mid-download reads the release once more and goes on with what it names', async () => {
  const { s, ports } = moving('0.1.42');
  s.gone.add('Handline-0.1.42-mac.zip');
  let reads = 0;
  ports.text = async (url) => (url.endsWith('.json') ? '' : reads++ === 0 ? yml('0.1.42') : yml('0.1.43'));
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  await new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'https://e.org', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  }).check();
  flow.act('restart');
  await tick();
  assert.deepEqual(s.calls, ['https://e.org/Handline-0.1.42-mac.zip', 'https://e.org/Handline-0.1.43-mac.zip']);
  assert.equal(flow.view.version, '0.1.43');
});

test('an offer is replaced by a newer release found by the next check', async () => {
  const { s, ports } = moving('0.1.42');
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  const u = new SelfUpdater({
    ports,
    flow,
    where: () => ({ channel: 'https://e.org', switched: false }),
    find: async (base) => ({ base, file: 'latest-mac.yml' }),
  });
  await u.check();
  assert.equal(flow.readyVersion, '0.1.42');
  s.v = '0.1.43';
  await u.check();
  assert.equal(flow.readyVersion, '0.1.43');
  assert.equal(s.calls.length, 0);
});

test('the go-in-at-once after a move lasts only the first check', async () => {
  const r = rig({ current: '0.1.42' }, { auto: true }); // nothing newer at the first check
  await r.u.check();
  (r.u as unknown as { ports: PkgPorts }).ports.current = () => '0.1.41';
  await r.u.check();
  assert.equal(r.flow.view.phase, 'ready');
  assert.ok(!r.calls.some((c) => c.startsWith('swap')));
});

test('a built app outside Applications moves at start; one in Applications or unpackaged does not', () => {
  assert.equal(
    moveAtStart({ packaged: true, inApplications: false, appPath: '/Users/x/Downloads/Handline.app/Contents/Resources/app.asar' }),
    true,
  );
  assert.equal(
    moveAtStart({
      packaged: true,
      inApplications: true,
      appPath: '/private/var/folders/x/AppTranslocation/y/d/Handline.app/Contents/Resources/app.asar',
    }),
    true,
  );
  assert.equal(
    moveAtStart({ packaged: true, inApplications: true, appPath: '/Applications/Handline.app/Contents/Resources/app.asar' }),
    false,
  );
  assert.equal(moveAtStart({ packaged: false, inApplications: false, appPath: '/Users/x/src/apps/electron' }), false);
});

test('a GitHub release download address gives its release page; any other source gives none', () => {
  assert.equal(releasePage('https://github.com/o/r/releases/download/mac-nightly'), 'https://github.com/o/r/releases/tag/mac-nightly');
  assert.equal(releasePage('https://example.org/dl'), '');
  assert.equal(releasePage('https://github.com/o/r/releases/download/mac-nightly/latest-mac.yml'), '');
});
