import { describe, expect, it } from 'vitest';
import type { Room } from '#src/town/room.ts';
import { viewOf, type View } from '#src/town/view.ts';

const room: Room = { w: 14, d: 12, wallH: 1, people: [], blocks: [], places: [], entry: [7, 11] };

describe('viewOf', () => {
  it('moving across its range, the camera keeps the picture one size, the side wall it stands by upright and the far one leaning', () => {
    const range = { ...room, eyes: [0, room.w] as [number, number] };
    const [a, b] = [viewOf({ ...range, eye: 0 }), viewOf({ ...range, eye: 14 })];
    expect([a.w, a.h]).toEqual([b.w, b.h]);
    const across = (v: View, x: number) => v.toPixel(x, 0, room.d)[0] - v.toPixel(x, 0, 0)[0];
    expect(Math.abs(across(a, 0))).toBeLessThan(1e-9);
    expect(Math.abs(across(b, 14))).toBeLessThan(1e-9);
    expect(Math.abs(across(a, 14))).toBeGreaterThan(10);
  });

  it('a row of the floor moves across, as the camera moves, by its side sum', () => {
    const [a, b] = [viewOf({ ...room, eye: 5 }), viewOf({ ...room, eye: 5.5 })];
    const [p, q] = [a.toPixel(3, 0, 0), a.toPixel(3, 0, room.d)];
    const drawn = b.toPixel(3, 0, 0)[0] - b.toPixel(3, 0, room.d)[0] - (p[0] - q[0]);
    const said = 0.5 * a.side[1] * (p[1] - q[1]);
    expect(drawn).toBeCloseTo(said, 6);
  });
});
