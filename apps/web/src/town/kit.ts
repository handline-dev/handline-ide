// Furniture from the CC0 Kenney Furniture Kit (models.gen.ts), drawn through the office's own 3D-to-pixel pass, each piece one part.
import { MODELS } from '#src/town/models.gen.ts';
import { sq, WALL_T, type Put } from '#src/town/room.ts';

type RGB = [number, number, number];

/** The kit's colours in the office's: its wood, leaves and steel. */
const OFFICE: Record<string, RGB> = {
  '229,153,100': [214, 138, 96],
  '173,116,76': [168, 104, 72],
  '46,209,147': [86, 146, 72],
  '189,210,214': [196, 200, 208],
  '78,99,99': [52, 56, 70],
  '94,119,119': [70, 74, 88],
  '241,94,87': [200, 110, 100],
};
/** Kept between a piece and the edge of its squares: clear of a wall along it, and of a piece beside it. */
const GAP = WALL_T / 2;

/** A model's width, height and depth in its own units. */
export function sizeOf(name: string): [number, number, number] {
  const all = (MODELS[name] ?? []).flatMap((p) => p.tris);
  return [0, 1, 2].map((a) => {
    const v = all.filter((_, i) => i % 3 === a);
    return Math.max(...v) - Math.min(...v);
  }) as [number, number, number];
}

/** Model `name` with its left, bottom, back corner at `at`, `s` metres to its unit. */
function model(
  put: Put,
  name: string,
  at: [number, number, number],
  s: number,
  { solid, part = `${name}:${at.map((v) => v.toFixed(2))}` }: { solid: boolean; part?: string },
) {
  const [w, h, d] = sizeOf(name);
  const [x, y, z] = at;
  (MODELS[name] ?? []).forEach((p, i) => {
    const colour = OFFICE[p.colour.join(',')] ?? p.colour;
    put([x, y, z], [x + w * s, y + h * s, z + d * s], 'thing', { colour, model: [name, i], part, solid });
  });
}

/** Model `name` on the squares from the edge (x, z), `cols` across and `rows` deep, at most `tall` metres high and smaller where they
 *  would not hold it: centred on them, or with `back` against the wall behind them. It stands at height `y` (on a counter), else on the
 *  floor, where the founder walks round it. Returns where it went: its left, bottom, back corner and its scale. */
export function kit(
  put: Put,
  name: string,
  x: number,
  z: number,
  [cols, rows]: [number, number],
  tall: number,
  opts: { y?: number; back?: boolean } = {},
) {
  const [w, h, d] = sizeOf(name);
  const behind = opts.back ? WALL_T / 2 : GAP;
  const s = Math.min(tall / h, (sq(cols) - 2 * GAP) / w, (sq(rows) - behind - GAP) / d);
  const at: [number, number, number] = [x + (sq(cols) - w * s) / 2, opts.y ?? 0, opts.back ? z + behind : z + (sq(rows) - d * s) / 2];
  model(put, name, at, s, { solid: !opts.y, part: `${name}:${x.toFixed(2)},${z.toFixed(2)}` });
  return { at, s };
}

/** Each open bookcase's shelves, in its model's units: the heights books stand at. */
const SHELVES: Record<string, number[]> = { bookcaseOpen: [0.13, 0.37, 0.61], bookcaseOpenLow: [0.13, 0.4] };

/** An open bookcase as kit() puts it, with books on its shelves, a row or two each, a little apart from shelf to shelf. */
export function bookcase(
  put: Put,
  name: keyof typeof SHELVES,
  x: number,
  z: number,
  size: [number, number],
  tall: number,
  opts: { y?: number; back?: boolean } = {},
) {
  const { at, s } = kit(put, name, x, z, size, tall, opts);
  SHELVES[name].forEach((y, k) => {
    for (const from of k % 2 ? [0.12] : [0.03, 0.22])
      model(put, 'books', [at[0] + from * s, at[1] + y * s, at[2] + 0.03 * s], s, { solid: false });
  });
}
