import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Status } from '@handline/client';
import { activityOf } from '#src/activity.ts';

const status = { state: 'preparing', reason: 'work', text: 'Starting in a moment' } as Status;

test('a start with nothing in its way reads as starting', () => {
  assert.equal(activityOf({ state: 'queued', status }), 'waking');
});

test('a start that waits on a person reads as their turn, not starting', () => {
  assert.equal(activityOf({ state: 'queued', status, needs_you: { kind: 'credits' } }), 'you');
});
