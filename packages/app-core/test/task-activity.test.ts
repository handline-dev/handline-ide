import { test } from 'node:test';
import assert from 'node:assert/strict';
import { activityOf, addressText, askRowOf, toldOf } from '#src/task-activity.ts';

const e = ({ kind, who, text, at, comment = null }: { kind: string; who: string; text: string; at: string; comment?: number | null }) =>
  ({ at, who, kind, text, comment, edited_at: null }) as Parameters<typeof activityOf>[0]['timeline'][number];

test('entries become comments and events in words, a handoff one line with its note kept', () => {
  const a = activityOf({
    comments: [{ id: 7, task: 1, author: 'founder', at: '2026-01-01T00:00:03Z', text: 'Hello' }],
    timeline: [
      e({ kind: 'state', who: 'handline.pc', text: 'new -> opened', at: '2026-01-01T00:00:01Z' }),
      e({ kind: 'handoff', who: 'handline.pc → worker2', text: 'Over to you', at: '2026-01-01T00:00:02Z' }),
      e({ kind: 'comment', who: 'founder', text: 'Hello', at: '2026-01-01T00:00:03Z', comment: 7 }),
      e({ kind: 'state', who: 'worker2', text: 'queued -> doing', at: '2026-01-01T00:00:04Z' }),
      e({ kind: 'reject', who: 'handline.pc', text: 'Not yet', at: '2026-01-01T00:00:05Z' }),
    ],
  });
  assert.deepEqual(
    a.map((i) => [i.kind, i.line]),
    [
      ['event', 'handline.pc opened it'],
      ['event', 'handline.pc handed it to worker2'],
      ['comment', ''],
      ['event', 'worker2 started it'],
      ['event', 'handline.pc sent it back'],
    ],
  );
  assert.equal(a[1].note, 'Over to you');
  assert.equal(a[2].comment, 7);
});

test('a request reads as who gave it to whom, with its mark and names', () => {
  const [sent, done] = activityOf({
    comments: [],
    timeline: [
      e({ kind: 'request', who: 'human → worker2', text: 'landed  Build it', at: '2026-01-01T00:00:01Z' }),
      e({ kind: 'state', who: 'worker2', text: 'doing -> done', at: '2026-01-01T00:00:02Z' }),
    ],
    me: 'human',
  });
  assert.deepEqual([sent.line, sent.icon, sent.names], ['You gave it to worker2', 'Send', ['human', 'worker2']]);
  assert.deepEqual([done.line, done.icon], ['worker2 marked it done', 'Check']);
});

test('a reopened result is shown beneath the original state change', () => {
  const [done] = activityOf({
    comments: [],
    timeline: [{ ...e({ kind: 'state', who: 'worker', text: 'doing -> done', at: '2026-01-01T00:00:02Z' }), note: 'Previous result' }],
  });
  assert.deepEqual([done.line, done.note], ['worker marked it done', 'Previous result']);
});

test('a comment lists the files its text does not name, a text file too; one it names is drawn in place, not again', () => {
  const comment = {
    id: 1,
    author: 'human',
    at: '2026-11-06T00:00:00Z',
    text: 'look ![capture](attachment:aaa)',
    files: [
      { id: 'aaa', name: 'capture.png', kind: 'image', mime: 'image/png', bytes: 10, gone: false },
      { id: 'bbb', name: 'other.png', kind: 'image', mime: 'image/png', bytes: 20, width: 4, height: 3, gone: false },
      { id: 'ccc', name: 'notes.md', kind: 'markdown', mime: 'text/markdown', bytes: 30, gone: false },
    ],
  } as unknown as Parameters<typeof activityOf>[0]['comments'][number];
  assert.equal(activityOf({ comments: [comment], timeline: [] })[0].files, comment.files);
  assert.deepEqual(activityOf({ comments: [comment], timeline: [] })[0].images, [
    { id: 'bbb', name: 'other.png', mime: 'image/png', size: 20, width: 4, height: 3 },
    { id: 'ccc', name: 'notes.md', mime: 'text/markdown', size: 30 },
  ]);
});

