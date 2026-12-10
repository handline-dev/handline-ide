// The fake daemon's offices (go/internal/office): the layout the app offers while nobody arranged one, the changes that arrange it
// (move and remove; no rule is checked), their history and a reset. Each change tells the office topic.
import type { Actor, Office, OfficeChange, OfficeLayout, OfficeOp, Workspace } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';

interface Kept {
  version: number;
  offered: OfficeLayout | null;
  arranged: OfficeLayout | null;
  changes: OfficeChange[];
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
    const k = this.kept.get(ws) ?? { version: 0, offered: null, arranged: null, changes: [] };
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
        throw refused({ gate: 'state', reason: 'the fake daemon does not undo an office change' });
    }
  }

  /** Puts `layout` in as `ws`'s arranged office, as a change by the founder would: a test or demo of an arranged office. */
  arrange(ws: string, layout: OfficeLayout): void {
    const k = this.kept.get(ws) ?? { version: 0, offered: null, arranged: null, changes: [] };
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
    const pieces = ops.reduce((all, op) => applied(all, op, from.flip), from.pieces);
    if (p.dry_run === true) return { version: k.version, change: null, placed: [], said: '' };
    k.arranged = { ...from, pieces };
    const said = typeof p.said === 'string' ? p.said : '';
    const id = this.nextChange++;
    const row = { id, version: k.version + 1, by: actor.name, at: this.host.iso(), ops, said, undoes: null, undone_by: null };
    k.changes.unshift(row);
    return this.moved({ ws, k, what: { change: id, by: actor.name, said } }, { version: k.version + 1, change: id, placed: [], said });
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

/** `pieces` with `op` done: a move by squares as shown (the other way along x when mirrored), or a removal. */
function applied(pieces: OfficeLayout['pieces'], op: OfficeOp, flip: boolean): OfficeLayout['pieces'] {
  const o = op;
  if (!pieces.some((x) => x.id === o.piece)) throw badRequest(`no piece ${String(o.piece)}`, 'ops');
  if (o.op === 'remove') return pieces.filter((x) => x.id !== o.piece);
  if (o.op !== 'move' || !o.by) throw badRequest('the fake daemon moves and removes only', 'ops');
  const [dc, dr] = [flip ? -o.by[0] : o.by[0], o.by[1]];
  return pieces.map((x) => (x.id === o.piece ? { ...x, shift: [(x.shift[0] ?? 0) + dc, (x.shift[1] ?? 0) + dr] } : x));
}
