import { expect, test } from 'vitest';
import { goneTabs, leftKeys } from '#src/layout/goneTabs.ts';
import { pane } from '#src/layout/tree.ts';

test("a deleted agent's and workspace's tabs are found, another cluster's and a page's are not", () => {
  const p = pane([
    { id: 't1', title: 'a chat', opens: 'chat:w1.ada' },
    { id: 't2', title: 'b chat', opens: 'chat:w2.bo' },
    { id: 't3', title: 'b settings', opens: 'agent:w2.bo' },
    { id: 't4', title: 'w2', opens: 'ws:w2' },
    { id: 't5', title: 'Tasks', opens: 'tasks' },
    { id: 't6', title: 'New tab' },
    { id: 't7', title: 'c chat', opens: '@c1/chat:w2.bo' },
  ]);
  expect(goneTabs(p, new Set(['w2.bo', 'w2']))).toEqual(['t2', 't3', 't4']);
});

test('only what left the lists is gone: a first read and a key never listed close nothing', () => {
  expect([...leftKeys(null, new Set(['w1']))]).toEqual([]);
  expect([...leftKeys(new Set(['w1', 'w1.ada']), new Set(['w1', 'w9.new']))]).toEqual(['w1.ada']);
});
