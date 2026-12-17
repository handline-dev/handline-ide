// The fake daemon's offices (go/internal/office): the layout the app offers while nobody arranged one, the changes that arrange it
// (move, place and remove, a piece moved or placed kept on the floor and off the others), their history, the undo of the last, a
// reset that sets the arrangement aside and the restore that brings it back. Each change tells the office topic.
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/contract';
import type { Actor, Office, OfficeChange, OfficeLayout, OfficeOp, OfficePiece, OfficeRect, Workspace } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

interface Kept {
  version: number;
  offered: OfficeLayout | null;
  arranged: OfficeLayout | null;
  /** The arrangement the last reset set aside. */
  aside: OfficeLayout | null;
  changes: OfficeChange[];
  /** Each change's office before and after it, for its undo. */
  made: Map<number, { before: OfficeLayout; after: OfficeLayout }>;
}
interface Host {
  iso(): string;
  spaces: { list(): Workspace[] };
  emit(topic: 'office', type: string, f?: { data?: Record<string, unknown> }): void;
}
type Ok = (said: string, extra?: object) => object;

const METHODS = ['office.get', 'office.offer', 'office.change', 'office.undo', 'office.reset', 'office.restore', 'office.changes'];
const SETTINGS: Office['settings'] = { arrange: 'me', hang: false };

export class FakeOffices {
  private kept = new Map<string, Kept>();
  private host: Host;
  private nextChange = 1;

  constructor(host: Host) {
    this.host = host;
  }

  owns = (method: string): boolean => METHODS.includes(method);

  call({ method, p, ok, actor, owner }: { method: string; p: Record<string, unknown>; ok: Ok; actor: Actor; owner: boolean }): unknown {
    const ws = this.workspace(p.workspace);
    const k = this.kept.get(ws) ?? { version: 0, offered: null, arranged: null, aside: null, changes: [], made: new Map() };
    this.kept.set(ws, k);
    switch (method) {
      case 'office.get':
        return this.office(ws, k, owner);
      case 'office.changes':
        return { changes: k.changes.slice(0, typeof p.limit === 'number' ? p.limit : undefined) };
      case 'office.offer':
        if (!owner) throw refused({ gate: 'role', reason: 'only the founder offers an office' });
        if (k.arranged) return ok('The office is arranged; it stays as it is.');
        if (JSON.stringify(k.offered) === JSON.stringify(p.layout)) return ok('The office is kept as drawn.');
        k.offered = p.layout as OfficeLayout;
        return this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, ok('The office is kept as drawn.'));
      case 'office.reset':
        if (!owner) throw refused({ gate: 'role', reason: 'only the founder resets an office' });
        if (k.arranged) k.aside = k.arranged;
        k.arranged = null;
        return this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, ok('The office is drawn as generated again.'));
      case 'office.restore':
        if (!owner) throw refused({ gate: 'role', reason: 'only the founder brings an arrangement back' });
        if (!k.aside) throw refused({ gate: 'state', reason: 'no arrangement of this office is set aside' });
        if (k.arranged) throw refused({ gate: 'state', reason: 'the office is arranged now: it was arranged again since the reset' });
        k.arranged = k.aside;
        k.aside = null;
        return this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, ok('The office is arranged as it was.'));
      case 'office.change':
        return this.change({ ws, k, p, actor, owner });
      default:
        return this.undo({ ws, k, p, by: owner ? OWNER : actor.name });
    }
  }

  /** Puts `layout` in as `ws`'s arranged office, as a change by the founder would: a test or demo of an arranged office. */
  arrange(ws: string, layout: OfficeLayout): void {
    const k = this.kept.get(ws) ?? { version: 0, offered: null, arranged: null, aside: null, changes: [], made: new Map() };
    k.arranged = layout;
    k.version++;
    this.kept.set(ws, k);
    this.host.emit('office', 'office.changed', {
      data: { workspace: ws, version: k.version, change: null, by: 'founder', said: '', aside: k.aside !== null },
    });
  }

  private office(ws: string, k: Kept, owner: boolean): Office {
    return {
      workspace: ws,
      version: k.version,
      arranged: k.arranged !== null,
      layout: k.arranged ?? k.offered,
      aside: k.aside !== null,
      settings: SETTINGS,
      may: { arrange: owner, hang: owner },
    };
  }

  private change({ ws, k, p, actor, owner }: { ws: string; k: Kept; p: Record<string, unknown>; actor: Actor; owner: boolean }) {
    if (!owner) throw refused({ gate: 'role', reason: 'only the founder arranges this office' });
    if (p.base !== k.version) throw refused({ gate: 'state', reason: 'the office changed since it was read: read it again' });
    const from = k.arranged ?? k.offered;
    if (!from) throw refused({ gate: 'state', reason: 'nothing was offered to start from' });
    const ops = (p.ops ?? []) as OfficeOp[];
    const by = { key: owner ? OWNER : actor.name, at: this.host.iso() };
    const after = ops.reduce((l, op) => applied(l, op, by), { ...from, placed: [] as string[], moved: [] as string[] });
    for (const id of after.moved) {
      const why = misplaced(after, id);
      if (why) throw refused({ gate: 'state', reason: why });
    }
    const placed = after.placed;
    if (p.dry_run === true) return { version: k.version, change: null, placed, said: '' };
    const { placed: _p, moved: _m, ...next } = after;
    k.arranged = next;
    const said = typeof p.said === 'string' ? p.said : '';
    const id = this.nextChange++;
    k.made.set(id, { before: from, after: next });
    const pieces = touchedBy(from, next);
    const row = { id, version: k.version + 1, by: by.key, at: this.host.iso(), ops, said, pieces, undoes: null, undone_by: null };
    k.changes.unshift(row);
    return this.moved({ ws, k, what: { change: id, by: by.key, said } }, { version: k.version + 1, change: id, placed, said });
  }

  private undo({ ws, k, p, by }: { ws: string; k: Kept; p: Record<string, unknown>; by: string }) {
    const made = k.made.get(Number(p.change));
    if (!made || k.arranged !== made.after)
      throw refused({ gate: 'state', reason: 'the office changed since: undo the later change first' });
    k.arranged = made.before;
    k.made.delete(Number(p.change));
    const id = this.nextChange++;
    const row = {
      id,
      version: k.version + 1,
      by,
      at: this.host.iso(),
      ops: [],
      said: '',
      pieces: touchedBy(made.after, made.before),
      undoes: Number(p.change),
      undone_by: null,
    };
    const undone = k.changes.find((c) => c.id === Number(p.change));
    if (undone) undone.undone_by = id;
    k.changes.unshift(row);
    return this.moved({ ws, k, what: { change: id, by, said: '' } }, { version: k.version + 1, change: id });
  }

  private moved<T>({ ws, k, what }: { ws: string; k: Kept; what: { change: number | null; by: string; said: string } }, answer: T): T {
    k.version++;
    this.host.emit('office', 'office.changed', { data: { workspace: ws, version: k.version, aside: k.aside !== null, ...what } });
    return answer;
  }

  private workspace(ref: unknown): string {
    const ws = this.host.spaces.list().find((w) => w.key === ref || w.name === ref);
    if (!ws) throw new Failure('not_found', `no workspace ${String(ref)}`, { what: 'workspace' });
    return ws.key;
  }
}

