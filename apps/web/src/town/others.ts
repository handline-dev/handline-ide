// The other people of the board in the town: each one here now stands in the office they have open, right of its door; one on the phone, or
// with no office of this city open, by the HQ. Gone when away.
import { useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Person as BoardPerson } from '@handline/client';
import { useMemo } from 'react';
import { HQ, type City } from '#src/town/city.ts';
import type { Sprite } from '#src/town/cover.ts';
import type { Ground } from '#src/town/founder.tsx';
import type { House, Person } from '#src/town/model.ts';
import { STANDING } from '#src/town/poses.ts';
import type { Door } from '#src/town/street.ts';
import type { Spot } from '#src/town/walk.ts';
import { walkerSprite } from '#src/town/walking.tsx';
import { lookOf } from '@handline/app-core/look';

/** Another person as the town draws them, with the look they keep. */
const drawnAs = ({ key, display_name: name, look }: BoardPerson): Person => ({
  key,
  name,
  look,
  activity: 'resting',
  doing: null,
  queue: 0,
  cached: false,
  other: true,
});

/** Those of `people` here now, but for the viewer `me`. */
const hereOf = (people: readonly BoardPerson[], me: string) => people.filter((p) => p.here && !p.removed && p.key !== me);

/** Who stands in office `key`. */
export const othersIn = (people: readonly BoardPerson[], me: string, key: string): Person[] =>
  hereOf(people, me)
    .filter((p) => p.office === key)
    .map(drawnAs);

/** One standing by the HQ, on the phone or with none of the city's offices open. */
export type ByHq = { person: Person; phone: boolean };
export const othersByHq = (people: readonly BoardPerson[], me: string, offices: readonly string[]): ByHq[] =>
  hereOf(people, me)
    .filter((p) => !p.office || !offices.includes(p.office))
    .map((p) => ({ person: drawnAs(p), phone: p.office === 'phone' }));

const NOBODY: BoardPerson[] = [];
const useBoardPeople = () => useRead('people.list', {}).data?.people ?? NOBODY;

/** `house` with the other people who have it open; none in the HQ or an example office. */
export function useWithOthers(house: House, on: boolean): House {
  const people = useBoardPeople();
  const me = useMe();
  return useMemo(() => {
    const others = on ? othersIn(people, me, house.key) : [];
    return others.length ? { ...house, others } : house;
  }, [house, on, people, me]);
}

/** How far apart two by the HQ stand, one from its doorway, and all of them from its front, in metres. */
const APART = 0.67;
const FROM_DOOR = 0.45;
const FROM_FRONT = 0.8;

/** Where people stand by the HQ: on its own pavement, two on each side of its door and clear of it, the nearer ones first. */
export function spotsByHq(doors: readonly Door[]): Spot[] {
  const hq = doors.find((d) => d.key === HQ);
  if (!hq) return [];
  // Out from the front, and along it: the HQ may stand turned.
  const [ax, az] = [hq.at[0] - hq.in[0], hq.at[1] - hq.in[1]];
  const far = Math.hypot(ax, az);
  const [nx, nz] = [ax / far, az / far];
  const half = (hq.x1 - hq.x0) / 2;
  return [0, 1].flatMap((n) =>
    [-1, 1].map((side): Spot => {
      const along = side * (half + FROM_DOOR + n * APART);
      return [hq.in[0] + nx * FROM_FRONT + nz * along, hq.in[1] + nz * FROM_FRONT + nx * along];
    }),
  );
}

/** One by the HQ, where they stand and the name under them. */
export type StandsByHq = ByHq & { at: Spot; name: string };

/** `by` each on one of `spots`, as many as there are; the first one's name tells how many more there are. */
export function standingByHq(by: readonly ByHq[], spots: readonly Spot[]): StandsByHq[] {
  const more = by.length - spots.length;
  return by
    .slice(0, spots.length)
    .map((o, i) => ({ ...o, at: spots[i], name: i === 0 && more > 0 ? `${o.person.name} +${more} more` : o.person.name }));
}

/** Who stands by the HQ of `city`, whose doors are `doors`. */
export function useByHq(city: City, doors: readonly Door[]): StandsByHq[] {
  const people = useBoardPeople();
  const me = useMe();
  return useMemo(() => {
    const by = othersByHq(
      people,
      me,
      city.lots.map((l) => l.key),
    );
    return standingByHq(by, spotsByHq(doors));
  }, [people, me, city, doors]);
}

/** Those by the HQ as drawn with the founder `me`, each standing still: who is `behind` them, and who is `before`. */
export function spritesByHq(
  others: readonly StandsByHq[],
  ground: Ground,
  me: { at: Spot } | null,
): { behind: Sprite[]; before: Sprite[] } {
  const spriteOf = ({ person, at }: StandsByHq): Sprite => ({
    ...walkerSprite(person.key, ground, { sheet: STANDING.sheet, at, col: STANDING.col, flip: STANDING.flip }),
    look: lookOf(person),
  });
  const isBehind = (o: StandsByHq) => !!me && o.at[1] <= me.at[1];
  const deep = [...others].sort((a, b) => a.at[1] - b.at[1]);
  return { behind: deep.filter(isBehind).map(spriteOf), before: deep.filter((o) => !isBehind(o)).map(spriteOf) };
}
