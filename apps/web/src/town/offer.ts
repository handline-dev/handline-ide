// An office as the daemon keeps it (contract OfficeLayout): the layout it was drawn from, each piece with an id and its footprints, solid
// what one walks round and bounds all of it, so the daemon checks a change without drawing anything (go/internal/office).
import type { Methods } from '@handline/client';
import { keptOf } from '#src/town/kept.ts';
import type { House } from '#src/town/model.ts';
import { redraw } from '#src/town/pieces.ts';
import { crew, FRONT, pen, SQUARE, type Block, type Room } from '#src/town/room.ts';

export type OfficeLayout = Methods['office.offer']['params']['layout'];
type Rect = OfficeLayout['floor'];

const rectOf = (b: Block): Rect => ({ x0: b.from[0], z0: b.from[2], x1: b.to[0], z1: b.to[2] });
const around = (rs: Rect[]): Rect =>
  rs.reduce((a, r) => ({ x0: Math.min(a.x0, r.x0), z0: Math.min(a.z0, r.z0), x1: Math.max(a.x1, r.x1), z1: Math.max(a.z1, r.z1) }));

/** `room`, drawn for `house`, as the daemon keeps it; null for one with no pieces (the HQ). */
export function offerOf(room: Room, house: House): OfficeLayout | null {
  const kept = keptOf(room);
  if (!kept) return null;
  const { put } = pen({ people: crew(house), dark: new Set(), places: [], decisions: house.decisions.length, seats: [] });
  const spans = redraw(put, kept, SQUARE);
  const pieces = kept.pieces.map(({ kind, args }, i) => {
    const blocks = put.blocks.slice(...spans[i]);
    const bounds = blocks.length ? around(blocks.map(rectOf)) : { x0: 0, z0: 0, x1: 0, z1: 0 };
    return { id: `p${i + 1}`, kind, args, shift: [0, 0], solid: blocks.filter((b) => b.solid).map(rectOf), bounds };
  });
  return {
    v: 1,
    w: kept.w,
    d: kept.d,
    wallH: kept.wallH,
    entry: kept.entry,
    flip: kept.flip === true,
    floor: { x0: 0, z0: 0, x1: kept.w, z1: kept.d - FRONT },
    fixed: kept.fixed as unknown as OfficeLayout['fixed'],
    fixed_solid: kept.fixed.filter((b) => b.solid).map(rectOf),
    pieces,
    next: pieces.length,
  };
}
