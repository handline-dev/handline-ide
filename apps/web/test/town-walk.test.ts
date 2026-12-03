import { describe, expect, it } from 'vitest';
import { standOf } from '#src/town/squares.ts';
import { floorOf, freeAt, nearestTile, pathTo, reach, squaresOf, step, tilePath, tileStep } from '#src/town/walk.ts';

// A 4 x 3 m room with a table across its middle, open only along the left wall.
const floor = floorOf(4, 3, [{ x0: 0.6, z0: 1.4, x1: 4, z1: 1.6 }]);
const on = (path: [number, number][], from: [number, number]) =>
  path.every((to, i) => {
    const a = i ? path[i - 1] : from;
    return Array.from(
      { length: 20 },
      (_, k) => [a[0] + ((to[0] - a[0]) * k) / 20, a[1] + ((to[1] - a[1]) * k) / 20] as [number, number],
    ).every((p) => freeAt(floor, p));
  });

describe('walking in an office', () => {
  it('keeps clear of furniture and the walls', () => {
    expect(freeAt(floor, [2, 1.5])).toBe(false);
    expect(freeAt(floor, [2, 1.3])).toBe(false); // within a body's width of the table
    expect(freeAt(floor, [0.05, 1])).toBe(false);
    expect(freeAt(floor, [2, 1])).toBe(true);
  });

  it('walks round the table to a spot behind it, along free floor', () => {
    const from: [number, number] = [3, 0.8];
    const path = pathTo(floor, from, [3, 2.4]);
    expect(path).not.toBeNull();
    expect(path?.at(-1)).toEqual([3, 2.4]);
    expect(Math.min(...(path ?? []).map((p) => p[0]))).toBeLessThan(0.6);
    expect(on(path ?? [], from)).toBe(true);
  });

  it('walks to the nearest free spot when the click lands on furniture', () => {
    const path = pathTo(floor, [2, 0.8], [2, 1.5]);
    expect(path && freeAt(floor, path.at(-1) ?? [0, 0])).toBe(true);
  });

  it('slides along what a held key walks into', () => {
    const at = step(floor, [2, 1.27], [1, 1], 0.05);
    expect(at[1]).toBe(1.27);
    expect(at[0]).toBeGreaterThan(2);
  });

  it('goes twice as far in the same time running, and a run is still stopped by what stands in the way', () => {
    expect(reach(2.4, 0.05, { running: false })).toBeCloseTo(0.12);
    expect(reach(2.4, 0.05, { running: true })).toBeCloseTo(0.24);
    const from: [number, number] = [2, 0.6];
    const walked = step(floor, from, [1, 0], reach(2.4, 0.05, { running: false }));
    const ran = step(floor, from, [1, 0], reach(2.4, 0.05, { running: true }));
    expect(ran[0] - from[0]).toBeCloseTo(2 * (walked[0] - from[0]));
    expect(step(floor, [2, 1.2], [0, 1], reach(2.4, 0.05, { running: true }))).toEqual([2, 1.2]);
  });
});

describe('squares', () => {
  const open = floorOf(3, 3, [], { cell: 0.05, body: 0, top: 0 });
  it('walks square by square, up, down, left or right, from the square it stands in', () => {
    expect(tilePath(open, 0.5, [0.1, 0.1], [1.3, 0.6])).toEqual([
      [0.25, 0.25],
      [0.75, 0.25],
      [1.25, 0.25],
      [1.25, 0.75],
    ]);
  });
  it('goes round a wall and finds no way through a closed one', () => {
    const wall = floorOf(3, 3, [{ x0: 1, z0: 0, x1: 1.5, z1: 2.5 }], { cell: 0.05, body: 0, top: 0 });
    const path = tilePath(wall, 0.5, [0.25, 0.25], [2.25, 0.25])!;
    expect(path.at(-1)).toEqual([2.25, 0.25]);
    expect(path.every(([x, z]) => !(x > 1 && x < 1.5 && z < 2.5))).toBe(true);
    const shut = floorOf(3, 3, [{ x0: 1, z0: 0, x1: 1.5, z1: 3 }], { cell: 0.05, body: 0, top: 0 });
    expect(tilePath(shut, 0.5, [0.25, 0.25], [2.25, 0.25])).toBeNull();
  });
  it('steps one square along the larger part of a direction, and not into a blocked one', () => {
    const wall = floorOf(3, 3, [{ x0: 1, z0: 0, x1: 1.5, z1: 3 }], { cell: 0.05, body: 0, top: 0 });
    expect(tileStep(open, 0.5, [0.3, 0.2], [1, 0.4])).toEqual([0.75, 0.25]);
    expect(tileStep(wall, 0.5, [0.75, 0.25], [1, 0])).toBeNull();
    expect(nearestTile(wall, 0.5, [1.2, 0.3])).toEqual([0.75, 0.25]);
  });

  it('takes a square what stands covers a quarter of, and shuts the edge a thin wall runs along, which nobody crosses', () => {
    // A 2 x 1 m floor of 0.5 m squares: a desk over the first square, and a wall 0.12 m thick on the edge at x = 1, open below 0.5 m.
    const f = squaresOf(
      2,
      1,
      [
        { x0: 0, z0: 0, x1: 0.5, z1: 0.4 },
        { x0: 0.94, z0: 0, x1: 1.06, z1: 0.5 },
      ],
      0.5,
    );
    expect([...f.free]).toEqual([0, 1, 1, 1, 1, 1, 1, 1]);
    expect(tileStep(f, 0.5, [0.75, 0.25], [1, 0])).toBeNull();
    expect(tileStep(f, 0.5, [0.75, 0.75], [1, 0])).toEqual([1.25, 0.75]);
    expect(tilePath(f, 0.5, [0.75, 0.25], [1.25, 0.25])).toEqual([
      [0.75, 0.25],
      [0.75, 0.75],
      [1.25, 0.75],
      [1.25, 0.25],
    ]);
    // One on the taken square beside the wall gets up onto its own side, though the square across the wall is nearer.
    f.free[1] = 0;
    expect(standOf(f, [0.9, 0.25])).toEqual([0.75, 0.75]);
    expect(standOf(f, [1.25, 0.75])).toEqual([1.25, 0.75]);
  });
});
