import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Proposal } from '@handline/client';
import { askAsStep, askedOf } from '#src/askStep.ts';
import { foldTurns, type TimelineEntry } from '#src/chat.ts';

const ask = (id: number, state: string, run?: { state?: string; exit?: number }): TimelineEntry => ({
  kind: 'proposal',
  at: '2026-11-30T09:00:00Z',
  id,
  proposal: { id, state, kind: 'run', run: { command: 'git merge x', ...run } } as unknown as Proposal,
});

test('an answered request becomes a Bash step with how it ended', () => {
  const done = askAsStep(ask(7, 'approved', { state: 'done' }));
  assert.equal(done.kind, 'item');
  if (done.kind !== 'item') return;
  assert.equal(done.item.tool, 'Bash');
  assert.equal(done.item.text, 'git merge x');
  assert.deepEqual(askedOf(done.item), { ran: true, word: 'you allowed' });
  const gone = askAsStep(ask(8, 'withdrawn'));
  assert.deepEqual(gone.kind === 'item' && askedOf(gone.item), { ran: false, word: 'withdrawn' });
});

test('an open or running request stays a request', () => {
  assert.equal(askAsStep(ask(9, 'open')).kind, 'proposal');
  assert.equal(askAsStep(ask(10, 'approved', { state: 'running' })).kind, 'proposal');
});

test('answered requests fold into one record', () => {
  const rows = foldTurns([askAsStep(ask(1, 'approved', { state: 'done' })), askAsStep(ask(2, 'withdrawn'))]);
  assert.equal(rows.length, 1);
  assert.equal(rows[0].kind, 'record');
});
