import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { fittedRoom, type Density } from '#src/town/fit.ts';
import { FRONT, HIRE_DESK, seatName, sq } from '#src/town/room.ts';
import { viewOf } from '#src/town/view.ts';

const person = (key: string, activity: Activity): Person => ({ key, name: key, activity, doing: null, queue: 0, cached: false });
const team = (n: number, activity: Activity = 'working'): House => {
  const people = Array.from({ length: n }, (_, i) => person(`p${i}`, activity));
  return { key: 'w', name: 'w', lead: people[0] ?? null, people, working: 0, decisions: [] };
};
/** Where a desk is drawn on the picture, in pixels. */
const deskAt = (h: House, key: string, density?: Density) => {
  const room = fittedRoom({ house: h, dark: new Set(), density });
  const [x, y, z] = room.blocks.find((b) => b.tag === `desk:${key}`)!.from;
  return viewOf(room).toPixel(x, y, z);
};

describe('fittedRoom', () => {
  it('draws the HQ at every size as a 4:3 picture, and every team office of rooms near that', () => {
    for (const n of [0, 1, 3, 8, 15, 30, 33, 61])
      for (const activity of ['working', 'resting'] as const) {
        const v = viewOf(fittedRoom({ house: { ...team(n, activity), lead: null, hq: true } }));
        expect(v.w / v.h).toBeCloseTo(4 / 3, 1);
      }
    for (const n of [1, 6, 12, 24])
      for (const density of ['wide'] as const) {
        const room = fittedRoom({ house: team(n), dark: new Set(), density });
        const v = viewOf(room);
        expect(v.w / v.h, `${density} ${n}`).toBeGreaterThan(1);
        expect(v.w / v.h, `${density} ${n}`).toBeLessThan(2.1);
      }
  });

  it("puts the HQ's free spot where one more person stands, also when the room reshapes for them, and a team's nowhere", () => {
    const hq = (n: number): House => ({ ...team(n), lead: null, hq: true });
    for (let n = 0; n <= 14; n++) {
      const after = fittedRoom({ house: hq(n + 1) }).places.find((p) => p.person.key === `p${n}`)!;
      expect(fittedRoom({ house: hq(n) }).join).toEqual([after.x, after.z]);
    }
    expect(fittedRoom({ house: team(3) }).join).toBeUndefined();
  });

  it('sizes a compact office by what is in it: at most a row of bare floor past its last desks, its picture wider than high', () => {
    for (let n = 0; n <= 40; n++) {
      const r = fittedRoom({ house: team(n, 'resting'), dark: new Set(), density: 'compact' });
      const desks = r.blocks.filter((b) => b.tag === HIRE_DESK);
      expect(r.d - FRONT - Math.max(...desks.map((b) => b.to[2])), `${n}`).toBeLessThanOrEqual(sq(9));
      const v = viewOf(r);
      expect(v.w / v.h, `${n}`).toBeGreaterThan(1);
      expect(v.w / v.h, `${n}`).toBeLessThan(2);
    }
  });

  it('keeps everyone on a sofa of their own in a compact office, in the same seat whatever the others do', () => {
    const seats = (h: House) =>
      fittedRoom({ house: h, dark: new Set(), density: 'compact' })
        .places.filter((p) => p.how === 'sofa')
        .map((p) => `${p.person.key} ${seatName(p)}`);
    for (const n of [1, 5, 9, 17, 24, 40]) {
      const all = seats(team(n, 'resting'));
      expect(new Set(all.map((s) => s.split(' ')[1])).size, `${n}`).toBe(n);
      // Every other one at work: those left resting keep the seats they had with everyone resting.
      const h = team(n, 'resting');
      const people = h.people.map((p, i): Person => (i % 2 ? { ...p, activity: 'working' } : p));
      for (const s of seats({ ...h, lead: people[0], people })) expect(all, `${n}`).toContain(s);
    }
  });

  it('draws the desks in the same place whoever rests on the sofas', () => {
    for (const density of [undefined, 'compact'] as const)
      for (const n of [1, 3, 5, 8, 10, 20, 30, 33])
        expect(deskAt(team(n, 'resting'), `p${n - 1}`, density)).toEqual(deskAt(team(n), `p${n - 1}`, density));
  });
});
