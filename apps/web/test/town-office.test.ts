import { describe, expect, it } from 'vitest';
import { boxAround, topsOf, touches } from '#src/town/office.ts';
import type { Picture } from '#src/town/shade.ts';
import { onSquares } from '#src/town/ground.ts';
import type { Room } from '#src/town/room.ts';
import { floorOf, freeAt } from '#src/town/walk.ts';

/** A picture `w` wide whose rows from `from[x]` down are covered in column x. */
const wall = (from: number[], h: number): Picture => {
  const w = from.length;
  const id = new Int32Array(w * h);
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) if (y >= from[x]) id[y * w + x] = 1;
  return { w, h, rgba: new Uint8ClampedArray(w * h * 4), id, depth: new Float32Array(w * h) };
};

describe('the front wall layer', () => {
  it('finds the topmost covered row of each column, the height where none is', () => {
    expect([...topsOf(wall([6, 4, 10, 4], 10))]).toEqual([6, 4, 10, 4]);
  });

  it('is touched by a box whose bottom reaches below the wall top in a column it spans', () => {
    const top = topsOf(wall([6, 6, 10, 10, 10], 10));
    expect(touches(top, { x: 0, y: 0, w: 2, h: 6 })).toBe(false);
    expect(touches(top, { x: 0, y: 0, w: 2, h: 7 })).toBe(true);
    // A box over columns the wall leaves open never touches it, however low.
    expect(touches(top, { x: 2, y: 0, w: 3, h: 10 })).toBe(false);
    // Partly off the picture: only its columns on the picture count.
    expect(touches(top, { x: -3, y: 0, w: 4, h: 8 })).toBe(true);
    expect(touches(top, { x: 4.5, y: 0, w: 9, h: 8 })).toBe(false);
  });

  it('reads back only the box round the wall: every corner of its blocks as projected, a pixel more each way', () => {
    const blocks: Room['blocks'] = [
      { from: [0, 0, 5], to: [2, 1, 5.1], kind: 'wall' },
      { from: [3, 0, 5], to: [4, 1, 5.1], kind: 'wall' },
    ];
    // A flat stand-in camera: x to the right, y up the picture, z down it.
    const toPixel = (x: number, y: number, z: number): [number, number] => [10 * x, 10 * z - 10 * y];
    expect(boxAround(blocks, toPixel)).toEqual({ x: -1, y: 39, w: 42, h: 13 });
  });
});

describe('whoever stands', () => {
  it('stands each on a square of its own, solid to the founder', () => {
    const person = (key: string) => ({ key, name: key, activity: 'waking' as const, doing: null, queue: 0, cached: false });
    const room: Room = {
      w: 4,
      d: 4,
      wallH: 1,
      people: [],
      blocks: [],
      entry: [2, 3],
      places: [
        { person: person('a'), x: 1.1, z: 1.6, how: 'door' },
        { person: person('b'), x: 1.3, z: 1.6, how: 'door' },
        { person: person('c'), x: 2.9, z: 2.9, how: 'desk' },
      ],
    };
    const { room: stood, solid } = onSquares(room, [], 0.5);
    const at = stood.places.map((p) => [p.x, p.z]);
    expect(at[0]).toEqual([1.25, 1.75]);
    expect(at[1]).not.toEqual(at[0]);
    expect(at[1].every((v) => (v / 0.5) % 1 === 0.5)).toBe(true);
    expect(at[2]).toEqual([2.9, 2.9]);
    expect(solid).toHaveLength(2);
    expect(floorOf(4, 4, solid).free.some(Boolean)).toBe(true);
    expect(freeAt(floorOf(4, 4, solid), [1.25, 1.75])).toBe(false);
  });
});
