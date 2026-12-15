import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import { joinRuns, type TimelineEntry } from '#src/chat.ts';
import {
  drawsNothing,
  dropFirstSession,
  noMessageYet,
  knownUpTo,
  keepRecordNames,
  onePerTask,
  placesOf,
  scheduledText,
  taskRuns,
  type TaskCard,
  type TaskEvent,
} from '#src/chat-runs.ts';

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

test('a task comment is a row of its task card; a deleted one draws nothing', () => {
  const comment = (id: number, text: string) =>
    item(id, { text: '', task_comment: { task: 10, comment: id, who: 'human', kind: 'answer', text } });
  const rows = taskRuns({
    entries: [notice(1, 10), comment(2, 'yes\nmore'), msg(3, { body: 'next' }), comment(4, 'and')],
    agent: A,
    me: 'human',
    nameOf,
  });
  assert.deepEqual(
    rows.map((r) => ('events' in r ? r.events.map((e) => e.detail || e.key) : `${r.kind}:${r.id}`)),
    [['Handed to lander', 'Commented: yes'], 'message:3', ['Commented: and']],
  );
  assert.equal(drawsNothing(comment(5, 'yes')), false);
  assert.equal(drawsNothing(comment(6, ' ')), true);
});

test("the agent's own task change is a row of its card where it happened, and one its notice message says is drawn once", () => {
  const change = (id: number, task_event: TranscriptItem['task_event']) => item(id, { kind: 'task_event', text: '', task_event });
  const rows = taskRuns({
    entries: [
      notice(1, 10),
      change(2, {
        event: 'changed',
        task: 10,
        request: 1,
        evidence: null,
        who: A,
        fields: [{ field: 'assignee', was: A, now: 'handline.lander' }], // local-ref-ok: a fixture
      }),
      msg(3, { body: 'next' }),
      change(4, { event: 'done', task: 12, request: null, evidence: 'abc', who: A, title: 't12' }),
      change(5, { event: 'changed', task: 12, request: null, evidence: null, who: A, fields: [{ field: 'title', was: 'a', now: 'b' }] }),
    ],
    agent: A,
    me: 'human',
    nameOf,
  });
  assert.deepEqual(
    rows.map((r) => ('events' in r ? r.events.map((e) => e.detail) : r.kind)),
    [['Handed to lander'], 'message', ['Done', 'Renamed']],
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

test('a task already drawn keeps its card when an older page brings an earlier card of it; tasks only the page has come up there', () => {
  const ev = (id: string, key: string): TaskEvent => ({ key, kind: 'edit', id, title: id, detail: '' });
  const drawn = [{ id: 'line' }, { id: 'b', events: [ev('T1', '3'), ev('T2', '4')] }, { id: 'c', events: [ev('T1', '5')] }];
  const places = placesOf(onePerTask(drawn));
  const out = onePerTask([{ id: 'a', events: [ev('T1', '1'), ev('T3', '2')] }, ...drawn], places);
  const keys = (r: object) => ('events' in r ? (r.events as TaskEvent[]).map((e) => e.key) : null);
  assert.deepEqual(out.map(keys), [['2'], null, ['3', '4', '5']]);
  // Drawn again with nothing new, the places are the same object, so the render settles.
  const now = placesOf(out, places);
  assert.equal(placesOf(onePerTask([{ id: 'a', events: [ev('T1', '1'), ev('T3', '2')] }, ...drawn], now), now), now);
  // The event a row began with is gone (a live change gave way to its notice): the first card takes the task again.
  assert.deepEqual(
    keys(
      onePerTask(
        [
          { id: 'a', events: [ev('T1', '1')] },
          { id: 'b', events: [ev('T1', '9')] },
        ],
        places,
      )[0],
    ),
    ['1', '9'],
  );
});

test('a run of steps keeps the name it was drawn with when an older page joins it at its top', () => {
  const rec = (...ids: number[]) => ({
    kind: 'record' as const,
    id: ids[0],
    at: at(ids[0]),
    until: at(ids[0]),
    items: ids.map((id) => ({ id })),
    steps: 1,
  });
  const places = placesOf([rec(5, 6)]);
  assert.deepEqual(
    keepRecordNames([rec(1), rec(3, 4, 5, 6), rec(7)], places).map((r) => r.id),
    [1, 5, 7],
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

test('every task card is a row that splits the steps, at the place of its first event', () => {
  const ev = (id: string, key: string, kind: TaskEvent['kind']): TaskEvent => ({ key, kind, id, title: id, detail: '' });
  const rec = (id: number) => ({ kind: 'record' as const, id, at: at(id), until: at(id), items: [], steps: 1 });
  const kinds = (rows: object[]) => rows.map((r) => ('events' in r ? 'card' : 'record'));
  const quiet = () => false;
  const inside = () => false;
  const given = onePerTask<object>([rec(1), { id: 'a', events: [ev('T1', '1', 'start')] }, rec(2)]);
  assert.deepEqual(kinds(joinRuns({ rows: given, quiet, inside })), ['record', 'card', 'record']);
  const own = onePerTask<object>([rec(1), { id: 'a', events: [ev('T1', '1', 'comment')] }, rec(2)]);
  assert.deepEqual(kinds(joinRuns({ rows: own, quiet, inside })), ['record', 'card', 'record']);
  const said = onePerTask<object>([rec(1), { id: 'a', events: [{ ...ev('T1', '1', 'comment'), said: 'hi' }] }, rec(2)]);
  assert.deepEqual(kinds(joinRuns({ rows: said, quiet, inside })), ['record', 'card', 'record']);
  const later = onePerTask<object>([
    rec(1),
    { id: 'a', events: [ev('T1', '1', 'comment')] },
    rec(2),
    { id: 'b', events: [ev('T1', '2', 'start')] },
    rec(3),
  ]);
  assert.deepEqual(kinds(joinRuns({ rows: later, quiet, inside })), ['record', 'card', 'record']);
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

test('tasks discarded in one go are a row each, and a chat of task changes alone is not empty', () => {
  const batch = item(1, {
    kind: 'task_batch',
    text: '',
    task_batch: { batch: 'x', who: A, tasks: [5, 6].map((task) => ({ task, title: `t${task}`, reason: 'old' })) },
  });
  const rows = taskRuns({ entries: [batch], agent: A, me: 'human', nameOf });
  assert.deepEqual(
    rows.map((r) => 'events' in r && r.events.map((e) => `${e.title} ${e.detail}`)),
    [['t5 Discarded', 't6 Discarded']],
  );
  assert.equal(noMessageYet([batch]), false);
});
