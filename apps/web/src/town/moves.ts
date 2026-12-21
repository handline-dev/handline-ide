// How the people of an office get from one place to another: each has a seat (where it is drawn: a desk chair, a sofa, by the door) and the
// free squares beside it it gets up to; when its seat changes it walks up from the old one, along the floor and down into the new one.
// One coming in or going away walks through the door. Nobody walks through a wall: with no way to its place, one is there at once.
import { deskIn } from '#src/town/people.ts';
import { AHEAD } from '#src/town/poses.ts';
import { MY_DESK, onSquare, seatName, SQUARE, type Place, type Room } from '#src/town/room.ts';
import { middleOf, squareAt, standOf, stepsOff } from '#src/town/squares.ts';
import { freeAt, through, tilePath, type Floor, type Spot } from '#src/town/walk.ts';

/** Where a person is: `id` names the place (room.ts seatName); `at` is where its figure is on the floor, `sides` the free floor it gets
 *  up to and sits down from, any one of them; `beside`, the squares either side of a table chair, which a walk to it or from it keeps
 *  off where it can, so it never walks past the chair to come back to it. */
export type Seat = { id: string; at: Spot; sides: Spot[]; beside?: Spot[] };
/** The door from inside: `inside` the floor just within it, `out` the doorway, where one coming or going is behind the door. */
export type Door = { inside: Spot; out: Spot };
/** A person whose seat changed: from where to where, null for out of the door. */
export type Change = { key: string; from: Seat | null; to: Seat | null };

/** How far in front of a sofa one stands up, clear of its front. */
const SOFA_UP = 0.45;

/** The free squares one steps onto off the squares under a chair, never across a wall: behind it, or beside it in its own row (its
 *  desk's are taken). */
function offChair(floor: Floor, under: Spot[]): Spot[] {
  const own = [...new Set(under.map((p) => squareAt(floor, p)))];
  return [...new Set(own.flatMap((i) => stepsOff(floor, i)))].map((j) => middleOf(floor, j));
}

/** A seat and where one gets up to from it: a desk chair stands across two squares, and one gets out of it onto any free square beside
 *  them, behind or alongside, the one on the way taken. */
export function seatOf(place: Omit<Place, 'person'>, floor: Floor): Seat {
  const at: Spot = [place.x, place.z];
  const id = seatName(place);
  // The middle of the free square nearest, on the same side of any wall, as everyone stands on one.
  const free = (p: Spot) => standOf(floor, p) ?? p;
  if (place.how === 'desk') {
    const row = onSquare(place.z);
    const sides = offChair(floor, [
      [place.x - SQUARE / 2, row],
      [place.x + SQUARE / 2, row],
    ]);
    // Shut in, it gets up behind the chair: behind one facing the camera, before one facing its screen.
    const z = row + (place.down ? -SQUARE : SQUARE);
    return { id, at, sides: sides.length ? sides : [free([place.x - SQUARE / 2, z]), free([place.x + SQUARE / 2, z])] };
  }
  // From a table's far chair backwards onto the square just behind it, away from the table; off a sofa forwards, the way it faces.
  const [fx, fz] = AHEAD[place.facing ?? 'down'];
  const up: Spot =
    place.how === 'door'
      ? at
      : place.how === 'table'
        ? [place.x, onSquare(place.z) - SQUARE]
        : [place.x + fx * SOFA_UP, place.z + fz * SOFA_UP];
  if (place.how !== 'table') return { id, at, sides: [free(up)] };
  const [cx, cz] = [onSquare(place.x), onSquare(place.z)];
  return { id, at, sides: [free(up)], beside: [-1, 1].map((k): Spot => [cx + k * SQUARE, cz]) };
}

/** `floor` with the squares of `shut` taken. */
function without(floor: Floor, shut: Spot[]): Floor {
  const free = floor.free.slice();
  for (const p of shut) if (p[0] >= 0 && p[0] < floor.cols * floor.cell) free[squareAt(floor, p)] = 0;
  return { ...floor, free };
}

/** Each person's desk chair as a seat, by key, whether or not anyone sits in it now, and the founder's by its tag. */
export function desksOf(room: Room, floor: Floor): Map<string, Seat> {
  const desks = new Map<string, Seat>();
  for (const [key, tag] of [...room.people.map((p) => [p.key, `desk:${p.key}`]), [MY_DESK, MY_DESK]]) {
    const desk = deskIn(room, tag);
    if (!desk) continue;
    const { top, across } = desk;
    const z = across ? top.from[2] - SQUARE / 2 : top.to[2] + SQUARE / 2;
    desks.set(key, seatOf({ x: (top.from[0] + top.to[0]) / 2, z, how: 'desk', down: across }, floor));
  }
  return desks;
}

