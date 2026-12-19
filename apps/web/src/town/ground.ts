// What the founder walks on in a drawn room, an office or the city: the room's footprints as a walk grid, and the camera's sums both ways.
import { Vector3 } from 'three';
import type { Ground } from '#src/town/founder.tsx';
import type { Person } from '#src/town/model.ts';
import type { Room } from '#src/town/room.ts';
import type { Seen } from '#src/town/scene3d.ts';
import { middleOf, squareAt, squaresFrom, stepsFrom, stepsInto, stepsOff } from '#src/town/squares.ts';
import { floorOf, squaresOf, type Floor, type Grid, type Rect, type Spot } from '#src/town/walk.ts';
import { FIGURE_TALL } from '#src/town/poses.ts';
import { SHEET } from '#src/town/sheet.ts';

/** The founder's walk, the same in an office and in the city: metres a second, and metres between the two feet frames. */
export const PACE = { speed: 2.4, stride: 0.2 } as const;

/** `speed` in metres a second and `stride` between the two feet frames; `grid` the walk grid's step and margins (an office's when left out);
 *  `floor`, when already made, the walk grid itself. */
export function groundOf(
  frame: Pick<Seen, 'camera' | 'w' | 'h' | 'toPixel'> & { solid?: Seen['solid'] },
  room: Pick<Room, 'w' | 'd' | 'entry' | 'personPx'>,
  walk: { speed: number; stride: number; grid?: Grid; tile?: number; floor?: Floor },
): Ground {
  const camera = frame.camera;
  const toCamera = camera.matrixWorldInverse;
  // On the floor the picture is the camera's own projection, so a pixel's ray meets the floor where that pixel shows it.
  const toFloor = (px: number, py: number): Spot => {
    const p = new Vector3((px / frame.w) * 2 - 1, 1 - (py / frame.h) * 2, 0.5).unproject(camera).sub(camera.position);
    const t = -camera.position.y / p.y;
    return [camera.position.x + t * p.x, camera.position.z + t * p.z];
  };
  return {
    floor: walk.floor ?? floorOf({ w: room.w, d: room.d, solid: frame.solid ?? [], ...walk.grid }),
    entry: room.entry,
    speed: walk.speed,
    stride: walk.stride,
    tile: walk.tile,
    toPixel: frame.toPixel,
    toFloor,
    depthOf: (x, y, z) => -new Vector3(x, y, z).applyMatrix4(toCamera).z,
    // In an office a person stands as tall as an agent's figure drawn one picture pixel to a pixel of its sheet.
    sprite: (room.personPx ?? FIGURE_TALL) / SHEET.walk,
  };
}

/** How far round a standing person the founder keeps, in metres: enough to take its square. */
const PERSON_R = 0.1;

/** `room` with whoever stands on a free square's middle of its own, and each such person solid, so the founder
 *  walks round them as round furniture. Those come from another office stand in a row along the front wall, as many as fit there:
 *  the rest are told on the first one's tag. */
export function onSquares(room: Room, solid: readonly Rect[], tile: number): { room: Room; solid: Rect[] } {
  const floor = squaresOf({ w: room.w, d: room.d, solid, tile });
  const people: Rect[] = [];
  const taken: number[] = [];
  const fits = lineSquares(floor, room.entry, solid);
  const left = new Set<string>();
  const placed = room.places.map((p) => {
    if (p.how !== 'door') return p;
    const i = squareFor({ floor, entry: room.entry, at: [p.x, p.z], taken, fits: p.person.visit ? fits : undefined });
    if (i === null) {
      if (p.person.visit) left.add(p.person.key);
      return p;
    }
    taken.push(i);
    const at = middleOf(floor, i);
    people.push({ x0: at[0] - PERSON_R, z0: at[1] - PERSON_R, x1: at[0] + PERSON_R, z1: at[1] + PERSON_R });
    return { ...p, x: at[0], z: at[1] };
  });
  return { room: left.size ? withoutLeft({ ...room, places: placed }, left) : { ...room, places: placed }, solid: [...solid, ...people] };
}

/** `room` without the visitors `left`, its first visitor's tag telling them as more waiting. */
function withoutLeft(room: Room, left: ReadonlySet<string>): Room {
  const more = (p: Person): Person =>
    p.visit?.more !== undefined ? { ...p, visit: { ...p.visit, more: (p.visit.more ?? 0) + left.size } } : p;
  return {
    ...room,
    people: room.people.filter((p) => !left.has(p.key)).map(more),
    places: room.places.filter((p) => !left.has(p.person.key)).map((p) => ({ ...p, person: more(p.person) })),
  };
}

/** How far in from a square's edges something standing must reach to keep one in line off it: a wall on the edge reaches in less. */
const CLEAR_IN = 0.08;

/** Whether a square has room in the line by the door: on the first row inside it, walked to straight along that row (so with no wall
 *  between), and nothing standing on it, small as a coat stand. Measured before anyone stands, so one in line does not put the next
 *  square of it out of reach. */
function lineSquares(floor: Floor, entry: Spot, solid: readonly Rect[]): (i: number) => boolean {
  const door = squareAt(floor, entry);
  const steps = stepsFrom(floor, entry);
  const row = (i: number) => Math.floor(i / floor.cols);
  const clear = (i: number) => {
    const [x0, z0] = [(i % floor.cols) * floor.cell + CLEAR_IN, row(i) * floor.cell + CLEAR_IN];
    const [x1, z1] = [x0 + floor.cell - 2 * CLEAR_IN, z0 + floor.cell - 2 * CLEAR_IN];
    return !solid.some((r) => r.x0 < x1 && r.x1 > x0 && r.z0 < z1 && r.z1 > z0);
  };
  // The first row inside: the door's own, or the one above it where the door stands in the front wall's gap.
  const up = stepsOff(floor, door).some((j) => row(j) === row(door)) ? 0 : 1;
  const across = (i: number) => Math.abs((i % floor.cols) - (door % floor.cols)) + up;
  // As many steps as squares across and up: straight along the first row, with nothing in the way.
  return (i) => steps.get(i) === across(i) && clear(i);
}

/** The square nearest `at` one more person can stand on and take: one gets to it from the door, and taken it shuts nobody off, neither
 *  a square of the floor nor a person already standing from the way out; null when there is none. With `fits`, only a square it takes,
 *  by straight distance alone. */
function squareFor({
  floor,
  entry,
  at,
  taken,
  fits,
}: {
  floor: Floor;
  entry: Spot;
  at: Spot;
  taken: readonly number[];
  fits?: (i: number) => boolean;
}): number | null {
  const door = squareAt(floor, entry);
  const open = (from: number[]) => new Set(from.filter((j) => floor.free[j]));
  const before = open(squaresFrom(floor, entry));
  // Without `fits`, fewest steps from `at` first, so a wall between counts; then, for what cannot be walked to from there, straight distance.
  const steps = new Map(squaresFrom(floor, at).map((j, k) => [j, k]));
  const far = (i: number) => Math.hypot(middleOf(floor, i)[0] - at[0], middleOf(floor, i)[1] - at[1]);
  const walked = (i: number) => (fits ? 0 : (steps.get(i) ?? Infinity));
  const rank = (a: number, b: number) => walked(a) - walked(b) || far(a) - far(b) || a - b;
  for (const i of [...before].filter((j) => j !== door && (fits?.(j) ?? true)).sort(rank)) {
    floor.free[i] = 0;
    const after = open(squaresFrom(floor, entry));
    if (after.size === before.size - 1 && [...taken, i].every((t) => stepsInto(floor, t, after))) return i;
    floor.free[i] = 1;
  }
  return null;
}
