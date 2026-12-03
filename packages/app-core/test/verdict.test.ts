import assert from 'node:assert/strict';
import { test } from 'node:test';
import { verdictOf } from '#src/verdict.ts';

const pop = (at: string, who = 'human → ui') => ({ kind: 'turn', turn: 'pop', at, who, text: '', comment: null });
const task = (review: object, ...timeline: object[]) =>
  ({ review: { ready: false, at: '2026-01-01T10:00:00Z', comment: 1, redo: 0, ok: false, ...review }, timeline }) as never;

test('verdictOf: the answer to the newest Ready, at the time its turn came off', () => {
  const at = '2026-01-01T10:05:00Z';
  const earlier = pop('2026-01-01T09:00:00Z');
  const last = pop(at);
  assert.deepEqual(verdictOf(task({ ok: true }, earlier, last), 'human'), { ok: true, at });
  assert.deepEqual(verdictOf(task({ redo: 1 }, last), 'human'), { ok: false, at });
});

test('verdictOf: none while it waits, for an automatic OK, or with no turn of the person given back since', () => {
  const at = '2026-01-01T10:05:00Z';
  const earlier = pop('2026-01-01T09:00:00Z');
  const last = pop(at);
  const other = pop(at, 'ui → architect');
  assert.equal(verdictOf(task({ ready: true, redo: 1 }, last), 'human'), null);
  assert.equal(verdictOf(task({ ok: true, auto: true }, last), 'human'), null);
  assert.equal(verdictOf(task({}, last), 'human'), null);
  assert.equal(verdictOf(task({ redo: 1 }, earlier, other), 'human'), null);
});
