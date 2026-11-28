import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { planOf } from '#src/town/plan.ts';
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
  return { key: 'w', name: 'w', lead: people[0], people, working: 0, decisions: [] };
};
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
  it('lets everyone walk from the door to every desk and sofa seat, at any team size', () => {
    for (let n = 1; n <= 24; n++) {
      for (const activity of ['working', 'resting'] as const) {
        const room = planOf(team(n, activity));
        const solid = room.blocks.filter((b) => b.solid).map((b) => ({ x0: b.from[0], z0: b.from[2], x1: b.to[0], z1: b.to[2] }));
        // A body wider than the founder's, so every way in reads as a walkway, not a squeeze.
        const floor = floorOf(room.w, room.d, solid, { cell: 0.05, body: 0.2, top: 0.12 });
        const entry = nearestFree(floor, room.entry);
        expect(entry, `door, team of ${n}`).not.toBeNull();
        const seen = reached(floor, entry!);
        for (const p of room.places) {
          const goal = nearestFree(floor, [p.x, p.z]);
          const near = goal && Math.hypot(goal[0] - p.x, goal[1] - p.z) < 0.5;
          const way = goal && seen[Math.floor(goal[1] / floor.cell) * floor.cols + Math.floor(goal[0] / floor.cell)];
          expect(near && way === 1, `${p.person.key} (${p.how}), team of ${n}`).toBe(true);
        }
      }
    }
  });

  it('gives each person a desk and the hire desk one more, shared over rooms of at most six', () => {
    for (const n of [1, 3, 5, 11, 12, 17]) {
      const room = planOf(team(n));
      const desks = room.blocks.filter((b) => b.tag && b.part?.startsWith('desk:')).map((b) => b.tag);
      expect(desks).toEqual([...team(n).people.map((p) => `desk:${p.key}`), 'desk:hire', 'desk:you']);
    }
  });
});
