import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { fittedRoom } from '#src/town/fit.ts';
import { viewOf } from '#src/town/view.ts';

const person = (key: string, activity: Activity): Person => ({ key, name: key, activity, doing: null, queue: 0, cached: false });
const team = (n: number, activity: Activity = 'working'): House => {
  const people = Array.from({ length: n }, (_, i) => person(`p${i}`, activity));
  return { key: 'w', name: 'w', lead: people[0] ?? null, people, working: 0, decisions: [] };
};
/** Where a desk is drawn on the picture, in pixels. */
const deskAt = (h: House, key: string) => {
  const room = fittedRoom(h);
  const [x, y, z] = room.blocks.find((b) => b.tag === `desk:${key}`)!.from;
  return viewOf(room).toPixel(x, y, z);
};

describe('fittedRoom', () => {
  it('draws the HQ at every size as a 4:3 picture, and every team office of rooms near that', () => {
    for (const n of [0, 1, 3, 8, 15, 30, 33, 61])
      for (const activity of ['working', 'resting'] as const) {
        const v = viewOf(fittedRoom({ ...team(n, activity), lead: null, hq: true }));
        expect(v.w / v.h).toBeCloseTo(4 / 3, 1);
      }
    for (const n of [1, 6, 12, 24])
      for (const density of ['wide'] as const) {
        const v = viewOf(fittedRoom(team(n), new Set(), density));
        expect(v.w / v.h, `${density} ${n}`).toBeGreaterThan(1);
        expect(v.w / v.h, `${density} ${n}`).toBeLessThan(2.1);
      }
  });

  it("puts the HQ's free spot where one more person stands, also when the room reshapes for them, and a team's nowhere", () => {
    const hq = (n: number): House => ({ ...team(n), lead: null, hq: true });
    for (let n = 0; n <= 14; n++) {
      const after = fittedRoom(hq(n + 1)).places.find((p) => p.person.key === `p${n}`)!;
      expect(fittedRoom(hq(n)).join).toEqual([after.x, after.z]);
    }
    expect(fittedRoom(team(3)).join).toBeUndefined();
  });

  it('draws the desks in the same place whoever rests on the sofas', () => {
    for (const n of [1, 3, 5, 8, 10, 20, 30, 33]) expect(deskAt(team(n, 'resting'), `p${n - 1}`)).toEqual(deskAt(team(n), `p${n - 1}`));
  });
});
