import { describe, expect, it } from 'vitest';
import { signBlocks, type Lettering, type GroupSign } from '#src/town/groupSigns.ts';
import { WALL_H } from '#src/town/room.ts';

// A letter 10 dots wide, its one run along the second row; a wall 100 picture pixels to a metre across and 50 up.
const letters: Lettering = {
  width: (t) => t.length * 10,
  dots: (t) => ({ w: t.length * 10, h: 18, runs: [{ x: 0, y: 1, n: t.length * 10 }] }),
};
const view = { toPixel: (x: number, y: number, z: number): [number, number] => [x * 100, 300 - y * 50 + z] };
const sign = (over: Partial<GroupSign>): GroupSign => ({ text: 'Core', mid: 2, w: 1.5, z: 0, rug: [150, 178, 228], ...over });
const across = (b: { from: number[]; to: number[] }) => Math.round((b.to[0] - b.from[0]) * 100);

describe('signBlocks', () => {
  it('draws each dot of a name a picture pixel big, in the middle of its board', () => {
    const [edge, board, run] = signBlocks([sign({})], view, letters);
    expect(across(run)).toBe(40);
    expect((run.to[1] - run.from[1]) * 50).toBeCloseTo(1);
    for (const b of [edge, board, run]) expect((b.from[0] + b.to[0]) / 2).toBeCloseTo(2);
    expect(edge.to[1]).toBeGreaterThan(WALL_H);
    expect(edge.from[1]).toBeLessThan(WALL_H);
  });

  it('cuts a name wider than its room, its sign inside it', () => {
    const [edge, , run] = signBlocks([sign({ text: 'Mobile applications' })], view, letters);
    expect(across(edge)).toBeLessThanOrEqual(150);
    expect(across(run)).toBe(130);
  });
});
