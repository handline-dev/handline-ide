// How the people of an office get from one place to another: each has a seat (where it is drawn: a desk chair, a sofa, by the door) and a
// free spot on the floor it gets up to, beside a desk chair; when its seat changes it walks up from the old one, along the floor and down into the new one.
// One coming in or going away walks through the door. Nobody ever gets from one place to another by a jump.
import { onSquare, seatName, SQUARE, TABLE_UP, type Place, type Room } from '#src/town/room.ts';
import { standOf } from '#src/town/squares.ts';
import { tilePath, type Floor, type Spot } from '#src/town/walk.ts';

/** Where a person is: `id` names the place (room.ts seatName); `at` is where its figure is on the floor, `stand`
 *  the free floor it gets up to and sits down from. */
export type Seat = { id: string; at: Spot; stand: Spot; sides?: Spot[] };
/** The door from inside: `inside` the floor just within it, `out` the doorway, where one coming or going is behind the door. */
export type Door = { inside: Spot; out: Spot };
/** A person whose seat changed: from where to where, null for out of the door. */
export type Change = { key: string; from: Seat | null; to: Seat | null };

/** How far in front of a sofa one stands up, clear of its front. */
const SOFA_UP = 0.45;

/** A seat and where one gets up to from it: a desk chair stands across two squares, onto either square behind it (`sides`, the nearer
 *  one taken on the way); off a sofa forwards. */
export function seatOf(place: Place, floor: Floor): Seat {
  const at: Spot = [place.x, place.z];
  // The middle of the free square nearest, on the same side of any wall, as everyone stands on one.
  const free = (p: Spot) => standOf(floor, p) ?? p;
  if (place.how === 'desk') {
    // Up from the side away from the desk: behind one facing the camera, before one facing its screen.
    const z = onSquare(place.z) + (place.down ? -SQUARE : SQUARE);
    const sides = [free([place.x - SQUARE / 2, z]), free([place.x + SQUARE / 2, z])];
    return { id: seatName(place), at, stand: sides[0], sides };
  }
  // Off a sofa forwards; from a table's far chair backwards, away from the table.
  const up: Spot = place.how === 'door' ? at : place.how === 'table' ? [place.x, place.z - TABLE_UP] : [place.x, place.z + SOFA_UP];
  return { id: seatName(place), at, stand: free(up) };
}

const nearer = (seat: Pick<Seat, 'stand' | 'sides'>, to: Spot): Spot =>
  (seat.sides ?? [seat.stand]).reduce((a, b) => (Math.hypot(b[0] - to[0], b[1] - to[1]) < Math.hypot(a[0] - to[0], a[1] - to[1]) ? b : a));

/** Each placed person's seat, by key. */
export const seatsOf = (room: Room, floor: Floor) => new Map(room.places.map((p) => [p.person.key, seatOf(p, floor)]));

export const doorOf = (room: Room): Door => ({ inside: room.entry, out: [room.entry[0], room.d - 0.03] });

/** Whose seat differs between two layouts of the same room, one that is only in one of them coming in or going away. */
export function changesOf(was: ReadonlyMap<string, Seat>, now: ReadonlyMap<string, Seat>): Change[] {
  const keys = new Set([...was.keys(), ...now.keys()]);
  return [...keys].map((key) => ({ key, from: was.get(key) ?? null, to: now.get(key) ?? null })).filter((c) => c.from?.id !== c.to?.id);
}

/** The turns of the walk from seat `from` to seat `to` (null: the door), starting where `from` is: up to standing, the floor's shortest
 *  way, down into the seat. A way the floor does not have is walked straight. */
export function routeOf({ floor, door, from, to }: { floor: Floor; door: Door; from: Seat | null; to: Seat | null }): Spot[] {
  const [a, b] = [from ?? { at: door.out, stand: door.inside }, to ?? { at: door.out, stand: door.inside }];
  // Out of and into a desk chair by its side nearer the other end.
  const up = nearer(a, b.at);
  const down = nearer(b, up);
  // Square by square, as the founder walks, between the squares' middles it gets up to and down from.
  const way = [...(tilePath({ floor: floor, tile: floor.cell, from: up, to: down })?.slice(1, -1) ?? []), down];
  const turns = [a.at, up, ...way, b.at];
  return turns.filter((p, i) => i === 0 || p[0] !== turns[i - 1][0] || p[1] !== turns[i - 1][1]);
}

/** A seat to walk on from for one stopped mid-walk at `at`: where it is, and the free square nearest it. */
export const standingAt = (floor: Floor, at: Spot): Seat => ({ id: '', at, stand: standOf(floor, at) ?? at });
