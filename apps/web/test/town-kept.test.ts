import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import type { House, Person } from '#src/town/model.ts';
import { DENSITIES, fittedRoom } from '#src/town/fit.ts';
import { keptOf, keptRoom } from '#src/town/kept.ts';
import { keptOfLayout, offered, offerOf, sameLayout } from '#src/town/offer.ts';
import { SQUARE, type Room } from '#src/town/room.ts';
import { placeOf } from '#src/town/steady.ts';
import { footprints } from '#src/town/scene3d.ts';
import { onSquares } from '#src/town/ground.ts';
import { squareAt, squaresFrom, stepsInto } from '#src/town/squares.ts';
import { squaresOf } from '#src/town/walk.ts';

const ACTIVITIES: Activity[] = ['working', 'resting', 'waking', 'asleep', 'held', 'error'];
const person = (i: number, activity: Activity): Person => ({
  key: `p${i}`,
  name: `p${i}`,
  activity,
  doing: null,
  queue: i % 4,
  cached: i % 5 === 3,
});
const house = (n: number, shift: number): House => {
  const people = Array.from({ length: n }, (_, i) => person(i, ACTIVITIES[(i + shift) % ACTIVITIES.length]));
  return { key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 2 };
};
/** Asserts whoever stands steps off its square onto floor one walks to from the door. */
function walkable(plain: Room, label: string) {
  const { room, solid } = onSquares(plain, footprints(plain.blocks), SQUARE);
  const floor = squaresOf({ w: room.w, d: room.d, solid, tile: SQUARE });
  const seen = new Set(squaresFrom(floor, room.entry).filter((i) => floor.free[i]));
  for (const p of room.places.filter((q) => q.how === 'door'))
    expect(stepsInto(floor, squareAt(floor, [p.x, p.z]), seen), `${p.person.key}, ${label}`).toBe(true);
}
const where = (r: Room) => r.places.map((p) => `${p.person.key} ${p.how} ${p.x.toFixed(3)},${p.z.toFixed(3)}`).sort();

