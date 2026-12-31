import { describe, expect, it } from 'vitest';
import type { Person } from '#src/town/model.ts';
import { hungIn, type Hung } from '#src/town/hung.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import { facingTo, nearOf, pushesInto, squareOf, thingsOf, type Near } from '#src/town/near.ts';
import { floorOf, nearestTile, squaresOf, type Rect } from '#src/town/walk.ts';
import { fittedRoom, type Density } from '#src/town/fit.ts';
import { onSquares } from '#src/town/ground.ts';
import { inFrontOf } from '#src/town/people.ts';
import { AHEAD } from '#src/town/poses.ts';
import { SQUARE } from '#src/town/room.ts';
import { footprints } from '#src/town/scene3d.ts';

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

describe('beside two people', () => {
  // The founder between two, one sitting to its left and one to its right, each met from the square it stands on.
  const left: Near = { ...a, key: 'left', at: [1, 1], where: [0.7, 1] };
  const right: Near = { ...b, key: 'right', at: [1, 1], where: [1.4, 1] };
  const me = (facing: 'left' | 'right' | 'up') => ({ ...still(1), facing });
  it('gives the one it faces, turning from one to the other, and the nearest when it faces neither', () => {
    expect(nearOf({ me: me('right'), things: [left, right], was: null })?.key).toBe('right');
    expect(nearOf({ me: me('left'), things: [left, right], was: right })?.key).toBe('left');
    expect(nearOf({ me: me('up'), things: [left, right], was: null })?.key).toBe('left');
    expect(facingTo([1, 1], [1.4, 1.1])).toBe('right');
    expect(facingTo([1, 1], [1.1, 0.6])).toBe('up');
  });
});

describe('two things on one spot', () => {
  const papers: Near = { key: 'papers:z', at: [1, 1], opens: 'tasks|z', title: 'Tasks · z' };
  it('gives the one listed first', () => {
    expect(nearOf({ me: still(1), things: [a, papers], was: null })?.key).toBe('a');
  });
});

