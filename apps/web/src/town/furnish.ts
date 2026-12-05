// The office's rooms beyond the desks: meeting and dining tables with side chairs, an armchair, a fridge, a kitchen counter, a low
// shelf and a floor plan on a stand. Placed as furniture.ts places its pieces: (x, z) the left front corner, reaching right along x and back along -z.
import { loadOf } from '#src/town/marks.ts';
import type { Person } from '#src/town/model.ts';
import { piece } from '#src/town/pieces.ts';
import { SOFA_SIT, type Put } from '#src/town/room.ts';
import { DESK_TOP } from '#src/town/furniture.ts';

type RGB = [number, number, number];

const WOOD: RGB = [214, 138, 96];
const WOOD_DARK: RGB = [168, 104, 72];
const SEAT: RGB = [206, 208, 214];
const SEAT_DARK: RGB = [164, 168, 178];
const STEEL: RGB = [196, 200, 208];
const CREAM: RGB = [246, 238, 222];
const BOOKS: RGB[] = [
  [86, 120, 196],
  [96, 160, 110],
  [230, 176, 72],
  [204, 96, 90],
];

/** A side chair 0.26 m across: a seat on four legs and a back on the side away from the table (`back` 'far' is away from the camera). */
export function sideChair({ put, x, z, back }: { put: Put; x: number; z: number; back: 'far' | 'near' }) {
  const part = `seat:${x},${z}`;
  const [x1, z0] = [x + 0.26, z - 0.24];
  for (const lx of [x + 0.02, x1 - 0.05])
    for (const lz of [z0 + 0.02, z - 0.05])
      put({ from: [lx, 0, lz], to: [lx + 0.03, 0.2, lz + 0.03], kind: 'thing', part, colour: SEAT_DARK });
  put({ from: [x, 0.2, z0], to: [x1, 0.24, z], kind: 'thing', part, colour: SEAT, solid: true });
  const bz = back === 'far' ? z0 : z - 0.05;
  put({ from: [x + 0.01, 0.24, bz], to: [x1 - 0.01, 0.5, bz + 0.05], kind: 'thing', part, colour: SEAT });
}

/** A wooden table `len` long and `deep` deep with `per` side chairs along each long side. */
export const table = piece(
  'table',
  function table({ put, x, z, len, deep, per }: { put: Put; x: number; z: number; len: number; deep: number; per: number }) {
    const part = `table:${x},${z}`;
    const [x1, z0] = [x + len, z - deep];
    const gap = len / per;
    for (let k = 0; k < per; k++) sideChair({ put, x: x + k * gap + (gap - 0.26) / 2, z: z0 + 0.06, back: 'far' });
    for (const lx of [x + 0.05, x1 - 0.09])
      for (const lz of [z0 + 0.05, z - 0.09])
        put({ from: [lx, 0, lz], to: [lx + 0.04, 0.32, lz + 0.04], kind: 'thing', part, colour: WOOD_DARK });
    put({ from: [x, 0.32, z0], to: [x1, 0.36, z], kind: 'thing', part, colour: WOOD, solid: true });
    for (let k = 0; k < per; k++) sideChair({ put, x: x + k * gap + (gap - 0.26) / 2, z: z + 0.2, back: 'near' });
  },
);

/** An armchair 0.5 m wide facing the camera, in `colour`. */
export const armchair = piece(
  'armchair',
  function armchair({
    put,
    x,
    z,
    colour,
    seat,
  }: {
    put: Put;
    x: number;
    z: number;
    colour: RGB;
    /** Its seat's place among a lounge's seats. */
    seat?: number;
  }) {
    const part = `armchair:${x},${z}`;
    put.ctx?.seats?.push({ x: x + 0.25, z: z - SOFA_SIT, order: seat });
    const roll = colour.map((c) => Math.min(255, c + 14)) as RGB;
    put({ from: [x, 0.03, z - 0.42], to: [x + 0.5, 0.2, z], kind: 'thing', part, colour, solid: true });
    put({ from: [x, 0.2, z - 0.42], to: [x + 0.5, 0.42, z - 0.33], kind: 'thing', part, colour });
    for (const ax of [x, x + 0.4]) put({ from: [ax, 0.2, z - 0.42], to: [ax + 0.1, 0.32, z], kind: 'thing', part, colour: roll });
    put({ from: [x + 0.1, 0.2, z - 0.33], to: [x + 0.4, 0.27, z - 0.02], kind: 'thing', part, colour: roll });
  },
);

