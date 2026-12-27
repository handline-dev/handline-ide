import { describe, expect, it, vi } from 'vitest';
import { PEOPLE } from '@handline/app-core/look';
import type { Activity } from '@handline/app-core/shared';
import { crowdOf, SPEED, stepped, toDesks, type Mover, type Stage } from '#src/town/crowd.ts';
import type { House, Person } from '#src/town/model.ts';
import { changesOf, desksOf, doorOf, routeOf, seatsOf, type Seat } from '#src/town/moves.ts';
import { planOf } from '#src/town/plan.ts';
import { freeAt, lengthOf, rushSpeed, squaresOf, through, type Floor, type Spot } from '#src/town/walk.ts';
import { onSquare, SQUARE } from '#src/town/room.ts';
import { fittedRoom } from '#src/town/fit.ts';
import { withHelpers } from '#src/town/helpers.ts';
import { footprints, wallsIn } from '#src/town/scene3d.ts';

const person = (key: string, activity: Activity, { cached = false } = {}): Person => ({
  key,
  name: key,
  activity,
  doing: null,
  queue: 0,
  cached,
});
const house = (people: Person[]): House => ({ key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 0 });
/** The room for `people` laid out as a team's office, its floor as the founder's (its squares), and its seats. */
const laid = (people: Person[]) => {
  const room = planOf({ house: house(people) });
  const floor = squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE });
  return { room, floor, seats: seatsOf(room, floor), desks: desksOf(room, floor), door: doorOf(room) };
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
    const side = (seat: Seat, p: Spot) => seat.sides.some((q) => q[0] === p[0] && q[1] === p[1]);
    expect(side(a.from!, route[1])).toBe(true);
    expect(side(a.to!, route.at(-2)!)).toBe(true);
    expect(steps(route.slice(1, -1)).every((p) => freeAt(now.floor, p))).toBe(true);
  });

  it('walks square by square between getting up and sitting down: one square along a side or corner to corner at a time', () => {
    const a = changesOf(was.seats, now.seats).find((c) => c.key === 'a')!;
    const way = routeOf({ floor: now.floor, door: now.door, from: a.from, to: a.to }).slice(1, -1);
    expect(way.length).toBeGreaterThan(2);
    for (const [i, p] of way.entries()) {
      for (const v of p) expect(v / SQUARE - 0.5 - Math.round(v / SQUARE - 0.5)).toBeCloseTo(0);
      if (!i) continue;
      const [dx, dz] = [Math.abs(p[0] - way[i - 1][0]), Math.abs(p[1] - way[i - 1][1])];
      expect(Math.max(dx, dz)).toBeCloseTo(SQUARE);
      expect(Math.min(dx, dz) < 1e-9 || Math.abs(Math.min(dx, dz) - SQUARE) < 1e-9).toBe(true);
    }
  });

  it('gets into a desk chair by the side nearer where it comes from', () => {
    const desk = [...now.seats.values()].find((s) => s.sides.length > 1)!;
    const lefts = desk.sides.filter((p) => p[0] < desk.at[0]);
    const rights = desk.sides.filter((p) => p[0] > desk.at[0]);
    const far = (dx: number): Seat => ({
      id: 'x',
      at: [desk.at[0] + dx, desk.at[1] + SQUARE],
      sides: [[desk.at[0] + dx, desk.at[1] + SQUARE]],
    });
    expect([far(3 * SQUARE), far(-3 * SQUARE)].every((f) => freeAt(now.floor, f.at))).toBe(true);
    expect(rights).toContainEqual(routeOf({ floor: now.floor, door: now.door, from: far(3 * SQUARE), to: desk }).at(-2));
    expect(lefts).toContainEqual(routeOf({ floor: now.floor, door: now.door, from: far(-3 * SQUARE), to: desk }).at(-2));
  });

  it('gets up out of a desk chair onto a free square beside the two it stands across, behind it or alongside', () => {
    for (const seat of now.seats.values()) {
      if (seat.sides.length < 2) continue;
      const under: Spot[] = [-1, 1].map((k) => [seat.at[0] + (k * SQUARE) / 2, onSquare(seat.at[1])]);
      const step = (p: Spot) => under.some((q) => Math.abs(Math.abs(p[0] - q[0]) + Math.abs(p[1] - q[1]) - SQUARE) < 1e-9);
      for (const p of seat.sides) expect(freeAt(now.floor, p) && step(p)).toBe(true);
      expect(freeAt(now.floor, seat.at)).toBe(false);
    }
  });

  it('never walks past a chair facing the camera to sit down in it, or past it once up', () => {
    const people = 'abcdefghij'.split('').map((k) => person(k, 'working'));
    people[0] = { ...people[0], helpers: ['t1', 't2'].map((k) => person(k, 'working')) };
    const room = withHelpers(fittedRoom({ house: house(people) }));
    const floor = squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE });
    const seats = seatsOf(room, floor);
    const facing = room.places.filter((p) => p.down || p.how === 'table');
    expect(facing.filter((p) => p.how === 'desk').length && facing.filter((p) => p.how === 'table').length).toBeTruthy();
    for (const p of facing) {
      const seat = seats.get(p.person.key)!;
      // The squares under the chair: a desk chair's two, a table chair's one.
      const under: Spot[] = (p.how === 'desk' ? [-1, 1] : [0]).map((k) => [onSquare(p.x + (k * SQUARE) / 2), onSquare(p.z)]);
      const by = (q: Spot) => under.some((u) => Math.abs(Math.abs(q[0] - u[0]) + Math.abs(q[1] - u[1]) - SQUARE) < 1e-9);
      // Only the last square before the chair, and the first after it, is beside it.
      expect(
        routeOf({ floor, door: doorOf(room), from: null, to: seat })
          .slice(0, -2)
          .some(by),
        p.person.key,
      ).toBe(false);
      expect(
        routeOf({ floor, door: doorOf(room), from: seat, to: null })
          .slice(2)
          .some(by),
        p.person.key,
      ).toBe(false);
    }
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
    let m: Mover = { at: route[0], path: route.slice(1), facing: 'down', walked: 0, look: PEOPLE[0], name: 'a', leaving: false };
    for (let i = 0; i < 2000 && m.path.length; i++) {
      const next = stepped(m, 1 / 60);
      expect(Math.hypot(next.at[0] - m.at[0], next.at[1] - m.at[1])).toBeLessThanOrEqual(SPEED / 60 + 1e-9);
      m = next;
    }
    expect(m.path).toEqual([]);
    expect(m.at).toEqual(route.at(-1));
  });

  it('hurries a walk too long to take a few seconds at its pace, and leaves a short one at it', () => {
    const long: Spot[] = [
      [0, 0],
      [20, 0],
      [20, 20],
    ];
    const far = lengthOf(long[0], long.slice(1));
    expect(rushSpeed(far, SPEED, 4)).toBeCloseTo(10);
    expect(rushSpeed(lengthOf([0, 0], [[3, 4]]), SPEED, 4)).toBe(SPEED);
    const m: Mover = { at: [0, 0], path: [[40, 0]], facing: 'down', walked: 0, look: PEOPLE[0], name: 'a', leaving: false, speed: 10 };
    expect(stepped(m, 0.1).at[0]).toBeCloseTo(1);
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
    const people = [person('a', 'working'), person('b', 'resting'), person('c', 'working')];
    // Before the office is laid out with a at its desk, so it is never drawn with a's screen lit and a still on its sofa.
    expect([toDesks(people, crowd.get(), null), toDesks(people, crowd.get(), crowd.stage())]).toEqual(['', 'a']);
    const now = stageOf(laid(people));
    crowd.place(now);
    // a gets up from a sofa for its desk; b leaves its desk for a sofa.
    expect([...crowd.get().keys()].sort()).toEqual(['a', 'b']);
    expect(toDesks(people, crowd.get(), now)).toBe('a');
    expect(toDesks(people, new Map(), now)).toBe('');
    // Drawn again with a's screen dark, every seat where it was: both walk on as they were.
    const was = crowd.get();
    crowd.place({ ...now, people: [...now.people] });
    expect(crowd.get()).toBe(was);
    crowd.place(null);
    // One coming in to rest at its desk while its cache lives has no screen to light.
    const cached = crowdOf();
    const resting = laid([person('a', 'resting'), person('b', 'working')]);
    cached.place(stageOf(resting));
    const rested = [person('a', 'resting', { cached: true }), person('b', 'working')];
    const back = stageOf(laid(rested));
    cached.place(back);
    expect([[...cached.get().keys()], toDesks(rested, cached.get(), back)]).toEqual([['a'], '']);
    cached.place(null);
  });

  it("keeps a temp's laptop away till it sits at its table: new to the office, then walking there", () => {
    const people = [{ ...person('a', 'resting'), helpers: [person('t1', 'working')] }];
    const without = stageOf(laid(people));
    expect([toDesks(people, new Map(), null), toDesks(people, new Map(), without)]).toEqual(['', 't1']);
    const room = withHelpers(planOf({ house: house(people) }));
    const floor = squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE });
    const seated: Stage = { ...without, seats: seatsOf(room, floor) };
    const walking = new Map([['t1', { coming: true } as Mover]]);
    const errand = new Map([['t1', {} as Mover]]);
    expect([walking, errand, new Map()].map((m) => toDesks(people, m, seated))).toEqual(['t1', '', '']);
    expect(withHelpers(planOf({ house: house(people) }), new Set(['t1'])).blocks.some((b) => b.part === 'laptop:t1')).toBe(false);
    expect(room.blocks.some((b) => b.part === 'laptop:t1')).toBe(true);
  });

  it('says who moves up a desk as a teammate ahead of it leaves, before the office is laid out so', () => {
    const crowd = crowdOf();
    const [a, b, c, d] = ['a', 'b', 'c', 'd'].map((k) => person(k, 'working'));
    const [four, three] = [laid([a, b, c, d]), laid([a, c, d])];
    const said = (people: Person[]) => toDesks(people, crowd.get(), crowd.stage());
    crowd.place(stageOf(four));
    expect([said([a, b, c, d]), said([a, c, d])]).toEqual(['', 'c,d']);
    crowd.place(stageOf(three));
    expect(said([a, c, d])).toBe('c,d');
    crowd.place(null);
  });

  it('is in its new seat at once when the window comes back after its walk began unseen', async () => {
    let next: FrameRequestCallback = () => {};
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => {
      next = f;
      return 1;
    });
    // A frame module of its own, with no frame asked for yet.
    vi.resetModules();
    const fresh = await import('#src/town/crowd.ts');
    const crowd = fresh.crowdOf();
    const [before, after] = [
      laid([person('a', 'working'), person('b', 'resting')]),
      laid([person('a', 'resting'), person('b', 'working')]),
    ];
    crowd.place(stageOf(before));
    crowd.place(stageOf(after));
    const start = performance.now();
    next(start + 16);
    expect([...crowd.get().keys()].sort()).toEqual(['a', 'b']);
    next(start + 5000);
    expect(crowd.get().size).toBe(0);
    crowd.place(null);
    vi.unstubAllGlobals();
  });

  it('goes out of the door looking as it did, though gone from the team', () => {
    const crowd = crowdOf();
    const ana = { ...person('a', 'working'), name: 'Ana', look: { head: 'hood', top: 'red', bottom: 'tan' } };
    const two = laid([ana, person('b', 'working')]);
    crowd.place(stageOf(two));
    const gone = () => {
      const a = crowd.get().get('a');
      return a && { name: a.name, look: a.look, leaving: a.leaving, end: a.path.at(-1) };
    };
    const out = { name: 'Ana', look: ana.look, leaving: true, end: two.door.out };
    const one = laid([person('b', 'working')]);
    crowd.place(stageOf(one));
    expect(gone()).toEqual(out);
    // Someone else getting up while it is still on its way out leaves it so.
    const moved = laid([person('b', 'resting')]);
    crowd.place(stageOf(moved));
    expect(gone()).toEqual(out);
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

describe('in an office of teams in rooms, laid out wide', () => {
  // Three teams, and five in none: the lead beside the founder, the rest in a room beside the hall.
  const TEAM_OF = [0, 0, 1, 2, 3, 1, 1, 2, 0, 3, 2, 0, 0, 2, 2];
  const keys = TEAM_OF.map((_, i) => `p${i}`);
  const office = (at: (key: string) => Activity, gone: string[] = []): Stage & { floor: Floor } => {
    const people = keys
      .filter((k) => !gone.includes(k))
      .map((k) => ({ ...person(k, at(k)), ...(TEAM_OF[keys.indexOf(k)] ? { groupId: TEAM_OF[keys.indexOf(k)] } : {}) }));
    people[2].helpers = ['t1', 't2'].map((k) => person(k, 'working'));
    const groups = [1, 2, 3].map((id) => ({ id, name: `Team ${id}` }));
    const room = withHelpers(fittedRoom({ house: { ...house(people), groups }, density: 'wide' }));
    const floor = { ...squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE }), walls: wallsIn(room.blocks) };
    return { seats: seatsOf(room, floor), desks: desksOf(room, floor), door: doorOf(room), floor, people: room.people, layout: 'teams' };
  };
  const resting = office(() => 'resting');
  /** Walks `turns` through no wall, and never further than a chair or a square corner to corner at once. */
  const walked = ({ walls }: Floor, turns: Spot[]) =>
    turns.slice(1).every((to, i) => {
      const from = turns[i];
      // One the new rooms' wall came to stand on steps out of it.
      const hit = walls!.some((w) => through(w, from, to) && !(i === 0 && through(w, from, from)));
      return Math.hypot(to[0] - from[0], to[1] - from[1]) < 2 * SQUARE && !hit;
    });

  it('walks between any two places through no wall', () => {
    const { floor, door, seats, desks } = resting;
    expect(floor.walls!.length).toBeGreaterThan(10);
    const kinds = [...seats, ...desks].map(([, seat]) => seat.id.split(':')[0]);
    expect(new Set(kinds)).toEqual(new Set(['sofa', 'desk', 'table']));
    const places = [...[...seats.values()].filter((_, i) => i % 4 === 0 || i >= keys.length), ...[...desks.values()].slice(0, 6), null];
    for (const key of keys) {
      const [from, to] = [seats.get(key)!, desks.get(key)!];
      for (const pair of [
        { from, to },
        { from: to, to: from },
      ]) {
        const route = routeOf({ floor, door, ...pair });
        expect(route.length > 1 && walked(floor, route), key).toBe(true);
      }
    }
    for (const from of places)
      for (const to of places) {
        if (from === to) continue;
        const route = routeOf({ floor, door, from, to });
        expect(route.length > 1 && walked(floor, route), `${from?.id} to ${to?.id}`).toBe(true);
      }
  });

  it('walks round the walls when it is sent on again while still getting up from its sofa', () => {
    vi.stubGlobal('requestAnimationFrame', () => 1);
    for (const key of keys) {
      const crowd = crowdOf();
      crowd.place(resting);
      const other = keys[(keys.indexOf(key) + 1) % keys.length];
      const up = office((k) => (k === key ? 'working' : 'resting'));
      crowd.place(up);
      // Someone else gets up the same moment; then it takes a teammate a paper, both before it is off the sofa.
      const both = office((k) => (k === key || k === other ? 'working' : 'resting'));
      crowd.place(both);
      const on = () => crowd.get().get(key)!;
      expect(walked(both.floor, [on().at, ...on().path]) && on().path.length > 2, key).toBe(true);
      expect(on().path.at(-1)).toEqual(both.seats.get(key)!.at);
      expect(crowd.errand(key, other)).toBe(true);
      expect(walked(both.floor, [on().at, ...on().path]), key).toBe(true);
      crowd.place(null);
    }
    vi.unstubAllGlobals();
  });

  it('walks through no wall when the rooms are laid out anew as teammates leave, and is there at once with no way', () => {
    vi.stubGlobal('requestAnimationFrame', () => 1);
    for (const gone of keys.slice(1)) {
      const crowd = crowdOf();
      crowd.place(resting);
      const now = office(() => 'working', [gone]);
      crowd.place(now);
      for (const [key, m] of crowd.get())
        expect(m.path.length > 0 && walked(now.floor, [m.at, ...m.path]), `${key} without ${gone}`).toBe(true);
      crowd.place(null);
    }
    // One asleep has a desk and no seat: as it goes nobody's seat changes but the rooms may, and one on its way walks on by the new ones.
    for (const gone of keys.slice(1)) {
      const crowd = crowdOf();
      const as = (k: string): Activity => (k === gone ? 'asleep' : k === 'p0' ? 'working' : 'resting');
      crowd.place(office((k) => (k === gone ? 'asleep' : 'resting')));
      crowd.place(office(as));
      const now = office(as, [gone]);
      crowd.place(now);
      for (const [key, m] of crowd.get()) expect(walked(now.floor, [m.at, ...m.path]), `${key} without ${gone} asleep`).toBe(true);
      crowd.place(null);
    }
    const [floor, sofa] = [{ ...resting.floor, free: new Uint8Array(resting.floor.free.length) }, resting.seats.get('p4')!];
    expect(routeOf({ floor, door: resting.door, from: sofa, to: resting.desks.get('p4')! })).toEqual([resting.desks.get('p4')!.at]);
    vi.unstubAllGlobals();
  });
});
