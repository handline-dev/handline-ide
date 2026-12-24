import { describe, expect, it } from 'vitest';
import { moveStatus } from '#src/town/moveStatus.ts';

const at = (stage: 'wait' | 'clone' | 'send' | 'place', done: number, total: number) => ({
  stage,
  to: 'n2',
  since: 0,
  done,
  total,
  waiting: [],
});

describe('the move status Town shows', () => {
  it('names the stage with its true count and the percent of it', () => {
    expect(moveStatus(at('wait', 3, 5), 'MacBook Air')).toEqual({
      title: 'Moving to MacBook Air',
      percent: 60,
      stage: 'Waiting for agents',
      detail: 'Waiting for agents · 3 of 5',
    });
    expect(moveStatus(at('clone', 1, 2), 'M').detail).toBe('Cloning from GitHub · 1 of 2 folders');
    expect(moveStatus(at('send', 38_000_000, 82_000_000), 'M').detail).toBe('Sending local changes · 38 of 82 MB');
    expect(moveStatus(at('place', 4, 12), 'M').detail).toBe('Putting in place · 4 of 12 worktrees');
  });

  it('shows no count or percent while the stage has no total, and never over a hundred', () => {
    expect(moveStatus(at('send', 0, 0), 'M')).toMatchObject({ percent: null, detail: 'Sending local changes' });
    expect(moveStatus(at('place', 3, 2), 'M').percent).toBe(100);
  });
});
