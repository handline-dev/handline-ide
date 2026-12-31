import { describe, expect, it } from 'vitest';
import { paneOn, reduce, walkOf, type Pane } from '#src/layout/tree.ts';

const tab = (id: string, extra = {}) => ({ id, title: id, opens: id, ...extra });
const pane = (extra: Partial<Pane> = {}): Pane => ({ kind: 'pane', id: 'p', tabs: [tab('a'), tab('b')], active: 'b', back: 'a', ...extra });

describe('Back at the first page of a tab opened from another', () => {
  it('closes it, which shows the opener again', () => {
    const action = walkOf(pane(), -1);
    expect(action).toEqual({ type: 'closeTab', pane: 'p', tab: 'b' });
    const after = reduce(pane(), action!) as Pane;
    expect(after.tabs.map((t) => t.id)).toEqual(['a']);
    expect(after.active).toBe('a');
  });
  it('steps through its own pages first', () => {
    const p = pane({ tabs: [tab('a'), tab('b', { past: [tab('x')] })] });
    expect(walkOf(p, -1)).toEqual({ type: 'step', pane: 'p', tab: 'b', by: -1 });
  });
  it('does nothing for a hand-opened tab, a gone opener, a pinned tab or Forward', () => {
    expect(walkOf(pane({ back: undefined }), -1)).toBeNull();
    expect(walkOf(pane({ back: 'gone' }), -1)).toBeNull();
    expect(walkOf(pane({ tabs: [tab('a'), tab('b', { closable: false })] }), -1)).toBeNull();
    expect(walkOf(pane(), 1)).toBeNull();
  });
});

describe('a tab opened straight on a request', () => {
  it('goes Back to the list, in the cluster it names', () => {
    for (const [opens, list] of [
      ['requests/task:1', 'requests'],
      ['@c/requests/task:1', '@c/requests'],
    ] as const) {
      const p = paneOn({ opens }, 'Requests');
      const after = reduce(p, walkOf(p, -1)!) as Pane;
      expect(after.tabs.map((t) => t.opens)).toEqual([list]);
    }
  });
  it('gives the list and a workspace page no such Back', () => {
    for (const opens of ['requests', 'ws:a/settings']) expect(walkOf(paneOn({ opens }, ''), -1)).toBeNull();
  });
});
