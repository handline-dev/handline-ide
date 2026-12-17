// Who of an office sits in which team's room: each team someone is in, in the workspace's order, then those in no team.
import type { House, Person } from '#src/town/model.ts';

/** A team's people as seats (their places in the office's seat order), `name` null for those in no team. */
export type Group = { name: string | null; seats: number[] };

/** `people`, the office's in seat order, by team: each team someone is in, in `house`'s order, then those in no team, who may be nobody;
 *  null when nobody is in a team, so the office is laid out by head count. One in a team the house does not list is in none. */
export function groupsOf(house: Pick<House, 'teams'>, people: readonly Pick<Person, 'teamId'>[]): Group[] | null {
  const teams = house.teams ?? [];
  const known = new Set(teams.map((t) => t.id));
  const seatsOf = (inIt: (id: number | undefined) => boolean) => people.flatMap((p, i) => (inIt(p.teamId) ? [i] : []));
  const groups = teams.map((t) => ({ name: t.name, seats: seatsOf((id) => id === t.id) })).filter((g) => g.seats.length);
  if (!groups.length) return null;
  return [...groups, { name: null, seats: seatsOf((id) => id === undefined || !known.has(id)) }];
}
