// Each group's name on a sign on its room's back wall, part of the room as its walls are: its board under the room's light, what stands nearer
// in front of it. Its letters, as bright at night as by day, are raised dots one picture pixel big, as the rest of the office's art is.
import { cut } from '#src/town/names.ts';
import { WALL_H, WALLS, type Block, type Room } from '#src/town/room.ts';
import type { House } from '#src/town/model.ts';
import { SIGN, type RGB } from '#src/town/palette.ts';
import type { View } from '#src/town/view.ts';

/** A group's name for the wall whose face is at z, its sign's middle at `mid`, `w` metres wide at most; `rug`, the colour
 *  of its room's carpet. */
export type GroupSign = { text: string; mid: number; w: number; z: number; rug: RGB };

/** The group that most of `groups` are in (null for one in no group); none on a tie or when those in no group are most. */
function mostOf(groups: (number | null)[]): number | null {
  const counts = new Map<number | null, number>();
  for (const t of groups) counts.set(t, (counts.get(t) ?? 0) + 1);
  const [first, second] = [...counts].sort((a, b) => b[1] - a[1]);
  return first && first[0] !== null && first[1] !== second?.[1] ? first[0] : null;
}

/** The group signs of `room` as it stands, an arranged one too: a carpet most of whose desks are one group's carries that group's name on
 *  the wall behind it. A carpet with no desk, a tie, or more desks of no group than of any one carries none. */
export function signsOf(room: Pick<Room, 'blocks' | 'people'>, house: Pick<House, 'groups'>): GroupSign[] {
  const names = new Map((house.groups ?? []).filter((t) => t.name).map((t) => [t.id, t.name]));
  if (!names.size) return [];
  const desks = room.people.flatMap((p) => {
    const top = room.blocks.find((b) => b.tag === `desk:${p.key}` && b.part?.startsWith('desk:'));
    const group = p.groupId !== undefined && names.has(p.groupId) ? p.groupId : null;
    return top ? [{ group, x: (top.from[0] + top.to[0]) / 2, z: (top.from[2] + top.to[2]) / 2 }] : [];
  });
  const walls = room.blocks.filter((b) => b.kind === 'wall' && b.part === WALLS);
  const rugs = room.blocks.filter((b) => b.kind === 'rug' && b.colour);
  // A rug lying on a carpet is part of that carpet's room.
  const inside = (a: Block, b: Block, axis: 0 | 2) => a.from[axis] >= b.from[axis] && a.to[axis] <= b.to[axis];
  const within = (a: Block, b: Block) => a !== b && inside(a, b, 0) && inside(a, b, 2);
  return rugs.flatMap((rug) => {
    if (rugs.some((other) => within(rug, other))) return [];
    const [x0, z0, x1, z1] = [rug.from[0], rug.from[2], rug.to[0], rug.to[2]];
    const group = mostOf(desks.filter((d) => d.x > x0 && d.x < x1 && d.z > z0 && d.z < z1).map((d) => d.group));
    const mid = (x0 + x1) / 2;
    const behind = walls.filter((w) => w.to[2] <= z0 + 1e-3 && w.from[0] < mid && w.to[0] > mid).map((w) => w.to[2]);
    if (group === null || !behind.length) return [];
    return [{ text: names.get(group)!, mid, w: x1 - x0, z: Math.max(...behind), rug: rug.colour! }];
  });
}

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
export function signBlocks(signs: readonly GroupSign[], { toPixel }: Pick<View, 'toPixel'>, { width, dots }: Lettering): Block[] {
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
