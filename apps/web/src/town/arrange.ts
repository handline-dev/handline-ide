// Arranging an office (Arrange.tsx): where its pieces stand as it shows them, on the squares the daemon moves them by, and its refusals
// said for the screen. Squares count from the office's left back corner as shown, mirrored when it is (contract OfficeOp).
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/client';
import type { OfficeLayout } from '#src/town/offer.ts';
import { turnedRect } from '#src/town/pieces.ts';

export type Piece = OfficeLayout['pieces'][number];
export type Kind = (typeof OFFICE_CATALOG)[number];
/** A footprint on the floor as the office shows it, in metres. */
export type Rect = { x0: number; z0: number; x1: number; z1: number };
export type Square = [number, number];

const SQ = OFFICE_SQUARE;

/** `r` as the office shows it: mirrored along x when it is. */
const shown = (layout: Pick<OfficeLayout, 'w' | 'flip'>, r: Rect): Rect =>
  layout.flip ? { x0: layout.w - r.x1, z0: r.z0, x1: layout.w - r.x0, z1: r.z1 } : r;

/** The footprint `r` of `piece` turned as it is, about its pivot. */
const turnedOf = (piece: Pick<Piece, 'turn' | 'pivot'>, r: Rect): Rect =>
  piece.turn && piece.pivot ? turnedRect(r, piece.turn, [piece.pivot[0] ?? 0, piece.pivot[1] ?? 0]) : r;

/** Where `piece` stands as the office shows it, moved `by` squares more (as shown). */
export function footprintOf(
  layout: Pick<OfficeLayout, 'w' | 'flip'>,
  piece: Pick<Piece, 'bounds' | 'shift' | 'turn' | 'pivot'>,
  by: Square = [0, 0],
): Rect {
  const [sx, sz] = [(piece.shift[0] ?? 0) * SQ, (piece.shift[1] ?? 0) * SQ];
  const r = turnedOf(piece, piece.bounds);
  const b = shown(layout, { x0: r.x0 + sx, z0: r.z0 + sz, x1: r.x1 + sx, z1: r.z1 + sz });
  return { x0: b.x0 + by[0] * SQ, z0: b.z0 + by[1] * SQ, x1: b.x1 + by[0] * SQ, z1: b.z1 + by[1] * SQ };
}

/** The centre of the floor square under the centre of `b`: what a piece turns about, as the daemon works it out (go/internal/office
 *  pivotOf). */
export function pivotOf(b: Rect): [number, number] {
  const mid = (lo: number, hi: number) => (Math.floor((lo + hi) / 2 / SQ) + 0.5) * SQ;
  return [mid(b.x0, b.x1), mid(b.z0, b.z1)];
}

/** How many quarters one turn of a piece drawn as `kind` takes it, as the daemon reads it: a desk, the founder's too, turns half round
 *  (it has no side to sit at); another catalog kind drawn so says it turns a quarter; the rest do not turn. */
export const turnStep = (kind: string) =>
  kind === 'desk' || kind === 'founderDesk' ? 2 : OFFICE_CATALOG.some((k) => k.piece === kind && 'turns' in k && k.turns) ? 1 : 0;

/** Whether a piece drawn as `kind` turns. */
export const turns = (kind: string) => turnStep(kind) > 0;

/** How many squares from `from` to `to`, floor points, each way. */
export const squaresBetween = (from: [number, number], to: [number, number]): Square => [
  Math.round((to[0] - from[0]) / SQ),
  Math.round((to[1] - from[1]) / SQ),
];

/** The shift that stands a kind with its footprint's left back square on `at`, as the daemon works it out (go/internal/office shiftTo). */
export function shiftTo(layout: Pick<OfficeLayout, 'w' | 'flip'>, { bounds: b }: Pick<Kind, 'bounds'>, [col, row]: Square): Square {
  const sz = Math.ceil(row - b.z0 / SQ - 1e-9);
  return [layout.flip ? Math.floor((layout.w - b.x1) / SQ - col + 1e-9) : Math.ceil(col - b.x0 / SQ - 1e-9), sz];
}

/** Where a kind put with its footprint's left back square on `at` stands. */
export const placedAt = (layout: Pick<OfficeLayout, 'w' | 'flip'>, kind: Pick<Kind, 'bounds'>, at: Square): Rect =>
  footprintOf(layout, { bounds: kind.bounds, shift: shiftTo(layout, kind, at) });

/** A piece's name as the screen shows it: its catalog label, or its kind written out (founderDesk: Founder desk). */
export function labelOf(kind: string): string {
  const k = OFFICE_CATALOG.find((c) => c.piece === kind || c.id === kind);
  if (k) return k.label;
  const words = kind.replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** The catalog's kind `piece` is of. */
export const kindOf = ({ kind, args }: Pick<Piece, 'kind' | 'args'>): Kind | undefined =>
  OFFICE_CATALOG.find((k) => k.piece === kind && ('name' in k.args ? k.args.name : undefined) === (args as { name?: string }).name);

/** A daemon's refusal of a change as one line for the screen: without which of several ops it was, and with the piece it names said by
 *  its name ("p12 would stand on something": "Would stand on something"). */
export function refusalOf(reason: string): string {
  const bare = reason.replace(/^op \d+: /, '').replace(/^p\d+ /, '');
  return bare.charAt(0).toUpperCase() + bare.slice(1);
}
