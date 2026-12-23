// Furniture from the CC0 Kenney Furniture Kit (models.gen.ts), drawn through the office's own 3D-to-pixel pass, each piece one part.
import { MODELS } from '#src/town/models.gen.ts';
import { piece } from '#src/town/pieces.ts';
import { sq, WALL_T, type Put } from '#src/town/room.ts';
import { LAMP_LIGHT, type Light } from '#src/town/nightLight.ts';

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
function model({
  put,
  name,
  at,
  s,
  solid,
  part = `${name}:${at.map((v) => v.toFixed(2))}`,
}: {
  put: Put;
  name: string;
  at: [number, number, number];
  s: number;
  solid: boolean;
  part?: string;
}) {
  const [w, h, d] = sizeOf(name);
  const [x, y, z] = at;
  // A lamp's shade, its last part, gives off its light.
  const lamp = name.startsWith('lamp') ? (MODELS[name]?.length ?? 0) - 1 : -1;
  (MODELS[name] ?? []).forEach((p, i) => {
    const colour = OFFICE[p.colour.join(',')] ?? p.colour;
    const light: Light = { ...LAMP_LIGHT, off: [h * s * 0.35, 0] };
    const shade = i === lamp && { kind: 'lit' as const, light };
    put({ from: [x, y, z], to: [x + w * s, y + h * s, z + d * s], kind: 'thing', colour, model: [name, i], part, solid, ...shade });
  });
}

/** Model `name` on the squares from the edge (x, z), `cols` across and `rows` deep, at most `tall` metres high and smaller where they
 *  would not hold it: centred on them, or with `back` against the wall behind them. It stands at height `y` (on a counter), else on the
 *  floor, where the founder walks round it. Returns where it went: its left, bottom, back corner and its scale. */
/** Where kit() puts a model: on the squares from the edge (x, z), `size` squares across and deep. */
export type KitAt = { put: Put; name: string; x: number; z: number; size: [number, number]; tall: number; y?: number; back?: boolean };

function placed({ put, name, x, z, size: [cols, rows], tall, y, back }: KitAt) {
  const [w, h, d] = sizeOf(name);
  const behind = back ? WALL_T / 2 : GAP;
  const s = Math.min(tall / h, (sq(cols) - 2 * GAP) / w, (sq(rows) - behind - GAP) / d);
  const at: [number, number, number] = [x + (sq(cols) - w * s) / 2, y ?? 0, back ? z + behind : z + (sq(rows) - d * s) / 2];
  model({ put, name, at, s, solid: !y, part: `${name}:${x.toFixed(2)},${z.toFixed(2)}` });
  return { at, s };
}
export const kit = piece('kit', (at: KitAt) => void placed(at));

/** The side table's top, where a television or a coffee machine stands. */
const TABLE_TOP = 0.4;

/** Model `name` standing on a side table of the same squares: the table is what one walks round. */
export const kitTable = piece('kitTable', (at: KitAt) => {
  placed({ ...at, name: 'sideTable', tall: TABLE_TOP, y: undefined });
  placed({ ...at, y: TABLE_TOP });
});

/** Each open bookcase's shelves, in its model's units: the heights books stand at. */
const SHELVES: Record<string, number[]> = { bookcaseOpen: [0.13, 0.37, 0.61], bookcaseOpenLow: [0.13, 0.4] };

/** An open bookcase as kit() puts it, with books on its shelves, a row or two each, a little apart from shelf to shelf. */
export const bookcase = piece('kitBookcase', (place: KitAt) => {
  const { at: corner, s } = placed(place);
  SHELVES[place.name].forEach((y, k) => {
    for (const from of k % 2 ? [0.12] : [0.03, 0.22])
      model({ put: place.put, name: 'books', at: [corner[0] + from * s, corner[1] + y * s, corner[2] + 0.03 * s], s, solid: false });
  });
});
