// Who waits on the founder from another office comes to the office the founder is in and stands in line by its door: the longest waiting
// first, up to STANDING at once, packed shoulder to shoulder along the front wall. Answered, it walks out and the line steps up.
import type { House, Person } from '#src/town/model.ts';
import { SQUARE, type Room } from '#src/town/room.ts';

/** How many stand in line at once; the last of them carries how many more wait. */
export const STANDING = 3;

/** One asking the founder: its agent's key and when it last asked. */
export type Asking = { agent: string; at: string };

/** `houses` with each one's visitors: everyone of the other houses that asks the founder something, the oldest ask first, one each. */
export function withVisitors(houses: House[], asking: readonly Asking[]): House[] {
  const home = new Map(houses.flatMap((h) => h.people.map((p) => [p.key, { person: p, house: h }])));
  const order = [...asking].sort((a, b) => Date.parse(a.at) - Date.parse(b.at)).map((a) => a.agent);
  const waiting = [...new Set(order)].flatMap((key) => {
    const at = home.get(key);
    return at ? [at] : [];
  });
  return houses.map((h) => {
    const from = waiting.filter((w) => w.house.key !== h.key);
    if (h.hq || !from.length) return h;
    const shown = from.slice(0, STANDING);
    const more = from.length - shown.length;
    const visitors = shown.map(({ person, house }, i): Person => {
      const last = i === shown.length - 1 && more > 0;
      const tag = i === 0 ? `${house.name} ${person.name}` : last ? `+${more}` : '';
      return { ...person, activity: 'you', team: house.name, visit: { tag } };
    });
    return { ...h, visitors };
  });
}

/** `room` with `visitors` standing in line inside its door, the first nearest it, each on the square beside the one before; the floor's
 *  squares settle where each can stand (ground.ts onSquares). One square is left free beside the door, so the founder coming in is not
 *  beside anyone yet. */
export function inLine(room: Room, visitors: readonly Person[]): Room {
  if (!visitors.length) return room;
  const [x, z] = room.entry;
  const places = visitors.map((person, i) => ({ person, x: x - SQUARE * (i + 2), z, how: 'door' as const }));
  return { ...room, people: [...room.people, ...visitors], places: [...room.places, ...places] };
}
