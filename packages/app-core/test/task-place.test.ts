import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Methods, Node, TaskDetail } from '@handline/client';
import { noRoomOf, sendOfTask, startChoicesOf, startWords, taskPlaceOf } from '#src/task-place.ts';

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
  chosen: false,
  automatic: 'mini',
  edits_may_stay: false,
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
    stage: 'wait',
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
  assert.equal(line({ last_action: move({}) })?.text, 'Moving to Mac mini · when this turn ends');
  assert.equal(line({ last_action: move({ stage: 'copying' }) })?.text, 'Moving to Mac mini');
  assert.equal(line({ last_action: move({ stage: 'starting' }) }), null);
  const failed = move({ state: 'failed', said: 'Handline restarted during the move' });
  assert.deepEqual(line({ last_action: failed }), {
    text: 'Did not move to Mac mini: Handline restarted during the move',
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

test('Run on lists Automatic, the shared machines, then the own ones, with one check', () => {
  const { choices } = placeOf({ device: 'mini' })!;
  assert.deepEqual(choices, {
    shared: [
      {
        to: 'automatic',
        title: 'Automatic',
        shared: false,
        leastBusy: 'Mac mini',
        loginMissing: false,
        current: true,
        unavailable: null,
        offline: false,
      },
      {
        to: 'mini',
        title: 'Mac mini',
        shared: true,
        leastBusy: null,
        loginMissing: false,
        current: false,
        unavailable: null,
        offline: false,
      },
      {
        to: 'studio',
        title: 'Studio',
        shared: true,
        leastBusy: null,
        loginMissing: true,
        current: false,
        unavailable: null,
        offline: false,
      },
    ],
    own: [
      {
        to: 'book',
        title: "Ben's MacBook",
        shared: false,
        leastBusy: null,
        loginMissing: false,
        current: false,
        unavailable: null,
        offline: false,
      },
      {
        to: 'air',
        title: "Ben's Air",
        shared: false,
        leastBusy: null,
        loginMissing: false,
        current: false,
        unavailable: 'Offline',
        offline: true,
      },
    ],
  });
  const marked = ([device, chosen]: [string, boolean]) => {
    const at = { ...places, chosen };
    const { shared, own } = taskPlaceOf({
      task: { state: 'doing', device },
      nodes,
      places: at,
      need: null,
      me: 'p1',
      tool: 'Claude',
    })!.choices;
    return [...shared, ...own].filter((c) => c.current).map((c) => c.to);
  };
  assert.deepEqual(
    (
      [
        ['mini', false],
        ['mini', true],
        ['book', true],
        ['air', true],
      ] as [string, boolean][]
    ).map(marked),
    [['automatic'], ['mini'], ['book'], ['air']],
  );
  const task: Task = { state: 'doing', device: 'book', last_action: undefined };
  const none = taskPlaceOf({ task, nodes, places: { ...places, automatic: null }, need: null, me: 'p3', tool: 'Claude' })!.choices;
  assert.deepEqual([none.shared.map((c) => c.to), none.own], [['automatic', 'mini', 'studio'], []]);
});

const startPlaces = {
  can_move: true,
  wait_reason: 'Mac mini is at its CPU limit',
  shared: null,
  chosen: false,
  automatic: 'studio',
  edits_may_stay: false,
  places: [
    { node: 'mine', shared: false, logged_in: true, unavailable_reason: null },
    { node: 'studio', shared: true, logged_in: false, unavailable_reason: 'Not logged in' },
    { node: 'theirs', shared: false, logged_in: true, unavailable_reason: null },
  ],
};
const startNodes = [node('mine', 'mac', { person: 'me' }), node('studio', 'Studio'), node('theirs', 'Air', { person: 'p2' })];

test("Start on keeps a device that cannot start the task, and leaves out another person's unshared one", () => {
  const { shared, own } = startChoicesOf({ places: startPlaces, nodes: startNodes, me: 'me' })!;
  assert.deepEqual(
    shared.map((c) => [c.to, c.unavailable, c.loginMissing]),
    [['studio', 'Not logged in', true]],
  );
  assert.deepEqual(
    own.map((c) => c.to),
    ['mine'],
  );
});

test('Start now is offered only for a waiting task the reader may send', () => {
  const menu = (over: object) => startChoicesOf({ places: { ...startPlaces, ...over }, nodes: startNodes, me: 'me' });
  assert.equal(menu({})?.reason, 'Mac mini is at its CPU limit');
  assert.equal(menu({ can_move: false }), null);
  assert.equal(menu({ wait_reason: null }), null);
});

test('a sent waiting task shows where it goes, and why it did not start there', () => {
  const sent = (state: 'running' | 'failed', said: string) =>
    taskPlaceOf({
      task: { state: 'queued', device: null, waiting: null, last_action: { kind: 'task_move', target: 'studio', state, said } as never },
      nodes: startNodes,
      places: startPlaces,
      need: null,
      me: 'me',
      tool: 'Claude',
    });
  assert.equal(sent('running', '')?.line?.text, 'Starting a helper');
  assert.equal(sent('failed', 'no account')?.line?.text, 'Did not start on Studio: no account');
  assert.equal(sent('failed', 'no account')?.line?.action, 'start');
});

test('the first task waiting for room is marked while the agent is on another', () => {
  const queued = [
    { id: 1, waiting: { on: 'owner' } },
    { id: 2, waiting: { on: 'full' } },
  ];
  assert.equal(noRoomOf(queued, 9)?.id, 2);
  assert.equal(noRoomOf(queued, undefined), undefined);
});

test('a done send stops being told once the task waits again', () => {
  const task = { state: 'queued', device: 'studio', waiting: null, last_action: { kind: 'task_move', target: 'studio', state: 'done' } };
  assert.ok(sendOfTask(task as never));
  assert.equal(sendOfTask({ ...task, waiting: { on: 'full' } } as never), null);
  assert.equal(sendOfTask({ ...task, device: 'mine' } as never), null);
});

test('a bar says the cause of a wait alone, with names written out', () => {
  const dir = { me: 'p1', agents: [{ key: 'a7', name: 'book', workspace: 'w' }], people: [], workspaces: [] } as never;
  assert.equal(startWords(dir, 'Mac mini is at its CPU limit. It starts by itself when it calms down.'), 'Mac mini is at its CPU limit');
  assert.equal(startWords(dir, '<@a7> is on the landing seat.'), 'book is on the landing seat');
});

test('Run on keeps a device that cannot take the task, with why: offline, or the reason read', () => {
  const rows = (device: string, studio: { unavailable_reason: string; logged_in?: boolean }) => {
    const all = [
      { node: 'mine', shared: false, logged_in: true, unavailable_reason: 'No copy of the workspace' },
      { node: 'studio', shared: true, logged_in: true, ...studio },
      { node: 'off', shared: false, logged_in: true, unavailable_reason: null },
    ];
    const at = [...startNodes, node('off', 'Air', { online: false, person: 'me' })];
    const task: Task = { state: 'doing', device, last_action: undefined };
    const { shared, own } = taskPlaceOf({
      task,
      nodes: at,
      places: { ...startPlaces, places: all },
      need: null,
      me: 'me',
      tool: 'Claude',
    })!.choices;
    return [...shared.slice(1), ...own].map((c) => [c.to, c.unavailable, c.loginMissing]);
  };
  assert.deepEqual(rows('studio', { unavailable_reason: 'No copy of the workspace' }), [
    ['studio', null, false],
    ['mine', 'No copy of the workspace', false],
    ['off', 'Offline', false],
  ]);
  assert.deepEqual(rows('mine', { unavailable_reason: 'Not logged in', logged_in: false })[0], ['studio', 'Not logged in', true]);
});

test('Run on says Offline on the device the work is on, and nothing else of it', () => {
  const air = (online: boolean) => {
    const task: Task = { state: 'doing', device: 'air', last_action: undefined };
    const all = places.places.map((p) => (p.node === 'air' ? { ...p, logged_in: false, unavailable_reason: 'Busy' } : p));
    const at = nodes.map((n) => (n.id === 'air' ? { ...n, online } : n));
    const read = { ...places, chosen: true, places: all };
    const { own } = taskPlaceOf({ task, nodes: at, places: read, need: null, me: 'p1', tool: 'Claude' })!.choices;
    const row = own.find((c) => c.to === 'air')!;
    return [row.current, row.unavailable, row.offline, row.loginMissing];
  };
  assert.deepEqual(air(false), [true, 'Offline', true, false]);
  assert.deepEqual(air(true), [true, null, false, false]);
});