/** Each placed person's seat, by key. */
export const seatsOf = (room: Room, floor: Floor) => new Map(room.places.map((p) => [p.person.key, seatOf(p, floor)]));

export const doorOf = (room: Room): Door => ({ inside: room.entry, out: [room.entry[0], room.d - 0.03] });

/** The founder's way out of the door: through the doorway and one square past the front wall, before the city shows. */
export const wayOut = ({ out: [x, z] }: Door): Spot[] => [
  [x, z],
  [x, z + SQUARE],
];

/** Whose seat differs between two layouts of the same room, one that is only in one of them coming in or going away. */
export function changesOf(was: ReadonlyMap<string, Seat>, now: ReadonlyMap<string, Seat>): Change[] {
  const keys = new Set([...was.keys(), ...now.keys()]);
  return [...keys].map((key) => ({ key, from: was.get(key) ?? null, to: now.get(key) ?? null })).filter((c) => c.from?.id !== c.to?.id);
}

const gap = (p: Spot, q: Spot) => Math.hypot(p[0] - q[0], p[1] - q[1]);

/** The turns of the shortest walk from `a` to `b` by a side of each; null with no way. Never up or down across a wall, but for one the
 *  rooms, laid out anew, put right where `a` is. */
function shortest({ floor, a, b }: { floor: Floor; a: Seat; b: Seat }): Spot[] | null {
  const walls = (floor.walls ?? []).filter((w) => !through(w, a.at, a.at));
  const open = (p: Spot, q: Spot) => p[0] >= 0 && p[0] < floor.cols * floor.cell && !walls.some((w) => through(w, p, q));
  const [ups, downs] = [a.sides.filter((up) => open(up, a.at)), b.sides.filter((down) => open(down, b.at))];
  // By how far each pair is as the crow flies, which no walk beats: once that is no shorter than the best walk found, nothing after is.
  const pairs = ups.flatMap((up) => downs.map((down) => ({ up, down, least: gap(a.at, up) + gap(up, down) + gap(down, b.at) })));
  pairs.sort((p, q) => p.least - q.least);
  // Kept off the squares beside a table chair where any pair can be; on the whole floor only when none can.
  const shut = [...(a.beside ?? []), ...(b.beside ?? [])];
  const floors = shut.length ? [without(floor, shut), floor] : [floor];
  for (const on of floors) {
    let best: { far: number; turns: Spot[] } | null = null;
    for (const { up, down, least } of pairs) {
      if (best && least >= best.far) break;
      // Square by square, as the founder walks, between the squares' middles it gets up to and down from.
      const path = tilePath({ floor: on, tile: floor.cell, from: up, to: down });
      if (!path) continue;
      const turns = [a.at, up, ...path.slice(1, -1), down, b.at];
      const far = turns.slice(1).reduce((n, p, i) => n + gap(turns[i], p), 0);
      if (!best || far < best.far) best = { far, turns };
    }
    if (best) return best.turns;
  }
  return null;
}

/** The turns of the walk from seat `from` to seat `to` (null: the door), starting where `from` is: up to standing, the floor's shortest
 *  way, down into the seat, by the sides that make the walk shortest, so it never walks past a seat to come back to it. With no way
 *  there (the rooms were laid out anew round where it was), it is there at once: the only turn is where `to` is. */
export function routeOf({ floor, door, from, to }: { floor: Floor; door: Door; from: Seat | null; to: Seat | null }): Spot[] {
  const out: Seat = { id: '', at: door.out, sides: [door.inside] };
  const [a, b] = [from ?? out, to ?? out];
  // With the sides it had gone, off the square it is on.
  const off = () => {
    const stand = standOf(floor, a.at);
    return stand && shortest({ floor, a: { ...a, sides: [stand] }, b });
  };
  const turns = shortest({ floor, a, b }) ?? off() ?? [b.at];
  return turns.filter((p, i) => i === 0 || p[0] !== turns[i - 1][0] || p[1] !== turns[i - 1][1]);
}

/** A seat to walk on from for one stopped mid-walk at `at`: where it is, and the free squares it is between, the one it came from
 *  (`last`) and the next on its `path`: one still getting up from a sofa has no other way off it. */
export const standingAt = (floor: Floor, { at, last, path }: { at: Spot; last?: Spot; path: Spot[] }): Seat => ({
  id: '',
  at,
  sides: [last, path[0]].filter((p): p is Spot => !!p && freeAt(floor, p)),
});
