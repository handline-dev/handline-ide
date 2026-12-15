import { describe, expect, it } from 'vitest';
import { markActOf } from '#src/layout/agentList.ts';
import { waitParts, type Waited, wordOf } from '#src/ui/waitWords.ts';

const w = (task: number, state: Waited['state'], acting: string | null): Waited => ({ task, state, acting, for: 1 });

describe('waitParts', () => {
  it('leads with what the viewer must do: the drafts of each held task, then their turns', () => {
    const tasks = [
      w(2, 'draft', 'p1'),
      w(3, 'draft', 'p1'),
      { ...w(4, 'draft', 'p1'), for: 9 },
      w(5, 'waiting', 'p1'),
      w(6, 'queued', 'a2'),
    ];
    expect(waitParts(tasks, 'p1')).toEqual({
      mine: [
        { who: null, text: 'Run 2 drafts of', tasks: [1] },
        { who: null, text: 'Run 1 draft of', tasks: [9] },
        { who: null, text: 'Your turn on', tasks: [5] },
      ],
      others: [{ who: 'a2', text: 'Up next', tasks: [6] }],
    });
  });

  it('puts one actor’s tasks of one state together', () => {
    const { mine, others } = waitParts([w(2, 'queued', 'a2'), w(3, 'doing', 'a3'), w(4, 'queued', 'a2'), w(5, 'doing', null)], 'p1');
    expect(mine).toEqual([]);
    expect(others).toEqual([
      { who: 'a2', text: 'Up next', tasks: [2, 4] },
      { who: 'a3', text: 'Doing', tasks: [3] },
      { who: null, text: 'Doing', tasks: [5] },
    ]);
  });

  it('another person’s turn is not the viewer’s; an open ask on an agent’s task is', () => {
    expect(wordOf(w(2, 'waiting', 'p2'), 'p1')).toBe('Waiting on');
    expect(waitParts([w(2, 'waiting', 'p2'), w(3, 'blocked', 'p2')], 'p1')).toEqual({
      mine: [],
      others: [{ who: 'p2', text: '', tasks: [2, 3] }],
    });
    expect(wordOf(w(2, 'doing', 'p1'), 'p1')).toBe('Your turn');
    expect(waitParts([w(2, 'waiting', 'a2')], 'p1').mine).toEqual([{ who: null, text: 'Your turn on', tasks: [2] }]);
  });

  it('marks the agent as the viewer’s turn when any of its tasks waits on them', () => {
    const a = { key: 'a1', name: 'a1', state: 'idle', waits_on: { tasks: [w(2, 'queued', 'a2'), w(3, 'draft', 'p1')] } };
    expect(markActOf(a, 'p1')).toBe('you');
    expect(markActOf(a, 'p2')).toBe('resting');
  });
});
