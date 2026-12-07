import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import {
  cardAboveNamesTask,
  drawsNothing,
  dropFirstSession,
  noMessageYet,
  foldsInRun,
  joinRuns,
  knownUpTo,
  onePerTask,
  scheduledText,
  taskRuns,
  type TaskCard,
  type TaskEvent,
  type TimelineEntry,
} from '#src/index.ts';

const A = 'handline.ui';
const at = (n: number) => `2026-01-01T00:00:0${n}Z`;
const msg = (id: number, over: Partial<ChatMessage>): TimelineEntry => ({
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
    ...over,
  },
});
const item = (id: number, over: Partial<TranscriptItem>): TimelineEntry => ({
  kind: 'item',
  id,
  at: at(id),
  item: { id, at: at(id), kind: 'reply', text: 'ok', ...over },
});
const notice = (id: number, task: number, to = 'handline.lander') =>
  msg(id, {
    from: A,
    to,
    kind: 'task',
    body: `T${task} handed to ${to}`,
    tasks: [{ id: task, title: `t${task}` }] as ChatMessage['tasks'],
  });
const nameOf = (k: string) => k.split('.').at(-1)!;
const cards = (rows: ReturnType<typeof taskRuns>) => rows.filter((r): r is TaskCard => 'events' in r);

test('task notices in a row are one card, and a line that draws nothing between them does not cut it', () => {
  const rows = taskRuns({ entries: [notice(1, 10), msg(2, { body: '' }), notice(3, 11)], agent: A, me: 'human', nameOf });
  assert.equal(rows.length, 2);
  assert.deepEqual(
    cards(rows)[0].events.map((e) => [e.id, e.detail]),
    [
      ['T10', 'Handed to lander'],
      ['T11', 'Handed to lander'],
    ],
  );
});

test('a task comment with the founder is talk at its own time, never a task row; a deleted one draws nothing', () => {
  const comment = (id: number, text: string) =>
    item(id, { text: '', task_comment: { task: 10, comment: id, who: 'human', kind: 'answer', text } });
  const rows = taskRuns({
    entries: [notice(1, 10), comment(2, 'yes'), msg(3, { body: 'next' }), comment(4, 'and')],
    agent: A,
    me: 'human',
    nameOf,
  });
  assert.deepEqual(
    rows.map((r) => ('events' in r ? r.events.map((e) => e.key) : `${r.kind}:${r.id}`)),
    [['1:10'], 'item:2', 'message:3', 'item:4'],
  );
  assert.equal(drawsNothing(comment(5, 'yes')), false);
  assert.equal(drawsNothing(comment(6, ' ')), true);
});

test('a task change heard live goes in by its time, and one its notice already says is dropped', () => {
  const live: TaskEvent[] = [
    { key: 'l1', kind: 'handoff', id: 'T10', title: '', detail: '', at: at(2), to: 'handline.lander' },
    { key: 'l2', kind: 'done', id: 'T12', title: '', detail: '', at: at(4) },
  ];
  const rows = taskRuns({ entries: [notice(1, 10), msg(3, { body: 'next' })], agent: A, me: 'human', nameOf, live });
  assert.deepEqual(
    rows.map((r) => ('events' in r ? r.events.map((e) => e.key) : r.kind)),
    [['1:10'], 'message', ['l2']],
  );
});

test('a session a move started draws nothing: its move line says it', () => {
  assert.equal(drawsNothing(item(1, { text: '', session: { cause: 'move' } } as Partial<TranscriptItem>)), true);
  assert.equal(drawsNothing(item(1, { text: '', session: { cause: 'context_full' } } as Partial<TranscriptItem>)), false);
});

test('a thought draws though a page carries its line count, not its text', () => {
  assert.equal(drawsNothing(item(1, { kind: 'thinking', text: undefined, lines: 2 })), false);
  assert.equal(drawsNothing(item(1, { kind: 'thinking', text: undefined })), true);
});

test('a message typed on a schedule is drawn, by its own words', () => {
  const scheduled = msg(1, { from: 'schedule', to: A, body: '[schedule 30 9 * * 1-5] Read the open requests.' });
  assert.equal(drawsNothing(scheduled), false);
  assert.equal(scheduledText(scheduled.kind === 'message' ? scheduled.message.body : ''), 'Read the open requests.');
  // a message that only happens to start like one keeps its words
  assert.equal(scheduledText('[scheduled] look'), '[scheduled] look');
  assert.equal(drawsNothing(msg(2, { from: 'schedule', to: A, body: '[schedule 0 9 * * *] ' })), true);
  // it stands between two task cards as a line of its own
  const rows = taskRuns({
    entries: [notice(1, 10), msg(2, { from: 'schedule', to: A, body: '[schedule 0 9 * * *] look' }), notice(3, 11)],
    agent: A,
    me: 'human',
    nameOf,
  });
  assert.deepEqual(
    rows.map((r) => ('events' in r ? 'card' : r.kind)),
    ['card', 'message', 'card'],
  );
});

test('each task shows once, in the first card it came up in, with all its changes; a later card left empty goes', () => {
  const ev = (id: string, key: string): TaskEvent => ({ key, kind: 'edit', id, title: id, detail: '' });
  const rows = [
    { id: 'a', events: [ev('T1', '1'), ev('T2', '2')] },
    { id: 'line' },
    { id: 'b', events: [ev('T2', '3')] },
    { id: 'c', events: [ev('T1', '4')] },
  ];
  const out = onePerTask(rows);
  assert.deepEqual(
    out.map((r) => r.id),
    ['a', 'line'],
  );
  assert.deepEqual(
    (out[0] as { events: TaskEvent[] }).events.map((e) => e.key),
    ['1', '2', '3', '4'],
  );
});

