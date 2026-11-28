import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { LAYOUTS, layoutOf, rerolled } from '#src/town/layout.ts';
import { hasMeeting, planOf } from '#src/town/plan.ts';
import { PLAN_BOARD, seatName, type Room } from '#src/town/room.ts';
import { floorOf, nearestFree, type Floor, type Spot } from '#src/town/walk.ts';

const person = (key: string, activity: Activity, cached = false): Person => ({
  key,
  name: key,
  activity,
  doing: null,
  queue: 0,
  cached,
});
const team = (n: number, activity: Activity = 'working'): House => {
  const people = Array.from({ length: n }, (_, i) => person(`p${i}`, activity));
  return house(people);
};
const house = (people: Person[]): House => ({ key: 'w', name: 'w', lead: people[0], people, working: 0, decisions: [] });
const desks = (r: Room) => r.blocks.filter((b) => b.tag && b.part?.startsWith('desk:')).map((b) => b.tag);
/** The cells a walk from `from` reaches. */
function reached(f: Floor, [x, z]: Spot): Uint8Array {
  const seen = new Uint8Array(f.cols * f.rows);
  const todo = [Math.floor(z / f.cell) * f.cols + Math.floor(x / f.cell)];
  seen[todo[0]] = 1;
  while (todo.length) {
    const i = todo.pop()!;
    const [c, r] = [i % f.cols, Math.floor(i / f.cols)];
    for (const [dc, dr] of [
      [1, 0],
      [-1, 0],
      [0, 1],
      [0, -1],
    ]) {
      const [c2, r2] = [c + dc, r + dr];
      const j = r2 * f.cols + c2;
      if (c2 < 0 || r2 < 0 || c2 >= f.cols || r2 >= f.rows || seen[j] || !f.free[j]) continue;
      seen[j] = 1;
      todo.push(j);
    }
  }
  return seen;
}

/** Asserts each place in `room` is reached on foot from its door. */
function walkable(room: Room, label: string) {
  const solid = room.blocks.filter((b) => b.solid).map((b) => ({ x0: b.from[0], z0: b.from[2], x1: b.to[0], z1: b.to[2] }));
  // A body wider than the founder's, so every way in reads as a walkway, not a squeeze.
  const floor = floorOf(room.w, room.d, solid, { cell: 0.05, body: 0.2, top: 0.12 });
  const entry = nearestFree(floor, room.entry);
  expect(entry, `door, ${label}`).not.toBeNull();
  const seen = reached(floor, entry!);
  const way = (spot: Spot | null) => spot && seen[Math.floor(spot[1] / floor.cell) * floor.cols + Math.floor(spot[0] / floor.cell)];
  // Beside the floor plan, where the layout is picked: right of it, or left of it in a mirrored office.
  const stand = room.blocks.filter((b) => b.tag === PLAN_BOARD);
  const sides: Spot[] = [
    [Math.max(...stand.map((b) => b.to[0])) + 0.2, Math.max(...stand.map((b) => b.to[2])) + 0.2],
    [Math.min(...stand.map((b) => b.from[0])) - 0.2, Math.max(...stand.map((b) => b.to[2])) + 0.2],
  ];
  expect(
    sides.some((s) => way(nearestFree(floor, s)) === 1),
    `board, ${label}`,
  ).toBe(true);
  for (const p of room.places) {
    const goal = nearestFree(floor, [p.x, p.z]);
    const near = goal && Math.hypot(goal[0] - p.x, goal[1] - p.z) < 0.5;
    expect(near && way(goal) === 1, `${p.person.key} (${p.how}), ${label}`).toBe(true);
  }
}

