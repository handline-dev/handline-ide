// An office's furniture as pieces: a drawing function named, with the arguments it was drawn with, kept apart from the blocks no piece
// drew (walls, the box). Drawn again, each piece shifted by whole squares, an office comes out as first drawn, block for block, so a
// layout the founder arranges starts as the office looked.
import type { Block, Place, Put } from '#src/town/room.ts';
import type { Person } from '#src/town/model.ts';
import type { Facing } from '#src/town/poses.ts';

/** A piece's arguments as kept: plain data, the pen left out. */
export type Json = null | boolean | number | string | Json[] | { [k: string]: Json };
/** A piece as kept: its kind, what it was drawn with, and how many squares it was moved along x and z since, in the office as drawn
 *  before any mirroring (a mirrored office shows a move along x the other way). */
export type Piece = { kind: string; args: { [k: string]: Json }; shift?: [number, number] };
/** A piece as a recording pen keeps it: `at`, how many of the blocks no piece drew come before it. */
export type Made = Piece & { at: number };
/** An office as drawn: the blocks no piece drew, and its pieces in the order they were drawn. `flip`: drawn mirrored along x. */
export type Making = { fixed: Block[]; pieces: Made[]; flip?: boolean };

/** What a piece that seats or names someone draws from: the office's people in seat order, whose screens stay dark, where each sits
 *  (pushed as it draws), the founder's decisions; `seats`, when kept, the sofa seats in the order sofas were drawn (a kept layout seats
 *  its people from its sofas); `vacant`, its people do not show. */
export type Context = {
  people: Person[];
  dark: ReadonlySet<string>;
  places: Place[];
  decisions: number;
  hq?: boolean;
  seats?: Seat[];
  vacant?: boolean;
};
/** A seat on a sofa or an armchair; `order`, where it comes among a lounge's seats (none: after them all). */
export type Seat = { x: number; z: number; order?: number; facing?: Facing };

/** What a pen records with: how deep in pieces it is, and the pieces drawn so far with where each one's blocks start and end. */
export type Recorder = { depth: number; marks: { piece: Piece; from: number; to: number }[] };

const KINDS = new Map<string, (args: Args) => void>();

/** What a piece is drawn with: the pen, and plain data that survives being kept as JSON. */
export type Args = { put: Put; [k: string]: Json | Put | undefined };

/** The arguments as kept: a copy, the pen left out. */
const kept = ({ put: _, ...rest }: Args): Piece['args'] => structuredClone(rest) as Piece['args'];

/** `draw` as a piece of kind `kind`: drawn straight onto a recording pen, it is kept with its arguments. A module loaded again (a reload
 *  while developing) puts its pieces in again, so a kind's last drawing is the one kept. */
export function piece<A extends Args>(kind: string, draw: (args: A) => void): (args: A) => void {
  KINDS.set(kind, draw as (args: Args) => void);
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

/** `b` moved `dx`, `dz` metres, its outline its own. */
const moved = (b: Block, [dx, dz]: [number, number], mark: string): Block => ({
  ...b,
  from: [b.from[0] + dx, b.from[1], b.from[2] + dz],
  to: [b.to[0] + dx, b.to[1], b.to[2] + dz],
  part: b.part && `${b.part}@${mark}`,
});

/** One piece drawn again with `put`, moved by its shift of `square`-metre squares: its blocks, and the places and seats it set. */
export function drawPiece(put: Put, p: Piece, square: number) {
  const draw = KINDS.get(p.kind);
  if (!draw) throw new Error(`no piece of kind ${p.kind}`);
  const ctx = put.ctx;
  const [b0, p0, s0] = [put.blocks.length, ctx?.places.length ?? 0, ctx?.seats?.length ?? 0];
  draw({ ...p.args, put });
  const [dc, dr] = p.shift ?? [0, 0];
  if (!dc && !dr) return;
  const [dx, dz] = [dc * square, dr * square];
  for (let i = b0; i < put.blocks.length; i++) put.blocks[i] = moved(put.blocks[i], [dx, dz], `${dc},${dr}`);
  if (ctx) {
    for (let i = p0; i < ctx.places.length; i++) ctx.places[i] = { ...ctx.places[i], x: ctx.places[i].x + dx, z: ctx.places[i].z + dz };
    for (let i = s0; i < (ctx.seats?.length ?? 0); i++)
      ctx.seats![i] = { ...ctx.seats![i], x: ctx.seats![i].x + dx, z: ctx.seats![i].z + dz };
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
