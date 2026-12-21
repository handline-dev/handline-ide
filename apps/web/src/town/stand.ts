// Where a thing hung on an office's floor would stand, to outline it before it is let go: on a stand of its own at the free place nearest
// to where it is held, as the daemon picks it (go/internal/office/stand.go), which has the last word.
import { OFFICE_CATALOG } from '@handline/client';
import { footprintOf, placedAt, squaresBetween, type Kind, type Rect, type Square } from '#src/town/arrange.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import type { PinKind } from '#src/town/pins.ts';
import { squareAt, squaresFrom } from '#src/town/squares.ts';
import type { Floor, Spot } from '#src/town/walk.ts';

/** The catalog kind a thing of each kind stands on. */
const STANDS: Record<PinKind, string> = { link: 'screen', page: 'screen', picture: 'easel', file: 'board' };

/** The squares of `f` that `r` covers any of. */
function under(f: Floor, r: Rect): number[] {
  const out = [];
  for (let row = Math.max(0, Math.floor(r.z0 / f.cell)); row < Math.min(f.rows, Math.ceil(r.z1 / f.cell - 1e-9)); row++)
    for (let c = Math.max(0, Math.floor(r.x0 / f.cell)); c < Math.min(f.cols, Math.ceil(r.x1 / f.cell - 1e-9)); c++)
      out.push(row * f.cols + c);
  return out;
}

/** Whether a stand on `squares` is on floor one walks to (`reached`), off the door's square (`door`) and those round it, with a square
 *  before it that one stops on. */
function opensOn({ f, squares, reached, door }: { f: Floor; squares: number[]; reached: ReadonlySet<number>; door: number }): boolean {
  const byDoor = (s: number) =>
    Math.abs((s % f.cols) - (door % f.cols)) <= 1 && Math.abs(Math.floor(s / f.cols) - Math.floor(door / f.cols)) <= 1;
  if (!squares.length || squares.some((s) => !f.free[s] || !reached.has(s) || byDoor(s))) return false;
  return squares.some((s) => !squares.includes(s + f.cols) && !f.shut?.[s * 2 + 1] && reached.has(s + f.cols));
}

/** Those after the first of one go stand beside it sooner than behind or before it, where one would hide the other. */
const BESIDE = 4;

/** A stand's place: `at`, the square its op names, and the floor it takes in whole squares, as shown. */
export type Place = { at: Square; on: Rect };

/** The places of one stand for each of `kinds`, side by side from floor point `near`: `floor` and `entry`, where one walks in the office
 *  of `layout`. `held`: floor taken by
 *  what is still on its way. One with no free place has none. */
export function placesOf({
  layout,
  floor,
  entry,
  near,
  kinds,
  held = [],
}: {
  layout: OfficeLayout;
  floor: Floor;
  entry: Spot;
  near: Spot;
  kinds: readonly PinKind[];
  held?: readonly Rect[];
}): (Place | null)[] {
  const things = [
    ...held,
    ...layout.fixed_solid.map((bounds) => footprintOf(layout, { bounds, shift: [0, 0] })),
    ...layout.pieces.filter((p) => p.solid.length).map((p) => footprintOf(layout, p)),
  ];
  // By whole squares: a board is thin enough that two on one square would hardly share any of it.
  const taken = new Set(things.flatMap((r) => under(floor, r)));
  const door = squareAt(floor, entry);
  const reached = new Set(squaresFrom(floor, entry));
  return kinds.map((k, i) => {
    const kind = OFFICE_CATALOG.find((c) => c.id === STANDS[k])!;
    const found = nearestPlace({ layout, floor, kind, near, deep: i ? BESIDE : 1 }, (squares) => {
      return opensOn({ f: floor, squares, reached, door }) && !squares.some((s) => taken.has(s));
    });
    found?.squares.forEach((s) => taken.add(s));
    return found && { at: found.at, on: aroundOf(floor, found.squares) };
  });
}

/** The floor `squares` of `f`, a block of them in order, take. */
function aroundOf(f: Floor, squares: readonly number[]): Rect {
  const [a, b] = [squares[0], squares[squares.length - 1]];
  const [x0, z0] = [(a % f.cols) * f.cell, Math.floor(a / f.cols) * f.cell];
  return { x0, z0, x1: ((b % f.cols) + 1) * f.cell, z1: (Math.floor(b / f.cols) + 1) * f.cell };
}

/** The place nearest to `near`, the stand's middle on it, where the squares it covers `fit`; null with none. `deep`: how many squares
 *  across one toward the back or the front counts as. */
function nearestPlace(
  { layout, floor: f, kind, near, deep }: { layout: OfficeLayout; floor: Floor; kind: Kind; near: Spot; deep: number },
  fit: (squares: number[]) => boolean,
): { at: Square; squares: number[] } | null {
  const first = placedAt(layout, kind, [0, 0]);
  const [col, row] = squaresBetween([(first.x0 + first.x1) / 2, (first.z0 + first.z1) / 2], near);
  const far = (i: number) => Math.hypot((i % f.cols) - col, (Math.floor(i / f.cols) - row) * deep);
  const all = Array.from({ length: f.cols * f.rows }, (_, i) => i).sort((a, b) => far(a) - far(b));
  for (const i of all) {
    const at: Square = [i % f.cols, Math.floor(i / f.cols)];
    const foot = placedAt(layout, kind, at);
    if (foot.x1 > layout.w || foot.z1 > layout.d) continue;
    const squares = under(f, foot);
    if (fit(squares)) return { at, squares };
  }
  return null;
}