type Working = OfficeLayout & { placed: string[]; moved: string[] };

/** The pieces that differ between an office before and after a change, each with its kind. */
const touchedBy = (before: OfficeLayout, after: OfficeLayout) => {
  const now = new Map(after.pieces.map((p) => [p.id, p]));
  const were = new Map(before.pieces.map((p) => [p.id, p]));
  return [...new Map([...were, ...now]).values()].filter((p) => were.get(p.id) !== now.get(p.id)).map(({ id, kind }) => ({ id, kind }));
};

const shifted = (r: OfficeRect, [sx, sz]: number[]): OfficeRect => ({
  x0: r.x0 + sx * OFFICE_SQUARE,
  z0: r.z0 + sz * OFFICE_SQUARE,
  x1: r.x1 + sx * OFFICE_SQUARE,
  z1: r.z1 + sz * OFFICE_SQUARE,
});

/** `l` with `op` done by `by`: a move by squares as shown (the other way along x when mirrored), a kind placed with its footprint's left
 *  back square on `at`, a removal, a thing hung or taken down, a lock or a share. */
function applied(l: Working, op: OfficeOp, by: { key: string; at: string }): Working {
  if (op.op === 'place') {
    const kind = OFFICE_CATALOG.find((c) => c.id === op.kind);
    if (!kind || !op.at) throw badRequest(`no kind ${String(op.kind)}`, 'ops');
    const [col, row] = op.at;
    const b = kind.bounds;
    const sz = Math.ceil(row - b.z0 / OFFICE_SQUARE - 1e-9);
    const sx = l.flip ? Math.floor((l.w - b.x1) / OFFICE_SQUARE - col + 1e-9) : Math.ceil(col - b.x0 / OFFICE_SQUARE - 1e-9);
    const id = `p${l.next + 1}`;
    const args = 'seat' in kind ? { ...kind.args, seat: freeSeat(l.pieces) } : { ...kind.args };
    const piece = { id, kind: kind.piece, args, shift: [sx, sz], solid: [...kind.solid], bounds: b };
    return { ...l, next: l.next + 1, pieces: [...l.pieces, piece], placed: [...l.placed, id], moved: [...l.moved, id] };
  }
  if (!l.pieces.some((x) => x.id === op.piece)) throw refused({ gate: 'state', reason: `there is no piece ${String(op.piece)}` });
  if (op.op === 'remove') return { ...l, pieces: removed(l.pieces, op.piece!) };
  if (op.op !== 'move') return { ...l, ...pinned(l, op, by) };
  if (!op.by) throw badRequest('move needs by', 'ops');
  const [dc, dr] = [l.flip ? -op.by[0] : op.by[0], op.by[1]];
  const pieces = l.pieces.map((x) => (x.id === op.piece ? { ...x, shift: [(x.shift[0] ?? 0) + dc, (x.shift[1] ?? 0) + dr] } : x));
  return { ...l, pieces, moved: [...l.moved, op.piece!] };
}

