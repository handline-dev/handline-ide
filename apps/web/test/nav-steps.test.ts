import { describe, expect, it } from 'vitest';
import { MAX_STEPS, canMove, move, push, start } from '#src/layout/steps.ts';

const walk = (...steps: string[]) => steps.slice(1).reduce((s, x) => push(s, x), start(steps[0]));

describe('the steps Back and Forward walk', () => {
  it('pushes, rewrites, goes back and forward, and stops at the ends', () => {
    let s = walk('a', 'b', 'c');
    expect(s).toEqual({ list: ['a', 'b', 'c'], at: 2 });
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
});
