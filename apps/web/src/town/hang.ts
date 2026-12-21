// The pieces things hang on (files, pictures, links, pages of the app): a cork board on legs, an easel with a frame, and a screen on a
// stand, each facing the camera with its left edge at x and its face at z. `pins`, the kinds of what hangs on one (offer.ts keptOfLayout):
// a board shows a card for each, an easel its picture (`art`), a screen lit.
import { piece } from '#src/town/pieces.ts';
import type { Put } from '#src/town/room.ts';

type RGB = [number, number, number];
const POST: RGB = [92, 84, 76];
const CORK: RGB = [176, 132, 88];
const WOOD: RGB = [168, 112, 70];
const INK: RGB = [40, 42, 54];
/** A card's colour on a board by what it is. */
const CARD: Record<string, RGB> = { file: [250, 250, 244], picture: [150, 196, 226], link: [244, 214, 122], page: [178, 216, 164] };
/** A board's cards: four to a row, three rows. */
const CARD_W = 0.09;
const CARD_H = 0.11;
type Hung = { put: Put; x: number; z: number; pins?: string[]; art?: number[][] | null };

/** A cork board 0.5 m wide on two posts. */
export const board = piece('board', function board({ put, x, z, pins = [] }: Hung) {
  const part = `board:${x},${z}`;
  for (const px of [x, x + 0.46])
    put({ from: [px, 0, z - 0.03], to: [px + 0.04, 0.95, z + 0.03], kind: 'thing', part, colour: POST, solid: true });
  put({ from: [x, 0.4, z], to: [x + 0.5, 0.9, z + 0.04], kind: 'thing', part, colour: CORK });
  pins.slice(0, 12).forEach((kind, i) => {
    const [cx, cy] = [x + 0.04 + (i % 4) * (CARD_W + 0.015), 0.88 - CARD_H - Math.floor(i / 4) * (CARD_H + 0.03)];
    put({ from: [cx, cy, z + 0.04], to: [cx + CARD_W, cy + CARD_H, z + 0.045], kind: 'paper', part, colour: CARD[kind] ?? CARD.file });
  });
});

/** An easel holding a frame 0.36 m wide: two legs in front, one behind. */
export const easel = piece('easel', function easel({ put, x, z, art }: Hung) {
  const part = `easel:${x},${z}`;
  for (const lx of [x + 0.02, x + 0.3])
    put({ from: [lx, 0, z - 0.02], to: [lx + 0.03, 1.0, z + 0.01], kind: 'thing', part, colour: WOOD, solid: true });
  put({ from: [x + 0.16, 0, z - 0.2], to: [x + 0.19, 0.9, z - 0.17], kind: 'thing', part, colour: WOOD, solid: true });
  put({ from: [x, 0.36, z + 0.01], to: [x + 0.36, 0.39, z + 0.06], kind: 'thing', part, colour: WOOD });
  put({ from: [x, 0.39, z + 0.01], to: [x + 0.36, 0.85, z + 0.03], kind: 'thing', part, colour: WOOD });
  put({ from: [x + 0.03, 0.42, z + 0.03], to: [x + 0.33, 0.82, z + 0.035], kind: 'paper', part, colour: [250, 250, 244] });
  // The picture hung, a cell a block, cells of one colour side by side drawn as one.
  const cell = art?.[0] && [0.3 / art[0].length, 0.4 / art.length];
  if (!art || !cell) return;
  art.forEach((row, r) => {
    for (let c = 0, end = 0; c < row.length; c = end) {
      while (row[end] === row[c]) end++;
      const [left, top] = [x + 0.03 + c * cell[0], 0.82 - r * cell[1]];
      const colour: RGB = [row[c] >> 16, (row[c] >> 8) & 255, row[c] & 255];
      put({ from: [left, top - cell[1], z + 0.035], to: [x + 0.03 + end * cell[0], top, z + 0.04], kind: 'paper', part, colour });
    }
  });
});

/** A screen 0.6 m wide on a pole and a foot. */
export const screenStand = piece('screen', function screenStand({ put, x, z, pins = [] }: Hung) {
  const part = `screen-stand:${x},${z}`;
  put({ from: [x + 0.15, 0, z - 0.15], to: [x + 0.45, 0.03, z + 0.05], kind: 'thing', part, colour: INK, solid: true });
  put({ from: [x + 0.28, 0.03, z - 0.06], to: [x + 0.32, 0.6, z - 0.02], kind: 'thing', part, colour: INK });
  put({ from: [x, 0.55, z - 0.02], to: [x + 0.6, 0.92, z + 0.02], kind: 'thing', part, colour: INK });
  put({
    from: [x + 0.02, 0.57, z + 0.02],
    to: [x + 0.58, 0.9, z + 0.025],
    kind: 'thing',
    part,
    colour: pins.length ? [214, 226, 240] : [70, 80, 104],
  });
  if (!pins.length) return;
  // A page shown: its bar along the top.
  put({ from: [x + 0.02, 0.84, z + 0.025], to: [x + 0.58, 0.9, z + 0.03], kind: 'thing', part, colour: [88, 128, 200] });
});
