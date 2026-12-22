import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { PendingRequest } from '@handline/client';
import { bulkNames, bulkOf, pickGroup, refusalLine, pickAllState, turnRow, turnsCounted, type Picked } from '#src/requests-pick.ts';

const turn = (over: Partial<PendingRequest> = {}): PendingRequest =>
  ({ source: 'task', id: '1', task: 1, items: [], ...over }) as unknown as PendingRequest;

test('an action names the rows it acts on by their kind', () => {
  const rows = [turnRow(turn({ id: 'q', task: 8, kind: 'ask' })), turnRow(turn({ id: 'r', task: 9, kind: 'ask' }))];
  assert.equal(bulkNames(bulkOf(rows, new Set([8]))).giveBack, 'Give 1 turn back');
  assert.equal(turnsCounted([turn({ kind: 'ask' }), turn({ kind: 'ask' })]), '2 questions');
  assert.equal(turnsCounted([turn({ kind: 'ask' }), turn({ kind: 'allow' })]), '2 items');
});

test('two rows of one task write once, for both rows', () => {
  const turns: Picked[] = [
    { key: 'x', p: turn({ id: '1', task: 9 }) },
    { key: 'y', p: turn({ source: 'comment', id: '2', task: 9 }) },
  ];
  assert.deepEqual(bulkOf(turns, new Set([9])).giveBack, [{ keys: ['x', 'y'], task: 9 }]);
});

test('a turn is given back only when the founder holds its top turn', () => {
  const rows: Picked[] = [{ key: 'x', p: turn({ task: 9 }) }];
  assert.deepEqual(bulkOf(rows, new Set()).giveBack, []);
  assert.deepEqual(bulkOf(rows, new Set([9])).giveBack, [{ keys: ['x'], task: 9 }]);
});

test('the select-all box follows the rows shown, not rows picked and gone', () => {
  const [a, b] = [turnRow(turn({ id: 'a' })), turnRow(turn({ id: 'b' }))] as [Picked, Picked];
  const picked = (...xs: Picked[]) => new Map(xs.map((x) => [x.key, x]));
  assert.equal(pickAllState([a, b], picked()), 'none');
  assert.equal(pickAllState([a, b], picked(a)), 'some');
  assert.equal(pickAllState([a, b], picked(a, b)), 'all');
  assert.equal(pickAllState([a], picked(b)), 'none');
});

test('a refusal for open sub-tasks reads as one line naming the first to open; any other is kept as it came', () => {
  assert.deepEqual(refusalLine('task T3890 still has open child tasks (T4071, T4072) - deal with them first'), {
    text: 'T3890 has open sub-tasks (T4071, T4072)', // local-ref-ok: a fixture
    open: 4071,
  });
  assert.deepEqual(refusalLine('not found'), { text: 'not found', open: null });
});

test('proposals are picked apart from the rest and answered together', () => {
  const hr = [
    turnRow(turn({ source: 'proposal', id: '41', task: null, kind: 'allow' })),
    turnRow(turn({ source: 'proposal', id: '42', task: null, kind: 'allow' })),
  ];
  const task = turnRow(turn({ id: 't', task: 9, kind: 'ask' }));
  assert.deepEqual([...hr, task].map(pickGroup), ['proposal', 'proposal', 'other']);
  const b = bulkOf(hr, new Set());
  assert.deepEqual(
    b.answer.map((x) => x.proposal),
    [41, 42],
  );
  assert.equal(bulkNames(b).allow, 'Allow 2');
  assert.equal(bulkOf([task], new Set([9])).answer.length, 0);
  assert.deepEqual(
    bulkOf(hr, new Set(), new Set([41])).answer.map((x) => x.proposal),
    [42],
  );
});
