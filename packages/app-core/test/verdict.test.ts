import assert from 'node:assert/strict';
import { test } from 'node:test';
import { verdictOf } from '#src/verdict.ts';

const pop = (at: string, who = 'human → ui') => ({ kind: 'turn', turn: 'pop', at, who, text: '', comment: null });
const task = (review: object, ...timeline: object[]) =>
  ({ review: { ready: false, at: '2026-01-01T10:00:00Z', comment: 1, redo: 0, ok: false, ...review }, timeline }) as never;

test('verdictOf: the answer to the newest Ready, at the time its turn came off', () => {
  const at = '2026-01-01T10:05:00Z';
  assert.deepEqual(verdictOf(task({ ok: true }, pop('2026-01-01T09:00:00Z'), pop(at)), 'human'), { ok: true, at });
  assert.deepEqual(verdictOf(task({ redo: 1 }, pop(at)), 'human'), { ok: false, at });
});

test('verdictOf: none while it waits, for an automatic OK, or with no turn of the person given back since', () => {
  const at = '2026-01-01T10:05:00Z';
  assert.equal(verdictOf(task({ ready: true, redo: 1 }, pop(at)), 'human'), null);
  assert.equal(verdictOf(task({ ok: true, auto: true }, pop(at)), 'human'), null);
  assert.equal(verdictOf(task({}, pop(at)), 'human'), null);
  assert.equal(verdictOf(task({ redo: 1 }, pop('2026-01-01T09:00:00Z'), pop(at, 'ui → architect')), 'human'), null);
});
