import { describe, expect, it } from 'vitest';
import { mountKey, placeOf, requestsOf, requestsRoute, sameTab, workspacePageOf, workspaceTab } from '#src/layout/address.ts';
import { opened } from '#src/layout/kinds.tsx';
import { reduce, type Node } from '#src/layout/tree.ts';
import { chosenFor, keep, type Chosen } from '#src/requests/chosen.ts';

const row = (key: string, task: number | null = 1): Chosen => ({ key, at: 0, task, cluster: '' });

describe('tab address', () => {
  it('a place is the address without its inner route', () => {
    expect(placeOf('requests/7')).toBe('requests');
    expect(placeOf('requests')).toBe('requests');
    expect(placeOf('task:3')).toBe('task:3');
    expect(placeOf('@east/requests/7')).toBe('@east/requests');
    expect(sameTab('@east/ws:w/settings', '@east/ws:w')).toBe(true);
    expect(sameTab('@east/ws:w/settings', 'ws:w')).toBe(false);
  });

  it('carries the chosen request row and gives it back', () => {
    for (const key of ['turn:task:12', 'east/decided:5', '/hr:3']) expect(requestsRoute(requestsOf(key))).toBe(key);
    expect(requestsOf(null)).toBe('requests');
    expect(requestsRoute('requests')).toBeNull();
    expect(requestsRoute('usage')).toBeNull();
  });

  it('matches a tab by its kind, not the choice in its address', () => {
    expect(mountKey('requests/turn:task:12')).toBe('requests');
    expect(sameTab('requests/turn:task:12', 'requests')).toBe(true);
    expect(sameTab('requests', 'requests/turn:task:1')).toBe(false);
  });

  it('brings up the open Requests tab with a row chosen, not a second one', () => {
    const root: Node = {
      kind: 'pane',
      id: 'p',
      active: 'a',
      tabs: [
        { id: 'a', opens: 'tasks', title: 'Tasks' },
        { id: 'b', opens: 'requests/turn:task:4', title: 'Requests' },
      ],
    };
    const after = reduce(root, { type: 'show', opens: 'requests', title: 'Requests' }) as Extract<Node, { kind: 'pane' }>;
    expect(after.active).toBe('b');
    expect(after.tabs).toHaveLength(2);
  });
});

describe('chosen request row', () => {
  it('shows the bare tab its first row, and an address its own row', () => {
    const kept = { first: row('a'), rows: [row('c', 3), row('b', 2)] };
    expect(chosenFor(kept, null, { routes: true })?.key).toBe('a');
    expect(chosenFor(kept, 'b', { routes: true })?.task).toBe(2);
    // A key this tab never kept shows what the bare tab shows, so the row shown is the one kept and stays once answered.
    expect(chosenFor(kept, 'gone', { routes: true })?.key).toBe('a');
    expect(chosenFor(kept, null, { routes: false })?.key).toBe('c');
  });

  it('keeps the latest rows, newest first, each once', () => {
    let rows: Chosen[] = [];
    for (let i = 0; i < 30; i++) rows = keep(rows, row(`r${i % 25}`));
    expect(rows).toHaveLength(20);
    expect(rows[0].key).toBe('r4');
    expect(new Set(rows.map((r) => r.key)).size).toBe(20);
  });
});

it('a workspace address keeps its tab, and is the same place either way', () => {
  expect(workspaceTab(workspacePageOf('w', 'settings'))).toBe('settings');
  expect(workspaceTab(workspacePageOf('w', 'overview'))).toBe('overview');
  expect(placeOf('ws:w/settings')).toBe('ws:w');
  expect(opened('ws:w/settings', 'ws')).toBe('w');
});
