import { describe, expect, it } from 'vitest';
import type { House, Person } from '#src/town/model.ts';
import { inLine, visitTag, withVisitors } from '#src/town/visitors.ts';
import { othersHqs } from '#src/town/hqs.ts';
import { cityOf, hqOf, isHq } from '#src/town/city.ts';
import { planOf } from '#src/town/plan.ts';
import { onSquares } from '#src/town/ground.ts';
import { footprints } from '#src/town/scene3d.ts';
import { SQUARE, WALL_T } from '#src/town/room.ts';
import { squaresOf } from '#src/town/walk.ts';
import { doorOf, seatsOf } from '#src/town/moves.ts';
import { crowdOf, type Stage } from '#src/town/crowd.ts';

const person = (key: string): Person => ({ key, name: key, activity: 'working', doing: null, queue: 0, cached: false });
const house = (key: string, keys: string[], more: Partial<House> = {}): House => {
  const people = keys.map(person);
  return { key, name: key.toUpperCase(), lead: people[0] ?? null, people, working: 0, turn: 0, ...more };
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
  const visits = (h: House | undefined) => (h?.visitors ?? []).map((v) => [v.key, v.visit && visitTag(v.visit), v.activity, v.team]);

  it('is everyone of another office who asks, once each, the oldest ask first, three at most, the first saying how many more', () => {
    const [a, b, , hq] = withVisitors(houses, asking);
    expect(visits(b)).toEqual([
      ['a1', 'A a1 +1 more', 'you', 'A'],
      ['c1', '', 'you', 'C'],
      ['c2', '', 'you', 'C'],
    ]);
    expect(visits(a)).toEqual([
      ['c1', 'C c1', 'you', 'C'],
      ['b1', '', 'you', 'B'],
      ['c2', '', 'you', 'C'],
    ]);
    // The HQ has every decision on its desk already.
    expect(hq.visitors).toBeUndefined();
  });

  it('looks as it does in its own office', () => {
    const look = { head: 'hood', top: 'red', bottom: 'tan' };
    const home = { ...houses[0], people: houses[0].people.map((p) => ({ ...p, look })) };
    const [, b] = withVisitors([home, ...houses.slice(1)], asking);
    expect(b.visitors?.[0].look).toBe(look);
  });

  it('leaves an office alone when only its own people ask', () => {
    const [a] = withVisitors(houses, [{ agent: 'a1', at: at(0) }]);
    expect(a.visitors).toBeUndefined();
  });
});

describe("another person's HQ", () => {
  const houses = [house('a', ['a1', 'a2']), house('b', ['b1'])];
  const member = (key: string, more: Record<string, unknown> = {}) => ({
    key,
    display_name: `${key.toUpperCase()} Lee`,
    handle: key,
    role: 'member' as const,
    removed: false,
    invited_until: null,
    ...more,
  });
  const task = (to: string, acting: string, minute: number) => ({ id: 100 + minute, to, acting, state: 'doing', created: at(minute) });
  const people = [
    member('me'),
    member('mina', { look: { head: 'hood', top: 'red', bottom: 'tan' } }),
    member('gone', { removed: true }),
    member('asked', { invited_until: at(9) }),
  ];
  const tasks = [task('b1', 'mina', 2), task('a1', 'mina', 1), task('a2', 'me', 0), { ...task('a2', 'mina', 3), state: 'draft' }];

  it('stands for each other person who joined, them at its desk in their look, a paper and a place in line for each task on their turn', () => {
    const hqs = othersHqs({ people, me: 'me', tasks, houses });
    expect(hqs.map((h) => [h.key, h.name, h.turn, h.owner?.name, h.owner?.look])).toEqual([
      [hqOf('mina'), "MINA's HQ", 2, 'MINA Lee', { head: 'hood', top: 'red', bottom: 'tan' }],
    ]);
    expect((hqs[0].visitors ?? []).map((v) => [v.key, v.visit && visitTag(v.visit), v.activity, v.waits])).toEqual([
      ['a1', 'A a1', 'resting', { task: 101, holder: 'mina', more: 0 }],
      ['b1', '', 'resting', { task: 102, holder: 'mina', more: 0 }],
    ]);
  });

  it('is a glass building after the town hall, and none stands when one is alone on the board', () => {
    expect(othersHqs({ people: [member('me')], me: 'me', tasks, houses })).toEqual([]);
    const lots = cityOf(houses, 16 / 9, [hqOf('mina')]).lots.map((l) => l.key);
    expect(lots.slice(0, 4)).toEqual(['hq', '+settings', hqOf('mina'), 'a']);
    expect([isHq('hq'), isHq(hqOf('mina')), isHq('a')]).toEqual([true, true, false]);
  });
});

describe('the line by the door', () => {
  const visitors = ['x', 'y', 'z'].map((k) => ({ ...person(k), activity: 'you' as const, visit: { tag: '' } }));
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

  const T = SQUARE;
  const asked = visitors.map((v, i) => (i ? v : { ...v, visit: { tag: 'W x' } }));
  const lineIn = (w: number, door: number, solid: { x0: number; z0: number; x1: number; z1: number }[]) => {
    const room = { ...plan, w: w * T, d: 5 * T, entry: [(door + 0.5) * T, 4.5 * T] as [number, number], places: [], people: [] };
    return onSquares(inLine(room, asked), solid, T).room;
  };

  it("keeps the line on the door's side of a thin wall beside it, never on behind the wall", () => {
    // The door in a corridor, a wall on the edge two squares to its left, with a way round at the back into the room behind it.
    const lined = lineIn(7, 3, [{ x0: 2 * T - WALL_T / 2, z0: T, x1: 2 * T + WALL_T / 2, z1: 5 * T }]);
    expect(lined.places).toHaveLength(3);
    for (const p of lined.places) expect(p.x).toBeGreaterThan(2 * T);
  });

  it('keeps it out of the next room where the wall beside the door has an opening', () => {
    const lined = lineIn(8, 4, [
      { x0: 2 * T, z0: 0, x1: 3 * T, z1: 3 * T },
      { x0: 2 * T, z0: 4 * T, x1: 3 * T, z1: 5 * T },
    ]);
    expect(lined.places).toHaveLength(3);
    for (const p of lined.places) expect(p.x).toBeGreaterThan(3 * T);
  });

  it('stands only as many as the row has room for, clear of a coat stand, the first one telling the rest', () => {
    const stand = { x0: 3.45 * T, z0: 4.45 * T, x1: 3.55 * T, z1: 4.55 * T };
    const lined = lineIn(4, 1, [stand]);
    expect(lined.places.map((p) => Math.floor(p.x / T))).toEqual([0, 2]);
    expect(lined.people.filter((p) => p.visit).map((p) => p.visit && visitTag(p.visit))).toEqual(['W x +1 more', '']);
  });
});
