// On a floor of squares (walk.ts squaresOf): which squares one gets to from where, never across a wall on an edge.
import { onFloor, type Floor, type Spot } from '#src/town/walk.ts';

const SIDES = [
  [1, 0],
  [-1, 0],
  [0, 1],
  [0, -1],
] as const;

/** Whether one on square (c, r), free or not, can step onto its neighbour (dc, dr): free floor with no wall on the edge between. */
function opens({ f, c, r, dc, dr }: { f: Floor; c: number; r: number; dc: number; dr: number }): boolean {
  const [c2, r2] = [c + dc, r + dr];
  if (!onFloor(f, c2, r2) || !f.free[r2 * f.cols + c2]) return false;
  const edge = dc ? (r * f.cols + Math.min(c, c2)) * 2 : (Math.min(r, r2) * f.cols + c) * 2 + 1;
  return !f.shut?.[edge];
}

export const squareAt = (f: Floor, [x, z]: Spot) => Math.floor(z / f.cell) * f.cols + Math.floor(x / f.cell);
export const middleOf = (f: Floor, i: number): Spot => [((i % f.cols) + 0.5) * f.cell, (Math.floor(i / f.cols) + 0.5) * f.cell];

/** The squares one gets to from the square `at` is in, that one first (even when taken: one standing there steps off it), then the
 *  free ones in order of steps; none when `at` is off the floor. */
export function squaresFrom(f: Floor, at: Spot): number[] {
  const [c0, r0] = [Math.floor(at[0] / f.cell), Math.floor(at[1] / f.cell)];
  if (c0 < 0 || r0 < 0 || c0 >= f.cols || r0 >= f.rows) return [];
  const order = [r0 * f.cols + c0];
  const seen = new Set(order);
  for (let i = 0; i < order.length; i++) {
    const [c, r] = [order[i] % f.cols, Math.floor(order[i] / f.cols)];
    for (const [dc, dr] of SIDES) {
      const j = (r + dr) * f.cols + c + dc;
      if (seen.has(j) || !opens({ f, c, r, dc, dr })) continue;
      seen.add(j);
      order.push(j);
    }
  }
  return order;
}

/** How many steps each square one gets to from `at`'s takes, by square: each is reached from one already counted. */
export function stepsFrom(f: Floor, at: Spot): Map<number, number> {
  const order = squaresFrom(f, at);
  const steps = new Map(order.slice(0, 1).map((j) => [j, 0]));
  for (const i of order) for (const j of stepsOff(f, i)) if (!steps.has(j)) steps.set(j, steps.get(i)! + 1);
  return steps;
}

/** The free square fewest steps from `at`'s, its middle: `at`'s own when free, else one beside it on the same side of any wall; null
 *  when it is shut in. */
export function standOf(f: Floor, at: Spot): Spot | null {
  const i = squaresFrom(f, at).find((j) => f.free[j]);
  return i === undefined ? null : middleOf(f, i);
}

/** The free squares one on square `i`, free or not, steps onto: beside it and not across a wall. */
export const stepsOff = (f: Floor, i: number): number[] =>
  SIDES.filter(([dc, dr]) => opens({ f, c: i % f.cols, r: Math.floor(i / f.cols), dc, dr })).map(([dc, dr]) => i + dr * f.cols + dc);

/** Whether one on square `i` can step off it onto a square of `to`. */
export const stepsInto = (f: Floor, i: number, to: ReadonlySet<number>) =>
  SIDES.some(([dc, dr]) => opens({ f, c: i % f.cols, r: Math.floor(i / f.cols), dc, dr }) && to.has(i + dr * f.cols + dc));
