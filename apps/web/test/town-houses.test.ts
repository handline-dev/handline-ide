import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import { cityOf } from '#src/town/city.ts';
import { shapeOf } from '#src/town/houses.ts';
import type { House, Person } from '#src/town/model.ts';
import { cityRoom } from '#src/town/street.ts';

const person = (key: string, activity: Activity): Person => ({ key, name: key, activity, doing: null, queue: 0, cached: false });
const house = (key: string, acts: Activity[]): House => {
  const people = acts.map((a, i) => person(`${key}${i}`, a));
  return { key, name: key, lead: people[0], people, working: acts.filter((a) => a === 'working').length, turn: 0 };
};

describe('houses by team size', () => {
  it('is a cottage below six agents and a building from six', () => {
    expect([0, 1, 2, 3, 5, 6, 12].map(shapeOf)).toEqual(['cottage', 'cottage', 'cottage', 'cottage', 'cottage', 'building', 'building']);
  });

  it('builds each with a door and a sign, the building with an awning and the cottage with two windows', () => {
    const six: Activity[] = Array(6).fill('working');
    const room = cityRoom(cityOf([house('t', ['working']), house('c', ['working', 'working', 'asleep']), house('b', six)]));
    for (const key of ['t', 'c', 'b']) {
      expect(room.blocks.some((b) => b.tag === `door:${key}`)).toBe(true);
      expect(room.blocks.some((b) => b.tag === `sign:${key}`)).toBe(true);
    }
    expect(room.blocks.filter((b) => b.part === 'awning').length).toBeGreaterThan(0);
    expect(room.blocks.filter((b) => b.part?.startsWith('win:c:'))).toHaveLength(8);
  });
});
