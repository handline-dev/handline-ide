// An office as the daemon keeps it (contract OfficeLayout): the layout it was drawn from, each piece with an id and its footprints, solid
// what one walks round and bounds all of it, so the daemon checks a change without drawing anything (go/internal/office).
import type { Methods } from '@handline/client';
import { keptOf, type Kept } from '#src/town/kept.ts';
import type { House } from '#src/town/model.ts';
import { redraw, type Json } from '#src/town/pieces.ts';
import { crew, FRONT, pen, SQUARE, standsOn, type Block, type Room } from '#src/town/room.ts';

/** Pictures hung in an office, by attachment: each row by row, a colour (0xrrggbb) a cell. */
export type Art = { [attachment: string]: number[][] };
export type OfficeLayout = Methods['office.offer']['params']['layout'];
type Rect = OfficeLayout['floor'];

const around = (rs: Rect[]): Rect =>
  rs.reduce((a, r) => ({ x0: Math.min(a.x0, r.x0), z0: Math.min(a.z0, r.z0), x1: Math.max(a.x1, r.x1), z1: Math.max(a.z1, r.z1) }));

/** `room`, drawn for `house`, as the daemon keeps it; null for one with no pieces (the HQ). */
export function offerOf(room: Room, house: House): OfficeLayout | null {
  return offered(room, house)?.offer ?? null;
}

/** `room` as offerOf keeps it, and `room` with each piece's blocks carrying the id the offer gives it: a piece is found by its blocks
 *  before the office is arranged too. The same office drawn again is the same blocks in the same order (keptRoom). */
export function offered(room: Room, house: House): { offer: OfficeLayout; room: Room } | null {
  const kept = keptOf(room);
  if (!kept) return null;
  const { put } = pen({ people: crew(house), dark: new Set(), places: [], decisions: house.turn, seats: [] });
  const spans = redraw(put, kept, SQUARE);
  const blocks = [...room.blocks];
  spans.forEach(([from, to], i) => {
    for (let j = from; j < to; j++) blocks[j] = { ...blocks[j], piece: `p${i + 1}` };
  });
  return { offer: offerOfKept(kept, put.blocks, spans), room: { ...room, blocks } };
}

function offerOfKept(kept: Kept, drawn: Block[], spans: [number, number][]): OfficeLayout {
  const pieces = kept.pieces.map(({ kind, args }, i) => {
    const blocks = drawn.slice(...spans[i]);
    const bounds = blocks.length ? around(blocks.map(standsOn)) : { x0: 0, z0: 0, x1: 0, z1: 0 };
    return { id: `p${i + 1}`, kind, args, shift: [0, 0], solid: blocks.filter((b) => b.solid).map(standsOn), bounds };
  });
  return {
    v: 1,
    w: kept.w,
    d: kept.d,
    wallH: kept.wallH,
    entry: kept.entry,
    flip: kept.flip === true,
    floor: { x0: 0, z0: 0, x1: kept.w, z1: kept.d - FRONT },
    fixed: kept.fixed,
    fixed_solid: kept.fixed.filter((b) => b.solid).map(standsOn),
    pieces,
    next: pieces.length,
  };
}

/** A layout the daemon keeps, as the town draws it (kept.ts keptRoom): it keeps no place among the fixed blocks, so each piece is
 *  drawn after them. `art`: the pictures hung, by attachment, as an easel draws them (hungArt.tsx). */
export function keptOfLayout(layout: OfficeLayout, art: Art = {}): Kept {
  const { w, d, wallH, entry, flip } = layout;
  const fixed = layout.fixed as unknown as Kept['fixed'];
  return {
    fixed,
    pieces: layout.pieces.map(({ kind, args, shift, pins, turn, pivot }) => ({
      at: fixed.length,
      kind,
      args: (pins?.length ? { ...args, pins: pins.map((p) => p.kind), art: art[pins[0].ref] ?? null } : args) as { [k: string]: Json },
      shift: [shift[0] ?? 0, shift[1] ?? 0],
      ...(turn && pivot && { turn, pivot: [pivot[0] ?? 0, pivot[1] ?? 0] as [number, number] }),
    })),
    flip,
    w,
    d,
    wallH,
    entry: [entry[0], entry[1]],
  };
}

/** Plain data in one key order, so two layouts compare by what they hold. */
const ordered = (v: unknown): unknown =>
  Array.isArray(v)
    ? v.map(ordered)
    : v && typeof v === 'object'
      ? Object.fromEntries(
          Object.entries(v)
            .filter(([, x]) => x !== undefined)
            .sort(([a], [b]) => (a < b ? -1 : 1))
            .map(([k, x]) => [k, ordered(x)]),
        )
      : v;

/** Whether two layouts hold the same, whatever order their keys came in. */
export const sameLayout = (a: OfficeLayout | null, b: OfficeLayout | null) => JSON.stringify(ordered(a)) === JSON.stringify(ordered(b));
