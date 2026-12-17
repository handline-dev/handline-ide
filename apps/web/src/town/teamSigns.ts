// Each team's name on a sign on its room's back wall, part of the room as its walls are: its board under the room's light, what stands nearer
// in front of it. Its letters, as bright at night as by day, are raised dots one picture pixel big, as the rest of the office's art is.
import { cut } from '#src/town/names.ts';
import { WALL_H, type Block } from '#src/town/room.ts';
import { SIGN, type RGB } from '#src/town/palette.ts';
import type { View } from '#src/town/view.ts';

/** A team's name for the wall whose face is at z, its sign's middle at `mid`, `w` metres wide at most; `rug`, the colour
 *  of its room's carpet. */
export type TeamSign = { text: string; mid: number; w: number; z: number; rug: RGB };

/** A name drawn in dots: each run of them along a row, `x` and `y` from its top left; `w` by `h` dots in all. */
export type Dots = { w: number; h: number; runs: { x: number; y: number; n: number }[] };
export type Lettering = { width: (text: string) => number; dots: (text: string) => Dots };

/** The letters' size, how tall the rows they are drawn in are with their accents, and the space round those, in picture pixels. */
const FONT = 18;
const ROWS = 22;
const PAD = { x: 7, y: 2 };
/** How far the sign rises over the wall's top, in picture pixels: what is under it stays clear of the names of those sitting there. */
const RISE = 9;
/** The board's edge in its room's carpet's colour, in picture pixels, the line drawn round it included. */
const EDGE = 2;
/** The board's colour, as a share of its room's carpet. */
const DEEP = 0.5;
/** How far the board and its letters stand out, in metres. */
const OUT = { board: 0.04, letters: 0.005 };

/** The letters of the system's font at FONT, each dot drawn or not, none in between. */
export function lettering(): Lettering {
  const face = `700 ${FONT}px system-ui, sans-serif`;
  const ruler = new OffscreenCanvas(1, 1).getContext('2d')!;
  ruler.font = face;
  const width = (text: string) => Math.ceil(ruler.measureText(text).width);
  const dots = (text: string): Dots => {
    const [w, h] = [Math.max(width(text), 1), ROWS];
    const ctx = new OffscreenCanvas(w, h).getContext('2d')!;
    ctx.font = face;
    ctx.fillText(text, 0, Math.round(FONT * 0.82) + (ROWS - FONT) / 2);
    const { data } = ctx.getImageData(0, 0, w, h);
    const runs: Dots['runs'] = [];
    for (let y = 0; y < h; y++)
      for (let x = 0; x < w; x++) {
        if (data[(y * w + x) * 4 + 3] < 128) continue;
        const last = runs[runs.length - 1];
        if (last?.y === y && last.x + last.n === x) last.n++;
        else runs.push({ x, y, n: 1 });
      }
    return { w, h, runs };
  };
  return { width, dots };
}

/** The signs as blocks, sized for the picture `view` sees: a wall faces it, so everything on one is as many pixels big as it is here. */
export function signBlocks(signs: readonly TeamSign[], { toPixel }: Pick<View, 'toPixel'>, { width, dots }: Lettering): Block[] {
  return signs.flatMap(({ text, mid, w, z, rug }) => {
    const face = z + OUT.board;
    const front = face + OUT.letters;
    const [[x0, y0], [x1], [, y1]] = [toPixel(0, 0, front), toPixel(1, 0, front), toPixel(0, 1, front)];
    // A picture pixel where the letters are, in metres.
    const [px, py] = [1 / (x1 - x0), 1 / (y0 - y1)];
    const name = dots(cut(text, Math.floor(w / px) - 2 * PAD.x, width));
    const [wide, high] = [name.w + 2 * PAD.x, name.h + 2 * PAD.y];
    const [left, top] = [mid - (wide * px) / 2, WALL_H + RISE * py];
    const deep = rug.map((v) => Math.round(v * DEEP)) as RGB;
    const part = `sign:${text}:${mid}`;
    // `at` from the sign's top left, in picture pixels; `z` in metres.
    const box = (
      b: { at: [number, number]; size: [number, number]; z: [number, number] },
      look: Pick<Block, 'kind' | 'colour'>,
    ): Block => ({
      from: [left + b.at[0] * px, top - (b.at[1] + b.size[1]) * py, b.z[0]],
      to: [left + (b.at[0] + b.size[0]) * px, top - b.at[1] * py, b.z[1]],
      part,
      ...look,
    });
    return [
      box({ at: [0, 0], size: [wide, high], z: [z, face - OUT.letters] }, { kind: 'frame', colour: rug }),
      box({ at: [EDGE, EDGE], size: [wide - 2 * EDGE, high - 2 * EDGE], z: [z, face] }, { kind: 'frame', colour: deep }),
      ...name.runs.map((r) => box({ at: [PAD.x + r.x, PAD.y + r.y], size: [r.n, 1], z: [face, front] }, { kind: 'lit', colour: SIGN.ink })),
    ];
  });
}
