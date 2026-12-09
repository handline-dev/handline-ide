import { describe, expect, it } from 'vitest';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';
import { figuresOf } from '#src/town/sheet.ts';
import { FRONT, inFront, roomOf, SQUARE, WALL_H, WALL_T, WALLS, type Block, type Room } from '#src/town/room.ts';

const person = (key: string, activity: Activity): Person => ({ key, name: key, activity, doing: null, queue: 0, cached: false });
const house = (people: Person[]): House => ({ key: 'w', name: 'w', lead: people[0], people, working: 0, turn: 0, hq: true });
/** A desk's top is the one block of a desk with a tag. */
/** The walls inside `r`, which share the outer walls' part. */
const inner = (r: Room) => (b: Block) => b.part === WALLS && b.from[0] >= 0 && b.from[2] >= 0 && b.to[0] <= r.w;
const desks = (r: Room) => r.blocks.filter((b) => b.tag && b.part?.startsWith('desk:')).map((b) => b.tag);

describe("roomOf (the HQ's)", () => {
  it("puts the door in the front wall, the founder's desk ahead of it, and the sofas behind a low wall, both rooms open to the left by a doorway", () => {
    const r = roomOf({ house: house([person('a', 'working'), person('b', 'resting'), person('c', 'working')]), cols: 2 });
    const door = r.blocks.find((b) => b.kind === 'door')!;
    // The founder comes up from below: the door stands in the front wall, the walk in starts just inside it.
    expect(door.to[2]).toBeGreaterThan(r.d - WALL_T);
    expect(r.entry[1]).toBeGreaterThan(r.d - 0.6);
    const front = r.blocks.filter(inFront);
    expect(front.filter((b) => b.solid).every((b) => b.from[2] >= r.d - WALL_T && b.to[2] === r.d)).toBe(true);
    // The front wall stands across the whole front but for the doorway, which the founder walks through.
    const spans = front.filter((b) => b.solid).map((b) => [b.from[0], b.to[0]]);
    expect(spans).toEqual([
      [-WALL_T, door.from[0]],
      [door.to[0], r.w + WALL_T],
    ]);
    // The founder's desk stands ahead inside the door, its left square the door's, right of everyone and clear of the front wall's cover.
    const mine = r.blocks.find((b) => b.tag === 'desk:you' && b.part?.startsWith('desk:'))!;
    const doorMid = (door.from[0] + door.to[0]) / 2;
    expect(mine.from[0] + SQUARE / 2).toBeCloseTo(doorMid);
    expect(Math.max(...r.places.map((p) => p.x))).toBeLessThan(mine.from[0]);
    expect(mine.to[2]).toBeLessThan(r.d - 1.6);
    // The rest room's wall runs from the left to the right wall, behind the founder's desk and in front of every sofa, and
    // the founder walks round it.
    const wall = r.blocks.find((b) => inner(r)(b) && b.kind === 'wall')!;
    expect(wall.solid).toBe(true);
    expect(wall.to[0]).toBe(r.w);
    expect(wall.from[0]).toBeLessThan(mine.from[0]);
    expect(wall.to[2]).toBeLessThan(mine.from[2]);
    expect(wall.to[1]).toBe(WALL_H);
    // The two right rooms share the depth half and half, to the nearest square (the front wall's cover is neither's), the rest room
    // more only for its sofas.
    const half = (room: Room) => (room.d - FRONT) / 2;
    const mid = (b: Block) => (b.from[2] + b.to[2]) / 2;
    expect(mid(wall)).toBeGreaterThan(half(r) - SQUARE / 2);
    // Deepened by the HQ's tables in a column.
    const deep = roomOf({ house: house(Array.from({ length: 12 }, (_, i) => person(`p${i}`, 'working'))), cols: 1 });
    expect(Math.abs(mid(deep.blocks.find((b) => inner(deep)(b) && b.kind === 'wall')!) - half(deep))).toBeLessThanOrEqual(SQUARE / 2);
    // The HQ's own sofas stand on the left; the rest room's all behind its wall.
    const rest = r.blocks.filter((b) => b.part?.startsWith('sofa:') && b.from[0] > wall.from[0]);
    expect(rest.length).toBeGreaterThan(0);
    for (const s of rest) expect(s.to[2]).toBeLessThan(wall.from[2]);
    // A wall parts both right rooms from the left, from the back wall to the front, with a doorway in the middle of each.
    const side = r.blocks.filter((b) => inner(r)(b) && b.kind === 'side').sort((a, b) => a.from[2] - b.from[2]);
    expect(side.every((b) => b.from[0] === wall.from[0] && b.to[1] === wall.to[1] && b.solid)).toBe(true);
    expect([side[0].from[2], side[side.length - 1].to[2]]).toEqual([0, r.d - WALL_T]);
    const gaps = side
      .slice(1)
      .map((b, i) => [side[i].to[2], b.from[2]])
      .filter(([a, b]) => b - a > 0.01);
    expect(gaps.map(([a, b]) => b - a)).toEqual([expect.closeTo(2 * SQUARE), expect.closeTo(2 * SQUARE)]);
    expect(gaps[0][1]).toBeLessThan(wall.from[2]);
    expect(gaps[1][0]).toBeGreaterThan(wall.to[2]);
    expect(gaps[1][1]).toBeLessThanOrEqual(r.d - FRONT);
  });

  it('gives teammates different figures while there are enough', () => {
    expect(new Set(figuresOf(['a', 'b', 'c', 'd', 'e', 'f'].map((k) => person(k, 'working'))).values()).size).toBe(6);
  });

  it("seats the HQ's pinned agents round coffee tables, one to a sofa, whatever they are doing, with no desks but the founder's", () => {
    const h = house([person('a', 'working'), person('b', 'resting'), person('c', 'waking'), person('d', 'asleep')]);
    const r = roomOf({ house: h, cols: 3 });
    // Dealt round the two tables in turn, so nobody sits alone: each table's back sofa, then a side.
    const seat = (k: string) => r.places.find((p) => p.person.key === k)!;
    expect(['a', 'b', 'c', 'd'].map((k) => [seat(k).how, seat(k).facing])).toEqual([
      ['sofa', 'down'],
      ['sofa', 'down'],
      ['sofa', 'right'],
      ['sofa', 'right'],
    ]);
    expect(Math.abs(seat('a').x - seat('c').x)).toBeLessThan(Math.abs(seat('a').x - seat('b').x));
    expect(desks(r)).toEqual(['desk:you']);
    // Four sofas round a table; a second table once four sit at the first, for the next one pinned.
    const wall = r.blocks.find((b) => inner(r)(b) && b.kind === 'side')!;
    const parts = (kind: string) =>
      new Set(r.blocks.filter((b) => b.part?.startsWith(kind) && b.to[0] < wall.from[0]).map((b) => b.part)).size;
    expect([parts('sofa:'), parts('table:')]).toEqual([8, 2]);
    // No two sit closer than a sofa's width, so their names stay apart.
    for (const [i, p] of r.places.entries())
      for (const q of r.places.slice(i + 1)) expect(Math.hypot(p.x - q.x, p.z - q.z)).toBeGreaterThan(0.9);
  });
});
