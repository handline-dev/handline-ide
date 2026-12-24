// An office's furniture as pieces: a drawing function named, with the arguments it was drawn with, kept apart from the blocks no piece
// drew (walls, the box). Drawn again, each piece shifted by whole squares, an office comes out as first drawn, block for block, so a
// layout the founder arranges starts as the office looked.
import type { Block, Place, Put } from '#src/town/room.ts';
import type { Person } from '#src/town/model.ts';
import type { Facing } from '#src/town/poses.ts';

/** A footprint on the floor, in metres. */
type Rect = { x0: number; z0: number; x1: number; z1: number };

/** A piece's arguments as kept: plain data, the pen left out. */
export type Json = null | boolean | number | string | Json[] | { [k: string]: Json };
/** A piece as kept: its kind, what it was drawn with, and how many squares it was moved along x and z since, in the office as drawn
 *  before any mirroring (a mirrored office shows a move along x the other way); `turn`, how many quarters it was turned clockwise about
 *  `pivot` before that, seen from above (contract OfficePiece). */
export type Piece = { kind: string; args: { [k: string]: Json }; shift?: [number, number]; turn?: number; pivot?: [number, number] };
/** A piece as a recording pen keeps it: `at`, how many of the blocks no piece drew come before it. */
export type Made = Piece & { at: number };
/** An office as drawn: the blocks no piece drew, and its pieces in the order they were drawn. `flip`: drawn mirrored along x. */
export type Making = { fixed: Block[]; pieces: Made[]; flip?: boolean };

/** What a piece that seats or names someone draws from: the office's people in seat order, whose screens stay dark, where each sits
 *  (pushed as it draws), the founder's decisions; `seats`, when kept, the sofa seats in the order sofas were drawn (a kept layout seats
 *  its people from its sofas). */
export type Context = {
  people: Person[];
  dark: ReadonlySet<string>;
  places: Place[];
  decisions: number;
  seats?: Seat[];
};
/** A seat on a sofa or an armchair; `order`, where it comes among a lounge's seats (none: after them all). */
export type Seat = { x: number; z: number; order?: number; facing?: Facing };

/** What a pen records with: how deep in pieces it is, and the pieces drawn so far with where each one's blocks start and end. */
export type Recorder = { depth: number; marks: { piece: Piece; from: number; to: number }[] };

const KINDS = new Map<string, (args: Args) => void>();
/** The kinds that turn half round by facing the other way, as drawn with `down` flipped, and how big a desk's top they stand on. */
const BACKS = new Map<string, { w: number; d: number }>();

/** What a piece is drawn with: the pen, and plain data that survives being kept as JSON. */
export type Args = { put: Put; [k: string]: Json | Put | undefined };

/** The arguments as kept: a copy, the pen left out. */
const kept = ({ put: _, ...rest }: Args): Piece['args'] => structuredClone(rest) as Piece['args'];

/** `draw` as a piece of kind `kind`: drawn straight onto a recording pen, it is kept with its arguments. A module loaded again (a reload
 *  while developing) puts its pieces in again, so a kind's last drawing is the one kept. */
export function piece<A extends Args>(kind: string, draw: (args: A) => void, back?: { w: number; d: number }): (args: A) => void {
  KINDS.set(kind, draw as (args: Args) => void);
  if (back) BACKS.set(kind, back);
  return (args: A) => {
    const rec = args.put.rec;
    if (!rec || rec.depth > 0) return draw(args);
    const from = args.put.blocks.length;
    rec.depth++;
    try {
      draw(args);
    } finally {
      rec.depth--;
    }
    rec.marks.push({ piece: { kind, args: kept(args) }, from, to: args.put.blocks.length });
  };
}

/** A recorded pen's drawing as `made`: `before`, the blocks drawn ahead of the pen's (the box), and `after` behind them. */
export function makingOf(put: Put, before: Block[] = [], after: Block[] = []): Making {
  const fixed = [...before];
  const pieces: Made[] = [];
  let next = 0;
  for (const { piece: p, from, to } of put.rec?.marks ?? []) {
    fixed.push(...put.blocks.slice(next, from));
    pieces.push({ ...p, at: fixed.length });
    next = to;
  }
  fixed.push(...put.blocks.slice(next), ...after);
  return { fixed, pieces };
}

/** (x, z) turned `turn` quarters clockwise about `pivot`, seen from above with x to the right and z toward the front. */
export function turnedPoint([x, z]: [number, number], turn: number, [px, pz]: [number, number]): [number, number] {
  for (let k = 0; k < turn % 4; k++) [x, z] = [px - (z - pz), pz + (x - px)];
  return [x, z];
}

/** `r` turned so: still a box along x and z. */
export function turnedRect(r: Rect, turn: number, pivot: [number, number]): Rect {
  const [[ax, az], [bx, bz]] = [turnedPoint([r.x0, r.z0], turn, pivot), turnedPoint([r.x1, r.z1], turn, pivot)];
  return { x0: Math.min(ax, bx), z0: Math.min(az, bz), x1: Math.max(ax, bx), z1: Math.max(az, bz) };
}

