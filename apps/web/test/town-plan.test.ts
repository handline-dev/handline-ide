import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import type { House, Person } from '#src/town/model.ts';
import { LAYOUTS, layoutOf, rerolled } from '#src/town/layout.ts';
import { hasMeeting, planOf } from '#src/town/plan.ts';
import { planWide } from '#src/town/planWide.ts';
import { signsOf } from '#src/town/groupSigns.ts';
import { HIRE_DESK, MY_CHAIR, MY_DESK, seatName, SQUARE, WALLS, type Room } from '#src/town/room.ts';
import { footprints } from '#src/town/scene3d.ts';
import { seatOf } from '#src/town/moves.ts';
import { fittedRoom } from '#src/town/fit.ts';
import { squareAt, squaresFrom } from '#src/town/squares.ts';
import { squaresOf, type Spot } from '#src/town/walk.ts';

const person = (key: string, activity: Activity, { cached = false } = {}): Person => ({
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
const house = (people: Person[]): House => ({ key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 0 });
const desks = (r: Room) => r.blocks.filter((b) => b.tag && b.part?.startsWith('desk:')).map((b) => b.tag);
/** Asserts each place in `room` is reached on foot, square by square and never across a wall, from its door: the square one gets up to
 *  from it. */
function walkable(room: Room, label: string) {
  const floor = squaresOf({ w: room.w, d: room.d, solid: footprints(room.blocks), tile: SQUARE });
  const seen = new Set(squaresFrom(floor, room.entry).filter((i) => floor.free[i]));
  for (const p of room.places) {
    const near = (up: Spot) => Math.hypot(up[0] - p.x, up[1] - p.z) < 0.6 && seen.has(squareAt(floor, up));
    expect(seatOf(p, floor).sides.some(near), `${p.person.key} (${p.how}), ${label}`).toBe(true);
  }
}

describe('planOf', () => {
  it('lets everyone walk from the door to every desk and sofa seat, at any team size and density', () => {
    for (let n = 1; n <= 24; n++)
      for (const activity of ['working', 'resting'] as const)
        for (const density of ['roomy', 'compact', 'wide'] as const) {
          const people = team(n, activity);
          walkable(fittedRoom({ house: people, dark: new Set(), density }), `${density} team of ${n}`);
        }
  });

  it('lays a compact office out as one box: a desk for each agent and one to hire at, a sofa seat for each one resting, no rooms', () => {
    for (const n of [1, 5, 12]) {
      const room = fittedRoom({ house: team(n, 'resting'), dark: new Set(), density: 'compact' });
      const tags = room.blocks.map((b) => b.tag ?? '');
      expect(tags.filter((t) => t.startsWith('desk:') && t !== MY_DESK && t !== HIRE_DESK && !t.includes('papers'))).toHaveLength(n);
      expect(tags).toContain(HIRE_DESK);
      expect(room.places.filter((p) => p.how === 'sofa')).toHaveLength(n);
      expect(room.blocks.some((b) => b.part?.startsWith('glass:meeting'))).toBe(false);
    }
  });

  it('keeps every desk and sofa seat in reach in every roomy layout', () => {
    for (let k = 0; k < LAYOUTS; k++)
      for (const n of [1, 6, 8, 12])
        for (const activity of ['working', 'resting'] as const) {
          const plan = planOf({ house: team(n, activity), dark: new Set(), layout: layoutOf(k) });
          walkable(plan, `layout ${k}, team of ${n}`);
          // No room is shut off, those with no seat in them either.
          const floor = squaresOf({ w: plan.w, d: plan.d, solid: footprints(plan.blocks), tile: SQUARE });
          const reached = new Set(squaresFrom(floor, plan.entry));
          const cut = Array.from(floor.free).filter((free, i) => free && !reached.has(i)).length;
          expect(cut, `squares cut off, layout ${k}, team of ${n}`).toBeLessThan(10);
        }
  });

  it('rolls an office that looks different each time, over all of those', () => {
    const blocks = (k: number, n: number) => JSON.stringify(planOf({ house: team(n), dark: new Set(), layout: layoutOf(k) }).blocks);
    for (const [n, meeting] of [
      [3, false],
      [12, true],
    ] as const) {
      expect(hasMeeting(team(n))).toBe(meeting);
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
    const [room, plain] = [
      planOf({ house: team(5), dark: new Set(), layout: flipped }),
      planOf({ house: team(5), dark: new Set(), layout: { ...flipped, flip: false } }),
    ];
    expect(room.entry).toEqual([plain.w - plain.entry[0], plain.entry[1]]);
    expect(room.places.map((p) => p.x)).toEqual(plain.places.map((p) => plain.w - p.x));
    for (const b of room.blocks) expect(b.from[0]).toBeLessThanOrEqual(b.to[0]);
  });

  it('gives each person a desk and the hire desk one more, shared over rooms of at most six', () => {
    for (const n of [0, 1, 3, 5, 11, 12, 17]) {
      const room = planOf({ house: team(n) });
      expect(desks(room)).toEqual([...team(n).people.map((p) => `desk:${p.key}`), 'desk:hire', 'desk:you']);
      // The hire desk: an empty chair at a dark screen, no papers, nobody sitting.
      expect(room.blocks.some((b) => b.tag === 'desk:hire' && b.part?.startsWith('chair:'))).toBe(true);
      expect(room.blocks.some((b) => b.tag === 'papers:hire')).toBe(false);
      expect(room.places.some((p) => p.chair === 'desk:hire')).toBe(false);
    }
  });

  it('seats a wide office at desks in pairs face to face, every other one turned to the camera across its desk', () => {
    const room = fittedRoom({ house: team(5), dark: new Set(), density: 'wide' });
    const seats = room.places.filter((p) => p.how === 'desk' && p.person.key !== 'you');
    expect(seats.map((p) => !!p.down)).toEqual([true, false, true, false, true]);
    for (const i of [0, 2]) {
      expect(seats[i].x).toBe(seats[i + 1].x);
      expect(seats[i].turned && seats[i].z < seats[i + 1].z).toBe(true);
    }
  });

  it("stacks a paper per queued task on each desk and per decision on the founder's, up to a limit", () => {
    const h = house([{ ...person('a', 'working'), queue: 3 }, { ...person('b', 'resting'), queue: 52 }, person('c', 'asleep')]);
    const r = planOf({ house: { ...h, turn: 1 } });
    const count = (tag: string) => r.blocks.filter((b) => b.kind === 'paper' && b.tag === tag).length;
    expect([count('papers:a'), count('papers:b'), count('papers:c'), count('papers:you')]).toEqual([3, 14, 0, 1]);
  });

  it('puts each where its state says and lights only the working, the starting and the waiting', () => {
    const r = planOf({
      house: house([
        person('a', 'working'),
        person('b', 'you'),
        person('c', 'asleep'),
        person('d', 'resting'),
        person('e', 'waking'),
        person('f', 'held'),
        person('g', 'resting', { cached: true }),
      ]),
    });
    // At their desks: working, starting, waiting for the founder, on hold, and the idle one whose prompt cache lives; the one whose cache ran
    // out on a sofa; the asleep nowhere.
    const where = Object.fromEntries(r.places.map((p) => [p.person.key, p.how]));
    expect(where).toEqual({ a: 'desk', b: 'desk', f: 'desk', g: 'desk', d: 'sofa', e: 'desk' });
    expect(r.blocks.filter((b) => b.kind === 'lit' && b.part?.startsWith('screen:')).map((b) => b.tag ?? 'lit')).toEqual([
      'screen:a',
      'lit',
      'screen:e',
    ]);
  });

  it('keeps the screen of one still walking to its desk dark', () => {
    const h = house([person('a', 'working'), person('b', 'you'), person('c', 'working')]);
    const lit = (r: Room) => r.blocks.filter((b) => b.kind === 'lit' && b.part?.startsWith('screen:')).map((b) => b.tag ?? 'lit');
    expect(lit(planOf({ house: h }))).toEqual(['screen:a', 'lit', 'screen:c']);
    expect(lit(planOf({ house: h, dark: new Set(['a', 'b']) }))).toEqual(['screen:c']);
  });

  it('has a sofa seat of its own for each idle one, however many', () => {
    for (let n = 1; n <= 24; n++) {
      const seats = planOf({ house: team(n, 'resting') }).places;
      expect(seats.every((p) => p.how === 'sofa')).toBe(true);
      expect(new Set(seats.map(seatName)).size, `team of ${n}`).toBe(n);
    }
  });

  it('spreads a big team’s last few resting over every lounge group of a wide office, none left empty', () => {
    const people = Array.from({ length: 24 }, (_, i) => person(`p${i}`, i < 18 ? 'working' : 'resting'));
    const room = planWide({ house: house(people) });
    const tables = room.blocks.filter((b) => b.part?.startsWith('table:') && b.solid && b.to[1] < 0.3).map((b) => [b.from[0], b.from[2]]);
    expect(tables).toHaveLength(3);
    const off = (i: number, x: number, z: number) => Math.hypot(tables[i][0] - x, tables[i][1] - z);
    const nearest = (x: number, z: number) => tables.reduce((a, _, i) => (off(i, x, z) < off(a, x, z) ? i : a), 0);
    const used = room.places.filter((p) => p.how === 'sofa').map((p) => nearest(p.x, p.z));
    expect(used).toHaveLength(6);
    expect(new Set(used).size).toBe(3);
  });

  it('lays every wall along the squares and every desk and sofa on whole squares, at any size, density and layout', () => {
    const on = (v: number) => Math.abs(v / SQUARE - Math.round(v / SQUARE)) < 1e-6;
    const rooms = [1, 4, 9, 17].flatMap((n) =>
      (['roomy', 'compact', 'wide'] as const).flatMap((density) =>
        [0, 1, 2].map((layout) => ({
          room: fittedRoom({ house: team(n, 'resting'), dark: new Set(), density, layout }),
          label: `${density} ${layout}, ${n}`,
        })),
      ),
    );
    for (const { room, label } of rooms) {
      expect(on(room.w) && on(room.d), label).toBe(true);
      // A desk's top: two squares across and its front on an edge; a sofa, along each axis: from an edge, to an edge or centred on the
      // squares; a wall inside: centred on an edge, along x or along z.
      const desks = room.blocks.filter((b) => b.tag?.startsWith('desk:') && b.part?.startsWith('desk:'));
      const sofas = room.blocks.filter((b) => b.part?.startsWith('sofa:') && b.solid);
      const walls = room.blocks.filter((b) => b.part === WALLS && b.solid && b.from[0] > 0 && b.to[0] < room.w);
      expect(
        desks.every((b) => [b.from[0], b.to[0], b.to[2]].every(on)),
        label,
      ).toBe(true);
      expect(
        sofas.every((b) => [0, 2].every((k) => on(b.from[k]) || on(b.to[k]) || on(b.from[k] + b.to[k]))),
        label,
      ).toBe(true);
      expect(
        walls.every((b) => on((b.from[0] + b.to[0]) / 2) || on((b.from[2] + b.to[2]) / 2)),
        label,
      ).toBe(true);
      // A piece of the furniture kit standing on the floor: centred across its squares.
      const kit = room.blocks.filter((b) => b.model && b.kind === 'thing' && b.solid);
      expect(
        kit.every((b) => on(b.from[0] + b.to[0])),
        label,
      ).toBe(true);
    }
  });
});

describe('planWide by team', () => {
  /** `sizes` people in each team in turn, then `none` in no team. */
  const teamed = (sizes: number[], none: number): House => {
    const groups = sizes.map((_, t) => ({ id: t + 1, name: `T${t + 1}` }));
    const people = [
      ...Array.from({ length: none }, (_, i) => person(`n${i}`, 'working')),
      ...sizes.flatMap((n, t) => Array.from({ length: n }, (_, i): Person => ({ ...person(`t${t}-${i}`, 'working'), groupId: t + 1 }))),
    ];
    return { ...house(people), groups };
  };
  const xOf = (room: Room, tag: string) => {
    const b = room.blocks.find((k) => k.tag === tag && k.part?.startsWith('desk:'))!;
    return (b.from[0] + b.to[0]) / 2;
  };

  it('gives each team a room in team order under its name, and those in no team the hire desk beside the hall', () => {
    const room = planWide({ house: teamed([3, 5, 2], 4), rows: 1 });
    expect(room.signs?.map((s) => s.text)).toEqual(['T1', 'T2', 'T3']);
    const spans = [3, 5, 2].map((n, t) => Array.from({ length: n }, (_, i) => xOf(room, `desk:t${t}-${i}`)));
    spans.forEach((xs, t) => {
      expect(Math.max(...xs), `T${t + 1} before the next`).toBeLessThan(Math.min(...(spans[t + 1] ?? [Infinity])));
      const { mid, w } = room.signs![t];
      expect(mid - w / 2).toBeLessThan(Math.min(...xs));
      expect(mid + w / 2).toBeGreaterThan(Math.max(...xs));
    });
    const none = [...Array.from({ length: 4 }, (_, i) => xOf(room, `desk:n${i}`)), xOf(room, HIRE_DESK)];
    expect(Math.min(...none)).toBeGreaterThan(Math.max(...spans.flat()));
  });

  it('puts a team past twelve in rooms side by side, its name in each, and lets everyone walk to their seats', () => {
    for (const rows of [1, 2, 3, 4]) {
      const room = planWide({ house: teamed([13, 2], 3), rows });
      expect(room.signs?.map((s) => s.text)).toEqual(['T1', 'T1', 'T2']);
      walkable(room, `rows ${rows}`);
    }
  });

  it('never parts the rooms of a team with the way through', () => {
    const cases: [number[], number][] = [
      [[1, 13], 3],
      [[20, 13], 0],
      [[13, 25], 0],
      [[4, 16, 13], 2],
    ];
    for (const [sizes, none] of cases)
      for (const rows of [1, 2, 3, 4, 5]) {
        const room = planWide({ house: teamed(sizes, none), rows });
        const sides = room.blocks.filter((b) => b.kind === 'side');
        sizes.forEach((n, t) => {
          const desks = Array.from({ length: n }, (_, i) =>
            room.blocks.find((b) => b.tag === `desk:t${t}-${i}` && b.part?.startsWith('desk:'))!,
          );
          const xs = [...new Set(desks.map((b) => (b.from[0] + b.to[0]) / 2))].sort((a, b) => a - b);
          const z = desks[0].from[2];
          xs.slice(1).forEach((x, i) => {
            const walls = sides.filter((w) => w.from[0] > xs[i] && w.to[0] < x && w.from[2] <= z && w.to[2] >= z);
            expect(walls.length, `${sizes} rows ${rows} T${t + 1}`).toBeLessThanOrEqual(1);
          });
        });
      }
  });

  it('seats a room of three or fewer in one row, and the lead in no team beside the founder, both facing the door', () => {
    const room = planWide({ house: teamed([2, 3, 4], 2), rows: 1 });
    const zOf = (tag: string) => room.blocks.find((k) => k.tag === tag && k.part?.startsWith('desk:'))!.from[2];
    for (const [t, n] of [
      [0, 2],
      [1, 3],
    ]) {
      const zs = new Set(Array.from({ length: n }, (_, i) => zOf(`desk:t${t}-${i}`)));
      expect(zs.size, `T${t + 1}`).toBe(1);
    }
    expect(new Set(Array.from({ length: 4 }, (_, i) => zOf(`desk:t2-${i}`))).size).toBe(2);
    const mine = room.blocks.find((k) => k.tag === MY_DESK)!;
    expect(zOf('desk:n0')).toBeCloseTo(mine.from[2]);
    expect(xOf(room, 'desk:n0')).toBeLessThan(mine.from[0]);
    expect(xOf(room, 'desk:n1')).not.toBeCloseTo(xOf(room, 'desk:n0'));
    expect(room.blocks.find((k) => k.tag === MY_CHAIR)!.to[2]).toBeLessThanOrEqual(mine.from[2]);
    expect(room.places.find((p) => p.person.key === 'n0')?.down).toBe(true);
  });

  it('lays Roomy by team too, and names the rooms of any office by who has a desk in each', () => {
    const roomy = teamed([3, 8], 2);
    const room = planOf({ house: roomy });
    expect(signsOf(room, roomy).map((s) => s.text)).toEqual(['T1', 'T2', 'T2']);
    walkable(room, 'roomy by team');
    // Everyone in one small team: the hire desk joins its room, no room of its own.
    expect([hasMeeting(teamed([3], 0)), hasMeeting(teamed([6], 0)), hasMeeting(teamed([3], 1))]).toEqual([false, true, true]);
    // The rooms Wide names as it lays them out, named the same by their desks.
    const wide = planWide({ house: teamed([3, 5, 2], 4), rows: 1 });
    expect(signsOf(wide, teamed([3, 5, 2], 4)).map(({ text, z }) => [text, z])).toEqual(wide.signs!.map(({ text, z }) => [text, z]));
    // One of a room of two moved to another team: a tie, so the room shows no name.
    const two = teamed([2], 0);
    const laid = planOf({ house: two });
    const moved = laid.people.map((p, i) => (i ? { ...p, groupId: 2 } : p));
    const groups = [...two.groups!, { id: 2, name: 'T2' }];
    expect(signsOf(laid, { groups }).map((s) => s.text)).toEqual(['T1']);
    expect(signsOf({ ...laid, people: moved }, { groups })).toEqual([]);
  });

  it('keeps an office with no groups as it was', () => {
    expect(planWide({ house: team(9) }).signs).toBeUndefined();
    expect(planWide({ house: { ...team(9), groups: [{ id: 1, name: 'Gone' }] } }).signs).toBeUndefined();
  });
});
