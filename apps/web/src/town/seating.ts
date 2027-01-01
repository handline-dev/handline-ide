// Which sofa each resting person takes in the office as drawn: the free seat nearest their own desk. The planners give everyone of the
// team a seat of their own (the office's size comes of it); this moves the ones who rest to nearer seats that nobody is on.
import type { Seat } from '#src/town/pieces.ts';
import type { Room } from '#src/town/room.ts';

const nameOfSeat = (s: Seat) => `${s.x.toFixed(2)},${s.z.toFixed(2)}`;

/** The seat each one resting was last given, by their key. */
const sat = new Map<string, string>();

/** `room` with those resting on a sofa each on a lounge seat: one keeps the seat they have while they rest, so nobody else's coming or
 *  going moves them; one sitting down takes the free one nearest their desk. A room that names no seats is left as it is. */
export function restNearest(room: Room): Room {
  const resting = room.places.filter((p) => p.how === 'sofa');
  for (const p of room.people) if (!resting.some((r) => r.person.key === p.key)) sat.delete(p.key);
  // A lounge's seats have a place in it; a sofa standing elsewhere (a corner's) has none, and one may not be able to walk to it.
  const free = (room.seats ?? []).filter((s) => s.order !== undefined).sort((a, b) => a.order! - b.order!);
  if (free.length < resting.length) return room;
  const taken = new Map<string, Seat>();
  for (const { person } of resting) {
    const i = free.findIndex((s) => nameOfSeat(s) === sat.get(person.key));
    if (i >= 0) taken.set(person.key, free.splice(i, 1)[0]);
  }
  for (const { person } of resting) {
    if (taken.has(person.key)) continue;
    const desk = room.blocks.find((b) => b.tag === `desk:${person.key}`);
    const far = (s: Seat) => (desk ? Math.hypot(s.x - (desk.from[0] + desk.to[0]) / 2, s.z - (desk.from[2] + desk.to[2]) / 2) : 0);
    const best = free.reduce((at, s, i) => (far(s) < far(free[at]) ? i : at), 0);
    taken.set(person.key, free.splice(best, 1)[0]);
  }
  const places = room.places.map((p) => {
    const seat = p.how === 'sofa' ? taken.get(p.person.key) : undefined;
    if (!seat) return p;
    sat.set(p.person.key, nameOfSeat(seat));
    return { ...p, x: seat.x, z: seat.z, facing: seat.facing };
  });
  return { ...room, places };
}
