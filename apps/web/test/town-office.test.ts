import { describe, expect, it } from 'vitest';
import { officeStore, type Port } from '#src/town/office.ts';
import { highestOn, roomShape, touches } from '#src/town/officeShape.ts';
import type { Answer, Ask } from '#src/town/office.worker.ts';
import type { Plan, Shot } from '#src/town/officeWork.ts';
import { squaresOf } from '#src/town/walk.ts';
import type { House } from '#src/town/model.ts';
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
    const shape = roomShape(toPixel, { w: 10, d: 8 }, highestOn(toPixel, { w: 10, d: 8, blocks }));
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

describe('an office drawn by the worker', () => {
  const portOf = () => {
    const asks: Ask[] = [];
    let ear: ((a: Answer) => void) | null = null;
    const port: Port = {
      ask: (a) => asks.push(a),
      hear: (_, on) => {
        ear = on;
        return () => void (ear = null);
      },
    };
    return { port, asks, answer: (a: Omit<Answer, 'id'>) => ear?.({ id: 0, ...a } as Answer) };
  };
  const house = (activity: string) =>
    ({ key: 'h', decisions: [], people: [{ key: 'a', name: 'a', activity, queue: 0, cached: false }] }) as unknown as House;
  const input = (activity: string) => ({ house: house(activity), dark: '', density: 'roomy' as const, layout: 0 });
  const picture = (name: string) => ({ name, width: 4, height: 3 }) as unknown as ImageBitmap;
  const floor = squaresOf({ w: 4, d: 4, solid: [], tile: 0.5 });
  const plan = {
    start: 2,
    last: 4,
    frame: { w: 4, d: 4, wallH: 1, entry: [2, 3], eyes: [0, 4] },
    floor,
    stage: { seats: new Map(), door: {}, floor, people: [], layout: '4 0' },
    highest: 0,
    flags: new Uint8Array(4),
    tags: new Map(),
  } as unknown as Plan;
  const shot = (eye: number) =>
    ({
      eye,
      room: picture(`room ${eye}`),
      wall: picture(`wall ${eye}`),
      id: picture('id'),
      depth: picture('depth'),
      cast: { figures: [] },
      boxes: new Map([['desk:a', { x: 1, y: 2, w: 3, h: 4 }]]),
      door: null,
      top: new Int32Array(4),
      people: false,
      screens: [],
      atlas: picture('atlas'),
    }) as unknown as Shot;

  it('asks for what it shows only when that changes, and from where the camera stands', () => {
    const { port, asks } = portOf();
    const office = officeStore(port);
    office.want(input('idle'));
    // Nothing goes out till it is open; then what it wants does.
    expect(asks).toEqual([]);
    const close = office.open();
    office.want(input('idle'));
    office.go(3);
    office.go(3);
    office.want(input('working'));
    expect(asks.map((a) => ('stop' in a ? [a.stop, !!a.input] : a))).toEqual([
      [null, true],
      [3, false],
      [3, true],
    ]);
    close();
    expect(asks.at(-1)).toEqual({ id: expect.any(Number), close: true });
    // Opened again, the worker hears again what it is drawn from.
    office.open();
    expect(asks.at(-1)).toMatchObject({ stop: 3, input: input('working') });
  });

  it('starts with the door as it stands, and says why the worker could not draw it', () => {
    const { port, asks, answer } = portOf();
    const office = officeStore(port, { swing: { angle: 1, out: false }, stop: 2 });
    office.open();
    office.want(input('idle'));
    expect(asks[0]).toMatchObject({ swing: { angle: 1, out: false }, stop: 2 });
    answer({ failed: 'no room' });
    expect(office.failed()).toBe('no room');
    expect(office.shown()).toBeNull();
  });

  it('shows nothing till a drawing with its plan arrives, then each drawing, keeping the plan between', () => {
    const { port, answer } = portOf();
    const office = officeStore(port);
    office.open();
    let heard = 0;
    office.subscribe(() => heard++);
    answer({ shot: shot(1) });
    expect(office.shown()).toBeNull();
    answer({ plan, shot: shot(2) });
    const first = office.shown()!;
    expect(first.room).toEqual(picture('room 2'));
    expect(first.stops).toEqual({ start: 2, last: 4 });
    expect(first.ground.boxOf?.('desk:a')).toEqual({ x: 1, y: 2, w: 3, h: 4 });
    answer({ shot: shot(3) });
    expect(office.shown()!.lean.eye).toBe(3);
    expect(office.shown()!.stage).toBe(first.stage);
    expect(heard).toBe(2);
  });

  it('shows the front wall as last drawn: by a drawing, or by the door turning', () => {
    const { port, asks, answer } = portOf();
    const office = officeStore(port);
    office.open();
    answer({ plan, shot: shot(2) });
    const front = office.shown()!.front;
    let heard = 0;
    front.subscribe(() => heard++);
    front.swing({ angle: 1, out: false });
    front.swing({ angle: 1, out: false });
    expect(asks.filter((a) => 'swing' in a && a.swing)).toHaveLength(1);
    answer({ wall: picture('turned') });
    expect(front.picture()).toEqual(picture('turned'));
    answer({ shot: shot(3) });
    expect(office.shown()!.front.picture()).toEqual(picture('wall 3'));
    expect(heard).toBe(2);
  });
});
