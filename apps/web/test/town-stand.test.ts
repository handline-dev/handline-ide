import { describe, expect, it } from 'vitest';
import { OFFICE_SQUARE as SQ } from '@handline/client';
import type { OfficeLayout } from '#src/town/offer.ts';
import { placesOf } from '#src/town/stand.ts';
import { squaresOf, type Rect, type Spot } from '#src/town/walk.ts';

// A room 12 by 10 squares, its door at the middle of the front, with a desk 3 by 2 at its left back.
const [W, D] = [12 * SQ, 10 * SQ];
const desk: Rect = { x0: SQ, z0: SQ, x1: 4 * SQ, z1: 3 * SQ };
const entry: Spot = [6.5 * SQ, 9.5 * SQ];
const roomOf = (flip: boolean) => {
  const layout: OfficeLayout = {
    v: 1,
    w: W,
    d: D,
    wallH: 1,
    entry: [flip ? W - entry[0] : entry[0], entry[1]],
    flip,
    floor: { x0: 0, z0: 0, x1: W, z1: D },
    fixed: [],
    fixed_solid: [],
    pieces: [{ id: 'p1', kind: 'sofa', args: {}, shift: [0, 0], solid: [desk], bounds: desk }],
    next: 1,
  };
  const shown = flip ? { ...desk, x0: W - desk.x1, x1: W - desk.x0 } : desk;
  return { layout, shown, floor: squaresOf({ w: W, d: D, solid: [shown], tile: SQ }), entry };
};
const apart = (a: Rect, b: Rect) => a.x1 <= b.x0 + 1e-9 || b.x1 <= a.x0 + 1e-9 || a.z1 <= b.z0 + 1e-9 || b.z1 <= a.z0 + 1e-9;

describe('where a thing hung on the floor would stand', () => {
  it('is under the point it is held at, on whole squares', () => {
    const near: Spot = [8 * SQ, 5.5 * SQ];
    const [place] = placesOf({ ...roomOf(false), near, kinds: ['picture'] });
    const { on } = place!;
    expect(on.x0 <= near[0] && near[0] <= on.x1 && on.z0 <= near[1] && near[1] <= on.z1).toBe(true);
    expect((on.x0 / SQ) % 1).toBeCloseTo(0);
  });

  it('puts several in a row, none behind another', () => {
    const on = placesOf({ ...roomOf(false), near: [7 * SQ, 5.5 * SQ], kinds: ['picture', 'link', 'picture'] }).map((p) => p!.on);
    expect(new Set(on.map((r) => r.z0)).size).toBe(1);
  });

  it('is beside what stands there, and apart from each other, in a mirrored office too', () => {
    for (const flip of [false, true]) {
      const room = roomOf(flip);
      const near: Spot = [(room.shown.x0 + room.shown.x1) / 2, (room.shown.z0 + room.shown.z1) / 2];
      const on = placesOf({ ...room, near, kinds: ['file', 'file', 'link', 'picture'] }).map((p) => p!.on);
      const all = [room.shown, ...on];
      all.forEach((a, i) => all.slice(i + 1).forEach((b) => expect(apart(a, b), JSON.stringify([a, b])).toBe(true)));
    }
  });

  it('keeps off the door, and has none where nothing is free', () => {
    const room = roomOf(false);
    const [place] = placesOf({ ...room, near: entry, kinds: ['link'] });
    expect(apart(place!.on, { x0: 5 * SQ, z0: 8 * SQ, x1: 8 * SQ, z1: D })).toBe(true);
    const full = { ...room.floor, free: new Uint8Array(room.floor.free.length) };
    expect(placesOf({ ...room, floor: full, near: entry, kinds: ['link'] })).toEqual([null]);
  });
});