/** The facings in the order a clockwise turn takes them. */
const ROUND: Facing[] = ['down', 'left', 'up', 'right'];
/** The way `facing` faces once turned `turn` quarters clockwise; none counts as the camera's. */
const turnedFacing = (facing: Facing | undefined, turn: number) => ROUND[(ROUND.indexOf(facing ?? 'down') + turn) % 4];

/** Where a piece's blocks, places and seats go: turned `turn` quarters about `pivot`, then moved `dx`, `dz` metres. */
type Move = { turn: number; pivot: [number, number]; dx: number; dz: number; mark: string | null };

const nowAt = ({ turn, pivot, dx, dz }: Move, x: number, z: number): [number, number] => {
  const [tx, tz] = turnedPoint([x, z], turn, pivot);
  return [tx + dx, tz + dz];
};

/** `b` turned and moved, its outline its own once moved; a cylinder along x lies along z once turned an odd number of times, and a
 *  model is drawn turned with it. */
function moved(b: Block, m: Move): Block {
  const r = turnedRect({ x0: b.from[0], z0: b.from[2], x1: b.to[0], z1: b.to[2] }, m.turn, m.pivot);
  const odd = m.turn % 2 === 1;
  return {
    ...b,
    from: [r.x0 + m.dx, b.from[1], r.z0 + m.dz],
    to: [r.x1 + m.dx, b.to[1], r.z1 + m.dz],
    part: b.part && m.mark ? `${b.part}@${m.mark}` : b.part,
    ...(b.round && odd && { round: ({ x: 'z', z: 'x', y: 'y' } as const)[b.round] }),
    ...(b.model && m.turn && { turn: ((b.turn ?? 0) + m.turn) % 4 }),
  };
}

/** One piece drawn again with `put`, turned and then moved by its shift of `square`-metre squares: its blocks, and the places and seats
 *  it set, a seat facing the way the piece turned it. */
export function drawPiece(put: Put, p: Piece, square: number) {
  const draw = KINDS.get(p.kind);
  // A kind this build does not know, one a newer office keeps, is drawn as nothing; the rest of the office still is.
  if (!draw) return;
  const ctx = put.ctx;
  const [b0, p0, s0] = [put.blocks.length, ctx?.places.length ?? 0, ctx?.seats?.length ?? 0];
  const [dc, dr] = p.shift ?? [0, 0];
  const quarters = p.pivot ? (p.turn ?? 0) % 4 : 0;
  // Half round, a desk is drawn facing the other way, its top where turning it would put it, not turned itself.
  const back = quarters === 2 && p.pivot ? BACKS.get(p.kind) : undefined;
  const [x, z] = [Number(p.args.x), Number(p.args.z)];
  const over: [number, number] = back && p.pivot ? [2 * p.pivot[0] - 2 * x - back.w, 2 * p.pivot[1] - 2 * z + back.d] : [0, 0];
  const turn = back ? 0 : quarters;
  draw({ ...p.args, put, ...(back && { down: !p.args.down }) });
  if (!dc && !dr && !turn && !back) return;
  const m: Move = {
    turn,
    pivot: p.pivot ?? [0, 0],
    dx: dc * square + over[0],
    dz: dr * square + over[1],
    mark: dc || dr ? `${dc},${dr}` : null,
  };
  for (let i = b0; i < put.blocks.length; i++) put.blocks[i] = moved(put.blocks[i], m);
  if (!ctx) return;
  for (let i = p0; i < ctx.places.length; i++) {
    const place = ctx.places[i];
    const [x, z] = nowAt(m, place.x, place.z);
    ctx.places[i] = { ...place, x, z, ...(turn && place.facing && { facing: turnedFacing(place.facing, turn) }) };
  }
  for (let i = s0; i < (ctx.seats?.length ?? 0); i++) {
    const seat = ctx.seats![i];
    const [x, z] = nowAt(m, seat.x, seat.z);
    ctx.seats![i] = { ...seat, x, z, ...(turn && { facing: turnedFacing(seat.facing, turn) }) };
  }
}

/** `made` drawn again onto `put`: the fixed blocks with each piece in its place among them. Returns where each piece's blocks are in
 *  `put.blocks`, from and to. */
export function redraw(put: Put, made: Pick<Making, 'fixed'> & { pieces: (Piece & { at?: number })[] }, square: number) {
  let next = 0;
  const spans: [number, number][] = [];
  for (const p of made.pieces) {
    const at = p.at ?? next;
    put.blocks.push(...made.fixed.slice(next, Math.max(next, at)));
    next = Math.max(next, at);
    const from = put.blocks.length;
    drawPiece(put, p, square);
    spans.push([from, put.blocks.length]);
  }
  put.blocks.push(...made.fixed.slice(next));
  return spans;
}
