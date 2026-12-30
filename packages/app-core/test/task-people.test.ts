import { test } from 'node:test';
import assert from 'node:assert/strict';
import { assignGroups, taskParties, involved } from '#src/task-people.ts';

const team = [
  { key: 'boss', workspace: 'w1' },
  { key: 'pc', workspace: 'w2' },
  { key: 'mobile', workspace: 'w1' },
  { key: 'rev', workspace: 'w1' },
  { key: 'pc-sub', workspace: 'w2' },
  { key: 'pc-sub2', workspace: 'w2' },
  { key: 'pc-sub3', workspace: 'w1' },
  { key: 'far', workspace: 'w3' },
];
const task = {
  from: 'boss',
  to: 'pc',
  events: [
    { at: '2026-10-01T10:00:00Z', agent: 'pc', actor: null },
    { at: '2026-10-03T10:00:00Z', agent: 'rev', actor: { kind: 'agent', name: 'sys' } },
    { at: '2026-10-02T10:00:00Z', agent: 'mobile', actor: { kind: 'user', name: 'human' } },
  ],
};

test("the picker lists who acted most recent first, then the holder's and opener's workspaces by name, then the rest by name", () => {
  const g = assignGroups(task, team, { me: 'me' });
  assert.deepEqual(
    g.map((x) => x.key),
    ['acted', 'near', 'rest'],
  );
  assert.deepEqual(g[0].names, ['rev', 'mobile', 'boss']);
  assert.deepEqual(g[1].names, ['pc-sub', 'pc-sub2', 'pc-sub3']);
  assert.deepEqual(g[2].names, ['far']);
});

test('the holder, the viewer and the system never appear, and an empty group is left out', () => {
  const all = assignGroups(task, [...team, { key: 'me', workspace: 'w2' }, { key: 'sys', workspace: 'w2' }], { me: 'me' }).flatMap(
    (g) => g.names,
  );
  for (const n of ['pc', 'me', 'sys']) assert.ok(!all.includes(n));
  assert.deepEqual(
    assignGroups({ ...task, events: [] }, [{ key: 'a', workspace: 'w9' }], { me: 'me' }).map((g) => g.key),
    ['rest'],
  );
});

test("the workspace's list is short: only the first few by name, the rest come after", () => {
  const many = [
    { key: 'boss', workspace: 'w1' },
    ...Array.from({ length: 10 }, (_, i) => ({ key: `k${String(i).padStart(2, '0')}`, workspace: 'w1' })),
  ];
  const t = { from: 'boss', to: 'boss', events: [] };
  const g = assignGroups(t, many, { me: 'me' });
  assert.equal(g.find((x) => x.key === 'near')!.names.length, 6);
  assert.equal(g.find((x) => x.key === 'rest')!.label, 'Other workspaces');
  assert.equal(g.find((x) => x.key === 'rest')!.names.length, 4);
});

test('the people a task names, latest first', () => {
  assert.deepEqual(involved(task), ['rev', 'mobile', 'human', 'pc', 'boss']);
});

test('a seat is never a choice: its work counts as its agent, and a task it holds marks its agent as the holder', () => {
  const seats: Record<string, string> = { 'pc-2': 'pc', 'rev-2': 'rev' };
  const held = { ...task, to: 'pc-2', events: [...task.events, { at: '2026-10-04T10:00:00Z', agent: 'rev-2', actor: null }] };
  const g = assignGroups(held, team, { me: 'me', own: (k) => seats[k] ?? k });
  const all = g.flatMap((x) => x.names);
  for (const n of ['pc', 'pc-2', 'rev-2']) assert.ok(!all.includes(n));
  assert.deepEqual(g[0].names, ['rev', 'mobile', 'boss']);
});

test("a task's parties are who acts, its turns, holder, asker, opener, hands and writers, each once", () => {
  const t = {
    acting: 'worker',
    turns: [{ agent: 'first' }, { agent: 'last' }],
    to: 'holder',
    asker: 'holder',
    from: 'opener',
    timeline: [
      { kind: 'handoff', who: 'earlier → holder' },
      { kind: 'run', who: 'runner' },
    ],
    comments: [{ author: 'old' }, { author: 'new' }],
  } as unknown as Parameters<typeof taskParties>[0];
  assert.deepEqual(taskParties(t), ['worker', 'last', 'first', 'holder', 'opener', 'earlier', 'new', 'old']);
});
