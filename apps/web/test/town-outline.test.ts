import { describe, expect, it } from 'vitest';
import { outlineDots } from '#src/town/outline.ts';

/** An image of `w` by `h` with a solid rectangle from (x0, y0) to (x1, y1), exclusive. */
const rect = (w: number, h: number, [x0, y0, x1, y1]: number[]) =>
  Array.from({ length: w * h }, (_, i) => (i % w >= x0 && i % w < x1 && Math.floor(i / w) >= y0 && Math.floor(i / w) < y1 ? 255 : 0));

describe('outlineDots', () => {
  it('dots every other cell of the ring just outside the figure, corners included', () => {
    // A 2 by 2 cell figure in a 6 by 6 cell grid: its ring is the 12 cells round it, every other one dotted.
    const dots = outlineDots({ alpha: rect(12, 12, [4, 4, 8, 8]), w: 12, h: 12, step: 2 });
    expect(dots).toHaveLength(6);
    for (const [x, y] of dots) {
      expect((x + y) % 2).toBe(0);
      const between = (v: number, lo: number, hi: number) => v >= lo && v <= hi;
      expect(between(x, 1, 4) && between(y, 1, 4) && !(between(x, 2, 3) && between(y, 2, 3))).toBe(true);
    }
  });

  it('counts a cell in the figure when half its pixels are, and an empty image has no outline', () => {
    // Half of cell (1, 1) is in: it is figure, not ring.
    const half = outlineDots({ alpha: rect(6, 6, [2, 2, 3, 4]), w: 6, h: 6, step: 2 });
    expect(half.some(([x, y]) => x === 1 && y === 1)).toBe(false);
    expect(half).toContainEqual([0, 0]);
    expect(outlineDots({ alpha: rect(6, 6, [0, 0, 0, 0]), w: 6, h: 6, step: 2 })).toEqual([]);
  });
});