/** A steel fridge 0.42 m wide and 0.95 m tall, two doors. */
export const fridge = piece('fridge', function fridge({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `fridge:${x},${z}`;
  put({ from: [x, 0, z - 0.4], to: [x + 0.42, 0.95, z], kind: 'thing', part, colour: STEEL, solid: true });
  put({ from: [x + 0.205, 0.04, z], to: [x + 0.215, 0.92, z + 0.005], kind: 'thing', part, colour: [150, 156, 168] });
  for (const hx of [x + 0.17, x + 0.235])
    put({ from: [hx, 0.45, z], to: [hx + 0.015, 0.7, z + 0.02], kind: 'thing', part, colour: [130, 136, 148] });
});

/** A kitchen counter `len` long against the wall: cream cupboards, a wooden top, a steel sink, a bowl of fruit and a kettle. */
export const counter = piece('counter', function counter({ put, x, z, len }: { put: Put; x: number; z: number; len: number }) {
  const part = `counter:${x},${z}`;
  put({ from: [x, 0, z - 0.4], to: [x + len, 0.42, z - 0.02], kind: 'thing', part, colour: CREAM, solid: true });
  put({ from: [x - 0.01, 0.42, z - 0.41], to: [x + len + 0.01, 0.45, z + 0.01], kind: 'thing', part, colour: WOOD });
  for (let k = 0, n = Math.round(len / 0.4); k < n; k++)
    put({
      from: [x + k * (len / n) + 0.02, 0.05, z - 0.02],
      to: [x + (k + 1) * (len / n) - 0.02, 0.38, z],
      kind: 'thing',
      part,
      colour: [250, 244, 232],
    });
  const sx = x + len * 0.6;
  put({ from: [sx, 0.44, z - 0.32], to: [sx + 0.3, 0.452, z - 0.08], kind: 'thing', part, colour: STEEL });
  put({ from: [sx + 0.13, 0.45, z - 0.38], to: [sx + 0.17, 0.56, z - 0.34], kind: 'thing', part, colour: STEEL, round: 'y' });
  const fx = x + 0.12;
  put({ from: [fx, 0.45, z - 0.3], to: [fx + 0.2, 0.5, z - 0.1], kind: 'thing', colour: [236, 230, 220], round: 'y' });
  for (const [dx, dz, c] of [
    [0.04, -0.24, [226, 84, 70]],
    [0.1, -0.2, [240, 180, 60]],
    [0.06, -0.15, [120, 180, 80]],
  ] as [number, number, RGB][])
    put({ from: [fx + dx, 0.5, z + dz], to: [fx + dx + 0.06, 0.55, z + dz + 0.06], kind: 'thing', colour: c, round: 'y' });
  put({ from: [x + len - 0.2, 0.45, z - 0.3], to: [x + len - 0.08, 0.6, z - 0.18], kind: 'thing', colour: [204, 96, 90], round: 'y' });
});

/** A low wooden shelf 0.7 m wide and 0.42 m tall against the wall, books and a small plant on top. */
export const lowShelf = piece('lowShelf', function lowShelf({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `shelf:${x},${z}`;
  const [x1, z0] = [x + 0.7, z - 0.26];
  put({ from: [x, 0, z0], to: [x1, 0.42, z], kind: 'thing', part, colour: WOOD, solid: true });
  put({ from: [x + 0.03, 0.04, z - 0.01], to: [x1 - 0.03, 0.2, z], kind: 'thing', part, colour: WOOD_DARK });
  let bx = x + 0.06;
  BOOKS.forEach((c, k) => {
    put({ from: [bx, 0.42, z0 + 0.05], to: [bx + 0.05, 0.56 + (k % 2) * 0.03, z - 0.05], kind: 'thing', part, colour: c });
    bx += 0.055;
  });
  put({ from: [x1 - 0.2, 0.42, z0 + 0.06], to: [x1 - 0.08, 0.5, z - 0.08], kind: 'thing', part, colour: [240, 238, 232], round: 'y' });
  put({ from: [x1 - 0.22, 0.5, z0 + 0.04], to: [x1 - 0.06, 0.6, z - 0.06], kind: 'thing', part, colour: [96, 168, 80], round: 'y' });
});

/** A mug at height y, in one of a few colours. */
export function mug({ put, x, z, y, n }: { put: Put; x: number; z: number; y: number; n: number }) {
  const colours: RGB[] = [
    [244, 242, 236],
    [230, 120, 100],
    [120, 160, 220],
    [240, 200, 90],
  ];
  put({ from: [x, y, z - 0.05], to: [x + 0.05, y + 0.06, z], kind: 'thing', colour: colours[n % colours.length], round: 'y' });
}

/** A water cooler: a white stand under a blue bottle. */
export const cooler = piece('cooler', function cooler({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `cooler:${x},${z}`;
  put({ from: [x, 0, z - 0.2], to: [x + 0.2, 0.5, z], kind: 'thing', part, colour: [240, 240, 236], solid: true });
  put({ from: [x + 0.03, 0.5, z - 0.17], to: [x + 0.17, 0.72, z - 0.03], kind: 'thing', part, colour: [150, 200, 240], round: 'y' });
});

/** A printer on a low cabinet. */
export const printer = piece('printer', function printer({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `printer:${x},${z}`;
  put({ from: [x, 0, z - 0.3], to: [x + 0.45, 0.3, z], kind: 'thing', part, colour: [214, 216, 222], solid: true });
  put({ from: [x + 0.03, 0.3, z - 0.28], to: [x + 0.42, 0.44, z - 0.04], kind: 'thing', part, colour: [244, 244, 240] });
  put({ from: [x + 0.08, 0.44, z - 0.2], to: [x + 0.37, 0.46, z - 0.08], kind: 'thing', part, colour: [96, 100, 116] });
  put({ from: [x + 0.1, 0.33, z - 0.04], to: [x + 0.35, 0.35, z + 0.04], kind: 'paper' });
});

/** A bag's colour and its band's by its load (1 to 3): light tan, brown, and a heavy reddish brown. */
const BAG_COLOURS: [RGB, RGB][] = [
  [
    [190, 150, 104],
    [140, 104, 70],
  ],
  [
    [150, 98, 62],
    [108, 68, 44],
  ],
  [
    [160, 70, 52],
    [112, 44, 34],
  ],
];
/** A bag's length, height and depth by its load (1 to 3). */
const BAG_SIZES: [number, number, number][] = [
  [0.14, 0.1, 0.09],
  [0.19, 0.15, 0.11],
  [0.24, 0.21, 0.13],
];
/** How much smaller a bag is on a desk, where the free end is shorter than the floor beside a chair. */
const ON_DESK = 0.66;

/** A duffel bag standing at height y, its left end at x and its front at z, larger and redder the heavier its `load` (1 to 3), `size`
 *  times its usual size: a leather roll, a dark band round its middle, a handle on top. */
export function bag({
  put,
  x,
  y,
  z,
  load,
  tag,
  size = 1,
}: {
  put: Put;
  x: number;
  y: number;
  z: number;
  load: number;
  tag: string;
  size?: number;
}) {
  const k = Math.min(BAG_SIZES.length, Math.max(1, load)) - 1;
  const [len, h, d] = BAG_SIZES[k].map((m) => m * size);
  const [colour, band] = BAG_COLOURS[k];
  const part = `bag:${x},${z}`;
  const mid = x + len / 2;
  put({ from: [x, y, z - d], to: [x + len, y + h, z], kind: 'thing', part, tag, colour, round: 'x' });
  put({
    from: [mid - 0.012, y, z - d - 0.004],
    to: [mid + 0.012, y + h + 0.004, z + 0.004],
    kind: 'thing',
    part,
    colour: band,
    round: 'x',
  });
  const [hx0, hx1, hz, top] = [mid - len * 0.22, mid + len * 0.22, z - d / 2, y + h];
  for (const hx of [hx0, hx1])
    put({ from: [hx - 0.008, top - 0.01, hz - 0.008], to: [hx + 0.008, top + 0.035, hz + 0.008], kind: 'thing', part, colour: band });
  put({ from: [hx0 - 0.008, top + 0.027, hz - 0.008], to: [hx1 + 0.008, top + 0.041, hz + 0.008], kind: 'thing', part, colour: band });
}

/** A person's bag, as heavy as its context is full and none for a fresh session, by the desk whose left front corner is (x, z): on the
 *  floor beside the chair, or for one sitting behind the desk (`across`), where the desk would hide it, on the desk's free left end,
 *  clear of its screen and its papers. */
export function packed({ put, p, x, z, across }: { put: Put; p: Pick<Person, 'key' | 'ctx'>; x: number; z: number; across: boolean }) {
  const load = loadOf(p.ctx);
  if (!load) return;
  const tag = `bag:${p.key}`;
  if (across) bag({ put, x: x + 0.005, y: DESK_TOP, z: z - 0.08, load, tag, size: ON_DESK });
  else bag({ put, x: x + 0.53, y: 0, z: z + 0.17, load, tag });
}
