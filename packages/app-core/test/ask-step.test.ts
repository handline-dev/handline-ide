import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, Proposal, TranscriptItem } from '@handline/client';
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
const step = (at: string, kind: TranscriptItem['kind'] = 'tool'): TimelineEntry => ({
  kind: 'item',
  at,
  id: 98,
  item: { id: 98, at, kind },
});
const LATER = '2026-11-30T09:02:00Z';

test('an ended request becomes a Bash step with how it ended once the person writes after its end', () => {
  const [done] = asksAsSteps([ask(7, 'approved', { state: 'done', exit: 0, output: 'boom' }), said(LATER, 'me')], 'me');
  assert.equal(done.kind, 'item');
  if (done.kind !== 'item') return;
  assert.equal(done.item.tool, 'Bash');
  assert.equal(done.item.text, 'git merge x');
  assert.deepEqual(askedOf(done.item), { ran: true, word: 'you allowed', output: 'boom', title: undefined });
  const [gone] = asksAsSteps([ask(8, 'withdrawn'), said(LATER, 'me')], 'me');
  assert.deepEqual(gone.kind === 'item' && askedOf(gone.item), { ran: false, word: 'withdrawn', output: undefined, title: undefined });
});

test('a failed run stays its own line, never folded into a step', () => {
  const failed = ask(11, 'approved', { state: 'failed', exit: 65, output: 'boom' });
  assert.equal(asksAsSteps([failed, said(LATER, 'me')], 'me')[0].kind, 'proposal');
});

test('an ended request stays its card while only the agent goes on after it', () => {
  const done = ask(1, 'approved', { state: 'done' });
  assert.equal(asksAsSteps([done], 'me')[0].kind, 'proposal');
  const agent = [step(LATER), step(LATER, 'thinking'), step(LATER, 'reply'), said(LATER, 'arch')];
  assert.equal(asksAsSteps([done, ...agent], 'me')[0].kind, 'proposal');
  assert.equal(asksAsSteps([done, said('2026-11-30T09:00:30Z', 'me')], 'me')[0].kind, 'proposal');
});

test('an open or running request stays a request', () => {
  assert.equal(asksAsSteps([ask(9, 'open'), said(LATER, 'me')], 'me')[0].kind, 'proposal');
  assert.equal(asksAsSteps([ask(10, 'approved', { state: 'running' }), said(LATER, 'me')], 'me')[0].kind, 'proposal');
});

test('answered requests fold into one record', () => {
  const rows = foldTurns(asksAsSteps([ask(1, 'approved', { state: 'done' }), ask(2, 'withdrawn'), said(LATER, 'me')], 'me').slice(0, 2));
  assert.equal(rows.length, 1);
  assert.equal(rows[0].kind, 'record');
});
