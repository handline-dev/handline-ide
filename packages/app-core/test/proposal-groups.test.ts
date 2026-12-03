import { test } from 'node:test';
import assert from 'node:assert/strict';
import { groupSameChange } from '#src/index.ts';

const p = (id: number, o: { kind?: string; by?: string; reason?: string; diff?: string } = {}) => ({
  id,
  kind: o.kind ?? 'settings',
  requested_by: o.by ?? 'cpo',
  reason: o.reason ?? 'cost trial',
  diff: o.diff ?? `context_k: ${400 + id} -> 250`,
});

test('one settings change asked of several agents is one group, placed where its first is', () => {
  const ids = groupSameChange([p(1), p(2, { kind: 'context' }), p(3), p(4)]).map((g) => g.map((x) => x.id));
  assert.deepEqual(ids, [[1, 3, 4], [2]]);
});

test('another asker, why, setting or kind is its own group', () => {
  const ids = groupSameChange([
    p(1),
    p(2, { by: 'lead' }),
    p(3, { reason: 'other' }),
    p(4, { diff: 'model: opus -> sonnet' }),
    p(5, { kind: 'context' }),
    p(6, { kind: 'context' }),
  ]).map((g) => g.map((x) => x.id));
  assert.deepEqual(ids, [[1], [2], [3], [4], [5], [6]]);
});

test('the same setting to another value is its own group', () => {
  const ids = groupSameChange([p(1, { diff: 'context_k: 700 -> 250' }), p(2, { diff: 'context_k: 500 -> 300' })]).map((g) =>
    g.map((x) => x.id),
  );
  assert.deepEqual(ids, [[1], [2]]);
});
