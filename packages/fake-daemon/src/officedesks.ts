// The desks of the fake's offices, as the live ones keep them (go/internal/office): each with a seat of its own, the team filling them
// from the first, and no fewer than the team has agents.
import { OFFICE_SQUARE } from '@handline/contract';
import type { OfficeLayout, OfficePiece } from '@handline/contract';

const isDesk = (p: OfficePiece) => p.kind === 'desk';
const seatOf = (p: OfficePiece) => Number(p.args.seat ?? 0);

export const desksOf = (l: OfficeLayout): number => l.pieces.filter(isDesk).length;

/** The first seat no desk has. */
export function freeSeat(pieces: OfficePiece[]): number {
  const taken = new Set(pieces.filter(isDesk).map(seatOf));
  let seat = 0;
  while (taken.has(seat)) seat++;
  return seat;
}

/** `pieces` without piece `id`: a desk's seat goes with it, and those after it move up one. */
export function without(pieces: OfficePiece[], id: string): OfficePiece[] {
  const gone = pieces.find((p) => p.id === id);
  const rest = pieces.filter((p) => p.id !== id);
  if (!gone || !isDesk(gone)) return rest;
  return rest.map((p) => (isDesk(p) && seatOf(p) > seatOf(gone) ? { ...p, args: { ...p.args, seat: seatOf(p) - 1 } } : p));
}

/** Whether `now` is `was` but for its seat, which moved as another desk went: it stands as it did. */
export const reseated = (was: OfficePiece | undefined, now: OfficePiece | undefined): boolean =>
  !!was && !!now && JSON.stringify({ ...was, args: now.args }) === JSON.stringify(now);

/** Why an office may not go from `was` to `now` for a team of `team` agents: it would keep too few desks; null when it may. */
export function tooFew(was: OfficeLayout, now: OfficeLayout, team: number): string | null {
  const n = desksOf(now);
  return n < team && n < desksOf(was) ? `the team has ${team} agents: the office keeps ${team} desks at least` : null;
}

/** Why desks `ids`, put back, cannot stay: one would share its seat with a desk that came later; null when they can. */
export function sharedSeat(pieces: OfficePiece[], ids: string[]): string | null {
  for (const p of pieces.filter((x) => isDesk(x) && ids.includes(x.id))) {
    const other = pieces.find((x) => isDesk(x) && x.id !== p.id && seatOf(x) === seatOf(p));
    if (other) return `${p.id} would share a seat with ${other.id}: undo the later change that added a desk first`;
  }
  return null;
}

/** Every square of `l`, from the back left, row by row. */
export function squares(l: OfficeLayout): [number, number][] {
  const [cols, rows] = [l.w, l.d].map((m) => Math.ceil(m / OFFICE_SQUARE));
  return Array.from({ length: cols * rows }, (_, i) => [i % cols, Math.floor(i / cols)]);
}
