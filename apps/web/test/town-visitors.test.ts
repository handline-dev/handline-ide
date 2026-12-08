import { describe, expect, it } from 'vitest';
import type { House, Person } from '#src/town/model.ts';
import { inLine, rowsHere, withVisitors } from '#src/town/visitors.ts';
import { figuresOf } from '#src/town/sheet.ts';
import { planOf } from '#src/town/plan.ts';
import { onSquares } from '#src/town/ground.ts';
import { footprints } from '#src/town/scene3d.ts';
import { SQUARE } from '#src/town/room.ts';
import { squaresOf } from '#src/town/walk.ts';
import { doorOf, seatsOf } from '#src/town/moves.ts';
import { crowdOf, type Stage } from '#src/town/crowd.ts';

const person = (key: string): Person => ({ key, name: key, activity: 'working', doing: null, queue: 0, cached: false });
const house = (key: string, keys: string[], more: Partial<House> = {}): House => {
  const people = keys.map(person);
  return { key, name: key.toUpperCase(), lead: people[0] ?? null, people, working: 0, decisions: [], ...more };
};
const at = (minute: number) => new Date(Date.UTC(2026, 0, 1, 0, minute)).toISOString();

describe('who comes to an office to wait on the founder', () => {
  const houses = [house('a', ['a1', 'a2']), house('b', ['b1']), house('c', ['c1', 'c2']), house('hq', [], { hq: true })];
  const asking = [
    { agent: 'c1', at: at(1) },
    { agent: 'a1', at: at(0) },
    { agent: 'b1', at: at(2) },
    { agent: 'a1', at: at(3) },
    { agent: 'c2', at: at(4) },
    { agent: 'a2', at: at(5) },
  ];
  const visits = (h: House | undefined) => (h?.visitors ?? []).map((v) => [v.key, v.visit?.tag, v.activity, v.team]);

  it('is everyone of another office who asks, once each, the oldest ask first, three at most, the last saying how many more', () => {
    const [a, b, , hq] = withVisitors(houses, asking);
    expect(visits(b)).toEqual([
      ['a1', 'a1 · A', 'you', 'A'],
      ['c1', '', 'you', 'C'],
      ['c2', '+1', 'you', 'C'],
    ]);
    expect(visits(a)).toEqual([
      ['c1', 'c1 · C', 'you', 'C'],
      ['b1', '', 'you', 'B'],
      ['c2', '', 'you', 'C'],
    ]);
    // The HQ has every decision on its desk already.
    expect(hq.visitors).toBeUndefined();
  });

  it('looks as its own office draws it, and takes no figure from the people of the office it visits', () => {
    const [, b] = withVisitors(houses, asking);
    const home = figuresOf(houses[0].people);
    expect(b.visitors?.[0].visit?.row).toBe(home.get('a1'));
    const rows = rowsHere([...b.people, ...(b.visitors ?? [])]);
    expect(rows.get('b1')).toBe(figuresOf(b.people).get('b1'));
    expect(rows.get('a1')).toBe(home.get('a1'));
  });

  it('leaves an office alone when only its own people ask', () => {
    const [a] = withVisitors(houses, [{ agent: 'a1', at: at(0) }]);
    expect(a.visitors).toBeUndefined();
  });
});

describe('the line by the door', () => {
  const visitors = ['x', 'y', 'z'].map((k, i) => ({ ...person(k), activity: 'you' as const, visit: { tag: '', row: i } }));
  const plan = planOf({ house: house('w', ['w1', 'w2']) });
  const stage = (line: Person[]): Stage => {
    const fitted = inLine(plan, line);
    const { room, solid } = onSquares(fitted, footprints(fitted.blocks), SQUARE);
    const floor = squaresOf({ w: room.w, d: room.d, solid, tile: SQUARE });
    return { seats: seatsOf(room, floor), door: doorOf(room), floor, people: room.people, layout: `${room.w}` };
  };

  it('stands each on a square of its own, packed side by side, the first nearest the door yet not beside it', () => {
    const s = stage(visitors);
    const spots = visitors.map((v) => s.seats.get(v.key)?.at ?? [NaN, NaN]);
    const fromDoor = spots.map(([x, z]) => Math.hypot(x - s.door.inside[0], z - s.door.inside[1]));
    expect(fromDoor[0]).toBeGreaterThan(SQUARE * 1.5);
    expect([...fromDoor].sort((p, q) => p - q)).toEqual(fromDoor);
    for (let i = 1; i < spots.length; i++)
      expect(Math.hypot(spots[i][0] - spots[i - 1][0], spots[i][1] - spots[i - 1][1])).toBeCloseTo(SQUARE);
  });

  it('walks the one answered out of the door and steps the rest up', () => {
    const crowd = crowdOf();
    crowd.place(stage(visitors));
    const answered = visitors.slice(1);
    crowd.place(stage(answered));
    const moving = crowd.get();
    expect(moving.get('x')?.leaving).toBe(true);
    expect(moving.get('x')?.path.at(-1)).toEqual(doorOf(plan).out);
    expect([moving.get('y')?.leaving, moving.get('z')?.leaving]).toEqual([false, false]);
    crowd.place(null);
  });
});
