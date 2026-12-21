import { describe, expect, it } from 'vitest';
import { standOf } from '#src/town/squares.ts';
import { facingAlong } from '#src/town/poses.ts';
import { onSquare, sq, SQUARE } from '#src/town/room.ts';
import {
  floorOf,
  freeAt,
  heldStep,
  nearestTile,
  pathTo,
  reach,
  squaresOf,
  step,
  tilePath,
  tileStep,
  type Rect,
  type Spot,
} from '#src/town/walk.ts';

// A 4 x 3 m room with a table across its middle, open only along the left wall.
const floor = floorOf({ w: 4, d: 3, solid: [{ x0: 0.6, z0: 1.4, x1: 4, z1: 1.6 }] });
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
    const at = step({ floor: floor, at: [2, 1.27], dir: [1, 1], dist: 0.05 });
    expect(at[1]).toBe(1.27);
    expect(at[0]).toBeGreaterThan(2);
  });

  it('goes twice as far in the same time running, and a run is still stopped by what stands in the way', () => {
    expect(reach(2.4, 0.05, { running: false })).toBeCloseTo(0.12);
    expect(reach(2.4, 0.05, { running: true })).toBeCloseTo(0.24);
    const from: [number, number] = [2, 0.6];
    const walked = step({ floor: floor, at: from, dir: [1, 0], dist: reach(2.4, 0.05, { running: false }) });
    const ran = step({ floor: floor, at: from, dir: [1, 0], dist: reach(2.4, 0.05, { running: true }) });
    expect(ran[0] - from[0]).toBeCloseTo(2 * (walked[0] - from[0]));
    expect(step({ floor: floor, at: [2, 1.2], dir: [0, 1], dist: reach(2.4, 0.05, { running: true }) })).toEqual([2, 1.2]);
  });
});

