import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import type { House, Person } from '#src/town/model.ts';
import { cityOf, doorTile, footprint, pavedSet, type City } from '#src/town/city.ts';

const acts: Activity[] = ['working', 'resting', 'working', 'resting', 'resting', 'working', 'resting', 'working'];
const team = (key: string, n: number): Person[] =>
  Array.from({ length: n }, (_, i) => ({
    key: `${key}-${i}`,
    name: `${key}${i}`,
    activity: acts[i % acts.length],
    doing: null,
    queue: 0,
    cached: true,
  }));
const house = (key: string, n: number): House => {
  const people = team(key, n);
  return { key, name: key, lead: people[0], people, working: people.filter((p) => p.activity === 'working').length, turn: 0 };
};

const NAMES = [
  'api',
  'web',
  'infra',
  'data',
  'mobile',
  'billing',
  'search',
  'docs',
  'growth',
  'ops',
  'ml',
  'edge',
  'design',
  'legal',
  'qa',
  'sales',
];
export const housesOf = ([big, small]: [number, number]): House[] => [
  ...Array.from({ length: big }, (_, i) => house(NAMES[i] ?? `big${i}`, 6 + (i % 3))),
  ...Array.from({ length: small }, (_, i) => house(NAMES[big + i] ?? `cottage${i}`, 2 + (i % 4))),
];

const KEY = 4096;
const tile = (x: number, y: number) => y * KEY + x;
const kindOf = (big: number, small: number) => cityOf(housesOf([big, small])).plan.kind;
const onRoads = (city: City) =>
  city.lots.filter((l) => {
    const f = footprint(l);
    return city.plan.keepOut.some((k) => f.x < k.x + k.w && k.x < f.x + f.w && f.y < k.y + k.h && k.y < f.y + f.h);
  });

describe('the roads', () => {
  it('take their shape from how many large buildings there are, the HQ counted', () => {
    expect([kindOf(0, 3), kindOf(2, 3), kindOf(3, 3), kindOf(7, 3), kindOf(8, 3), kindOf(11, 3)]).toEqual([
      'street',
      'street',
      'street',
      'street',
      'street',
      'street',
    ]);
  });

  it('run straight out through the lawn to the forest, with no ring or roundabout', () => {
    for (const bigs of [2, 4, 9]) {
      const { plan, w } = cityOf(housesOf([bigs, 3]));
      expect([plan.rings.length, plan.rounds.length]).toEqual([0, 0]);
      expect(plan.street!.road.x).toBeLessThan(0);
      expect(plan.street!.road.x + plan.street!.road.w).toBeGreaterThan(w);
    }
    expect(cityOf(housesOf([4, 3])).plan.street!.extra).toHaveLength(3);
  });

  it('keep every house off them and give every door a way onto the paving', () => {
    for (const [big, small] of [
      [1, 1],
      [2, 9],
      [4, 4],
      [7, 12],
      [9, 6],
      [12, 20],
    ] as [number, number][]) {
      const city = cityOf(housesOf([big, small]));
      expect(onRoads(city).map((l) => l.key)).toEqual([]);
      const paved = pavedSet(city);
      for (const l of city.lots) {
        const door = doorTile(l);
        expect(paved.has(tile(door.x, door.y)) || paved.has(tile(door.x + door.dx, door.y + door.dy)), `${big}:${small} ${l.key}`).toBe(
          true,
        );
      }
    }
  });

  it('give each large building a crossing at its door', () => {
    const city = cityOf(housesOf([4, 2]));
    const doors = city.lots.filter((l) => l.d === 4).map((l) => Math.floor(l.x + l.w / 2));
    for (const x of doors) expect(city.plan.zebras.some((z) => z.x <= x && x < z.x + z.w)).toBe(true);
  });
});
