import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import type { TimelineEntry } from '#src/chat.ts';
import { chatRows } from '#src/chat-blocks.ts';
import type { ChatRow } from '#src/chat-runs.ts';

const A = 'acme.ui';
const LANDER = 'acme.lander';
const at = (n: number) => `2026-01-01T00:${String(Math.floor(n / 60)).padStart(2, '0')}:${String(n % 60).padStart(2, '0')}Z`;
const msg = (id: number, part: number, over: Partial<ChatMessage> = {}): TimelineEntry => ({
  kind: 'message',
  id,
  at: at(id),
  message: {
    id,
    at: at(id),
    state_at: at(id),
    from: 'human',
    to: A,
    state: 'delivered',
    landing: 'delivered',
    sending_reason: null,
    body: 'hi',
    delivered_at: null,
    typed_at: null,
    landed_at: null,
    parent: null,
    kind: 'message',
    tasks: [],
    part,
    ...over,
  },
});
const item = (id: number, part: number, over: Partial<TranscriptItem>): TimelineEntry => ({
  kind: 'item',
  id,
  at: at(id),
  item: { id, at: at(id), kind: 'reply', text: 'ok', part, ...over },
});
const step = (id: number, part: number) => item(id, part, { kind: 'tool', text: 'ls' });
const notice = (id: number, part: number, task: number) =>
  msg(id, part, {
    from: A,
    to: LANDER,
    kind: 'task',
    body: `T${task} handed to ${LANDER}`,
    tasks: [{ id: task, title: `t${task}` }] as ChatMessage['tasks'],
  });
const restart = (id: number, part: number, changed: string) =>
  item(id, part, { kind: 'session', session: { cause: 'restart', resumed: true, changed } as never });
const nameOf = (k: string) => k.split('.').at(-1)!;
const rows = (entries: TimelineEntry[]) => chatRows({ entries, agent: A, me: 'human', nameOf });
const shape = (r: ChatRow) =>
  'events' in r
    ? `card:${r.events.map((e) => e.id.slice(1)).join(',')}`
    : r.kind === 'record'
      ? `steps:${r.items.length}`
      : `${r.kind}:${r.id}`;

test('between two things said, the cards are one block and the steps one line under it; a later card of a task in the part joins its first', () => {
  const entries = [msg(1, 1), notice(2, 1, 10), step(3, 1), notice(4, 1, 11), step(5, 1), msg(6, 1), notice(7, 1, 10), step(8, 1)];
  assert.deepEqual(rows(entries).map(shape), ['message:1', 'card:10,10,11', 'steps:2', 'message:6', 'steps:1']);
});

test('cards and steps never join across a part: a task has a card in each part it comes up in', () => {
  const entries = [msg(1, 1), notice(2, 1, 10), step(3, 1), notice(4, 4, 10), step(5, 4)];
  assert.deepEqual(rows(entries).map(shape), ['message:1', 'card:10', 'steps:1', 'card:10', 'steps:1']);
});

test('restarts merge only inside a part', () => {
  const inPart = rows([msg(1, 1), restart(2, 1, 'team rules'), restart(3, 1, 'settings')]);
  assert.deepEqual(inPart.map(shape), ['message:1', 'item:3']);
  assert.deepEqual(rows([msg(1, 1), restart(2, 1, 'team rules'), restart(3, 3, 'settings')]).map(shape), ['message:1', 'item:2', 'item:3']);
});

test('an older page leaves every row already drawn equal, id and content, wherever the pages are cut', () => {
  // Parts begin at a person's message or a task given; the history mixes cards, steps, restarts and lines that draw nothing.
  const parts: TimelineEntry[][] = [];
  let id = 1;
  for (let p = 0; p < 6; p++) {
    const part = id;
    const lines = [msg(id++, part)];
    for (let k = 0; k < 4; k++) {
      lines.push(step(id++, part), notice(id++, part, 10 + ((p + k) % 3)));
      if (k === 1) lines.push(restart(id++, part, `r${p}`), item(id++, part, { text: '' }));
      if (k === 2 && p % 2) lines.push(msg(id++, part, { from: A, to: 'human', body: 'said' }));
    }
    parts.push(lines);
  }
  const whole = rows(parts.flat());
  for (let cut = 1; cut < parts.length; cut++) {
    const page = rows(parts.slice(cut).flat());
    assert.deepEqual(whole.slice(whole.length - page.length), page, `cut before part ${cut}`);
  }
});
