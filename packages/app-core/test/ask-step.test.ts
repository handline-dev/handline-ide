import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, Proposal } from '@handline/client';
import { asksAsSteps, askedOf } from '#src/askStep.ts';
import { foldTurns, type TimelineEntry } from '#src/chat.ts';

const ENDED = '2026-11-30T09:01:00Z';
const ask = (id: number, state: string, run?: { state?: string; exit?: number; output?: string }): TimelineEntry => ({
  kind: 'proposal',
  at: '2026-11-30T09:00:00Z',
  id,
  proposal: { id, state, kind: 'run', run: { command: 'git merge x', ended: ENDED, ...run } } as unknown as Proposal,
});
const said = (at: string, from = 'arch'): TimelineEntry => ({
  kind: 'message',
  at,
  id: 99,
  message: { id: 99, at, from, body: 'x' } as unknown as ChatMessage,
});
const step = (at: string): TimelineEntry => ({ kind: 'item', at, id: 98, item: { id: 98, at, kind: 'tool' } });
const LATER = '2026-11-30T09:02:00Z';

test('an ended request becomes a Bash step with how it ended once the agent says something after its end', () => {
  const [done] = asksAsSteps([ask(7, 'approved', { state: 'failed', exit: 65, output: 'boom' }), step(LATER)], 'arch');
  assert.equal(done.kind, 'item');
  if (done.kind !== 'item') return;
  assert.equal(done.item.tool, 'Bash');
  assert.equal(done.item.text, 'git merge x');
  assert.deepEqual(askedOf(done.item), { ran: true, word: 'failed · exit 65', output: 'boom' });
  const [gone] = asksAsSteps([ask(8, 'withdrawn'), said(LATER)], 'arch');
  assert.deepEqual(gone.kind === 'item' && askedOf(gone.item), { ran: false, word: 'withdrawn', output: undefined });
});

test('an ended request stays its card until a line of the agent comes after its end', () => {
  assert.equal(asksAsSteps([ask(1, 'approved', { state: 'done' })], 'arch')[0].kind, 'proposal');
  assert.equal(asksAsSteps([ask(2, 'approved', { state: 'done' }), said(LATER, 'human')], 'arch')[0].kind, 'proposal');
  assert.equal(asksAsSteps([ask(3, 'approved', { state: 'done' }), step('2026-11-30T09:00:30Z')], 'arch')[0].kind, 'proposal');
  const bang: TimelineEntry = { kind: 'item', at: LATER, id: 97, item: { id: 97, at: LATER, kind: 'bash' } };
  assert.equal(asksAsSteps([ask(4, 'approved', { state: 'done' }), bang], 'arch')[0].kind, 'proposal');
});

test('an open or running request stays a request', () => {
  assert.equal(asksAsSteps([ask(9, 'open'), step(LATER)], 'arch')[0].kind, 'proposal');
  assert.equal(asksAsSteps([ask(10, 'approved', { state: 'running' }), step(LATER)], 'arch')[0].kind, 'proposal');
});

test('answered requests fold into one record', () => {
  const rows = foldTurns(asksAsSteps([ask(1, 'approved', { state: 'done' }), ask(2, 'withdrawn'), said(LATER)], 'arch').slice(0, 2));
  assert.equal(rows.length, 1);
  assert.equal(rows[0].kind, 'record');
});
