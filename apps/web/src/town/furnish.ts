// The office's rooms beyond the desks: meeting and dining tables with side chairs, an armchair, a fridge, a kitchen counter, a low
// shelf and a floor plan on a stand. Placed as furniture.ts places its pieces: (x, z) the left front corner, reaching right along x and back along -z.
import type { Put } from '#src/town/room.ts';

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
export function sideChair(put: Put, x: number, z: number, back: 'far' | 'near') {
  const part = `seat:${x},${z}`;
  const [x1, z0] = [x + 0.26, z - 0.24];
  for (const lx of [x + 0.02, x1 - 0.05])
    for (const lz of [z0 + 0.02, z - 0.05]) put([lx, 0, lz], [lx + 0.03, 0.2, lz + 0.03], 'thing', { part, colour: SEAT_DARK });
  put([x, 0.2, z0], [x1, 0.24, z], 'thing', { part, colour: SEAT, solid: true });
  const bz = back === 'far' ? z0 : z - 0.05;
  put([x + 0.01, 0.24, bz], [x1 - 0.01, 0.5, bz + 0.05], 'thing', { part, colour: SEAT });
}

/** A wooden table `len` long and `deep` deep with `per` side chairs along each long side. */
export function table(put: Put, x: number, z: number, len: number, deep: number, per: number) {
  const part = `table:${x},${z}`;
  const [x1, z0] = [x + len, z - deep];
  const gap = len / per;
  for (let k = 0; k < per; k++) sideChair(put, x + k * gap + (gap - 0.26) / 2, z0 + 0.06, 'far');
  for (const lx of [x + 0.05, x1 - 0.09])
    for (const lz of [z0 + 0.05, z - 0.09]) put([lx, 0, lz], [lx + 0.04, 0.32, lz + 0.04], 'thing', { part, colour: WOOD_DARK });
  put([x, 0.32, z0], [x1, 0.36, z], 'thing', { part, colour: WOOD, solid: true });
  for (let k = 0; k < per; k++) sideChair(put, x + k * gap + (gap - 0.26) / 2, z + 0.2, 'near');
}

/** An armchair 0.5 m wide facing the camera, in `colour`. */
export function armchair(put: Put, x: number, z: number, colour: RGB) {
  const part = `armchair:${x},${z}`;
  const roll = colour.map((c) => Math.min(255, c + 14)) as RGB;
  put([x, 0.03, z - 0.42], [x + 0.5, 0.2, z], 'thing', { part, colour, solid: true });
  put([x, 0.2, z - 0.42], [x + 0.5, 0.42, z - 0.33], 'thing', { part, colour });
  for (const ax of [x, x + 0.4]) put([ax, 0.2, z - 0.42], [ax + 0.1, 0.32, z], 'thing', { part, colour: roll });
  put([x + 0.1, 0.2, z - 0.33], [x + 0.4, 0.27, z - 0.02], 'thing', { part, colour: roll });
}

/** A steel fridge 0.42 m wide and 0.95 m tall, two doors. */
export function fridge(put: Put, x: number, z: number) {
  const part = `fridge:${x},${z}`;
  put([x, 0, z - 0.4], [x + 0.42, 0.95, z], 'thing', { part, colour: STEEL, solid: true });
  put([x + 0.205, 0.04, z], [x + 0.215, 0.92, z + 0.005], 'thing', { part, colour: [150, 156, 168] });
  for (const hx of [x + 0.17, x + 0.235]) put([hx, 0.45, z], [hx + 0.015, 0.7, z + 0.02], 'thing', { part, colour: [130, 136, 148] });
}

/** A kitchen counter `len` long against the wall: cream cupboards, a wooden top, a steel sink, a bowl of fruit and a kettle. */
export function counter(put: Put, x: number, z: number, len: number) {
  const part = `counter:${x},${z}`;
  put([x, 0, z - 0.4], [x + len, 0.42, z - 0.02], 'thing', { part, colour: CREAM, solid: true });
  put([x - 0.01, 0.42, z - 0.41], [x + len + 0.01, 0.45, z + 0.01], 'thing', { part, colour: WOOD });
  for (let k = 0, n = Math.round(len / 0.4); k < n; k++)
    put([x + k * (len / n) + 0.02, 0.05, z - 0.02], [x + (k + 1) * (len / n) - 0.02, 0.38, z], 'thing', { part, colour: [250, 244, 232] });
  const sx = x + len * 0.6;
  put([sx, 0.44, z - 0.32], [sx + 0.3, 0.452, z - 0.08], 'thing', { part, colour: STEEL });
  put([sx + 0.13, 0.45, z - 0.38], [sx + 0.17, 0.56, z - 0.34], 'thing', { part, colour: STEEL, round: 'y' });
  const fx = x + 0.12;
  put([fx, 0.45, z - 0.3], [fx + 0.2, 0.5, z - 0.1], 'thing', { colour: [236, 230, 220], round: 'y' });
  for (const [dx, dz, c] of [
    [0.04, -0.24, [226, 84, 70]],
    [0.1, -0.2, [240, 180, 60]],
    [0.06, -0.15, [120, 180, 80]],
  ] as [number, number, RGB][])
    put([fx + dx, 0.5, z + dz], [fx + dx + 0.06, 0.55, z + dz + 0.06], 'thing', { colour: c, round: 'y' });
  put([x + len - 0.2, 0.45, z - 0.3], [x + len - 0.08, 0.6, z - 0.18], 'thing', { colour: [204, 96, 90], round: 'y' });
}

