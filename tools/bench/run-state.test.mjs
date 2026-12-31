import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { beginRun, ownerIsRunning, saveRun, serverEnv } from './run-state.mjs';
import { isMissing, Leak, Missing } from './results.mjs';

test('the manifest excludes another run and records its owner', (context) => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'bench-run-'));
  context.after(() => fs.rmSync(home, { recursive: true, force: true }));
  const file = path.join(home, 'run.json');
  const state = beginRun(file);
  assert.throws(() => beginRun(file), /a bench run exists/);
  assert.equal(ownerIsRunning(state), true);
  state.status = 'kept';
  state.devices.push({ name: 'Mini' });
  saveRun(file, state);
  assert.equal(ownerIsRunning(state), false);
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')).devices, [{ name: 'Mini' }]);
});

test('only a missing feature is reported as not built', () => {
  assert.equal(isMissing(new Missing('absent')), true);
  assert.equal(isMissing(new Leak('private data exposed')), false);
  assert.equal(isMissing(new Error('connection failed')), false);
});

test('two local servers never share a Worker registry', (context) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'bench-env-'));
  context.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const [first, second] = [serverEnv(dir), serverEnv(dir)];
  assert.notEqual(first.WRANGLER_REGISTRY_PATH, second.WRANGLER_REGISTRY_PATH);
  assert.equal(first.PATH, process.env.PATH);
});
