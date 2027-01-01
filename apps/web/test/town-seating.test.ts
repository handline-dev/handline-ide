import { describe, expect, it } from 'vitest';
import type { Person } from '#src/town/model.ts';
import type { Block, Room } from '#src/town/room.ts';
import { restNearest } from '#src/town/seating.ts';

const desk = (key: string, x: number): Block => ({ from: [x, 0, 0], to: [x, 0, 0], kind: 'thing', tag: `desk:${key}` });
const blocks = [desk('late', 0), desk('early', 0)];
const seats = [
  { x: 10, z: 1, order: 0 },
  { x: 0, z: 1, order: 1 },
];

/** A room with `keys` resting, each put on a seat by the planner. */
const room = (keys: string[]) =>
  ({
    blocks,
    seats,
    people: ['late', 'early'].map((key) => ({ key })),
    places: keys.map((key) => ({ person: { key } as Person, x: 99, z: 99, how: 'sofa' })),
  }) as unknown as Room;
const where = (keys: string[]) => restNearest(room(keys)).places.map((p) => [p.person.key, p.x]);

describe('restNearest', () => {
  it('sits one down on the free seat nearest their desk and leaves them there as another comes and goes', () => {
    expect(where(['early'])).toEqual([['early', 0]]);
    expect(where(['late', 'early'])).toEqual([
      ['late', 10],
      ['early', 0],
    ]);
    expect(where(['late'])).toEqual([['late', 10]]);
  });
});
