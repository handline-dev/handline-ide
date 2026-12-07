import { test } from 'node:test';
import assert from 'node:assert/strict';
import { blocksTurnOn } from '#src/device-on.ts';

test('only non-push blockers keep a machine from turning on', () => {
  assert.equal(blocksTurnOn([]), false);
  assert.equal(blocksTurnOn([{ kind: 'push' }]), false);
  assert.equal(blocksTurnOn([{ kind: 'push' }, { kind: 'login' }]), true);
});
