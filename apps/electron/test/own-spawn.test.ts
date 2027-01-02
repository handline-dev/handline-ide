import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { LatePair, spawnDetached } from '#src/own-spawn.ts';
import { pathTimedOut, type Owner } from '#src/owner.ts';
import { engineCmd } from '#src/engine-cmd.ts';

test('a cluster engine started after a slow shell leaves the retry marker', (t) => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'engine-path-'));
  const logFile = path.join(home, 'daemon.log');
  const log = fs.openSync(logFile, 'a');
  t.after(() => {
    fs.closeSync(log);
    fs.rmSync(home, { recursive: true, force: true });
  });
  const timedOut = true;
  const cmd = engineCmd({ env: () => '/usr/bin/true', root: home, home, ownHome: home, listen: undefined }, '/usr/bin', timedOut);
  spawnDetached(cmd, { log, logFile }, home);
  assert.equal(pathTimedOut(home), true);
});

test('a started daemon that exits says its own last line, not what the log held before it', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'own-spawn-'));
  const logFile = path.join(dir, 'daemon.log');
  fs.writeFileSync(logFile, '2026/01/01 00:00:00 handlined: an older run\n');
  const log = fs.openSync(logFile, 'a');
  const script = 'echo "2026/01/02 00:00:00 handlined: schema: newer than this code knows"; exit 3';
  const exited = spawnDetached({ file: '/bin/sh', args: ['-c', script] }, { log, logFile }, dir);
  for (let i = 0; i < 200 && exited() === null; i++) await new Promise((r) => setTimeout(r, 25));
  assert.equal(exited(), 'schema: newer than this code knows');
  const silent = spawnDetached({ file: '/bin/sh', args: ['-c', 'exit 4'] }, { log, logFile }, dir);
  for (let i = 0; i < 200 && silent() === null; i++) await new Promise((r) => setTimeout(r, 25));
  assert.equal(silent(), 'Handline service exited (code 4)');
  fs.closeSync(log);
  fs.rmSync(dir, { recursive: true, force: true });
});

test('a daemon that comes up late is paired once; a pairing that failed is tried at the next start', async () => {
  const fns: (() => void)[] = [];
  const owner = { state: 'failed', onChange: (f: () => void) => fns.push(f) };
  const results = [false, true];
  let calls = 0;
  const late = new LatePair(
    owner as unknown as Owner,
    () => true,
    async () => results[calls++],
  );
  let told = 0;
  late.on(() => told++);
  const up = async () => {
    owner.state = 'running';
    for (const f of fns) f();
    await new Promise((r) => setImmediate(r));
  };
  await up();
  assert.deepEqual([calls, told, late.paired, late.pairing], [1, 0, false, false]);
  await up();
  await up();
  assert.deepEqual([calls, told, late.paired], [2, 1, true]);
});
