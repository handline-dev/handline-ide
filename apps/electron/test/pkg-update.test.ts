import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { isNewer, misplaced, moveAtStart, parseLatest, SelfUpdater, type PkgPorts } from '#src/pkg-update.ts';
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
    text: async (url) => (calls.push(`text ${url}`), YML),
    download: async (url, progress) => (calls.push(`download ${url}`), progress(0.5), '/tmp/x.zip'),
    sha512: async () => o.sum ?? 'ZZZ==',
    stage: async () => (calls.push('stage'), '/stage/Handline.app'),
    idle: async () => o.idle ?? true,
    swapAndRestart: async (s) => void calls.push(`swap ${s}`),
    misplaced: () => o.misplaced ?? false,
    move: () => (calls.push('move'), o.moves ?? true),
  };
}

function rig(o: Rig = {}, auto = false) {
  const calls: string[] = [];
  const flow = new UpdateFlow();
  const ports = rigPorts(o, calls);
  return { flow, calls, u: new SelfUpdater(ports, flow, () => ({ base: 'https://example.org/dl/', switched: false }), auto) };
}

test('an app outside /Applications, translocated or not, is misplaced; one inside is not', () => {
  assert.ok(misplaced(false, '/Users/me/Downloads/Handline.app/Contents/Resources/app.asar'));
  assert.ok(misplaced(false, '/private/var/folders/x/AppTranslocation/ABC/d/Handline.app/Contents/Resources/app.asar'));
  assert.ok(misplaced(true, '/private/var/folders/x/AppTranslocation/ABC/d/Handline.app/Contents/Resources/app.asar'));
  assert.ok(!misplaced(true, '/Applications/Handline.app/Contents/Resources/app.asar'));
});

test('outside /Applications the update is offered without staging, and its press moves the app', async () => {
  const r = rig({ misplaced: true });
  await r.u.check();
  assert.equal(r.flow.view.phase, 'ready');
  assert.ok(!r.calls.includes('stage'));
  r.flow.act('restart');
  assert.deepEqual(r.calls.slice(-1), ['move']);
});

test('a move that fails says to move the app, and its button tries the move again', async () => {
  const r = rig({ misplaced: true, moves: false });
  await r.u.check();
  r.flow.act('restart');
  assert.equal(r.flow.view.phase, 'failed');
  assert.equal(r.flow.view.fix, 'move');
  assert.equal(r.flow.view.reason, 'Move Handline to Applications, then update.');
  r.flow.act('retry');
  assert.equal(r.calls.filter((c) => c === 'move').length, 2);
});

test('right after a move the update goes in at once, with no second press', async () => {
  const r = rig({}, true);
  await r.u.check();
  assert.deepEqual(r.calls.slice(-1), ['swap /stage/Handline.app']);
});

test('a newer build is downloaded, checked and unpacked, then offered once; Restart now swaps it in', async () => {
  const r = rig();
  const phases: string[] = [];
  r.flow.onChange(() => phases.push(`${r.flow.view.phase}:${r.flow.view.step}`));
  await r.u.check();
  assert.deepEqual(r.calls, [
    'text https://example.org/dl/latest-mac.yml',
    'download https://example.org/dl/Handline-0.1.42-universal-mac.zip',
    'stage',
  ]);
  assert.equal(r.flow.view.phase, 'ready');
  assert.ok(phases.includes('preparing:Downloading') && phases.includes('preparing:Checking'));
  await r.u.check(); // told already: nothing more is fetched
  assert.equal(r.calls.length, 3);
  r.flow.act('restart');
  await new Promise((res) => setImmediate(res));
  assert.equal(r.calls.at(-1), 'swap /stage/Handline.app');
});

test('Restart now pressed twice swaps once; after a failure it can be pressed again', async () => {
  const swaps: string[] = [];
  let release: () => void = () => undefined;
  let fail = true;
  const r = rig();
  const flow = r.flow;
  const ports = {
    ...rigPorts(),
    swapAndRestart: (s: string) => (swaps.push(s), new Promise<void>((res, rej) => (release = fail ? () => rej(new Error('no')) : res))),
  };
  const u = new SelfUpdater(ports, flow, () => ({ base: 'https://example.org/dl', switched: false }));
  await u.check();
  flow.act('restart');
  flow.act('restart');
  assert.equal(swaps.length, 1);
  release();
  await new Promise((res) => setImmediate(res));
  assert.equal(flow.view.phase, 'failed');
  fail = false;
  flow.act('retry');
  await new Promise((res) => setImmediate(res));
  assert.equal(swaps.length, 2);
});

test('the same version, a busy app or a failed fetch offers nothing', async () => {
  const same = rig({ current: '0.1.42' });
  await same.u.check();
  assert.equal(same.flow.view.phase, 'idle');
  const busy = rig({ idle: false });
  await busy.u.check();
  assert.equal(busy.flow.view.phase, 'idle');
  assert.ok(!busy.calls.some((c) => c.startsWith('download')));
});

