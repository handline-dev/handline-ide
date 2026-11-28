import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { planOf } from '#src/town/plan.ts';
import { PLAN_BOARD } from '#src/town/room.ts';
import { seatName, type Room } from '#src/town/room.ts';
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

describe('planOf', () => {
  it('lets everyone walk from the door to every desk and sofa seat, at any team size and density', () => {
    for (let n = 1; n <= 24; n++) {
      for (const [activity, density] of [
        ['working', 'roomy'],
        ['resting', 'roomy'],
        ['working', 'compact'],
        ['resting', 'compact'],
      ] as const) {
        const room = planOf(team(n, activity), new Set(), density);
        const solid = room.blocks.filter((b) => b.solid).map((b) => ({ x0: b.from[0], z0: b.from[2], x1: b.to[0], z1: b.to[2] }));
        // A body wider than the founder's, so every way in reads as a walkway, not a squeeze.
        const floor = floorOf(room.w, room.d, solid, { cell: 0.05, body: 0.2, top: 0.12 });
        const entry = nearestFree(floor, room.entry);
        expect(entry, `door, ${density} team of ${n}`).not.toBeNull();
        const seen = reached(floor, entry!);
        // Beside the floor plan, where the layout is picked.
        const stand = room.blocks.filter((b) => b.tag === PLAN_BOARD);
        const board: Spot = [Math.max(...stand.map((b) => b.to[0])) + 0.2, Math.max(...stand.map((b) => b.to[2])) + 0.2];
        const atBoard = nearestFree(floor, board);
        expect(
          atBoard && seen[Math.floor(atBoard[1] / floor.cell) * floor.cols + Math.floor(atBoard[0] / floor.cell)],
          `board, ${density} team of ${n}`,
        ).toBe(1);
        for (const p of room.places) {
          const goal = nearestFree(floor, [p.x, p.z]);
          const near = goal && Math.hypot(goal[0] - p.x, goal[1] - p.z) < 0.5;
          const way = goal && seen[Math.floor(goal[1] / floor.cell) * floor.cols + Math.floor(goal[0] / floor.cell)];
          expect(near && way === 1, `${p.person.key} (${p.how}), ${density} team of ${n}`).toBe(true);
        }
      }
    }
  });

  it('keeps a compact office to the team rooms, hall and lounge, no deeper than a roomy one', () => {
    for (const n of [1, 3, 12, 24]) {
      const [compact, roomy] = [planOf(team(n), new Set(), 'compact'), planOf(team(n))];
      const kinds = (r: typeof roomy) => r.blocks.map((b) => b.part ?? '');
      expect(kinds(compact).some((k) => k.startsWith('glass:meeting') || k.startsWith('seat:') || k.startsWith('printer'))).toBe(false);
      expect(kinds(compact).some((k) => k.startsWith('counter:'))).toBe(true);
      expect(compact.d).toBeLessThanOrEqual(roomy.d);
      expect(compact.places.length).toBe(roomy.places.length);
    }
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
