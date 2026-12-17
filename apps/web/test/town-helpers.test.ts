import { describe, expect, it } from 'vitest';
import { withHelpers } from '#src/town/helpers.ts';
import type { Person } from '#src/town/model.ts';
import type { Block, Room } from '#src/town/room.ts';

type At = [number, number, number];
const person = (key: string, helpers?: Person[]): Person => ({
  key,
  name: key,
  activity: 'working',
  doing: null,
  queue: 0,
  cached: false,
  helpers,
});
const box = (from: At, to: At, part: string): Block => ({ from, to, kind: 'thing', part, tag: part, solid: true });
/** A table from x 1 to 4, its far edge at z 2, with a chair behind it at each of `xs`. */
const table = (xs: number[]): Block[] => [
  box([1, 0, 2], [4, 0.4, 2.8], 'table:t'),
  ...xs.map((x, i) => box([x - 0.15, 0, 1.7], [x + 0.15, 0.25, 2], `seat:${i}`)),
];
const room = (people: Person[], blocks: Block[]): Room => ({ w: 6, d: 6, wallH: 1, people, blocks, places: [], entry: [0, 0] });

describe('withHelpers', () => {
  it('seats temps at the far chairs nearest their agent, a chair apart, each with a laptop and a lamp', () => {
    const temps = [person('a-2'), person('a-3')];
    const blocks = [box([3.5, 0, 0], [4.5, 0.4, 0.6], 'desk:a'), ...table([1.5, 2.6, 3.1, 3.6])];
    const r = withHelpers(room([person('a', temps)], blocks));
    const seated = r.places.filter((p) => p.how === 'table');
    expect(seated.map((p) => [p.person.key, p.of, p.x])).toEqual([
      ['a-2', 'a', 3.6],
      ['a-3', 'a', 2.6],
    ]);
    const laptops = r.blocks.filter((b) => b.part?.startsWith('laptop:')).map((b) => b.part);
    expect(new Set(laptops)).toEqual(new Set(['laptop:a-2', 'laptop:a-3']));
    expect(r.blocks.filter((b) => b.light)).toHaveLength(2);
  });

  it('leaves out a temp with no chair left, and a room with no temps as it was', () => {
    const a = person('a', [person('a-2'), person('a-3')]);
    const one = table([2]);
    const r = withHelpers(room([a], one));
    expect(r.places.map((p) => p.person.key)).toEqual(['a-2']);
    const plain = room([person('a')], one);
    expect(withHelpers(plain)).toBe(plain);
  });
});
