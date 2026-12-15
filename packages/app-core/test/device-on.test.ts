import { test } from 'node:test';
import assert from 'node:assert/strict';
import { blocksTurnOn } from '#src/device-on.ts';

test('only what stops every agent keeps a machine from turning on', () => {
  assert.equal(blocksTurnOn([]), false);
  assert.equal(blocksTurnOn([{ kind: 'login', all: false }, { kind: 'push' }]), false);
  assert.equal(blocksTurnOn([{ kind: 'login', all: true }, { kind: 'push' }]), true);
});
