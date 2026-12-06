import { describe, expect, it } from 'vitest';
import type { Pane } from '#src/layout/tree.ts';
import type { Step } from '#src/layout/nav.ts';
import { MAX_STEPS, canMove, move, push, remap, rewrite, start } from '#src/layout/steps.ts';

const walk = (...steps: string[]) => steps.slice(1).reduce((s, x) => push(s, x), start(steps[0]));

describe('the steps Back and Forward walk', () => {
  it('pushes, rewrites, goes back and forward, and stops at the ends', () => {
    let s = walk('a', 'b', 'c');
    expect(s).toEqual({ list: ['a', 'b', 'c'], at: 2 });
    s = rewrite(s, 'C');
    expect(s.list).toEqual(['a', 'b', 'C']);
    expect(canMove(s, 1)).toBe(false);
    for (const _ of [1, 2, 3]) s = move(s, -1);
    expect(s.at).toBe(0);
    expect(canMove(s, -1)).toBe(false);
    expect(move(s, 1).at).toBe(1);
  });
  it('drops the forward steps on a push after Back, and a push equal to where it is adds nothing', () => {
    const back = move(walk('a', 'b', 'c'), -1);
    const s = push(back, 'd');
    expect(s).toEqual({ list: ['a', 'b', 'd'], at: 2 });
    expect(push(s, 'd')).toEqual(s);
  });
  it('keeps at most the last steps', () => {
    const s = walk(...Array.from({ length: MAX_STEPS + 5 }, (_, i) => `s${i}`));
    expect(s.list).toHaveLength(MAX_STEPS);
    expect(s.list[0]).toBe('s5');
    expect(s.at).toBe(MAX_STEPS - 1);
  });
  it('a close takes a tab out of every step and merges the steps then equal, keeping the place', () => {
    const s = move(walk('a', 'ax', 'b', 'bx', 'c'), -1);
    const closed = remap(s, (x) => x.replace('x', ''));
    expect(closed).toEqual({ list: ['a', 'b', 'c'], at: 1 });
  });
});

it('a close that leaves an Empty tab in each step merges them, though each Empty tab has its own id', async () => {
  const { showsSame } = await import('#src/layout/nav.ts');
  const { dropTabs } = await import('#src/layout/tree.ts');
  const tasks: Pane = { kind: 'pane', id: 'p', tabs: [{ id: 't', title: 'Tasks', opens: 'tasks' }], active: 't' };
  const s = push(start<Step>({ layout: tasks }), {
    layout: { ...tasks, tabs: [...tasks.tabs, { id: 'r', title: 'Requests', opens: 'requests' }], active: 'r' },
  });
  const closed = remap(s, (x) => ({ ...x, layout: dropTabs(x.layout, new Set(['t', 'r'])) }), showsSame);
  expect(closed.list).toHaveLength(1);
});
