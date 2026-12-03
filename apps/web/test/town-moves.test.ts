import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import { crowdOf, SPEED, stepped, toDesks, type Mover, type Stage } from '#src/town/crowd.ts';
import type { House, Person } from '#src/town/model.ts';
import { changesOf, doorOf, routeOf, seatsOf, type Seat } from '#src/town/moves.ts';
import { planOf } from '#src/town/plan.ts';
import { freeAt, squaresOf, type Spot } from '#src/town/walk.ts';
import { SQUARE } from '#src/town/room.ts';
import { footprints } from '#src/town/scene3d.ts';

const person = (key: string, activity: Activity, { cached = false } = {}): Person => ({
  key,
  name: key,
  activity,
  doing: null,
  queue: 0,
  cached,
});
const house = (people: Person[]): House => ({ key: 'w', name: 'w', lead: people[0], people, working: 0, decisions: [] });
/** The room for `people` laid out as a team's office, its floor as the founder's (its squares), and its seats. */
const laid = (people: Person[]) => {
  const room = planOf({ house: house(people) });
  const floor = squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE });
  return { room, floor, seats: seatsOf(room, floor), door: doorOf(room) };
};
/** The stage of a laid room. */
const stageOf = (l: ReturnType<typeof laid>): Stage => ({
  ...l,
  people: l.room.people,
  layout: `${l.room.w}`,
});
/** Every step a walker takes along `turns`, a centimetre apart. */
const steps = (turns: Spot[]) =>
  turns.slice(1).flatMap((to, i) => {
    const from = turns[i];
    const n = Math.ceil(Math.hypot(to[0] - from[0], to[1] - from[1]) / 0.01);
    return Array.from({ length: n }, (_, k): Spot => [
      from[0] + ((to[0] - from[0]) * (k + 1)) / n,
      from[1] + ((to[1] - from[1]) * (k + 1)) / n,
    ]);
  });