test('a turn passed or a handoff reads by who it went to, the person as you; the person giving it back is no line; a delivery the daemon made says why', () => {
  const turn = (who: string, text: string, at: string) => ({ ...e({ kind: 'turn', who, text, at }), turn: text ? 'push' : 'pop' }) as const;
  const a = activityOf({
    comments: [],
    timeline: [
      turn('handline.ui → human', 'Which one?', '2026-01-01T00:00:01Z'),
      turn('human → handline.ui', '', '2026-01-01T00:00:02Z'),
      turn('handline.ui → handline.pc', 'Look at this', '2026-01-01T00:00:03Z'),
      { ...e({ kind: 'turn', who: 'handline.pc → human', text: '', at: '2026-01-01T00:00:03Z' }), turn: 'push' },
      e({ kind: 'handoff', who: 'handline.pc → human', text: 'Pick one', at: '2026-01-01T00:00:03Z' }),
      { ...e({ kind: 'request', who: 'handline.pc → handline.ui', text: 'landed  T1', at: '2026-01-01T00:00:04Z' }), forwards: 'queue' },
      { ...e({ kind: 'request', who: 'handline.pc → handline.ux', text: 'landed  T1', at: '2026-01-01T00:00:05Z' }), forwards: 'resend' },
    ],
    me: 'human',
  });
  assert.deepEqual(
    a.map((i) => [i.line, i.note, i.turnTo]),
    [
      ['handline.ui asked you', 'Which one?', 'human'],
      ['handline.ui gave the turn to handline.pc', 'Look at this', 'handline.pc'],
      ['handline.pc asked you', '', 'human'],
      ['handline.pc assigned you', 'Pick one', undefined],
      ['It reached handline.ui from the queue', 'landed  T1', undefined],
      ['Sent again to handline.ux, new holder', 'landed  T1', undefined], // local-ref-ok: a fixture
    ],
  );
});

test("the person's comment that gives the turn back is headed with whom it went to", () => {
  const comment = { id: 7, author: 'human', at: '2026-01-01T00:00:02Z', text: 'Go.' } as unknown as Parameters<
    typeof activityOf
  >[0]['comments'][number];
  const [c, ...rest] = activityOf({
    comments: [comment],
    timeline: [{ ...e({ kind: 'turn', who: 'human → handline.ui', text: '', at: '2026-01-01T00:00:02Z' }), comment: 7, turn: 'pop' }],
    me: 'human',
  });
  assert.deepEqual([c.turn, c.turnTo, rest.length], ['pop', 'handline.ui', 0]);
});

test('addressText drops a leading mention of whom the comment went to, by id or name, and keeps others', () => {
  assert.equal(addressText('@architect what is it?', ['a2', 'architect']), 'what is it?');
  assert.equal(addressText('@a2 what is it?', ['a2', 'architect']), 'what is it?');
  assert.equal(addressText('@lead ask @architect', ['a2', 'architect']), '@lead ask @architect');
  assert.equal(addressText('see @architect', ['architect']), 'see @architect');
  assert.equal(addressText('<@architect> what is it?', ['a2', 'architect']), 'what is it?');
  assert.equal(addressText('<@lead> ask', ['a2', 'architect']), '<@lead> ask');
});

const told = (agent: string) => ({ agent, request: 1, state: 'sent' as const, at: '2026-11-21T00:00:00Z' });
test("the founder's own comment is addressed to whom the daemon told, never the founder", () => {
  assert.deepEqual(toldOf({ readers: [told('human'), told('architect')] }, 'ron'), ['architect']);
  assert.deepEqual(toldOf({ readers: [told('ron')] }, 'ron'), []);
  assert.deepEqual(toldOf({}, 'ron'), []);
  assert.equal(addressText('@architect here', toldOf({ readers: [told('architect')] }, 'ron')), 'here');
});

