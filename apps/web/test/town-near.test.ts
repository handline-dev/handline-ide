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
    expect(nearOf({ me: still(1.2), things: [a, b], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1.8), things: [a, b], was: null })?.key).toBe('b');
    expect(nearOf({ me: walking(1.1), things: [a, b], was: null })).toBeNull();
    expect(nearOf({ me: still(1.5), things: [a, b], was: null })).toBeNull();
    expect(nearOf({ me: null, things: [a, b], was: a })).toBeNull();
  });

  it('keeps it while the founder is still close, and lets go once it walks off or stops beside another', () => {
    expect(nearOf({ me: walking(1.5), things: [a, b], was: a })?.key).toBe('a');
    expect(nearOf({ me: walking(1.7), things: [a, b], was: a })).toBeNull();
    expect(nearOf({ me: still(1.95), things: [a, b], was: a })?.key).toBe('b');
    expect(nearOf({ me: still(1.2), things: [b], was: a })).toBeNull();
  });
});

describe('two things on one spot', () => {
  const papers: Near = { key: 'papers:z', at: [1, 1], opens: 'tasks|z', title: 'Tasks · z' };
  it('gives the one clicked, else the one listed first', () => {
    expect(nearOf({ me: still(1), things: [a, papers], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1), things: [a, papers], was: null, sought: 'papers:z' })?.key).toBe('papers:z');
    expect(nearOf({ me: still(1.5), things: [a, papers], was: null, sought: 'papers:z' })).toBeNull();
  });
});

describe('either side of a desk', () => {
  const desk: Near = { ...a, right: [2, 1] };
  it('is beside it on its right too', () => {
    expect(nearOf({ me: still(2), things: [desk], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1.5), things: [desk], was: null })).toBeNull();
  });
  it('walks to the right side only when it is nearer and free', () => {
    const open = floorOf({ w: 3, d: 3, solid: [], cell: 0.05, body: 0, top: 0 });
    const blocked = floorOf({ w: 3, d: 3, solid: [{ x0: 1.9, z0: 0.9, x1: 2.1, z1: 1.1 }], cell: 0.05, body: 0, top: 0 });
    expect(sideNearer({ left: [1, 1], right: [2, 1], me: [2.6, 1], floor: open })).toEqual([2, 1]);
    expect(sideNearer({ left: [1, 1], right: [2, 1], me: [0.4, 1], floor: open })).toBeNull();
    expect(sideNearer({ left: [1, 1], right: [2, 1], me: [2.6, 1], floor: blocked })).toBeNull();
    expect(sideNearer({ left: [1, 1], right: [2, 1], me: undefined, floor: open })).toBeNull();
  });
});

describe('on squares', () => {
  it('is beside a thing on the square a walk to it stops on', () => {
    const open = floorOf({ w: 3, d: 3, solid: [], cell: 0.05, body: 0, top: 0 });
    const [thing] = thingsOf({
      cast: { desks: [], spots: [{ person: { key: 'a' } as Person, at: [1.1, 1.1] }], papers: [] },
      people: [],
      desk: DESKLIKE,
      onto: squareOf({ floor: open, tile: 0.5 }),
    });
    expect(thing.at).toEqual([1.25, 1.25]);
    expect(nearOf({ me: still(1.25, 1.25), things: [thing], was: null })?.key).toBe('spot:a');
  });
});

describe("a team's board", () => {
  it("is a thing to stand beside, opening the team's page, only when the team is given", () => {
    const cast = { desks: [], spots: [], papers: [], board: { at: [2, 3] as [number, number] } };
    expect(thingsOf({ cast, people: [], desk: DESKLIKE }).map((t) => t.key)).toEqual([]);
    const [board] = thingsOf({ cast, people: [], desk: DESKLIKE, onto: undefined, team: { opens: 'ws:w1', title: 'core' } });
    expect([board.key, board.opens, board.at]).toEqual(['board', 'ws:w1', [2, 3]]);
  });
});
