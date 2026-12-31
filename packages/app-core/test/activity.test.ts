import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Status } from '@handline/client';
import { activityOf, loginExpired } from '#src/activity.ts';

const status = { state: 'preparing', reason: 'work', text: 'Starting in a moment' } as Status;

test('a start with nothing in its way reads as starting', () => {
  assert.equal(activityOf({ state: 'queued', status }), 'waking');
});

test('a start that waits on a person reads as their turn, not starting', () => {
  assert.equal(activityOf({ state: 'queued', status, needs_you: { kind: 'credits' } }), 'you');
});

test('a login is expired only for an agent in error whose account needs one, with no card of its own', () => {
  const accounts = [{ name: 'a', login_state: 'needs_login' }];
  const agent = { state: 'stalled', account: 'a' } as unknown as Parameters<typeof loginExpired>[0];
  assert.equal(activityOf(agent), 'error');
  assert.equal(loginExpired(agent, accounts), true);
  assert.equal(loginExpired({ ...agent, needs_login: {} }, accounts), false);
  assert.equal(loginExpired(agent, [{ name: 'a', login_state: 'ok' }]), false);
});

test('a stop the daemon raised reads as stopped, not as their turn', () => {
  const needs_you = { kind: 'stuck', source: 'daemon' };
  assert.equal(activityOf({ state: 'waiting', needs_you }), 'error');
  assert.equal(activityOf({ state: 'queued', status, needs_you }), 'error');
  assert.equal(activityOf({ state: 'waiting', needs_you: { kind: 'ask', source: 'agent' } }), 'you');
});
