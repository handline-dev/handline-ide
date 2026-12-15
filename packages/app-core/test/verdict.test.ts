import assert from 'node:assert/strict';
import { test } from 'node:test';
import { pendingVerdictRow, verdictOf } from '#src/verdict.ts';

const pop = (at: string, who = 'human → ui') => ({ kind: 'turn', turn: 'pop', at, who, text: '', comment: null });
const task = (review: object, ...timeline: object[]) =>
  ({ review: { ready: false, at: '2026-01-01T10:00:00Z', comment: 1, redo: 0, ok: false, ...review }, timeline }) as never;

test('verdictOf: the answer to the newest Ready, at the time its turn came off', () => {
  const at = '2026-01-01T10:05:00Z';
  const earlier = pop('2026-01-01T09:00:00Z');
  const last = pop(at);
  assert.deepEqual(verdictOf(task({ ok: true }, earlier, last)), { ok: true, at, by: 'human' });
  assert.deepEqual(verdictOf(task({ redo: 1 }, last)), { ok: false, at, by: 'human' });
  const another = pop(at, 'p2 → ui');
  const later = pop('2026-01-01T10:30:00Z');
  assert.deepEqual(verdictOf(task({ ok: true }, another, later)), { ok: true, at, by: 'p2' }, "another person's answer, not a later one");
});

test("verdictOf: none while it waits, for an automatic OK, or with no person's turn given back since", () => {
  const at = '2026-01-01T10:05:00Z';
  const earlier = pop('2026-01-01T09:00:00Z');
  const last = pop(at);
  const other = pop(at, 'ui → architect');
  assert.equal(verdictOf(task({ ready: true, redo: 1 }, last)), null);
  assert.equal(verdictOf(task({ ok: true, auto: true }, last)), null);
  assert.equal(verdictOf(task({}, last)), null);
  assert.equal(verdictOf(task({ redo: 1 }, earlier, other)), null);
});

test('pendingVerdictRow: the answer pressed, until the task as read has it or it is taken back', () => {
  const at = '2026-01-01T10:05:00Z';
  const row = (t: never, given?: { ok: boolean; at: string; said: string }) =>
    pendingVerdictRow(t, { me: 'human', nameOf: (k) => k.toUpperCase(), given });
  const waiting = task({ ready: true, land_by: 'lander' });
  const no = { ok: false, at, said: 'smaller' };
  assert.equal(row(waiting), null);
  const ok = row(waiting, { ok: true, at, said: '' });
  assert.deepEqual([ok?.kind, ok?.line], ['event', 'You handed it to LANDER']);
  const back = row(waiting, no);
  assert.deepEqual([back?.kind, back?.who, back?.note, back?.readers], ['comment', 'human', 'smaller', undefined]);
  const sent = task({ redo: 1, land_by: 'lander' }, pop(at));
  assert.equal(row(sent, no), null);
});
