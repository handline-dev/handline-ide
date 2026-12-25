// An agent's head as pixels, put together from the pictures Town draws its people with: the body in the look's colours, its head on the
// neck, cut to the square round the head and each pixel enlarged whole.
import { coloursOf, faceSquare, headOf, OWN, ownColoursOf, PEOPLE, POSES, swapColours } from '@handline/app-core/look';
import type { AgentLook } from '@handline/client';

/** A picture as four bytes a pixel: red, green, blue, alpha. */
export interface Pixels {
  width: number;
  height: number;
  data: Uint8Array;
}

/** One cell of a pose's sheet. */
const CELL = { w: 48, h: 80 };
/** How many times each pixel is drawn, so it stays square when the phone scales the picture to a face's size. */
const UP = 6;

/** The founder's own figure, drawn enlarged this many times in its sheet, and the square round its head in a cell (its hair to its chin). */
const OWN_UP = 3;
const OWN_HEAD: [number, number, number] = [10, 19, 31];

/** Whether `look` is the figure a person drew themselves, which has a sheet of its own and no head to put on a body. */
export const isOwn = (look: AgentLook): boolean => look.head === OWN.head;

export const headName = (look: AgentLook): string => PEOPLE[headOf(look)].head;

/** `from`'s cell at `x` drawn over `to`, `down` rows lower; a clear pixel leaves what is there. */
function over(to: Pixels, from: Pixels, { x, down }: { x: number; down: number }) {
  for (let y = 0; y < from.height; y++)
    for (let i = 0; i < CELL.w; i++) {
      const a = (y * from.width + x + i) * 4;
      const at = y + down;
      if (!from.data[a + 3] || at < 0 || at >= to.height) continue;
      to.data.set(from.data.subarray(a, a + 4), (at * to.width + i) * 4);
    }
}

export function drawFace(look: AgentLook, { body, heads }: { body: Pixels; heads: Pixels }): Pixels {
  const dressed: Pixels = { ...body, data: Uint8Array.from(body.data) };
  swapColours(dressed.data, coloursOf(look));
  const cell: Pixels = { width: CELL.w, height: CELL.h, data: new Uint8Array(CELL.w * CELL.h * 4) };
  const [face, top] = POSES['walk-front'].frames[0];
  over(cell, dressed, { x: 0, down: 0 });
  over(cell, heads, { x: face * CELL.w, down: top });
  return cut(cell, faceSquare(look, { whole: true }));
}

/** A person's own figure's face: its standing cell, taken down to the cell's pixel size, in the look's jacket colours. */
export function drawOwnFace(look: AgentLook, sheet: Pixels): Pixels {
  const cell: Pixels = { width: CELL.w, height: CELL.h, data: new Uint8Array(CELL.w * CELL.h * 4) };
  for (let y = 0; y < CELL.h; y++)
    for (let x = 0; x < CELL.w; x++) {
      const a = (y * OWN_UP * sheet.width + x * OWN_UP) * 4;
      cell.data.set(sheet.data.subarray(a, a + 4), (y * CELL.w + x) * 4);
    }
  swapColours(cell.data, ownColoursOf(look).jacket);
  return cut(cell, OWN_HEAD);
}

function cut(from: Pixels, [left, top, side]: [number, number, number]): Pixels {
  const size = Math.round(side * UP);
  const data = new Uint8Array(size * size * 4);
  for (let y = 0; y < size; y++)
    for (let x = 0; x < size; x++) {
      const [sx, sy] = [Math.floor(left + x / UP), Math.floor(top + y / UP)];
      if (sx < 0 || sy < 0 || sx >= from.width || sy >= from.height) continue;
      const a = (sy * from.width + sx) * 4;
      data.set(from.data.subarray(a, a + 4), (y * size + x) * 4);
    }
  return { width: size, height: size, data };
}
