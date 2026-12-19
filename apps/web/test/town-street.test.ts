import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import { BOARD, cityOf, HALL, HELP, HQ, MAIL, ROAD, SITE, type City } from '#src/town/city.ts';
import type { House, Person } from '#src/town/model.ts';
import { STOPPED_GLOW } from '#src/town/palette.ts';
import { cityRoom, U } from '#src/town/street.ts';
import { stepOf } from '#src/town/cityPicture.ts';
import { leanBy } from '#src/town/pan.ts';
import { viewOf } from '#src/town/view.ts';

const person = (key: string, activity: Activity): Person => ({ key, name: key, activity, doing: null, queue: 0, cached: false });
const house = (key: string, acts: Activity[]): House => {
  const people = acts.map((a, i) => person(`${key}${i}`, a));
  return { key, name: key, lead: people[0], people, working: acts.filter((a) => a === 'working').length, turn: 0 };
};

const covers = (b: { from: number[]; to: number[] }, x: number, z: number) => b.from[0] < x && b.to[0] > x && b.from[2] < z && b.to[2] > z;

describe('cityRoom', () => {
  const city = cityOf([house('a', ['working', 'resting', 'working']), house('b', ['asleep', 'asleep'])]);
  const room = cityRoom(city, 3);

  it('gives the HQ, the town hall and every house a building with a door, the founder starting at the HQ', () => {
    expect(room.doors.map((d) => d.key).sort()).toEqual(['a', 'b', HQ, HALL].sort());
    expect(room.entry).toEqual(room.doors.find((d) => d.key === HQ)?.at);
    expect(new Set(room.blocks.filter((b) => b.kind === 'wall' && b.tag?.startsWith('house:')).map((b) => b.part))).toHaveProperty(
      'size',
      4,
    );
    // The town hall stands on the lot beside the HQ's, in its block.
    expect(city.lots.slice(0, 2).map((l) => l.key)).toEqual([HQ, HALL]);
    expect(city.lots[1].x).toBe(city.lots[0].x + 7);
  });

  it('opens each door into a doorway as deep as its leaves are wide, empty but for its floor and dark back, the founder kept out', () => {
    for (const d of room.doors) {
      const tag = `door:${d.key}`;
      const leaves = room.blocks.filter((b) => b.tag === tag && b.from[1] === 0 && b.kind !== 'frame');
      const mid = (Math.min(...leaves.map((b) => b.from[0])) + Math.max(...leaves.map((b) => b.to[0]))) / 2;
      const sill = Math.min(...leaves.map((b) => b.from[2]));
      const floor = room.blocks.find((b) => b.kind === 'floor' && b.solid && covers(b, mid, sill - 0.01));
      const deep = sill - (floor?.from[2] ?? sill);
      expect(deep, d.key).toBeGreaterThan(Math.max(...leaves.map((b) => b.to[0] - b.from[0])));
      const z = sill - deep / 2;
      expect(
        room.blocks.filter((b) => b.tag !== tag && covers(b, mid, z) && b.from[1] < 0.4 && b.to[1] > 0.4),
        d.key,
      ).toEqual([]);
      expect(
        room.blocks.some((b) => b.kind === 'side' && covers(b, mid, sill - deep + 0.005)),
        d.key,
      ).toBe(true);
    }
  });

  it('lights a window for each agent at work and no other', () => {
    expect(room.blocks.filter((b) => b.kind === 'lit' && !b.colour)).toHaveLength(2); // lamps and car lights carry their own colour
  });

  it('glows a window red for an agent stopped on a fault, apart from the lit ones', () => {
    const faulty = cityRoom(cityOf([house('c', ['working', 'error', 'asleep'])]), 0);
    expect(faulty.blocks.filter((b) => b.kind === 'lit' && b.colour === STOPPED_GLOW)).toHaveLength(1);
    expect(faulty.blocks.filter((b) => b.kind === 'lit' && !b.colour)).toHaveLength(1);
    expect(room.blocks.filter((b) => b.colour === STOPPED_GLOW)).toHaveLength(0);
  });

  it('keeps the buildings and street things solid for the founder to walk round, and cars off the crossings', () => {
    expect(
      new Set(room.blocks.filter((b) => b.solid && b.kind === 'wall' && b.tag?.startsWith('house:')).map((b) => b.part)),
    ).toHaveProperty('size', 4);
    const crossings = city.avenues.map((a) => [(a + ROAD) * U, (a + ROAD) * U + 2.4]);
    const cars = room.blocks.filter((b) => b.solid && b.part?.startsWith('car:'));
    expect(cars.length).toBeGreaterThan(0);
    for (const c of cars) for (const [x0, x1] of crossings) expect(c.to[0] < x0 || c.from[0] > x1).toBe(true);
  });
});

