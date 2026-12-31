import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Methods, Node, TaskDetail } from '@handline/client';
import { taskPlaceOf } from '#src/task-place.ts';

const at = new Date();
at.setHours(14, 2, 0, 0);
const node = (id: string, name: string, over: Partial<Node> = {}) =>
  ({ id, name, online: true, person: 'p1', last_seen: null, ...over }) as Node;
const nodes = [
  node('mini', 'Mac mini', { person: 'p2' }),
  node('studio', 'Studio', { person: 'p2' }),
  node('book', "Ben's MacBook"),
  node('air', "Ben's Air", { online: false, last_seen: at.toISOString() }),
];
const places: Methods['task.places']['result'] = {
  can_move: true,
  wait_reason: null,
  shared: 'mini',
  places: [
    { node: 'mini', shared: true, logged_in: true, unavailable_reason: null },
    { node: 'studio', shared: true, logged_in: false, unavailable_reason: null },
    { node: 'book', shared: false, logged_in: true, unavailable_reason: null },
    { node: 'air', shared: false, logged_in: true, unavailable_reason: null },
  ],
};
type Task = Pick<TaskDetail, 'state' | 'device' | 'last_action'>;
const move = (over: object) =>
  ({
    id: 7,
    kind: 'task_move',
    state: 'running',
    stage: 'draining',
    target: 'mini',
    said: '',
    started_at: 1,
    ...over,
  }) as TaskDetail['last_action'];
const placeOf = (task: Partial<Task>, need?: { machine: string; vendor: string; accounts: string[]; tool_missing?: boolean }) =>
  taskPlaceOf({ task: { state: 'doing', device: 'book', ...task }, nodes, places, need, me: 'p1', tool: 'Claude' });
const line = (...a: Parameters<typeof placeOf>) => placeOf(...a)!.line;

test('a task has a place from its machine on until it ends', () => {
  assert.equal(placeOf({ device: null }), null);
  assert.equal(placeOf({ state: 'done' }), null);
  const { choices: _, ...mini } = placeOf({ device: 'mini' })!;
  assert.deepEqual(mini, { node: 'mini', device: 'Mac mini', shared: true, canMove: true, state: null, held: null, line: null });
});

test('a move says its stage, and why it did not move until a later one is done', () => {
  assert.equal(line({ last_action: move({}) })?.text, 'Moving to Mac mini · waiting for its turn to end');
  assert.equal(line({ last_action: move({ stage: 'reading' }) })?.text, 'Moving to Mac mini · checking its branch');
  const failed = move({ state: 'failed', said: 'Handline restarted during task move.' });
  assert.deepEqual(line({ last_action: failed }), {
    text: 'Did not move to Mac mini: Handline restarted during task move.',
    tone: 'wait',
    action: 'take_over',
  });
  assert.equal(line({ last_action: move({ state: 'failed' }) })?.text, 'Did not move to Mac mini');
  assert.equal(line({ last_action: move({ state: 'done' }) }), null);
});

test('an offline machine, or one that left the team, holds its task', () => {
  assert.deepEqual(line({ device: 'air' }), { text: 'Offline since 14:02, waiting', tone: 'wait', action: 'take_over' });
  assert.equal(line({ device: 'gone' })?.text, 'Offline, waiting');
});

test('a missing login shows on the machine it is missing on, when a login there would help', () => {
  const need = { machine: 'studio', vendor: 'claude', accounts: ['alpha'] };
  assert.deepEqual(line({ device: 'studio' }, need), {
    text: "Your Claude account isn't logged in here, waiting",
    tone: 'wait',
    action: 'login',
  });
  assert.equal(line({ device: 'book' }, need), null);
  assert.equal(line({ device: 'studio' }, { ...need, accounts: [] }), null);
  assert.equal(line({ device: 'studio' }, { ...need, tool_missing: true }), null);
});

test('Run on lists any shared machine, the shared ones, then the own ones that are online', () => {
  const { choices } = placeOf({ device: 'mini' })!;
  assert.deepEqual(choices, {
    shared: [
      { to: 'shared', title: 'Any shared device', shared: false, leastBusy: 'Mac mini', loginMissing: false, current: true },
      { to: 'mini', title: 'Mac mini', shared: true, leastBusy: null, loginMissing: false, current: false },
      { to: 'studio', title: 'Studio', shared: true, leastBusy: null, loginMissing: true, current: false },
    ],
    own: [{ to: 'book', title: "Ben's MacBook", shared: false, leastBusy: null, loginMissing: false, current: false }],
  });
  const marked = (device: string) => {
    const { shared, own } = placeOf({ device })!.choices;
    return [...shared, ...own].filter((c) => c.current).map((c) => c.to);
  };
  assert.deepEqual([marked('mini'), marked('studio'), marked('book'), marked('air')], [['shared'], ['studio'], ['book'], []]);
  const task: Task = { state: 'doing', device: 'book', last_action: undefined };
  const none = taskPlaceOf({ task, nodes, places: { ...places, shared: null }, need: null, me: 'p3', tool: 'Claude' })!.choices;
  assert.deepEqual([none.shared.map((c) => c.to), none.own], [['mini', 'studio'], []]);
});
