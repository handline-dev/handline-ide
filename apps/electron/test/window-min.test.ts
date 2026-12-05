import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Sender } from '#src/bridge.ts';
import { setMinSize } from '#src/window-min.ts';

const origin = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${origin}/`, parent: null } };

test('takes whole px from the app window only', () => {
  const set: [number, number][] = [];
  const apply = (w: number, h: number) => void set.push([w, h]);
  assert.deepEqual(setMinSize({ e: top, origin, arg: { width: 980, height: 400 }, apply }), { ok: true });
  for (const arg of [{ width: 1.5, height: 1 }, { width: -1, height: 1 }, { width: 1 }, { width: 20000, height: 1 }, null])
    assert.equal(setMinSize({ e: top, origin, arg, apply }).ok, false);
  assert.equal(setMinSize({ e: { senderFrame: null }, origin, arg: { width: 1, height: 1 }, apply }).ok, false);
  assert.deepEqual(set, [[980, 400]]);
});
