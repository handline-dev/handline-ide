import { describe, expect, it } from 'vitest';
import { latestOf, roomShape, touches, type Drawn } from '#src/town/office.ts';
import { boxAround, tagsOf, topsOf } from '#src/town/projected.ts';
import type { Seen } from '#src/town/scene3d.ts';
import { PerspectiveCamera } from 'three';
import { onSquares } from '#src/town/ground.ts';
import type { Room } from '#src/town/room.ts';
import { floorOf, freeAt } from '#src/town/walk.ts';
import { hingesOf, leavesOf } from '#src/town/swing.ts';

/** A flat stand-in camera: x to the right, y up the picture, z down it, ten pixels a metre. */
const toPixel = (x: number, y: number, z: number): [number, number] => [10 * x, 10 * z - 10 * y];
const block = (
  from: [number, number, number],
  to: [number, number, number],
  more: Partial<Room['blocks'][number]> = {},
): Room['blocks'][number] => ({
  from,
  to,
  kind: 'wall',
  ...more,
});

describe('roomShape', () => {
  it('spans the side walls and the slab and takes its top from the room, not the trees round it', () => {
    const toPixel = (x: number, y: number, z: number): [number, number] => [100 + 10 * x, 50 + 10 * z - 10 * y];
    const blocks: Room['blocks'] = [
      { from: [0, 0, 0], to: [10, 1, 0.12], kind: 'wall' },
      { from: [2, 0, 1], to: [3, 1.5, 2], kind: 'thing' },
      { from: [-3, 0, 2], to: [-2, 4, 3], kind: 'trunk' },
    ];
    const shape = roomShape(toPixel, { w: 10, d: 8, blocks });
    expect(shape.top).toBe(40);
    expect(shape.bottom).toBeCloseTo(132.2);
    const [l, r] = shape.side(100);
    expect(l).toBeCloseTo(98.8);
    expect(r).toBeCloseTo(201.2);
  });
});

describe('the front wall layer', () => {
  it('finds the topmost row the projected blocks cover in each column, the height where none do', () => {
    // A wall 1 m high from x 0 to 2 standing at z 1, and a low one from x 3 to 4: tops at rows 0 and 5, none past x 4.
    const tops = topsOf({ blocks: [block([0, 0, 1], [2, 1, 1.1]), block([3, 0, 1], [4, 0.5, 1.1])], toPixel, w: 6 * 10, h: 20 });
    expect([tops[5], tops[15], tops[25], tops[35], tops[45]]).toEqual([0, 0, 20, 5, 20]);
  });

  it('is touched by a box whose bottom reaches below the wall top in a column it spans', () => {
    const top = Int32Array.from([6, 6, 10, 10, 10]);
    expect(touches(top, { x: 0, y: 0, w: 2, h: 6 })).toBe(false);
    expect(touches(top, { x: 0, y: 0, w: 2, h: 7 })).toBe(true);
    // A box over columns the wall leaves open never touches it, however low.
    expect(touches(top, { x: 2, y: 0, w: 3, h: 10 })).toBe(false);
    // Partly off the picture: only its columns on the picture count.
    expect(touches(top, { x: -3, y: 0, w: 4, h: 8 })).toBe(true);
    expect(touches(top, { x: 4.5, y: 0, w: 9, h: 8 })).toBe(false);
  });

  it('boxes blocks round every corner as projected, a pixel more each way', () => {
    const blocks = [block([0, 0, 5], [2, 1, 5.1]), block([3, 0, 5], [4, 1, 5.1])];
    expect(boxAround(blocks, toPixel)).toEqual({ x: -1, y: 39, w: 42, h: 13 });
  });

  it('gives each tag the box of every block of the parts it is on, and its nearest depth', () => {
    const camera = new PerspectiveCamera();
    camera.position.set(0, 0, 10);
    camera.updateMatrixWorld();
    const frame = { camera, toPixel } as unknown as Seen;
    const tags = tagsOf(
      [
        block([0, 0, 1], [1, 0.1, 2], { part: 'chair:a', tag: 'chair:a' }),
        block([0, 0.1, 1], [1, 1, 1.2], { part: 'chair:a' }),
        block([5, 0, 0], [6, 1, 1], { part: 'desk:b', tag: 'desk:b' }),
      ],
      frame,
    );
    // The chair's back, untagged, is in its box: from its top at row 0 down to its seat's front at row 20.
    expect(tags.get('chair:a')?.box).toEqual({ x: 0, y: 0, w: 10, h: 20 });
    expect(tags.get('chair:a')?.near).toBeCloseTo(8);
    expect(tags.get('desk:b')?.box).toEqual({ x: 50, y: -10, w: 10, h: 20 });
  });
});

describe('a swinging door', () => {
  it('turns each block with its leaf, about the leaf hinge: one at its hinged end, a pair at their outer ends', () => {
    const one = [
      block([1, 0, 0.9], [2, 2, 1], { tag: 'door' }),
      block([1.1, 1, 0.89], [1.9, 1.5, 1.01], { tag: 'door' }),
      block([0, 0, 0], [1, 1, 1]),
    ];
    const right = leavesOf(one, 'door', 'right')!;
    expect(hingesOf(one, [{ tag: 'door', leaves: right }])).toEqual([
      { door: 1, hinge: [2, 1, -1] },
      { door: 1, hinge: [2, 1, -1] },
      { door: 0, hinge: [0, 0, 0] },
    ]);
    const pair = [
      block([0, 0, 0.9], [1, 2, 1], { tag: 'a' }),
      block([1, 0, 0.9], [2, 2, 1], { tag: 'a' }),
      block([5, 0, 0], [6, 1, 1], { tag: 'b' }),
    ];
    const doors = [
      { tag: 'b', leaves: leavesOf(pair, 'b', 'left')! },
      { tag: 'a', leaves: leavesOf(pair, 'a', 'left')! },
    ];
    expect(hingesOf(pair, doors).map((h) => [h.door, ...h.hinge])).toEqual([
      [2, 0, 1, 1],
      [2, 2, 1, -1],
      [1, 5, 1, 1],
    ]);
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
    expect(floorOf({ w: 4, d: 4, solid }).free.some(Boolean)).toBe(true);
    expect(freeAt(floorOf({ w: 4, d: 4, solid }), [1.25, 1.75])).toBe(false);
  });
});

describe('the latest drawing', () => {
  it('draws the first at once, then each new place asked, and tells those listening', () => {
    const drawn: number[] = [];
    const latest = latestOf(
      (s) => Math.min(s, 5),
      (s) => {
        drawn.push(s);
        return { stop: s } as unknown as Drawn;
      },
    );
    expect(latest.shown(2)).toEqual({ stop: 2 });
    let heard = 0;
    latest.subscribe(() => heard++);
    latest.go(2);
    latest.go(3);
    latest.go(9);
    latest.go(5);
    expect(drawn).toEqual([2, 3, 5]);
    expect(latest.shown(0)).toEqual({ stop: 5 });
    expect(heard).toBe(2);
    latest.stop();
    latest.go(1);
    expect(drawn).toHaveLength(3);
  });
});
