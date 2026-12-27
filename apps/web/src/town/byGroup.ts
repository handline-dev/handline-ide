// Who of an office sits in which group's room: each group someone is in, in the workspace's order, then those in no group.
import type { House, Person } from '#src/town/model.ts';

/** A group's people as seats (their places in the office's seat order), `name` null for those in no group. */
export type Group = { name: string | null; seats: number[] };

/** `people`, the office's in seat order, by group: each group someone is in, in `house`'s order, then those in no group, who may be nobody;
 *  null when nobody is in a group, so the office is laid out by head count. One in a group the house does not list is in none. */
export function groupsOf(house: Pick<House, 'groups'>, people: readonly Pick<Person, 'groupId'>[]): Group[] | null {
  const kept = house.groups ?? [];
  const known = new Set(kept.map((t) => t.id));
  const seatsOf = (inIt: (id: number | undefined) => boolean) => people.flatMap((p, i) => (inIt(p.groupId) ? [i] : []));
  const groups = kept.map((t) => ({ name: t.name, seats: seatsOf((id) => id === t.id) })).filter((g) => g.seats.length);
  if (!groups.length) return null;
  return [...groups, { name: null, seats: seatsOf((id) => id === undefined || !known.has(id)) }];
}
