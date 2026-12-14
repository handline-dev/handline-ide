// Who waits on the founder from another office comes to the office the founder is in and stands in line by its door: the longest waiting
// first, up to STANDING at once, packed shoulder to shoulder along the front wall, the first's name tag saying how many more wait.
// Answered, it walks out and the line steps up.
import type { House, Person } from '#src/town/model.ts';
import { SQUARE, type Room } from '#src/town/room.ts';

/** How many stand in line at once. */
export const STANDING = 3;

/** One asking: its agent's key and when it last asked. */
export type Asking = { agent: string; at: string };

type Waiting = { person: Person; house: House };

/** Of `houses`' people, those `asking`, the oldest ask first, one each. */
export function waitingOf(houses: readonly House[], asking: readonly Asking[]): Waiting[] {
  const home = new Map(houses.flatMap((h) => h.people.map((p) => [p.key, { person: p, house: h }])));
  const order = [...asking].sort((a, b) => Date.parse(a.at) - Date.parse(b.at)).map((a) => a.agent);
  return [...new Set(order)].flatMap((key) => {
    const at = home.get(key);
    return at ? [at] : [];
  });
}

/** The line `waiting` makes: the first STANDING, one tag for them all under the first. */
export function lineOf(waiting: readonly Waiting[]): Person[] {
  const shown = waiting.slice(0, STANDING);
  const more = waiting.length - shown.length;
  return shown.map(({ person, house }, i): Person => {
    // One tag for the line, under its first: a tag under one standing behind would fall on the face of one before it.
    const visit = i === 0 ? { tag: `${house.name} ${person.name}`, more } : { tag: '' };
    return { ...person, activity: 'you', team: house.name, visit };
  });
}

/** `houses` with each one's visitors: everyone of the other houses that asks the founder something, the oldest ask first, one each. */
export function withVisitors(houses: House[], asking: readonly Asking[]): House[] {
  const waiting = waitingOf(houses, asking);
  return houses.map((h) => {
    const from = waiting.filter((w) => w.house.key !== h.key);
    if (h.hq || !from.length) return h;
    return { ...h, visitors: lineOf(from) };
  });
}

/** What a visitor's name tag says: its own, and how many more wait than stand. */
export const visitTag = ({ tag, more = 0 }: NonNullable<Person['visit']>) => (more > 0 ? `${tag} +${more} more` : tag);

/** `room` with `visitors` standing in line inside its door, the first nearest it, each on the square beside the one before; the floor's
 *  squares settle where each can stand (ground.ts onSquares). The first is aimed two squares from the door, so the founder coming in is
 *  not beside anyone where the row has room. */
export function inLine(room: Room, visitors: readonly Person[]): Room {
  if (!visitors.length) return room;
  const [x, z] = room.entry;
  const places = visitors.map((person, i) => ({ person, x: x - SQUARE * (i + 2), z, how: 'door' as const }));
  return { ...room, people: [...room.people, ...visitors], places: [...room.places, ...places] };
}
