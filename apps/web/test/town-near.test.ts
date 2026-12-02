import { describe, expect, it } from 'vitest';
import type { Person } from '#src/town/model.ts';
import { nearOf, sideNearer, squareOf, thingsOf, type Near } from '#src/town/near.ts';
import { floorOf } from '#src/town/walk.ts';

const a: Near = { key: 'a', at: [1, 1], opens: 'chat:a', title: 'a' };
const b: Near = { key: 'b', at: [2, 1], opens: 'chat:b', title: 'b' };
const DESKLIKE = { opens: 'requests', title: 'Requests' };
const still = (x: number, z = 1) => ({ at: [x, z] as [number, number], moving: false });
const walking = (x: number, z = 1) => ({ at: [x, z] as [number, number], moving: true });

describe('what the founder is beside', () => {
  it('is the nearest thing it stopped beside, none while walking up to it', () => {
    expect(nearOf(still(1.2), [a, b], null)?.key).toBe('a');
    expect(nearOf(still(1.8), [a, b], null)?.key).toBe('b');
    expect(nearOf(walking(1.1), [a, b], null)).toBeNull();
    expect(nearOf(still(1.5), [a, b], null)).toBeNull();
    expect(nearOf(null, [a, b], a)).toBeNull();
  });

  it('keeps it while the founder is still close, and lets go once it walks off or stops beside another', () => {
    expect(nearOf(walking(1.5), [a, b], a)?.key).toBe('a');
    expect(nearOf(walking(1.7), [a, b], a)).toBeNull();
    expect(nearOf(still(1.95), [a, b], a)?.key).toBe('b');
    expect(nearOf(still(1.2), [b], a)).toBeNull();
  });
});

describe('two things on one spot', () => {
  const papers: Near = { key: 'papers:z', at: [1, 1], opens: 'tasks|z', title: 'Tasks · z' };
  it('gives the one clicked, else the one listed first', () => {
    expect(nearOf(still(1), [a, papers], null)?.key).toBe('a');
    expect(nearOf(still(1), [a, papers], null, 'papers:z')?.key).toBe('papers:z');
    expect(nearOf(still(1.5), [a, papers], null, 'papers:z')).toBeNull();
  });
});

describe('either side of a desk', () => {
  const desk: Near = { ...a, right: [2, 1] };
  it('is beside it on its right too', () => {
    expect(nearOf(still(2), [desk], null)?.key).toBe('a');
    expect(nearOf(still(1.5), [desk], null)).toBeNull();
  });
  it('walks to the right side only when it is nearer and free', () => {
    const open = floorOf(3, 3, [], { cell: 0.05, body: 0, top: 0 });
    const blocked = floorOf(3, 3, [{ x0: 1.9, z0: 0.9, x1: 2.1, z1: 1.1 }], { cell: 0.05, body: 0, top: 0 });
    expect(sideNearer([1, 1], [2, 1], [2.6, 1], open)).toEqual([2, 1]);
    expect(sideNearer([1, 1], [2, 1], [0.4, 1], open)).toBeNull();
    expect(sideNearer([1, 1], [2, 1], [2.6, 1], blocked)).toBeNull();
    expect(sideNearer([1, 1], [2, 1], undefined, open)).toBeNull();
  });
});

describe('on squares', () => {
  it('is beside a thing on the square a walk to it stops on', () => {
    const open = floorOf(3, 3, [], { cell: 0.05, body: 0, top: 0 });
    const [thing] = thingsOf(
      { desks: [], spots: [{ person: { key: 'a' } as Person, at: [1.1, 1.1] }], papers: [] },
      [],
      DESKLIKE,
      squareOf({ floor: open, tile: 0.5 }),
    );
    expect(thing.at).toEqual([1.25, 1.25]);
    expect(nearOf(still(1.25, 1.25), [thing], null)?.key).toBe('spot:a');
  });
});

describe("a team's board", () => {
  it("is a thing to stand beside, opening the team's page, only when the team is given", () => {
    const cast = { desks: [], spots: [], papers: [], board: { at: [2, 3] as [number, number] } };
    expect(thingsOf(cast, [], DESKLIKE).map((t) => t.key)).toEqual([]);
    const [board] = thingsOf(cast, [], DESKLIKE, undefined, { opens: 'ws:w1', title: 'core' });
    expect([board.key, board.opens, board.at]).toEqual(['board', 'ws:w1', [2, 3]]);
  });
});
