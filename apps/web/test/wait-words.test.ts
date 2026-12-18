import { describe, expect, it } from 'vitest';
import { markActOf } from '#src/layout/agentList.ts';
import { waitOrder, type Waited } from '#src/ui/waitWords.ts';

const w = (task: number, state: Waited['state'], acting: string | null): Waited => ({ task, state, acting, for: 1 });

describe('waitOrder', () => {
  it("names the viewer's first, then one being worked on, then any other, and the agent's own last", () => {
    const tasks = [w(2, 'queued', 'a1'), w(3, 'queued', 'a2'), w(4, 'doing', 'a3'), w(5, 'waiting', 'p1')];
    expect(waitOrder(tasks, 'p1', 'a1').map((t) => t.task)).toEqual([5, 4, 3, 2]);
  });

  it('marks the agent as the viewer’s turn when any of its tasks waits on them', () => {
    const a = { key: 'a1', name: 'a1', state: 'idle', waits_on: { tasks: [w(2, 'queued', 'a2'), w(3, 'draft', 'p1')] } };
    expect(markActOf(a, 'p1')).toBe('you');
    expect(markActOf(a, 'p2')).toBe('resting');
  });

  it('does not count a task the viewer put off as their turn, and names it after the live ones', () => {
    const off = { ...w(3, 'draft', 'p1'), later: { until: '2026-12-20T09:00:00Z' } };
    const a = { key: 'a1', name: 'a1', state: 'idle', waits_on: { tasks: [off] } };
    expect(markActOf(a, 'p1')).toBe('resting');
    expect(waitOrder([off, w(2, 'queued', 'a2'), w(4, 'queued', 'a1')], 'p1', 'a1').map((t) => t.task)).toEqual([2, 3, 4]);
  });

  it('names first a draft that can start, before a draft that waits on it', () => {
    const tasks = [{ ...w(11363, 'draft', 'p1'), blockedBy: [11965] }, w(11965, 'draft', 'p1')];
    expect(waitOrder(tasks, 'p1', 'a1').map((t) => t.task)).toEqual([11965, 11363]);
  });
});
