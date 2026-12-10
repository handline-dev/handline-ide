// The fake daemon's offices (go/internal/office): the layout the app offers while nobody arranged one, the changes that arrange it
// (move, place and remove, a piece moved or placed kept on the floor and off the others), their history, the undo of the last and a
// reset. Each change tells the office topic.
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/contract';
import type { Actor, Office, OfficeChange, OfficeLayout, OfficeOp, OfficeRect, Workspace } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';

interface Kept {
  version: number;
  offered: OfficeLayout | null;
  arranged: OfficeLayout | null;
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

const METHODS = ['office.get', 'office.offer', 'office.change', 'office.undo', 'office.reset', 'office.changes'];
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
    const k = this.kept.get(ws) ?? { version: 0, offered: null, arranged: null, changes: [], made: new Map() };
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
        k.arranged = null;
        return this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, ok('The office is drawn as generated again.'));
      case 'office.change':
        return this.change({ ws, k, p, actor, owner });
      default:
        return this.undo({ ws, k, p, actor });
    }
  }

  /** Puts `layout` in as `ws`'s arranged office, as a change by the founder would: a test or demo of an arranged office. */
  arrange(ws: string, layout: OfficeLayout): void {
    const k = this.kept.get(ws) ?? { version: 0, offered: null, arranged: null, changes: [], made: new Map() };
    k.arranged = layout;
    k.version++;
    this.kept.set(ws, k);
    this.host.emit('office', 'office.changed', { data: { workspace: ws, version: k.version, change: null, by: 'founder', said: '' } });
  }

  private office(ws: string, k: Kept, owner: boolean): Office {
    return {
      workspace: ws,
      version: k.version,
      arranged: k.arranged !== null,
      layout: k.arranged ?? k.offered,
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
    const after = ops.reduce(applied, { ...from, placed: [] as string[], moved: [] as string[] });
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
    const row = { id, version: k.version + 1, by: actor.name, at: this.host.iso(), ops, said, undoes: null, undone_by: null };
    k.changes.unshift(row);
    return this.moved({ ws, k, what: { change: id, by: actor.name, said } }, { version: k.version + 1, change: id, placed, said });
  }

  private undo({ ws, k, p, actor }: { ws: string; k: Kept; p: Record<string, unknown>; actor: Actor }) {
    const made = k.made.get(Number(p.change));
    if (!made || k.arranged !== made.after)
      throw refused({ gate: 'state', reason: 'the office changed since: undo the later change first' });
    k.arranged = made.before;
    k.made.delete(Number(p.change));
    const id = this.nextChange++;
    const row = {
      id,
      version: k.version + 1,
      by: actor.name,
      at: this.host.iso(),
      ops: [],
      said: '',
      undoes: Number(p.change),
      undone_by: null,
    };
    k.changes.unshift(row);
    return this.moved({ ws, k, what: { change: id, by: actor.name, said: '' } }, { version: k.version + 1, change: id });
  }

  private moved<T>({ ws, k, what }: { ws: string; k: Kept; what: { change: number | null; by: string; said: string } }, answer: T): T {
    k.version++;
    this.host.emit('office', 'office.changed', { data: { workspace: ws, version: k.version, ...what } });
    return answer;
  }

  private workspace(ref: unknown): string {
    const ws = this.host.spaces.list().find((w) => w.key === ref || w.name === ref);
    if (!ws) throw new Failure('not_found', `no workspace ${String(ref)}`, { what: 'workspace' });
    return ws.key;
  }
}

type Working = OfficeLayout & { placed: string[]; moved: string[] };

const shifted = (r: OfficeRect, [sx, sz]: number[]): OfficeRect => ({
  x0: r.x0 + sx * OFFICE_SQUARE,
  z0: r.z0 + sz * OFFICE_SQUARE,
  x1: r.x1 + sx * OFFICE_SQUARE,
  z1: r.z1 + sz * OFFICE_SQUARE,
});

/** `l` with `op` done: a move by squares as shown (the other way along x when mirrored), a kind placed with its footprint's left back
 *  square on `at`, or a removal. */
function applied(l: Working, op: OfficeOp): Working {
  if (op.op === 'place') {
    const kind = OFFICE_CATALOG.find((c) => c.id === op.kind);
    if (!kind || !op.at) throw badRequest(`no kind ${String(op.kind)}`, 'ops');
    const [col, row] = op.at;
    const b = kind.bounds;
    const sz = Math.ceil(row - b.z0 / OFFICE_SQUARE - 1e-9);
    const sx = l.flip ? Math.floor((l.w - b.x1) / OFFICE_SQUARE - col + 1e-9) : Math.ceil(col - b.x0 / OFFICE_SQUARE - 1e-9);
    const id = `p${l.next + 1}`;
    const piece = { id, kind: kind.piece, args: { ...kind.args }, shift: [sx, sz], solid: [...kind.solid], bounds: b };
    return { ...l, next: l.next + 1, pieces: [...l.pieces, piece], placed: [...l.placed, id], moved: [...l.moved, id] };
  }
  if (!l.pieces.some((x) => x.id === op.piece)) throw refused({ gate: 'state', reason: `there is no piece ${String(op.piece)}` });
  if (op.op === 'remove') return { ...l, pieces: l.pieces.filter((x) => x.id !== op.piece) };
  if (op.op !== 'move' || !op.by) throw badRequest('the fake daemon moves, places and removes only', 'ops');
  const [dc, dr] = [l.flip ? -op.by[0] : op.by[0], op.by[1]];
  const pieces = l.pieces.map((x) => (x.id === op.piece ? { ...x, shift: [(x.shift[0] ?? 0) + dc, (x.shift[1] ?? 0) + dr] } : x));
  return { ...l, pieces, moved: [...l.moved, op.piece!] };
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
