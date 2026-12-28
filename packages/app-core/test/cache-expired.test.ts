import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import { chatView } from '#src/chatView.ts';

const A = 'team.designer';
const me = 'founder';
const msg = (id: number, at: string, over: Partial<ChatMessage> = {}): ChatMessage => ({
  id,
  at,
  state_at: at,
  from: me,
  to: A,
  state: 'queued',
  landing: 'queued',
  sending_reason: null,
  body: 'hi',
  delivered_at: null,
  typed_at: null,
  landed_at: null,
  parent: null,
  kind: 'message',
  tasks: [],
  ...over,
});
const reply = (id: number, at: string): TranscriptItem => ({ id, at, kind: 'reply', text: 'done', part: 1 });
const lapsed = (id: number, at: string): TranscriptItem => ({
  id,
  at,
  kind: 'session',
  part: 1,
  session: { id: 's', started: at, handoff: null, cause: 'cache_expired' },
});
const order = (messages: ChatMessage[], items: TranscriptItem[], cacheExpired: boolean) =>
  chatView({ messages, items, from: null, older: false }, A, { cacheExpired, me }).entries.map((e) =>
    e.kind === 'item' && e.item.session ? 'line' : e.kind === 'item' ? 'reply' : 'message',
  );

const LAPSED = true;
const HELD = false;
const earlier = [reply(1, '2026-01-01T00:00:00Z')];
const sent = msg(5, '2026-01-01T01:00:00Z');

test('a send into a lapsed cache draws the line above the message at once', () => {
  assert.deepEqual(order([sent], earlier, LAPSED), ['reply', 'line', 'message']);
});

test('the line stays hidden before the send, and while the cache holds', () => {
  assert.deepEqual(order([], earlier, LAPSED), ['reply']);
  assert.deepEqual(order([sent], earlier, HELD), ['reply', 'message']);
});

test("the daemon's own row replaces the placeholder: one line, in the same place", () => {
  assert.deepEqual(order([sent], [...earlier, lapsed(9, '2026-01-01T00:59:59Z')], LAPSED), ['reply', 'line', 'message']);
  assert.deepEqual(order([sent], [...earlier, lapsed(9, '2026-01-01T00:59:59Z')], HELD), ['reply', 'line', 'message']);
});

test('a send that failed draws no line, and only the person’s own message starts one', () => {
  assert.deepEqual(order([msg(5, sent.at, { state: 'failed' })], earlier, LAPSED), ['reply', 'message']);
  assert.deepEqual(order([msg(5, sent.at, { from: 'team.lead' })], earlier, LAPSED), ['reply', 'message']);
});

test('the line goes above the first message after the last line, not a later one', () => {
  assert.deepEqual(order([sent, msg(6, '2026-01-01T01:05:00Z')], earlier, LAPSED), ['reply', 'line', 'message', 'message']);
});