test('a download that does not match its checksum fails the update and says so; Try again prepares it again', async () => {
  const r = rig({ sum: 'WRONG' });
  await r.u.check();
  assert.equal(r.flow.view.phase, 'failed');
  assert.match(r.flow.log, /checksum/);
  assert.ok(!r.calls.includes('stage'));
  r.flow.act('retry');
  await new Promise((res) => setImmediate(res));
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
      if (req.url !== '/z.zip') return void res.writeHead(404).end();
      res.writeHead(200, { 'content-length': fs.statSync(zip).size });
      fs.createReadStream(zip).pipe(res);
    });
    await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
    const base = `http://127.0.0.1:${(server.address() as { port: number }).port}`;
    try {
      const seen: number[] = [];
      const got = await downloadTo(dir, `${base}/z.zip`, (f) => seen.push(f));
      assert.equal(await sha512Of(got), await sha512Of(zip));
      assert.equal(seen.at(-1), 1);
      const staged = await unpackApp(got, path.join(dir, '.Handline-update'), 'Handline.app');
      assert.ok(fs.existsSync(path.join(staged, 'Contents', 'MacOS', 'Electron')));
      assert.ok(!fs.existsSync(got), 'the download is removed once unpacked');
      await assert.rejects(
        downloadTo(dir, `${base}/missing`, () => undefined),
        /404/,
      );
    } finally {
      server.close();
      fs.rmSync(dir, { recursive: true, force: true });
    }
  },
);

test('an Intel build reads its own file, an Apple silicon one the file every build had', async () => {
  for (const [arch, file] of [
    ['x64', 'latest-x64-mac.yml'],
    ['arm64', 'latest-mac.yml'],
  ] as const) {
    const r = rig({ arch });
    await r.u.check();
    assert.equal(r.calls[0], `text https://example.org/dl/${file}`);
  }
});

test('on a channel the person switched to, any other version is offered, even a lower one; on the build’s own channel only a newer one', async () => {
  for (const [switched, current, offered] of [
    [true, '0.1.50', true],
    [true, '0.1.42', false],
    [false, '0.1.50', false],
  ] as const) {
    const flow = new UpdateFlow();
    await new SelfUpdater(rigPorts({ current }), flow, () => ({ base: 'https://example.org/dl', switched })).check();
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
    sha512: async (zip) => `S${/Handline-(.+)-mac\.zip/.exec(zip)?.[1]}`,
  };
  return { s, ports };
}

test('a zip gone at Try again: the retry reads the release again and takes the newer version', async () => {
  const { s, ports } = moving('0.1.42');
  ports.sha512 = async () => 'bad';
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  const u = new SelfUpdater(ports, flow, () => ({ base: 'https://e.org', switched: false }));
  await u.check();
  assert.equal(flow.view.phase, 'failed');
  ports.sha512 = async (zip) => `S${/Handline-(.+)-mac\.zip/.exec(zip)?.[1]}`;
  s.v = '0.1.43';
  s.gone.add('Handline-0.1.42-mac.zip');
  flow.act('retry');
  await new Promise((res) => setTimeout(res, 5));
  assert.equal(flow.view.phase, 'ready');
  assert.equal(flow.readyVersion, '0.1.43');
});

test('a 404 mid-download reads the release once more and goes on with what it names', async () => {
  const { s, ports } = moving('0.1.42');
  s.gone.add('Handline-0.1.42-mac.zip');
  let reads = 0;
  ports.text = async () => (reads++ === 0 ? yml('0.1.42') : yml('0.1.43'));
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  await new SelfUpdater(ports, flow, () => ({ base: 'https://e.org', switched: false })).check();
  assert.equal(flow.readyVersion, '0.1.43');
  assert.equal(s.calls.length, 2);
});

test('a failed update keeps checking: a newer release found by the next check is prepared', async () => {
  const { s, ports } = moving('0.1.42');
  s.gone.add('Handline-0.1.42-mac.zip');
  const flow = new UpdateFlow(Date.now, () => () => undefined);
  const u = new SelfUpdater(ports, flow, () => ({ base: 'https://e.org', switched: false }));
  await u.check();
  assert.equal(flow.view.phase, 'failed');
  assert.match(flow.log, /404/);
  s.v = '0.1.43';
  await u.check();
  assert.equal(flow.view.phase, 'ready');
  assert.equal(flow.readyVersion, '0.1.43');
});

test('the go-in-at-once after a move lasts only the first check', async () => {
  const r = rig({ current: '0.1.42' }, true); // nothing newer at the first check
  await r.u.check();
  (r.u as unknown as { ports: PkgPorts }).ports.current = () => '0.1.41';
  await r.u.check();
  assert.equal(r.flow.view.phase, 'ready');
  assert.ok(!r.calls.some((c) => c.startsWith('swap')));
});

test('a built app outside Applications moves at start; one in Applications or unpackaged does not', () => {
  assert.equal(moveAtStart(true, false, '/Users/x/Downloads/Handline.app/Contents/Resources/app.asar'), true);
  assert.equal(moveAtStart(true, true, '/private/var/folders/x/AppTranslocation/y/d/Handline.app/Contents/Resources/app.asar'), true);
  assert.equal(moveAtStart(true, true, '/Applications/Handline.app/Contents/Resources/app.asar'), false);
  assert.equal(moveAtStart(false, false, '/Users/x/src/apps/electron'), false);
});
