import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { TaskDetail } from '@handline/client';
import { activityOf, type ActivityItem } from '#src/task-activity.ts';
import { answeredAsks, othersTurn, turnReply, withOpenTurn } from '#src/turn-answer.ts';

const ask = 'Bell: how should each pause show?\nA) One line per pause\nB. One line per agent';

test('the turn as what the box answers: its question, by whoever asked, marked as the turn', () => {
  const t = {
    comments: [],
    turns: [{ agent: 'human', ask, by: 'asker', since: new Date().toISOString() }],
  } as unknown as TaskDetail;
  assert.deepEqual(turnReply(t), { author: 'asker', text: ask, turn: true });
  assert.equal(turnReply({ comments: [], turns: [] } as unknown as TaskDetail), null);
});

test("another person's turn is theirs; yours, an agent's and a closed task's are none", () => {
  const t = (over: object) => ({ state: 'doing', turns: [{ agent: 'p2' }], ...over }) as unknown as TaskDetail;
  assert.equal(othersTurn(t({}), 'p1'), 'p2');
  assert.equal(othersTurn(t({}), 'p2'), null);
  assert.equal(othersTurn(t({ state: 'done' }), 'p1'), null);
  assert.equal(othersTurn(t({ turns: [{ agent: 'a2' }] }), 'p1'), null);
  assert.equal(othersTurn(t({ turns: [] }), 'p1'), null);
});

const me = 'human';
const nameOf = (k: string) => k;
const turns = [{ agent: me, by: 'town', ask: 'Which one?', comment: 7, since: '2026-12-08T13:20:00Z' }] as TaskDetail['turns'];
const earlier: ActivityItem = { kind: 'comment', at: '2026-12-08T13:00:00Z', who: 'town', line: '', note: 'hi', comment: 6, edited: false };

test('a turn whose comment the lists do not have yet still draws its row, once, at the time it was passed', () => {
  const { items, open } = withOpenTurn([earlier], { turns }, { me, nameOf });
  assert.equal(items.length, 2);
  assert.equal(items.filter((i) => i === open).length, 1);
  assert.equal(open?.at, '2026-12-08T13:20:00Z');
  assert.equal(open?.note, 'Which one?');
  assert.equal(open?.line, 'town asked you');
  assert.equal(open?.turn, 'push');
});

test('once the comment comes, the turn is drawn on it and nothing stands in', () => {
  const listed = activityOf({
    comments: [{ id: 7, author: 'town', text: 'Which one?', at: '2026-12-08T13:20:00Z' }] as TaskDetail['comments'],
    timeline: [
      { kind: 'turn', turn: 'push', who: 'town → human', comment: 7, at: '2026-12-08T13:20:00Z', text: '' },
    ] as TaskDetail['timeline'],
    me,
    nameOf,
  });
  const { items, open } = withOpenTurn(listed, { turns }, { me, nameOf });
  assert.equal(items.length, 1);
  assert.equal(open, items[0]);
  assert.equal(open?.kind, 'comment');
});

test('a comment that came before its push event carries the turn, with no stand-in', () => {
  const said: ActivityItem = { ...earlier, at: '2026-12-08T13:20:00Z', note: 'Which one?', comment: 7 };
  const { items, open } = withOpenTurn([earlier, said], { turns }, { me, nameOf });
  assert.equal(items.length, 2);
  assert.equal(open, said);
});

test("a run proposal's turn is drawn on the run's card, named by its id in hex, not on the comment that asks for the OK", () => {
  const said: ActivityItem = { ...earlier, at: '2026-12-08T13:20:00Z', note: 'Waiting for your OK', comment: 7 };
  const run = { ...earlier, kind: 'run', comment: null, proposal: { id: 960 } } as unknown as ActivityItem;
  const runTurns = [{ ...turns![0], comment: 7, on_pass: 'run', evidence: '000003c0' }] as unknown as TaskDetail['turns'];
  const { open } = withOpenTurn([said, run], { turns: runTurns }, { me, nameOf });
  assert.equal(open, run);
});

test('a comment answering what asked me closes every open ask, and any other none', () => {
  const t = {
    requests: [
      { id: 1, to: 'human', state: 'queued' },
      { id: 2, to: 'human', state: 'done' },
    ],
  } as never;
  assert.deepEqual(answeredAsks(t, { author: 'x', text: '<@human> which?' }, 'human'), [1]);
  assert.deepEqual(answeredAsks(t, { author: 'x', text: 'done' }, 'human'), []);
  assert.deepEqual(answeredAsks(t, null, 'human'), []);
});
