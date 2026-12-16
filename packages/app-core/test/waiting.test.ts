import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { RequestsViewRow } from '@handline/client';
import { askerName, waitingMark, waitingOrder } from '#src/waiting.ts';

const row = (last_at: string) => ({ p: { last_at } });
const nameOf = (k: string) => k.toUpperCase();

test("one cluster keeps the daemon's order; several are one list, newest first", () => {
  const [a, b, c] = [row('2026-12-16T08:00:00Z'), row('2026-12-16T09:00:00Z'), row('2026-12-16T08:30:00Z')];
  assert.deepEqual(waitingOrder([[a, b]]), [a, b]);
  assert.deepEqual(waitingOrder([[b, a], [c]]), [b, c, a]);
});

test('a row is marked with the answer it waits for', () => {
  const mark = (need: string, kind?: string) => waitingMark({ need, proposal: kind ? { kind } : null } as unknown as RequestsViewRow);
  assert.deepEqual(
    [mark('approval'), mark('permission'), mark('proposal', 'add'), mark('proposal', 'run')],
    ['Approve', 'Allow', 'Allow', 'Run'],
  );
  assert.deepEqual([mark('decision'), mark('question')], ['Your turn', 'Your turn']);
});

test("a proposal's asker comes first; what the daemon raised is Handline's", () => {
  const asks = { kind: 'ask', agent: 'ui' } as const;
  assert.equal(askerName(asks, { nameOf }), 'UI');
  assert.equal(askerName(asks, { proposal: { requested_by: 'lead' }, nameOf }), 'LEAD');
  assert.equal(askerName({ kind: 'warning', agent: 'ui' }, { nameOf }), 'Handline');
  assert.equal(askerName({ kind: 'allow', agent: null }, { nameOf }), 'Handline');
});