describe('either side of a desk', () => {
  const desk: Near = { ...a, right: [2, 1] };
  it('is beside it on its right too', () => {
    expect(nearOf({ me: still(2), things: [desk], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1.5), things: [desk], was: null })).toBeNull();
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

describe('pushesInto', () => {
  // A chair straddling squares 0 and 1 of row 1; its sitter on their shared edge.
  const seat: [number, number] = [1, 1.4];
  const push = (at: [number, number], dir: [number, number]) => pushesInto({ tile: 1, at, dir, seat });
  it("is a push into either of the chair's two squares, from beside or behind it", () => {
    expect(push([2.5, 1.5], [-1, 0])).toBe(true);
    expect(push([-0.5, 1.5], [1, 0])).toBe(true);
    expect(push([0.5, 2.5], [0, -1])).toBe(true);
    expect(push([1.5, 2.5], [0, -1])).toBe(true);
  });
  it('is not a push away from it, past it, or with no key', () => {
    expect(push([2.5, 1.5], [1, 0])).toBe(false);
    expect(push([3.5, 1.5], [-1, 0])).toBe(false);
    expect(push([2.5, 2.5], [-1, 0])).toBe(false);
    expect(push([2.5, 1.5], [0, 0])).toBe(false);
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

describe('nearOf on a square two share', () => {
  it('gives the one sitting nearer the founder', () => {
    const sitter = (key: string, where: [number, number]): Near => ({ key, at: [1, 2], opens: key, title: key, where });
    const me = { at: [1, 2] as [number, number], moving: false };
    expect(nearOf({ me, things: [sitter('far', [0.7, 1.7]), sitter('near', [1.1, 1.7])], was: null })?.key).toBe('near');
    expect(nearOf({ me, things: [sitter('near', [1.1, 1.7]), sitter('far', [0.7, 1.7])], was: null })?.key).toBe('near');
  });
});

describe('inFrontOf', () => {
  it('gives the two free squares right in front of each one resting on a sofa, the way it faces, the sofa just behind them', () => {
    const people: Person[] = Array.from({ length: 7 }, (_, i) => ({
      key: `p${i}`,
      name: `p${i}`,
      activity: 'resting',
      doing: null,
      queue: 0,
      cached: false,
    }));
    for (const density of ['compact', 'roomy', 'wide'] as Density[]) {
      const fitted = fittedRoom({
        house: { key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 0 },
        dark: new Set(),
        density,
      });
      const { room, solid } = onSquares(fitted, footprints(fitted.blocks), SQUARE);
      const floor = squaresOf({ w: room.w, d: room.d, solid, tile: SQUARE });
      const sitters = room.places.filter((p) => p.how === 'sofa');
      expect(sitters.length).toBeGreaterThan(0);
      for (const place of sitters) {
        const { at, right } = inFrontOf(place);
        const [fx, fz] = AHEAD[place.facing ?? 'down'];
        expect(Math.hypot(right[0] - at[0], right[1] - at[1])).toBeCloseTo(SQUARE);
        for (const sq of [at, right]) {
          expect(nearestTile(floor, SQUARE, sq), `${density} ${place.person.key}`).toEqual(sq);
          const behind: [number, number] = [sq[0] - fx * SQUARE, sq[1] - fz * SQUARE];
          expect(nearestTile(floor, SQUARE, behind)).not.toEqual(behind);
        }
      }
    }
  });
});

describe('one standing', () => {
  it('is beside the founder stopped before it or behind it, as well as either side', () => {
    const standing: Near = {
      ...a,
      at: [0.6, 1],
      right: [1.4, 1],
      around: [
        [1, 0.6],
        [1, 1.4],
      ],
    };
    expect(nearOf({ me: still(1, 1.4), things: [standing], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1, 0.6), things: [standing], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1, 2.2), things: [standing], was: null })).toBeNull();
  });
});

describe('a thing hung', () => {
  const by = { by: 'founder', at: '2026-01-01T00:00:00Z' };
  const link = { id: 'h1', kind: 'link' as const, ref: 'https://www.example.com/a', ...by };
  const picture = { id: 'h2', kind: 'picture' as const, ref: 'f00', title: 'usage.png', ...by };
  // A piece as wide as two squares standing in the first row, from the second square on.
  const bounds: Rect = { x0: SQUARE * 1.1, z0: SQUARE * 0.2, x1: SQUARE * 2.9, z1: SQUARE * 0.7 };
  const layoutOf = (kind: string, pins: (typeof link | typeof picture)[]) =>
    ({
      w: 6 * SQUARE,
      flip: false,
      pieces: [{ id: 'p1', kind, args: {}, shift: [0, 0], solid: [], bounds, pins }],
    }) as unknown as OfficeLayout;
  const floor = (solid: Rect[] = []) => squaresOf({ w: 6 * SQUARE, d: 4 * SQUARE, solid, tile: SQUARE });
  const hungOn = (kind: string, pins: (typeof link | typeof picture)[], solid?: Rect[]) =>
    hungIn({ workspace: 'w1', layout: layoutOf(kind, pins), floor: floor(solid) });
  const square = (c: number, r: number): [number, number] => [(c + 0.5) * SQUARE, (r + 0.5) * SQUARE];
  const cast = { desks: [], spots: [], papers: [] };
  const near = (hung: Hung[], at: [number, number]) =>
    nearOf({ me: { at, moving: false, facing: 'up' }, things: thingsOf({ cast, people: [], desk: DESKLIKE, hung }), was: null });

  it('opens from each free square in front of it, and from none behind or past it', () => {
    const hung = hungOn('screen', [link]);
    expect(near(hung, square(1, 1))).toMatchObject({ opens: 'web:https://www.example.com/a', title: 'example.com' });
    expect(near(hung, square(2, 1))?.opens).toBe('web:https://www.example.com/a');
    expect(near(hung, square(3, 1))).toBeNull();
    expect(near(hung, square(1, 0))).toBeNull();
    expect(near(hung, square(1, 2))).toBeNull();
  });

  it('leaves out a square taken, one past a wall, and a thing with neither free', () => {
    const taken = (c: number): Rect => ({ x0: c * SQUARE, z0: SQUARE, x1: (c + 1) * SQUARE, z1: 2 * SQUARE });
    expect(hungOn('easel', [picture], [taken(1)])[0].at).toEqual([square(2, 1)]);
    expect(near(hungOn('easel', [picture], [taken(1), taken(2)]), square(2, 1))).toBeNull();
    const wall = { x0: SQUARE, z0: SQUARE - 0.02, x1: 3 * SQUARE, z1: SQUARE + 0.02 };
    expect(hungOn('easel', [picture], [wall])[0].at).toEqual([]);
  });

  it('opens the one thing on a board, and the list of several; an empty one, or the team board, is not a thing', () => {
    expect(hungOn('board', [picture])[0]).toMatchObject({ opens: 'attached:f00/usage.png', title: 'usage.png' });
    expect(hungOn('board', [picture, link])[0]).toMatchObject({ opens: 'hung:w1/p1', title: 'Board', one: null });
    expect(hungOn('board', [])).toEqual([]);
    expect(hungOn('teamBoard', [link])).toEqual([]);
  });

  it('gives way to a person beside the founder when that is who it faces', () => {
    const sitter = { person: { key: 'a', name: 'a' } as Person, at: square(1, 1), where: square(0, 1) };
    const things = thingsOf({ cast: { ...cast, spots: [sitter] }, people: [], desk: DESKLIKE, hung: hungOn('screen', [link]) });
    const facing = (f: 'up' | 'left') => nearOf({ me: { at: square(1, 1), moving: false, facing: f }, things, was: null })?.key;
    expect(facing('up')).toBe('hung:p1.h1');
    expect(facing('left')).toBe('spot:a');
  });
});

describe('nearOf in reach of a person', () => {
  const sitter = (walls: { x0: number; z0: number; x1: number; z1: number }[] = []) => ({
    key: 'a',
    at: [1, 0.5] as [number, number],
    where: [1, 1] as [number, number],
    reach: { far: 0.78, walls },
    opens: 'chat:a',
    title: 'a',
  });
  const still = (x: number, z: number) => ({ at: [x, z] as [number, number], moving: false });

  it('is beside them from any side that close', () => {
    expect(nearOf({ me: still(1, 1.7), things: [sitter()], was: null })?.key).toBe('a');
    expect(nearOf({ me: still(1, 1.9), things: [sitter()], was: null })).toBeNull();
  });

  it('is not beside them through a wall', () => {
    const wall = { x0: 0, z0: 1.3, x1: 2, z1: 1.4 };
    expect(nearOf({ me: still(1, 1.7), things: [sitter([wall])], was: null })).toBeNull();
  });
});