describe('the building site for a new team', () => {
  const blockOf = (city: City, a: { x: number; y: number }) =>
    city.blocks.findIndex((b) => a.x >= b.x && a.x < b.x + b.w && a.y >= b.y && a.y < b.y + b.h);

  it('is the lot after the last building, in its block when that has a lot left, and no park grows over it', () => {
    const ten = Array.from({ length: 10 }, (): Activity => 'resting');
    const city = cityOf([house('a', ten), house('b', ['working'])]);
    const last = city.lots[city.lots.length - 1];
    expect(last.key).toBe('b');
    // A lot is as wide as the widest building.
    expect(city.site.x).toBe(last.x + 7);
    expect(blockOf(city, city.site)).toBe(blockOf(city, last));
    const beside = city.parks.filter((p) => blockOf(city, p) === blockOf(city, city.site) && p.x > city.site.x);
    expect(beside).toHaveLength(1);
    expect(beside[0].x).toBe(city.site.x + city.site.w);
  });

  it('is a lot of its own, in the next block, when the last block is full', () => {
    const city = cityOf([house('a', ['working'])]);
    const last = city.lots[city.lots.length - 1];
    const [mine, theirs] = [blockOf(city, city.site), blockOf(city, last)];
    expect(mine).toBeGreaterThanOrEqual(0);
    expect(mine).not.toBe(theirs);
    expect(city.site.x).toBe(city.blocks[mine].x + 1);
    expect(city.lots.some((l) => blockOf(city, l) === mine)).toBe(false);
  });

  it('is with one team or none, and is no workspace building', () => {
    for (const houses of [[], [house('a', ['working'])]]) {
      const city = cityOf(houses);
      expect(blockOf(city, city.site)).toBeGreaterThanOrEqual(0);
      expect(city.lots.map((l) => l.key)).not.toContain(SITE);
    }
  });

  it('is built with a board to name it and a spot before it to stand at, and has no door', () => {
    const city = cityOf([house('a', ['working', 'resting', 'working'])]);
    const room = cityRoom(city, 0);
    const site = room.stops.find((d) => d.key === SITE);
    expect(room.doors.map((d) => d.key)).not.toContain(SITE);
    expect(site?.key).toBe(SITE);
    expect(room.blocks.filter((b) => b.tag === `sign:${SITE}`)).toHaveLength(1);
    expect(room.blocks.filter((b) => b.tag === `house:${SITE}`)).toHaveLength(1);
    const [x, z] = site?.at ?? [0, 0];
    expect(x).toBeGreaterThan(city.site.x * U);
    expect(x).toBeLessThan((city.site.x + city.site.w) * U);
    expect(z).toBeGreaterThan(site?.front ?? Infinity);
    // Nothing solid stands where the founder is put.
    const solid = room.blocks.filter((b) => b.solid && covers(b, x, z));
    expect(solid).toHaveLength(0);
  });
});