describe('planOf', () => {
  it('lets everyone walk from the door to every desk and sofa seat, at any team size and density', () => {
    for (let n = 1; n <= 24; n++)
      for (const activity of ['working', 'resting'] as const)
        for (const density of ['roomy', 'compact'] as const)
          walkable(planOf(team(n, activity), new Set(), layoutOf(0), density), `${density} team of ${n}`);
  });

  it('keeps a compact office to the team rooms, hall and lounge, no deeper than a roomy one', () => {
    for (const n of [1, 3, 12, 24]) {
      const [compact, roomy] = [planOf(team(n), new Set(), layoutOf(0), 'compact'), planOf(team(n))];
      const kinds = (r: typeof roomy) => r.blocks.map((b) => b.part ?? '');
      expect(kinds(compact).some((k) => k.startsWith('glass:meeting') || k.startsWith('seat:') || k.startsWith('printer'))).toBe(false);
      expect(kinds(compact).some((k) => k.startsWith('counter:'))).toBe(true);
      expect(compact.d).toBeLessThanOrEqual(roomy.d);
      expect(compact.places.length).toBe(roomy.places.length);
    }
  });

  it('keeps every desk and sofa seat in reach in every layout, roomy or compact', () => {
    for (let k = 0; k < LAYOUTS; k++)
      for (const n of [1, 6, 12])
        for (const activity of ['working', 'resting'] as const)
          for (const density of ['roomy', 'compact'] as const)
            walkable(planOf(team(n, activity), new Set(), layoutOf(k), density), `${density} layout ${k}, team of ${n}`);
  });

  it('rolls an office that looks different each time, over all of those', () => {
    const blocks = (k: number, n: number) => JSON.stringify(planOf(team(n), new Set(), layoutOf(k)).blocks);
    for (const [n, meeting] of [
      [3, false],
      [12, true],
    ] as const) {
      expect(hasMeeting(n)).toBe(meeting);
      const seen = new Set<number>();
      for (let r = 0; r < 1; r += 1 / 256) seen.add(rerolled(0, meeting, () => r));
      const looks = new Set([...seen].map((k) => blocks(k, n)));
      expect(looks.has(blocks(0, n))).toBe(false);
      // Every look but the one shown; with no meeting room, two of the three orders of the rooms beside the hall look the same.
      expect(looks.size).toBe(meeting ? LAYOUTS - 1 : (LAYOUTS * 2) / 3 - 1);
    }
  });

  it('mirrors a flipped office', () => {
    const flipped = Array.from({ length: LAYOUTS }, (_, k) => layoutOf(k)).find((l) => l.flip)!;
    const [room, plain] = [planOf(team(5), new Set(), flipped), planOf(team(5), new Set(), { ...flipped, flip: false })];
    expect(room.entry).toEqual([plain.w - plain.entry[0], plain.entry[1]]);
    expect(room.places.map((p) => p.x)).toEqual(plain.places.map((p) => plain.w - p.x));
    for (const b of room.blocks) expect(b.from[0]).toBeLessThanOrEqual(b.to[0]);
  });

  it('gives each person a desk and the hire desk one more, shared over rooms of at most six', () => {
    for (const n of [0, 1, 3, 5, 11, 12, 17]) {
      const room = planOf(team(n));
      expect(desks(room)).toEqual([...team(n).people.map((p) => `desk:${p.key}`), 'desk:hire', 'desk:you']);
      // The hire desk: an empty chair at a dark screen, no papers, nobody sitting.
      expect(room.blocks.some((b) => b.tag === 'desk:hire' && b.part?.startsWith('chair:'))).toBe(true);
      expect(room.blocks.some((b) => b.tag === 'papers:hire')).toBe(false);
      expect(room.places.some((p) => p.chair === 'desk:hire')).toBe(false);
    }
  });

  it("stacks a paper per queued task on each desk and per decision on the founder's, up to a limit", () => {
    const h = house([{ ...person('a', 'working'), queue: 3 }, { ...person('b', 'resting'), queue: 52 }, person('c', 'asleep')]);
    const r = planOf({ ...h, decisions: [{ id: '1', task: 1, title: 't', agent: 'a', house: 'w' }] });
    const count = (tag: string) => r.blocks.filter((b) => b.kind === 'paper' && b.tag === tag).length;
    expect([count('papers:a'), count('papers:b'), count('papers:c'), count('papers:you')]).toEqual([3, 14, 0, 1]);
  });

  it('puts each where its state says and lights only the working and the waiting', () => {
    const r = planOf(
      house([
        person('a', 'working'),
        person('b', 'you'),
        person('c', 'asleep'),
        person('d', 'resting'),
        person('e', 'waking'),
        person('f', 'held'),
        person('g', 'resting', true),
      ]),
    );
    // At their desks: working, waiting for the founder, on hold, and the idle one whose prompt cache lives; the one whose cache ran
    // out on a sofa; the starting one by the founder's desk, the asleep nowhere.
    const where = Object.fromEntries(r.places.map((p) => [p.person.key, p.how]));
    expect(where).toEqual({ a: 'desk', b: 'desk', f: 'desk', g: 'desk', d: 'sofa', e: 'door' });
    expect(r.blocks.filter((b) => b.kind === 'lit')).toHaveLength(2);
  });

  it('keeps the screen of one still walking to its desk dark', () => {
    const h = house([person('a', 'working'), person('b', 'you'), person('c', 'working')]);
    const lit = (r: Room) => r.blocks.filter((b) => b.kind === 'lit').map((b) => b.tag ?? 'lit');
    expect(lit(planOf(h))).toEqual(['screen:a', 'lit', 'screen:c']);
    expect(lit(planOf(h, new Set(['a', 'b'])))).toEqual(['screen:c']);
  });

  it('has a sofa seat of its own for each idle one, however many', () => {
    for (let n = 1; n <= 24; n++) {
      const seats = planOf(team(n, 'resting')).places;
      expect(seats.every((p) => p.how === 'sofa')).toBe(true);
      expect(new Set(seats.map(seatName)).size, `team of ${n}`).toBe(n);
    }
  });
});