const seatOf = (p: OfficePiece): number => (typeof p.args.seat === 'number' ? p.args.seat : 0);

/** The first seat no desk has: the one after the last, but for a seat an undo of an earlier desk left free. */
function freeSeat(pieces: OfficePiece[]): number {
  let seat = 0;
  while (pieces.some((p) => p.kind === 'desk' && seatOf(p) === seat)) seat++;
  return seat;
}

/** `pieces` without `id`; when it is a desk, the desks after its seat move up one, so the team still fills them from the first. */
function removed(pieces: OfficePiece[], id: string): OfficePiece[] {
  const gone = pieces.find((x) => x.id === id)!;
  const rest = pieces.filter((x) => x.id !== id);
  if (gone.kind !== 'desk') return rest;
  return rest.map((x) => (x.kind === 'desk' && seatOf(x) > seatOf(gone) ? { ...x, args: { ...x.args, seat: seatOf(x) - 1 } } : x));
}

/** The office's pieces and next pin with `op` done on its piece: hang, unhang, lock, unlock or share. */
function pinned(l: Working, op: OfficeOp, by: { key: string; at: string }): Pick<OfficeLayout, 'pieces' | 'next_pin'> {
  const p = l.pieces.find((x) => x.id === op.piece)!;
  const pins = p.pins ?? [];
  const holds = OFFICE_CATALOG.find((c) => c.piece === (p.kind === 'teamBoard' ? 'board' : p.kind) && 'holds' in c);
  let next = l.next_pin ?? 0;
  let now: OfficePiece;
  if (op.op === 'hang') {
    if (!holds || !op.pin) throw refused({ gate: 'state', reason: `nothing hangs on ${p.id}` });
    if (pins.length >= (p.kind === 'board' || p.kind === 'teamBoard' ? 12 : 1))
      throw refused({ gate: 'state', reason: `${p.id} is full: take something down first` });
    next++;
    now = { ...p, pins: [...pins, { id: `h${next}`, ...op.pin, by: by.key, at: by.at }] };
  } else if (op.op === 'unhang') {
    if (!pins.some((x) => x.id === op.pin_id)) throw refused({ gate: 'state', reason: `${p.id} holds no ${String(op.pin_id)}` });
    now = { ...p, pins: pins.filter((x) => x.id !== op.pin_id) };
  } else if (op.op === 'lock' || op.op === 'unlock') now = { ...p, lock: op.op === 'lock' };
  else if (op.op === 'share') now = { ...p, shared: op.on === true };
  else throw badRequest(`no op ${op.op}`, 'ops');
  return { pieces: l.pieces.map((x) => (x.id === p.id ? now : x)), next_pin: next };
}

/** Why piece `id` cannot stand where it is in `l`: off the floor or on another's footprint; null when it can. */
function misplaced(l: Working, id: string): string | null {
  const p = l.pieces.find((x) => x.id === id);
  if (!p) return null;
  const mine = p.solid.map((r) => shifted(r, p.shift));
  const f = l.floor;
  const off = (r: OfficeRect) => r.x0 < f.x0 - 0.06 || r.z0 < f.z0 - 0.06 || r.x1 > f.x1 + 0.06 || r.z1 > f.z1 + 0.06;
  const b = shifted(p.bounds, p.shift);
  const outside = b.x0 < -0.06 || b.z0 < -0.06 || b.x1 > l.w + 0.06 || b.z1 > l.d;
  if (outside || mine.some(off)) return `${id} would stand off the floor`;
  const others = [...l.fixed_solid, ...l.pieces.filter((x) => x.id !== id).flatMap((x) => x.solid.map((r) => shifted(r, x.shift)))];
  const overlaps = (a: OfficeRect, b: OfficeRect) => a.x0 < b.x1 - 0.1 && b.x0 < a.x1 - 0.1 && a.z0 < b.z1 - 0.1 && b.z0 < a.z1 - 0.1;
  return mine.some((r) => others.some((o) => overlaps(r, o))) ? `${id} would stand on something` : null;
}
