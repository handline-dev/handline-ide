import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test, { after } from 'node:test';
import { keepLook, lookOf, takeLook } from '#src/relaunch-look.ts';

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-rl-'));
after(() => fs.rmSync(dir, { recursive: true, force: true }));
const file = path.join(dir, 'relaunch-window.json');

test('only a focused window comes back in front; a closed, minimized or hidden one, or a full-screen one behind, stays out of sight', () => {
  const shown = { appHidden: false };
  const w = { minimized: false, focused: false, fullScreen: false };
  assert.equal(lookOf({ ...shown, window: { ...w, focused: true } }), 'front');
  assert.equal(lookOf({ ...shown, window: { ...w, focused: true, fullScreen: true } }), 'front');
  assert.equal(lookOf({ ...shown, window: w }), 'behind');
  assert.equal(lookOf({ ...shown, window: { ...w, fullScreen: true } }), 'hidden');
  assert.equal(lookOf({ ...shown, window: null }), 'hidden');
  assert.equal(lookOf({ ...shown, window: { ...w, minimized: true } }), 'hidden');
  assert.equal(lookOf({ appHidden: true, window: { ...w, focused: true } }), 'hidden');
});

test('the kept look is taken once, and only while the relaunch is fresh', () => {
  keepLook(file, { look: 'behind', dock: true }, 1_000);
  assert.deepEqual(takeLook(file, 2_000), { look: 'behind', dock: true });
  assert.equal(takeLook(file, 2_000), null);
  keepLook(file, { look: 'hidden', dock: false }, 1_000);
  assert.equal(takeLook(file, 1_000 + 11 * 60_000), null);
  assert.equal(fs.existsSync(file), false);
  keepLook(file, { look: 'front', dock: true }, 5_000);
  assert.equal(takeLook(file, 4_000), null);
});

test('an unreadable kept look is no look', () => {
  fs.writeFileSync(file, '{"look":"sideways","dock":true,"at":1}');
  assert.equal(takeLook(file, 2), null);
  fs.writeFileSync(file, 'not json');
  assert.equal(takeLook(file, 2), null);
  assert.equal(fs.existsSync(file), false);
});