test('whom a comment is written to comes from the daemon (Comment.to), never from its words', () => {
  type M = Parameters<typeof activityOf>[0]['comments'][number];
  const to = { id: 1, author: 'a2', at: '2026-01-01T00:00:00Z', text: '<@p1> OK?', to: 'p1' } as unknown as M;
  const plain = { id: 2, author: 'a2', at: '2026-01-01T00:00:01Z', text: '<@p1> OK?' } as unknown as M;
  const [a, b] = activityOf({ comments: [to, plain], timeline: [], me: 'p1' });
  assert.equal(a.to, 'p1');
  assert.equal(b.to, undefined);
});

test('a run row becomes a run item carrying its proposal; one without a proposal draws nothing', () => {
  const proposal = { id: 910, state: 'open', run: { command: 'ls', cwd: '/w' } };
  const run = { ...e({ kind: 'run', who: 'a1', text: 'ls', at: '2026-01-01T00:00:01Z' }), proposal } as Parameters<
    typeof activityOf
  >[0]['timeline'][number];
  const a = activityOf({ comments: [], timeline: [run, e({ kind: 'run', who: 'a1', text: 'ls', at: '2026-01-01T00:00:02Z' })] });
  assert.equal(a.length, 1);
  assert.equal(a[0].kind, 'run');
  assert.equal(a[0].proposal?.id, 910);
});

test('a later comment is marked while open and reads as plain once answered', () => {
  type M = Parameters<typeof activityOf>[0]['comments'][number];
  const m = (id: number, { later_open }: { later_open: boolean }) =>
    ({ id, task: 1, author: 'a1', at: '2026-01-01T00:00:01Z', text: 'x', later: 'human', later_open }) as M;
  const [open, answered] = activityOf({ comments: [m(1, { later_open: true }), m(2, { later_open: false })], timeline: [] });
  assert.equal(open.later, true);
  assert.equal(answered.later, undefined);
});

test("a comment carrying an agent's page keeps it, and another carries none", () => {
  const page = { agent: 'a1', source: 'browser' as const };
  const [asks, plain] = activityOf({
    comments: [
      { id: 1, task: 1, author: 'a1', at: '2026-01-01T00:00:01Z', text: 'Sign in', page },
      { id: 2, task: 1, author: 'a1', at: '2026-01-01T00:00:02Z', text: 'x' },
    ],
    timeline: [],
  });
  assert.deepEqual(asks.page, page);
  assert.equal(plain.page, undefined);
});

test('the ask row is the shown comment, else the turn event carrying the hidden comment, else none', () => {
  const shown = activityOf({
    comments: [{ id: 9, task: 1, author: 'ui', at: '2026-01-01T00:00:02Z', text: 'Ready' }],
    timeline: [e({ kind: 'turn', who: 'ui', text: 'Ready', at: '2026-01-01T00:00:02Z', comment: 9 })],
  });
  assert.equal(askRowOf(shown, 9)?.kind, 'comment');
  const hidden = activityOf({
    comments: [],
    timeline: [
      e({ kind: 'state', who: 'ui', text: 'new -> opened', at: '2026-01-01T00:00:01Z' }),
      e({ kind: 'turn', who: 'ui', text: 'Ready', at: '2026-01-01T00:00:02Z', comment: 9 }),
    ],
  });
  const row = askRowOf(hidden, 9);
  assert.equal(row?.kind, 'event');
  assert.equal(row?.comment, 9);
  assert.equal(askRowOf(hidden, 10), null);
  assert.equal(askRowOf(hidden, undefined), null);
});

import { restOfAgent } from '#src/activity.ts';

test('restOfAgent keeps the activity when the daemon did not say, and cools it when the cache is null or past', () => {
  const now = Date.parse('2026-01-01T00:10:00Z');
  assert.equal(restOfAgent('resting', undefined, now), 'resting');
  assert.equal(restOfAgent('asleep', undefined, now), 'asleep');
  assert.equal(restOfAgent('resting', null, now), 'asleep');
  assert.equal(restOfAgent('resting', '2026-01-01T00:05:00Z', now), 'asleep');
  assert.equal(restOfAgent('asleep', '2026-01-01T00:15:00Z', now), 'resting');
  assert.equal(restOfAgent('working', null, now), 'working');
});
