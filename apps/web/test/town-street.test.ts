import { describe, expect, it } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import { BOARD, cityOf, doorTile, fits, footprint, HELP, HQ, MAIL, SETTINGS, SITE, turnedOn, type City } from '#src/town/city.ts';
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
  const room = cityRoom(city);

  it('gives the HQ and every house a building with a door, the founder starting at the HQ', () => {
    expect(room.doors.map((d) => d.key).sort()).toEqual(['a', 'b', HQ].sort());
    expect(room.entry).toEqual(room.doors.find((d) => d.key === HQ)?.at);
    expect(new Set(room.blocks.filter((b) => b.kind === 'wall' && b.tag?.startsWith('house:')).map((b) => b.part))).toHaveProperty(
      'size',
      3,
    );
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
    const faulty = cityRoom(cityOf([house('c', ['working', 'error', 'asleep'])]));
    expect(faulty.blocks.filter((b) => b.kind === 'lit' && b.colour === STOPPED_GLOW)).toHaveLength(1);
    expect(faulty.blocks.filter((b) => b.kind === 'lit' && !b.colour)).toHaveLength(1);
    expect(room.blocks.filter((b) => b.colour === STOPPED_GLOW)).toHaveLength(0);
  });

  it('keeps the buildings and street things solid for the founder to walk round', () => {
    expect(
      new Set(room.blocks.filter((b) => b.solid && b.kind === 'wall' && b.tag?.startsWith('house:')).map((b) => b.part)),
    ).toHaveProperty('size', 3);
  });
});

describe('the building site for a new team', () => {
  it('stands on the lawn of its own, no workspace building', () => {
    for (const houses of [[], [house('a', ['working'])]]) {
      const city = cityOf(houses);
      expect(city.site.w).toBeGreaterThan(0);
      expect(city.lots.map((l) => l.key)).not.toContain(SITE);
      expect(city.lots.every((l) => fits({ ...city, spine: [] }, footprint(l), []) || l.key === HQ)).toBe(true);
    }
  });

  it('is built with a board to name it and a spot before it to stand at, and has no door', () => {
    const city = cityOf([house('a', ['working', 'resting', 'working'])]);
    const room = cityRoom(city);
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

describe('the houses', () => {
  const at = (city: City, key: string) => {
    const lot = city.lots.find((l) => l.key === key);
    return lot && { x: lot.x, y: lot.y, turn: lot.turn };
  };
  const six = Array.from({ length: 6 }, (): Activity => 'working');
  const mix = [house('a', ['working']), house('b', six), house('c', ['working', 'asleep', 'asleep']), house('d', six)];

  it('put the HQ and the large buildings in a row across the back and the small houses before the square', () => {
    const city = cityOf(mix);
    const [hq, a, b, c, d] = [HQ, 'a', 'b', 'c', 'd'].map((k) => city.lots.find((l) => l.key === k)!);
    expect(new Set([hq.y, b.y, d.y]).size).toBe(1);
    expect(a.y).toBe(c.y);
    expect(a.y).toBeGreaterThan(b.y);
    expect(city.lots.map((l) => l.turn)).toEqual(city.lots.map(() => 0));
  });

  it('lay a path from each door that is not on the paving to the nearest paving, through no house', () => {
    const city = cityOf(mix);
    const moved = cityOf(mix, { a: { x: 3, y: 24, turn: 0 } });
    const a = moved.lots.find((l) => l.key === 'a')!;
    expect(a.moved).toBe(true);
    const tiles = new Set(moved.paths.map((p) => `${p.x},${p.y}`));
    const door = doorTile(a);
    expect(tiles.has(`${door.x},${door.y}`)).toBe(true);
    for (const p of moved.paths)
      for (const l of moved.lots)
        expect(
          footprint(l).x <= p.x && p.x < footprint(l).x + footprint(l).w && footprint(l).y <= p.y && p.y < footprint(l).y + footprint(l).h,
        ).toBe(false);
    // Moved away, the path it needed goes.
    expect(moved.paths.length).toBeGreaterThan(city.paths.length);
  });

  it('keep a house where the founder put it when workspaces come and go, the others filling the places left', () => {
    const placed = { a: { x: 3, y: 24, turn: 0 as const } };
    const before = cityOf(mix, placed);
    const more = cityOf([...mix, house('e', ['working']), house('f', ['working', 'asleep'])], placed);
    expect(at(more, 'a')).toEqual({ x: 3, y: 24, turn: 0 });
    expect(more.lots.map((l) => l.key)).toContain('f');
    for (const l of more.lots)
      for (const o of more.lots)
        if (l !== o) expect(fits({ ...more, spine: [] }, footprint(l), [footprint(o)]) || l.key === HQ || o.key === HQ).toBe(true);
    expect(before.lots.find((l) => l.key === 'a')?.moved).toBe(true);
  });

  it('leave the square, the fountain and the paving as they are when one is put somewhere by hand', () => {
    const [plain, moved] = [cityOf(mix), cityOf(mix, { a: { x: 3, y: 24, turn: 0 } })];
    expect([moved.w, moved.h, moved.fountains, moved.spine]).toEqual([plain.w, plain.h, plain.fountains, plain.spine]);
  });

  it('turn a quarter about their middle, the door going with them', () => {
    const lot = cityOf(mix).lots.find((l) => l.key === 'a')!;
    const spot = turnedOn(lot);
    expect(spot.turn).toBe(1);
    const [f, g] = [footprint(lot), footprint({ ...lot, ...spot })];
    expect([f.w, f.h]).toEqual([g.h, g.w]);
    expect(doorTile({ ...lot, ...spot }).dx).toBe(-1);
    expect(doorTile({ ...lot, ...turnedOn({ ...lot, ...spot }) }).dy).toBe(-1);
  });

  it('draw a turned house turned: its door box is at the side its front faces', () => {
    const city = cityOf(mix, { a: { x: 3, y: 24, turn: 1 } });
    const room = cityRoom(city);
    const door = room.blocks.find((b) => b.tag === 'door:a' && b.kind === 'door')!;
    const body = room.blocks.find((b) => b.part === 'b:a' && b.kind === 'wall')!;
    expect(door.to[0]).toBeLessThanOrEqual(body.from[0] + 0.1);
  });
});

describe("the town's own places", () => {
  const city = cityOf([house('a', ['working'])]);
  const flagTop = (mail: boolean) =>
    Math.max(
      ...cityRoom(city, { mail })
        .blocks.filter((b) => b.tag === `house:${MAIL}`)
        .map((b) => b.to[1]),
    );

  it("raises the mailbox's flag only while there is mail", () => {
    expect(flagTop(true)).toBeGreaterThan(flagTop(false));
  });

  it("stands the mailbox, the notice board, the help post and the Settings post on the HQ's pavement, each named and with a free spot before it", () => {
    const room = cityRoom(city);
    const hq = room.doors.find((d) => d.key === HQ)!;
    for (const key of [MAIL, BOARD, HELP, SETTINGS]) {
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
  const built = cityRoom(city);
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