describe('a person whose place changes', () => {
  const was = laid([person('a', 'working'), person('b', 'resting', { cached: true }), person('c', 'asleep')]);
  const now = laid([person('a', 'resting'), person('b', 'working'), person('c', 'waking')]);

  it('is seen to change only when its place does', () => {
    // a stops working and b starts while their caches live: each stays in its own chair.
    const resting = laid([person('a', 'resting', { cached: true }), person('b', 'working'), person('c', 'asleep')]);
    expect(changesOf(was.seats, resting.seats)).toEqual([]);
    // Once a's cache runs out it goes to a sofa.
    const sofa = laid([person('a', 'resting'), person('b', 'working'), person('c', 'asleep')]);
    expect(changesOf(resting.seats, sofa.seats).map((c) => c.key)).toEqual(['a']);
  });

  it('walks from its old seat to its new one: up to the floor, along free floor, down into the seat', () => {
    const changes = changesOf(was.seats, now.seats);
    expect(changes.map((c) => c.key).sort()).toEqual(['a', 'c']);
    const a = changes.find((c) => c.key === 'a')!;
    const route = routeOf({ floor: now.floor, door: now.door, from: a.from, to: a.to });
    expect(route[0]).toEqual(a.from!.at);
    expect(route.at(-1)).toEqual(a.to!.at);
    // Up by one side of the old chair, down by one side of the new, and every step between on free floor.
    const side = (seat: Seat, p: Spot) => (seat.sides ?? [seat.stand]).some((q) => q[0] === p[0] && q[1] === p[1]);
    expect(side(a.from!, route[1])).toBe(true);
    expect(side(a.to!, route.at(-2)!)).toBe(true);
    expect(steps(route.slice(1, -1)).every((p) => freeAt(now.floor, p))).toBe(true);
  });

  it('walks square by square between getting up and sitting down: one square up, down, left or right at a time', () => {
    const a = changesOf(was.seats, now.seats).find((c) => c.key === 'a')!;
    const way = routeOf({ floor: now.floor, door: now.door, from: a.from, to: a.to }).slice(1, -1);
    expect(way.length).toBeGreaterThan(2);
    for (const [i, p] of way.entries()) {
      for (const v of p) expect(v / SQUARE - 0.5 - Math.round(v / SQUARE - 0.5)).toBeCloseTo(0);
      if (i) expect(Math.abs(p[0] - way[i - 1][0]) + Math.abs(p[1] - way[i - 1][1])).toBeCloseTo(SQUARE);
    }
  });

  it('gets into a desk chair by the side nearer where it comes from', () => {
    const desk = [...now.seats.values()].find((s) => s.sides)!;
    const [left, right] = desk.sides!;
    const fromRight = { id: 'x', at: [right[0] + 2, right[1]] as Spot, stand: [right[0] + 2, right[1]] as Spot };
    const fromLeft = { id: 'y', at: [left[0] - 2, left[1]] as Spot, stand: [left[0] - 2, left[1]] as Spot };
    expect(routeOf({ floor: now.floor, door: now.door, from: fromRight, to: desk }).at(-2)).toEqual(right);
    expect(routeOf({ floor: now.floor, door: now.door, from: fromLeft, to: desk }).at(-2)).toEqual(left);
  });

  it('gets up out of a desk chair backwards, onto either square behind the two it stands across', () => {
    for (const seat of now.seats.values()) {
      if (!seat.sides) continue;
      expect(seat.sides[0][0]).toBeCloseTo(seat.at[0] - SQUARE / 2);
      expect(seat.sides[1][0]).toBeCloseTo(seat.at[0] + SQUARE / 2);
      for (const p of seat.sides) expect(freeAt(now.floor, p) && p[1] > seat.at[1] + SQUARE / 2).toBe(true);
      expect(freeAt(now.floor, seat.at)).toBe(false);
    }
    expect([...now.seats.values()].filter((s) => Math.abs(s.stand[1] - s.at[1]) <= 0.1)).not.toHaveLength(0);
  });

  it('comes in and goes away through the door', () => {
    const c = changesOf(was.seats, now.seats).find((c) => c.key === 'c')!;
    expect(c.from).toBeNull();
    const coming = routeOf({ floor: now.floor, door: now.door, from: null, to: c.to });
    expect(coming.slice(0, 2)).toEqual([now.door.out, now.door.inside]);
    const going = routeOf({ floor: now.floor, door: now.door, from: c.to, to: null });
    expect(going.slice(-2)).toEqual([now.door.inside, now.door.out]);
  });

  it('never moves further than its speed allows in a frame, and ends where its walk ends', () => {
    const seat = was.seats.get('a') as Seat;
    const route = routeOf({ floor: now.floor, door: now.door, from: seat, to: now.seats.get('a')! });
    let m: Mover = { at: route[0], path: route.slice(1), facing: 'down', walked: 0, row: 0, name: 'a', leaving: false };
    for (let i = 0; i < 2000 && m.path.length; i++) {
      const next = stepped(m, 1 / 60);
      expect(Math.hypot(next.at[0] - m.at[0], next.at[1] - m.at[1])).toBeLessThanOrEqual(SPEED / 60 + 1e-9);
      m = next;
    }
    expect(m.path).toEqual([]);
    expect(m.at).toEqual(route.at(-1));
  });

  it('walks when its desk is laid out elsewhere, as when a teammate before it leaves the team', () => {
    const four = laid(['a', 'b', 'c', 'd'].map((k) => person(k, 'working')));
    const three = laid(['a', 'c', 'd'].map((k) => person(k, 'working')));
    expect(changesOf(four.seats, three.seats).map((c) => c.key)).toEqual(['b', 'c', 'd']);
  });

  it('says who walks to its desk, whose screen lights once it sits', () => {
    const crowd = crowdOf();
    const before = laid([person('a', 'resting'), person('b', 'working'), person('c', 'working')]);
    crowd.place(stageOf(before));
    const now = stageOf(laid([person('a', 'working'), person('b', 'resting'), person('c', 'working')]));
    crowd.place(now);
    // a gets up from a sofa for its desk; b leaves its desk for a sofa.
    expect([...crowd.get().keys()].sort()).toEqual(['a', 'b']);
    expect(toDesks(crowd.get(), now)).toBe('a');
    // Drawn again with a's screen dark, every seat where it was: both walk on as they were.
    const was = crowd.get();
    crowd.place({ ...now, people: [...now.people] });
    expect(crowd.get()).toBe(was);
    crowd.place(null);
    // One coming in to rest at its desk while its cache lives has no screen to light.
    const cached = crowdOf();
    const resting = laid([person('a', 'resting'), person('b', 'working')]);
    cached.place(stageOf(resting));
    const back = stageOf(laid([person('a', 'resting', { cached: true }), person('b', 'working')]));
    cached.place(back);
    expect([[...cached.get().keys()], toDesks(cached.get(), back)]).toEqual([['a'], '']);
    cached.place(null);
  });

  it('goes out of the door looking as it did, though gone from the team', () => {
    const crowd = crowdOf();
    const two = laid([{ ...person('a', 'working'), name: 'Ana' }, person('b', 'working')]);
    crowd.place(stageOf(two));
    const one = laid([person('b', 'working')]);
    crowd.place(stageOf(one));
    const a = crowd.get().get('a');
    expect(a && { name: a.name, leaving: a.leaving, end: a.path.at(-1) }).toEqual({ name: 'Ana', leaving: true, end: two.door.out });
    crowd.place(null);
  });
});

describe('where one resting sits', () => {
  it('keeps its own sofa seat when a teammate gets up, and stays at its desk turned round while its cache lives', () => {
    const both = laid([person('a', 'resting'), person('b', 'resting'), person('c', 'resting', { cached: true })]);
    const one = laid([person('a', 'working'), person('b', 'resting'), person('c', 'resting', { cached: true })]);
    expect(one.seats.get('b')).toEqual(both.seats.get('b'));
    expect(both.seats.get('a')?.id.startsWith('sofa:')).toBe(true);
    const c = both.room.places.find((p) => p.person.key === 'c');
    expect(c && { how: c.how, turned: c.turned }).toEqual({ how: 'desk', turned: true });
    expect(one.room.places.find((p) => p.person.key === 'a')?.turned).toBe(false);
  });
});