/** A low wooden shelf 0.7 m wide and 0.42 m tall against the wall, books and a small plant on top. */
export function lowShelf(put: Put, x: number, z: number) {
  const part = `shelf:${x},${z}`;
  const [x1, z0] = [x + 0.7, z - 0.26];
  put([x, 0, z0], [x1, 0.42, z], 'thing', { part, colour: WOOD, solid: true });
  put([x + 0.03, 0.04, z - 0.01], [x1 - 0.03, 0.2, z], 'thing', { part, colour: WOOD_DARK });
  let bx = x + 0.06;
  BOOKS.forEach((c, k) => {
    put([bx, 0.42, z0 + 0.05], [bx + 0.05, 0.56 + (k % 2) * 0.03, z - 0.05], 'thing', { part, colour: c });
    bx += 0.055;
  });
  put([x1 - 0.2, 0.42, z0 + 0.06], [x1 - 0.08, 0.5, z - 0.08], 'thing', { part, colour: [240, 238, 232], round: 'y' });
  put([x1 - 0.22, 0.5, z0 + 0.04], [x1 - 0.06, 0.6, z - 0.06], 'thing', { part, colour: [96, 168, 80], round: 'y' });
}

/** A mug at height y, in one of a few colours. */
export function mug(put: Put, x: number, z: number, y: number, n: number) {
  const colours: RGB[] = [
    [244, 242, 236],
    [230, 120, 100],
    [120, 160, 220],
    [240, 200, 90],
  ];
  put([x, y, z - 0.05], [x + 0.05, y + 0.06, z], 'thing', { colour: colours[n % colours.length], round: 'y' });
}

/** A water cooler: a white stand under a blue bottle. */
export function cooler(put: Put, x: number, z: number) {
  const part = `cooler:${x},${z}`;
  put([x, 0, z - 0.2], [x + 0.2, 0.5, z], 'thing', { part, colour: [240, 240, 236], solid: true });
  put([x + 0.03, 0.5, z - 0.17], [x + 0.17, 0.72, z - 0.03], 'thing', { part, colour: [150, 200, 240], round: 'y' });
}

/** A printer on a low cabinet. */
export function printer(put: Put, x: number, z: number) {
  const part = `printer:${x},${z}`;
  put([x, 0, z - 0.3], [x + 0.45, 0.3, z], 'thing', { part, colour: [214, 216, 222], solid: true });
  put([x + 0.03, 0.3, z - 0.28], [x + 0.42, 0.44, z - 0.04], 'thing', { part, colour: [244, 244, 240] });
  put([x + 0.08, 0.44, z - 0.2], [x + 0.37, 0.46, z - 0.08], 'thing', { part, colour: [96, 100, 116] });
  put([x + 0.1, 0.33, z - 0.04], [x + 0.35, 0.35, z + 0.04], 'paper');
}

/** A floor plan on a wooden stand 0.8 m wide, facing the camera: rooms drawn in white on blue; every piece carries `tag`. */
export function planBoard(put: Put, x: number, z: number, tag: string) {
  const part = `board:${x},${z}`;
  for (const lx of [x + 0.08, x + 0.68])
    put([lx, 0, z - 0.06], [lx + 0.04, 0.5, z - 0.02], 'thing', { part, tag, colour: WOOD_DARK, solid: true });
  put([x, 0.42, z - 0.05], [x + 0.8, 0.46, z + 0.02], 'thing', { part, tag, colour: WOOD });
  put([x + 0.02, 0.46, z - 0.04], [x + 0.78, 1.02, z], 'thing', { part, tag, colour: [70, 112, 176] });
  // The rooms' walls in white: the outline, two rooms on the left, a hall, a room on the right.
  const t = 0.024;
  const line = (x0: number, y0: number, x1: number, y1: number) =>
    put([x + x0, y0, z], [x + x1, y1, z + 0.004], 'thing', { part, tag, colour: [226, 236, 250] });
  line(0.08, 0.94, 0.72, 0.94 + t);
  line(0.08, 0.53, 0.72, 0.53 + t);
  line(0.08, 0.53, 0.08 + t, 0.94 + t);
  line(0.72 - t, 0.53, 0.72, 0.94 + t);
  line(0.34, 0.53, 0.34 + t, 0.94);
  line(0.48, 0.53, 0.48 + t, 0.94);
  line(0.08, 0.74, 0.27, 0.74 + t);
  line(0.48, 0.76, 0.72, 0.76 + t);
}