describe('keptRoom', () => {
  it('draws a generated office again block for block, and seats everyone where it did', () => {
    for (let n = 1; n <= 20; n++)
      for (const density of DENSITIES)
        for (const layout of [0, 1, 7, 18]) {
          const plain = house(n, n + layout);
          // Every third in a team of two, so a team office is kept too.
          const teamed = { ...plain, people: plain.people.map((p, i) => (i % 3 ? p : { ...p, teamId: 1 + (i % 2) })) };
          const h =
            layout % 2
              ? {
                  ...teamed,
                  teams: [
                    { id: 1, name: 'A' },
                    { id: 2, name: 'B' },
                  ],
                }
              : plain;
          const room = fittedRoom({ house: h, dark: new Set(['p1']), density, layout });
          const kept = keptOf(room);
          expect(kept?.pieces.length, `${density} ${n}`).toBeGreaterThan(n);
          const again = keptRoom({ kept: kept!, house: h, dark: new Set(['p1']) });
          const label = `${density}, team of ${n}, layout ${layout}`;
          expect(again.blocks, label).toEqual(room.blocks);
          expect(where(again), label).toEqual(where(room));
          expect([again.w, again.d, again.entry], label).toEqual([room.w, room.d, room.entry]);
        }
  });

  it('keeps everyone of a team grown past its desks and sofas in the office, those over standing on foot', () => {
    for (const density of DENSITIES) {
      const room = fittedRoom({ house: house(3, 0), density });
      for (const shift of [0, 1]) {
        const grown = house(9, shift);
        const again = keptRoom({ kept: keptOf(room)!, house: grown });
        const shown = grown.people.filter((p) => placeOf(p) !== 'away');
        expect(new Set(again.places.map((p) => p.person.key)), density).toEqual(new Set(shown.map((p) => p.key)));
        walkable(again, `${density}, grown`);
      }
    }
  });

  it('seats a grown team at the layout it was kept with: the newcomer at the desk the founder hired at', () => {
    const room = fittedRoom({ house: house(4, 0), density: 'roomy' });
    const grown = house(5, 0);
    const again = keptRoom({ kept: keptOf(room)!, house: grown });
    const tags = new Set(again.blocks.map((b) => b.tag));
    expect(tags.has('desk:p4')).toBe(true);
  });

  it('moves a piece by whole squares, and only that piece', () => {
    const h = house(3, 0);
    const room = fittedRoom({ house: h, density: 'roomy' });
    const kept = keptOf(room)!;
    const k = kept.pieces.findIndex((p) => p.kind === 'sofa');
    const moved = { ...kept, pieces: kept.pieces.map((p, i) => (i === k ? { ...p, shift: [1, -2] as [number, number] } : p)) };
    const again = keptRoom({ kept: moved, house: h });
    const changed = again.blocks.filter((b, i) => b.from[0] !== room.blocks[i].from[0] || b.from[2] !== room.blocks[i].from[2]);
    expect(again.blocks.length).toBe(room.blocks.length);
    expect(changed.length).toBeGreaterThan(0);
    for (const b of changed) expect(b.part ?? '').toMatch(/@1,-2$/);
  });

  it('draws an office the daemon keeps as it was offered, and an offer read back is the same offer', () => {
    const sorted = (r: Room) => r.blocks.map((b) => JSON.stringify(b)).sort();
    for (const density of DENSITIES) {
      const h = house(5, 1);
      const room = fittedRoom({ house: h, density });
      const offered = offerOf(room, h)!;
      const back = JSON.parse(JSON.stringify(offered)) as typeof offered;
      expect(sameLayout(offered, { ...back, w: back.w })).toBe(true);
      expect(sameLayout(offered, { ...back, next: back.next + 1 })).toBe(false);
      const again = keptRoom({ kept: keptOfLayout(back), house: h });
      expect(sorted(again), density).toEqual(sorted(room));
      expect(where(again), density).toEqual(where(room));
    }
  });

  it('offers the same office whether its people work or rest at their desks', () => {
    const doing = (activity: Activity): House => {
      const h = house(6, 0);
      const people = h.people.map((p) => ({ ...p, activity, cached: true }));
      return { ...h, lead: people[0], people };
    };
    for (const density of DENSITIES) {
      const [work, rest] = [doing('working'), doing('resting')].map((h) => offerOf(fittedRoom({ house: h, density }), h)!);
      expect(sameLayout(work, rest), density).toBe(true);
    }
  });

  it('keeps the floor one walks on whether its people work or rest at their desks', () => {
    const doing = (activity: Activity): House => {
      const h = house(6, 0);
      const people = h.people.map((p) => ({ ...p, activity, cached: true }));
      return { ...h, lead: people[0], people };
    };
    const floorOf = (h: House, density: (typeof DENSITIES)[number]) => {
      const r = fittedRoom({ house: h, density });
      return squaresOf({ w: r.w, d: r.d, solid: footprints(r.blocks), tile: SQUARE });
    };
    for (const density of DENSITIES) {
      const [work, rest] = [floorOf(doing('working'), density), floorOf(doing('resting'), density)];
      expect([[...rest.free], [...(rest.shut ?? [])]], density).toEqual([[...work.free], [...(work.shut ?? [])]]);
    }
  });

  it('draws the chair of one resting at its desk as one at work has it while the people do not show', () => {
    const doing = (activity: Activity): House => {
      const h = house(6, 0);
      const people = h.people.map((p) => ({ ...p, activity, cached: true }));
      return { ...h, lead: people[0], people };
    };
    const [work, rest] = [doing('working'), doing('resting')];
    const chairs = (r: Room) => r.blocks.filter((b) => b.part?.startsWith('chair:'));
    for (const density of DENSITIES) {
      const kept = keptOf(fittedRoom({ house: work, density }))!;
      const usual = chairs(keptRoom({ kept, house: work }));
      expect(chairs(keptRoom({ kept, house: rest })), density).not.toEqual(usual);
      expect(chairs(keptRoom({ kept, house: rest, vacant: true })), density).toEqual(usual);
    }
  });

  it('marks each block of an office not arranged yet with its piece of the offer, as the office kept from it would', () => {
    for (const density of DENSITIES)
      for (const layout of [0, 18]) {
        const h = house(6, layout);
        const dark = new Set(['p2']);
        const made = offered(fittedRoom({ house: h, dark, density, layout }), h)!;
        const ids = made.offer.pieces.map((p) => p.id);
        const again = keptRoom({ kept: keptOfLayout(made.offer), house: h, dark, ids });
        const tagged = (r: Room) => r.blocks.map((b) => JSON.stringify(b)).sort();
        expect(tagged(made.room), `${density} ${layout}`).toEqual(tagged(again));
        expect(new Set(made.room.blocks.flatMap((b) => (b.piece ? [b.piece] : []))), `${density} ${layout}`).toEqual(new Set(ids));
      }
  });
});