test('the rows known before a render are those up to the last line drawn; a line folded into an earlier card counts from there', () => {
  const entries = [msg(1, {}), notice(2, 10), msg(3, {}), notice(4, 10)];
  const rows = onePerTask(taskRuns({ entries, agent: A, me: 'human', nameOf }));
  assert.equal(knownUpTo(rows, entries, 'message:1'), 0);
  assert.equal(knownUpTo(rows, entries, 'message:3'), 2);
  assert.equal(knownUpTo(rows, entries, 'message:4'), 1); // the second notice joined the first card
  assert.equal(knownUpTo(rows, entries, 'message:99'), Infinity);
});

test('a task given to the agent mid-turn splits the steps; its own comment stays folded; an earlier card a later start moves into is lifted out', () => {
  const ev = (id: string, key: string, kind: TaskEvent['kind']): TaskEvent => ({ key, kind, id, title: id, detail: '' });
  const rec = (id: number) => ({ kind: 'record' as const, id, at: at(id), until: at(id), items: [], steps: 1 });
  const kinds = (rows: object[]) => rows.map((r) => ('events' in r ? 'card' : 'record'));
  const quiet = () => false;
  const given = onePerTask<object>([rec(1), { id: 'a', events: [ev('T1', '1', 'start')] }, rec(2)]);
  assert.deepEqual(kinds(joinRuns({ rows: given, quiet, inside: foldsInRun })), ['record', 'card', 'record']);
  const own = onePerTask<object>([rec(1), { id: 'a', events: [ev('T1', '1', 'comment')] }, rec(2)]);
  assert.deepEqual(kinds(joinRuns({ rows: own, quiet, inside: foldsInRun })), ['record']);
  const said = onePerTask<object>([rec(1), { id: 'a', events: [{ ...ev('T1', '1', 'comment'), said: 'hi' }] }, rec(2)]);
  assert.deepEqual(kinds(joinRuns({ rows: said, quiet, inside: foldsInRun })), ['record', 'card', 'record']);
  const later = onePerTask<object>([
    rec(1),
    { id: 'a', events: [ev('T1', '1', 'comment')] },
    rec(2),
    { id: 'b', events: [ev('T1', '2', 'start')] },
    rec(3),
  ]);
  assert.deepEqual(kinds(joinRuns({ rows: later, quiet, inside: foldsInRun })), ['record', 'card', 'record']);
});

test("the agent's say about a task it opened is a line of that task's card; a reply on a task stays talk", () => {
  const say = (id: number, parent: number | null) =>
    msg(id, {
      from: A,
      to: 'human',
      kind: 'say',
      body: 'bob takes it\nmore',
      parent,
      tasks: [{ id: 10, title: 't10' }] as ChatMessage['tasks'],
    });
  const rows = taskRuns({ entries: [notice(1, 10), say(2, null), say(3, 1)], agent: A, me: 'human', nameOf });
  assert.deepEqual(
    cards(rows).map((c) => c.events.map((e) => [e.id, e.kind])),
    [
      [
        ['T10', 'handoff'],
        ['T10', 'comment'],
      ],
    ],
  );
  assert.equal(cards(rows)[0].events[1].said, 'bob takes it\nmore');
  const last = rows.at(-1)!;
  assert.ok('kind' in last && last.kind === 'message');
});

test('a first start draws no session line; a later one, or one under unread lines, keeps it', () => {
  const s = (id: number) => item(id, { text: '', session: { cause: 'launch' } } as Partial<TranscriptItem>);
  assert.deepEqual(
    dropFirstSession([s(1), msg(2, {})], { older: false }).map((e) => e.id),
    [2],
  );
  assert.deepEqual(
    dropFirstSession([s(1), msg(2, {})], { older: true }).map((e) => e.id),
    [1, 2],
  );
  assert.deepEqual(
    dropFirstSession([msg(1, {}), s(2)], { older: false }).map((e) => e.id),
    [1, 2],
  );
  assert.equal(noMessageYet([s(1)]), true);
  assert.equal(noMessageYet([s(1), msg(2, {})]), false);
  assert.equal(noMessageYet([s(1), item(2, {})]), false);
});

test('a task comment right under a card of its task is not named again; under another row or another task it is', () => {
  const comment = (id: number, task: number) =>
    item(id, { text: '', task_comment: { task, comment: id, who: 'human', kind: 'answer', text: 'yes' } });
  const card = (task: number): TaskCard => ({
    id: 'c',
    key: 'c',
    events: [{ key: 'k', kind: 'comment', id: `T${task}`, title: '', detail: '', at: at(1) }],
  });
  assert.equal(cardAboveNamesTask([card(10), comment(2, 10)], 1), true);
  assert.equal(cardAboveNamesTask([card(11), comment(2, 10)], 1), false);
  assert.equal(cardAboveNamesTask([msg(1, {}), comment(2, 10)], 1), false);
  assert.equal(cardAboveNamesTask([comment(2, 10)], 0), false);
  assert.equal(cardAboveNamesTask([card(10), msg(2, {})], 1), false);
});