describe('the lots', () => {
  const at = (city: City, key: string) => {
    const lot = city.lots.find((l) => l.key === key);
    return lot && { x: lot.x, y: lot.y };
  };
  const teams = (first: Activity[]) => [house('a', first), house('b', ['working']), house('c', ['working']), house('d', ['working'])];

  it('keep every building where it stands when a team grows or shrinks', () => {
    const small = cityOf(teams(['working']));
    const twelve = Array.from({ length: 12 }, (): Activity => 'working');
    const big = cityOf(teams(twelve));
    for (const key of ['a', 'b', 'c', 'd']) expect(at(big, key)).toEqual(at(small, key));
    expect(big.lots.find((l) => l.key === 'a')?.w).toBeGreaterThan(small.lots.find((l) => l.key === 'a')?.w ?? 0);
  });

  it('follow the order given, three blocks to a strip', () => {
    const city = cityOf(['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'].map((k) => house(k, ['working'])));
    const keys = city.lots.map((l) => l.key);
    expect(keys).toEqual([HQ, HALL, 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']);
    expect(city.avenues).toHaveLength(4);
    expect(at(city, 'h')?.y).toBeGreaterThan(at(city, 'g')?.y ?? Infinity);
    expect(at(city, 'h')?.x).toBe(at(city, HQ)?.x);
  });
});

describe("the town's own places", () => {
  const city = cityOf([house('a', ['working'])]);
  const flagTop = (mail: boolean) =>
    Math.max(
      ...cityRoom(city, 0, { mail })
        .blocks.filter((b) => b.tag === `house:${MAIL}`)
        .map((b) => b.to[1]),
    );

  it("raises the mailbox's flag only while there is mail", () => {
    expect(flagTop(true)).toBeGreaterThan(flagTop(false));
  });

  it("stands the mailbox, the notice board and the help post on the HQ's pavement, each named and with a free spot before it", () => {
    const room = cityRoom(city, 0);
    const hq = room.doors.find((d) => d.key === HQ)!;
    for (const key of [MAIL, BOARD, HELP]) {
      const stop = room.stops.find((d) => d.key === key);
      expect(stop, key).toBeDefined();
      expect(
        room.blocks.filter((b) => b.tag === `sign:${key}`),
        key,
      ).toHaveLength(1);
      expect(
        room.blocks.some((b) => b.tag === `house:${key}`),
        key,
      ).toBe(true);
      const [x, z] = stop!.at;
      expect(z, key).toBeGreaterThan(hq.front);
      const solid = room.blocks.filter((b) => b.solid && covers(b, x, z));
      expect(solid, key).toHaveLength(0);
    }
  });
});

describe('what is placed over the city between steps', () => {
  const city = cityOf([house('a', ['working', 'resting', 'working']), house('b', ['asleep', 'asleep'])]);
  const built = cityRoom(city, 3);
  const room = { ...built, eyes: [0, built.w] as [number, number] };

  it('is placed from the step nearest the camera, in the city, none before the camera stands', () => {
    expect(stepOf(3.24, room.w)).toBe(3);
    expect(stepOf(3.26, room.w)).toBe(3.5);
    expect(stepOf(-1, room.w)).toBe(0);
    expect(stepOf(room.w + 1, room.w)).toBe(room.w);
    expect(stepOf(null, room.w)).toBeNull();
  });

  it('leans a point on the ground to within a pixel of where the camera standing on draws it', () => {
    const scale = 2;
    for (const eye of [2.3, room.w / 2 + 0.2, room.w - 1.7]) {
      const from = stepOf(eye, room.w)!;
      const [placed, now] = [viewOf({ ...room, eye: from }), viewOf({ ...room, eye })];
      const { skew, shift } = leanBy(placed.side, eye - from, scale);
      for (const [x, z] of [
        [from, 0.5],
        [from - 3, room.d / 2],
        [from + 4, room.d - 0.5],
      ]) {
        const [px, py] = placed.toPixel(x, 0, z).map((n) => n * scale);
        const [wx, wy] = now.toPixel(x, 0, z).map((n) => n * scale);
        expect(Math.abs(px + skew * py + shift - wx), `${eye} ${x} ${z}`).toBeLessThan(1);
        expect(py).toBeCloseTo(wy);
      }
    }
  });
});