describe('squares', () => {
  const open = floorOf({ w: 3, d: 3, solid: [], cell: 0.05, body: 0, top: 0 });
  it('walks square by square, along a side or corner to corner, from the square it stands in', () => {
    expect(tilePath({ floor: open, tile: 0.5, from: [0.1, 0.1], to: [1.3, 0.6] })).toEqual([
      [0.25, 0.25],
      [0.75, 0.25],
      [1.25, 0.75],
    ]);
  });
  it('shows its side walking corner to corner, whatever a hair of rounding says', () => {
    expect(facingAlong([-0.367, 0.367 + 1e-12], 'up')).toBe('left');
    expect(facingAlong([0.5, -0.5], 'down')).toBe('right');
    expect(facingAlong([0.1, 0.5], 'left')).toBe('down');
    expect(facingAlong([0, 0], 'up')).toBe('up');
  });
  it('steps corner to corner only with both squares round the corner free and no wall on its edges', () => {
    expect(tileStep({ floor: open, tile: 0.5, at: [0.75, 0.75], dir: [1, 1] })).toEqual([1.25, 1.25]);
    expect(tileStep({ floor: open, tile: 0.5, at: [0.75, 0.75], dir: [-1, -1] })).toEqual([0.25, 0.25]);
    // A desk on the square to the right: no corner cut past it, it goes down instead.
    const desk = floorOf({ w: 3, d: 3, solid: [{ x0: 1, z0: 0.5, x1: 1.5, z1: 1 }], cell: 0.05, body: 0, top: 0 });
    expect(tileStep({ floor: desk, tile: 0.5, at: [0.75, 0.75], dir: [1, 1] })).toEqual([0.75, 1.25]);
    // A thin wall on the edge below: it goes right instead.
    const wall = squaresOf({ w: 2, d: 2, solid: [{ x0: 0, z0: 0.94, x1: 0.5, z1: 1.06 }], tile: 0.5 });
    expect(tileStep({ floor: wall, tile: 0.5, at: [0.25, 0.75], dir: [1, 1] })).toEqual([0.75, 0.75]);
    expect(tilePath({ floor: desk, tile: 0.5, from: [0.75, 0.75], to: [1.25, 1.25] })).toEqual([
      [0.75, 0.75],
      [0.75, 1.25],
      [1.25, 1.25],
    ]);
  });
  it('goes round a wall and finds no way through a closed one', () => {
    const wall = floorOf({ w: 3, d: 3, solid: [{ x0: 1, z0: 0, x1: 1.5, z1: 2.5 }], cell: 0.05, body: 0, top: 0 });
    const path = tilePath({ floor: wall, tile: 0.5, from: [0.25, 0.25], to: [2.25, 0.25] })!;
    expect(path.at(-1)).toEqual([2.25, 0.25]);
    expect(path.every(([x, z]) => !(x > 1 && x < 1.5 && z < 2.5))).toBe(true);
    const shut = floorOf({ w: 3, d: 3, solid: [{ x0: 1, z0: 0, x1: 1.5, z1: 3 }], cell: 0.05, body: 0, top: 0 });
    expect(tilePath({ floor: shut, tile: 0.5, from: [0.25, 0.25], to: [2.25, 0.25] })).toBeNull();
  });
  it('steps one square along the larger part of a direction, and not into a blocked one', () => {
    const wall = floorOf({ w: 3, d: 3, solid: [{ x0: 1, z0: 0, x1: 1.5, z1: 3 }], cell: 0.05, body: 0, top: 0 });
    expect(tileStep({ floor: open, tile: 0.5, at: [0.3, 0.2], dir: [1, 0.4] })).toEqual([0.75, 0.25]);
    expect(tileStep({ floor: wall, tile: 0.5, at: [0.75, 0.25], dir: [1, 0] })).toBeNull();
    expect(nearestTile(wall, 0.5, [1.2, 0.3])).toEqual([0.75, 0.25]);
  });

  it('takes a square what stands covers a quarter of, and shuts the edge a thin wall runs along, which nobody crosses', () => {
    // A 2 x 1 m floor of 0.5 m squares: a desk over the first square, and a wall 0.12 m thick on the edge at x = 1, open below 0.5 m.
    const f = squaresOf({
      w: 2,
      d: 1,
      solid: [
        { x0: 0, z0: 0, x1: 0.5, z1: 0.4 },
        { x0: 0.94, z0: 0, x1: 1.06, z1: 0.5 },
      ],
      tile: 0.5,
    });
    expect([...f.free]).toEqual([0, 1, 1, 1, 1, 1, 1, 1]);
    expect(tileStep({ floor: f, tile: 0.5, at: [0.75, 0.25], dir: [1, 0] })).toBeNull();
    expect(tileStep({ floor: f, tile: 0.5, at: [0.75, 0.75], dir: [1, 0] })).toEqual([1.25, 0.75]);
    expect(tilePath({ floor: f, tile: 0.5, from: [0.75, 0.25], to: [1.25, 0.25] })).toEqual([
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

  it('passes a doorway centred on a square only through its middle square: the half squares the wall ends in stay shut', () => {
    // Two squares wide, centred on the middle of the twelfth square of a wall along x, where rounding put the left end a hair short of half.
    const gap = onSquare(sq(11) + 0.01);
    const wall = (x0: number, x1: number) => ({ x0, z0: SQUARE - 0.06, x1, z1: SQUARE + 0.06 });
    const f = squaresOf({ w: sq(16), d: sq(2), solid: [wall(0, gap - sq(1)), wall(gap + sq(1), sq(16))], tile: SQUARE });
    const down = (col: number) => tileStep({ floor: f, tile: SQUARE, at: [onSquare(sq(col)), onSquare(0)], dir: [0, 1] });
    expect([down(10), down(11), down(12)]).toEqual([null, [onSquare(sq(11)), onSquare(sq(1))], null]);
  });
});

type Turn = (r: Rect) => Rect;
describe('two keys held past an opening', () => {
  // Each of the four diagonals, past an opening in what stands along x and along z.
  const cases = [-1, 1].flatMap((x) => [-1, 1].flatMap((z) => (['x', 'z'] as const).map((wall) => ({ dir: [x, z] as Spot, wall }))));
  const T = 0.5;
  /** Walks a 7 x 7 floor with `dir` held along the line between rows 2 and 3 (columns, for a wall along z), from `off` squares before the
   *  opening's middle, column 3, till it is through; gives each square walked to as [squares past the middle, squares through]. */
  const walkIn = ({ dir, wall, off, solid }: { dir: Spot; wall: 'x' | 'z'; off: number; solid: (turn: Turn) => Rect[] }) => {
    const [along, into] = wall === 'x' ? dir : [dir[1], dir[0]];
    const swap = ([a, b]: Spot): Spot => (wall === 'x' ? [a, b] : [b, a]);
    const turn: Turn = (r) => (wall === 'x' ? r : { x0: r.z0, z0: r.x0, x1: r.z1, z1: r.x1 });
    const floor = squaresOf({ w: 7 * T, d: 7 * T, solid: solid(turn), tile: T });
    const row = into < 0 ? 3 : 2;
    let at = swap([(3 - along * off + 0.5) * T, (row + 0.5) * T]);
    let facing = swap([along, 0]);
    const walked: Spot[] = [];
    for (let i = 0; i < 4 && !walked.at(-1)?.[1]; i++)
      for (const p of heldStep({ floor, tile: T, at, dir, along: facing }) ?? []) {
        facing = [Math.sign(p[0] - at[0]), Math.sign(p[1] - at[1])];
        at = p;
        const [a, b] = swap(at);
        walked.push([(Math.floor(a / T) - 3) * along || 0, (Math.floor(b / T) - row) * into || 0]);
      }
    return walked;
  };

  it.each(cases)('turns into a doorway in a wall along $wall with $dir held, from a little past its middle too', ({ dir, wall }) => {
    // Two squares wide, centred on the middle of a square, as an office's are.
    const solid = (turn: Turn) => [
      turn({ x0: 0, z0: 3 * T - 0.06, x1: 2.5 * T, z1: 3 * T + 0.06 }),
      turn({ x0: 4.5 * T, z0: 3 * T - 0.06, x1: 7 * T, z1: 3 * T + 0.06 }),
    ];
    const from = (off: number) => walkIn({ dir, wall, off, solid }).join(' ');
    expect(from(2)).toBe('-1,0 0,0 0,1');
    expect(from(0)).toBe('0,1');
    expect(from(-1)).toBe('0,0 0,1');
    // Clear past the doorway, it goes on along the wall.
    expect(from(-2)).toBe('3,0');
  });

  it.each(cases)('turns into a gap one square wide in furniture along $wall with $dir held', ({ dir, wall }) => {
    const row = dir[wall === 'x' ? 1 : 0] < 0 ? 2 : 3;
    const solid = (turn: Turn) => [0, 4].map((c) => turn({ x0: c * T, z0: row * T, x1: (c + 3) * T, z1: (row + 1) * T }));
    expect(walkIn({ dir, wall, off: 2, solid }).join(' ')).toBe('-1,0 0,0 0,1');
    // One square deep, as the front door is, it is passed.
    const niche = (turn: Turn) => [...solid(turn), turn({ x0: 0, z0: (row === 2 ? 1 : 4) * T, x1: 7 * T, z1: (row === 2 ? 2 : 5) * T })];
    expect(walkIn({ dir, wall, off: 2, solid: niche }).join(' ')).toBe('-1,0 0,0 1,0 2,0');
  });
});
