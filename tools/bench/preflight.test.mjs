import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { test } from 'node:test';
import { preflight } from './run-state.mjs';

test('the bench CLI loads and lists scenarios', () => {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
  const result = spawnSync(process.execPath, [path.join(root, 'tools/bench.mjs'), 'list'], { encoding: 'utf8' });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /invite-join/);
});

test('a scenario leaves another instance or recording alone', (context) => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'bench-preflight-'));
  context.after(() => fs.rmSync(home, { recursive: true, force: true }));
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
  const instances = path.join(home, 'app-instances');
  const name = path.basename(root);
  for (const relative of [`${name}--Other.json`, `${name}.record.json`, `phones/${name}--Other.json`]) {
    const file = path.join(instances, relative);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, 'other instance');
    assert.throws(() => preflight(instances, name), /another named instance or recording exists/);
    assert.equal(fs.readFileSync(file, 'utf8'), 'other instance');
    assert.equal(fs.existsSync(path.join(home, 'video.mp4')), false);
    fs.unlinkSync(file);
  }
});
