// An office as it will be once the changes made here are taken: the office as read with each of their ops done on it as the daemon does
// them (go/internal/office ops.go), so a change shows from the press; a refused one is no longer among them and shows no more.
import type { OfficeMade } from '@handline/app-data';
import { OFFICE_CATALOG, OFFICE_SQUARE, type Office } from '@handline/client';
import { pivotOf, shiftTo, turnStep, type Piece, type Square } from '#src/town/arrange.ts';
import type { OfficeLayout } from '#src/town/offer.ts';

type Op = OfficeMade['ops'][number];
/** Who does an op, the key their pins carry, and when. */
type By = { me: string; at: number };

/** `office` with `made` done on it, by `me`. */
export function laidOver(office: Office, made: readonly OfficeMade[], me: string): Office {
  if (!office.layout || !made.length) return office;
  const layout = made.reduce((l, { ops, at }) => ops.reduce((now, op) => withOp(now, op, { me, at }), l), office.layout);
  return { ...office, version: Math.max(office.version, ...made.map((m) => m.version)), arranged: true, layout };
}

/** The id of the piece placed next in `layout`. */
export const nextPiece = (layout: Pick<OfficeLayout, 'next'>) => `p${layout.next + 1}`;

/** `layout` with `op` done; as it was where the op names what is not there. */
export function withOp(layout: OfficeLayout, op: Op, by: By): OfficeLayout {
  if (op.op === 'place') return placed(layout, op);
  // Where its stand goes is the daemon's to say, so it shows once read; what is placed or hung after it is numbered after it.
  if (op.op === 'hang' && !op.piece) return { ...layout, next: layout.next + 1, next_pin: (layout.next_pin ?? 0) + 1 };
  const piece = layout.pieces.find((p) => p.id === op.piece);
  if (!piece) return layout;
  if (op.op === 'remove') return removed(layout, piece);
  const next = layout.next_pin ?? 0;
  const changed = { ...piece, ...changeOf(piece, op, { ...by, flip: layout.flip, pin: `h${next + 1}` }) };
  // The last thing off a stand placed for it takes the stand away too.
  if (op.op === 'unhang' && piece.stand && !piece.lock && !changed.pins?.length) return removed(layout, piece);
  const pieces = layout.pieces.map((p) => (p === piece ? changed : p));
  return op.op === 'hang' ? { ...layout, pieces, next_pin: next + 1 } : { ...layout, pieces };
}

/** What `op` changes of `piece`. */
function changeOf(piece: Piece, op: Op, { me, at, flip, pin }: By & { flip: boolean; pin: string }): Partial<Piece> {
  const pins = piece.pins ?? [];
  switch (op.op) {
    case 'move': {
      const [dx = 0, dz = 0] = op.by ?? [];
      return { shift: [(piece.shift[0] ?? 0) + (flip ? -dx : dx), (piece.shift[1] ?? 0) + dz] };
    }
    case 'turn': {
      const step = turnStep(piece.kind);
      if (!step) return {};
      // Clockwise as shown: three quarters as kept in a mirrored office. Back where it began, it keeps no pivot.
      const turn = ((piece.turn ?? 0) + (flip ? 4 - step : step)) % 4;
      return turn ? { turn, pivot: piece.pivot ?? pivotOf(piece.bounds) } : { turn: undefined, pivot: undefined };
    }
    case 'hang':
      return op.pin ? { pins: [...pins, { ...op.pin, id: pin, by: me, at: new Date(at).toISOString() }] } : {};
    case 'unhang':
      return { pins: pins.filter((p) => p.id !== op.pin_id) };
    case 'lock':
    case 'unlock':
      return { lock: op.op === 'lock' };
    case 'share':
      return { shared: op.on === true };
    default:
      return {};
  }
}

function placed(layout: OfficeLayout, { kind: id, at }: Op): OfficeLayout {
  const kind = OFFICE_CATALOG.find((k) => k.id === id);
  if (!kind || !at) return layout;
  const { piece, args, solid, bounds } = kind;
  const seat = 'seat' in args ? { seat: freeSeat(layout) } : {};
  const shift = shiftTo(layout, kind, [at[0] ?? 0, at[1] ?? 0]);
  const put: Piece = { id: nextPiece(layout), kind: piece, args: { ...args, ...seat }, shift, solid: [...solid], bounds };
  return { ...layout, next: layout.next + 1, pieces: [...layout.pieces, put] };
}

const seatOf = (p: Piece) => Number((p.args as { seat?: number }).seat ?? 0);

/** The first seat no desk has: the one after the last, but for a seat an undo of an earlier desk left free. */
function freeSeat({ pieces }: OfficeLayout): number {
  const taken = new Set(pieces.filter((p) => p.kind === 'desk').map(seatOf));
  let seat = 0;
  while (taken.has(seat)) seat++;
  return seat;
}

/** `layout` without `piece`; a desk's seat goes with it, and those after it move up one. */
function removed(layout: OfficeLayout, piece: Piece): OfficeLayout {
  const left = layout.pieces.filter((p) => p !== piece);
  if (piece.kind !== 'desk') return { ...layout, pieces: left };
  const up = (p: Piece) => (p.kind === 'desk' && seatOf(p) > seatOf(piece) ? { ...p, args: { ...p.args, seat: seatOf(p) - 1 } } : p);
  return { ...layout, pieces: left.map(up) };
}

/** How far off a piece stands from where it is drawn, in metres across and deep as shown; null for one no longer there. */
export type Off = ReadonlyMap<string, [number, number] | null>;

/** The pieces of `layout` standing off from where a drawing has them: `stood`, each one's shift when it was drawn. */
export function offOf(stood: ReadonlyMap<string, number[]>, layout: Pick<OfficeLayout, 'pieces' | 'flip'>): Off {
  const now = new Map(layout.pieces.map((p) => [p.id, p.shift]));
  const off = new Map<string, [number, number] | null>();
  for (const [id, was] of stood) {
    const shift = now.get(id);
    const [dx, dz]: Square = shift ? [shift[0] - was[0], shift[1] - was[1]] : [0, 0];
    if (!shift) off.set(id, null);
    else if (dx || dz) off.set(id, [(layout.flip ? -dx : dx) * OFFICE_SQUARE, dz * OFFICE_SQUARE]);
  }
  return off;
}
