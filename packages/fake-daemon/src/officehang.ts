// A hang that names no piece, as the live offices do it (go/internal/office/stand.go): the stand placed for the thing in the same change;
// and the card an agent the rules do not let hang gets for the owner in place of a refusal.
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/contract';
import type {
  Actor,
  Attachment,
  HangPlace,
  OfficeLayout,
  OfficeOp,
  OfficePiece,
  OfficeRect,
  Proposal,
  Workspace,
} from '@handline/contract';
import { Failure, refused } from '#src/errors.ts';
import { squares } from '#src/officedesks.ts';
import { identOf } from '#src/names.ts';
import type { FakeProposals } from '#src/proposals.ts';

export const HANG_PLACE_CHANGED = 'The place to hang this changed. Review the new place before allowing it.';

type Pin = NonNullable<OfficeOp['pin']>;

/** The catalog kind a thing hangs on when its hang names no piece, by the thing's kind, and how a refusal says it. */
export const STANDS: Record<Pin['kind'], { kind: NonNullable<HangPlace['stand']>; named: string }> = {
  link: { kind: 'screen', named: 'a screen' },
  page: { kind: 'screen', named: 'a screen' },
  picture: { kind: 'easel', named: 'an easel' },
  file: { kind: 'board', named: 'a board' },
};

/** The squares of `l`, nearest `at` first, or nearest the door without it. */
export function nearestFirst(l: OfficeLayout, at?: number[]): [number, number][] {
  const door = [l.flip ? l.w - l.entry[0] : l.entry[0], l.entry[1]].map((m) => Math.floor(m / OFFICE_SQUARE));
  const [col, row] = at ?? door;
  const far = ([c, r]: [number, number]) => (c - col) ** 2 + (r - row) ** 2;
  return squares(l).sort((a, b) => far(a) - far(b));
}

type BoundsOf = (p: OfficePiece) => OfficeRect;

/** Decorates an open card with the destination worked out by the office's hang operation. */
export function previewOfHang(
  p: Proposal,
  tryHang: () => { from: OfficeLayout; at?: number[]; generation: string },
  boundsOf: BoundsOf,
): Proposal {
  if (p.state !== 'open' || !p.hang) return p;
  const hang = p.hang;
  try {
    const { from, at, generation } = tryHang();
    if (hang.piece) {
      const piece = from.pieces.find((p) => p.id === hang.piece)!;
      const where = piece.kind === 'teamBoard' ? 'Team board' : OFFICE_CATALOG.find((k) => k.piece === piece.kind)!.label;
      return { ...p, hang: { ...hang, place: { piece: hang.piece, generation }, where } };
    }
    const { kind } = STANDS[hang.kind];
    return { ...p, hang: { ...hang, place: { stand: kind, at }, where: `New ${kind} by ${landmark(from, at!, boundsOf)}` } };
  } catch (e) {
    if (!(e instanceof Failure)) throw e;
    return { ...p, hang: { ...hang, place_error: e.message } };
  }
}

/** The desk or door nearest to a new stand, in the words shown on the card. */
function landmark(l: OfficeLayout, [col, row]: number[], boundsOf: BoundsOf): string {
  const distance = (x: number, z: number) => Math.hypot(col + 0.5 - (l.flip ? l.w - x : x) / OFFICE_SQUARE, row + 0.5 - z / OFFICE_SQUARE);
  let nearest = distance(l.entry[0], l.entry[1]);
  let label = 'the door';
  for (const p of l.pieces) {
    if (p.kind !== 'desk' && p.kind !== 'founderDesk') continue;
    const b = boundsOf(p);
    const there = distance((b.x0 + b.x1) / 2, (b.z0 + b.z1) / 2);
    if (there >= nearest) continue;
    nearest = there;
    label = p.kind === 'founderDesk' ? 'your desk' : 'a desk';
  }
  return label;
}

export interface AskHost {
  spaces: { list(): Workspace[] };
  uploads: { info(id: string): Attachment | null };
  script: { proposals: Pick<FakeProposals, 'raise' | 'proposals'> };
}

/** What the card says in words, as the daemon does: a file by its name, a link or page whole, and the title when it says more. */
function linesOf({ kind, ref, title }: Pin, file: Attachment | null, piece?: string): string {
  const what = file?.name ?? ref;
  return [`${kind}: ${what}`, title && title !== what && `title: ${title}`, piece && `on: ${piece}`].filter(Boolean).join('\n');
}

/** Raises the hang proposal for `op`, which `agent` may not do in workspace `ws` by its rules. */
export function askToHang(host: AskHost, { ws, agent, op, said }: { ws: string; agent: string; op: OfficeOp; said: string }): Proposal {
  const pin = op.pin!;
  const book = host.script.proposals;
  const mine = book.proposals.filter((p) => p.kind === 'hang' && p.state === 'open' && p.requested_by === agent);
  const same = mine.find((p) => p.hang?.ref === pin.ref);
  if (same) throw refused({ gate: 'state', reason: `proposal ${same.id} asks the owner for this already: wait for the answer` });
  const file = pin.kind === 'file' || pin.kind === 'picture' ? host.uploads.info(pin.ref) : null;
  return book.raise({
    id: Math.max(0, ...book.proposals.map((p) => p.id)) + 1,
    kind: 'hang',
    agent,
    requested_by: agent,
    title: `Hang in ${host.spaces.list().find((w) => w.key === ws)?.name ?? ws}`,
    diff: linesOf(pin, file, op.piece),
    ...(said && { reason: said }),
    hang: {
      workspace: ws,
      ...pin,
      ...(op.piece && { piece: op.piece }),
      ...(op.at && { at: op.at }),
      ...(file && { file }),
    },
  });
}

/** Refuses a change by an agent of another workspace, or one that is more than a hang alone, which the owner may be asked for. */
export function mayAsk(ws: string, { kind, name }: Actor, ops: OfficeOp[]): void {
  if (kind !== 'agent') throw refused({ gate: 'role', reason: 'only the founder arranges this office' });
  if (identOf(name).workspace !== ws) throw refused({ gate: 'not_self', reason: "an agent changes its own workspace's office only" });
  if (ops.length !== 1 || ops[0].op !== 'hang') throw refused({ gate: 'role', reason: 'only the founder arranges this office' });
}
