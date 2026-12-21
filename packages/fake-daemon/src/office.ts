// The fake daemon's offices (go/internal/office): the layout the app offers while nobody arranged one, the changes that arrange it and
// the undo of the last, a reset that sets the arrangement aside and the restore that brings it back. An agent who joins an arranged office
// gets a desk there. Each change tells the office topic.
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/contract';
import type { Actor, Office, OfficeChange, OfficeLayout, OfficeOp, OfficePiece, OfficeRect, HangPlace, Proposal } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';
import { identOf, OWNER } from '#src/names.ts';
import { desksOf, freeSeat, reseated, sharedSeat, squares, tooFew, without } from '#src/officedesks.ts';
import { askToHang, HANG_PLACE_CHANGED, mayAsk, nearestFirst, previewOfHang, STANDS } from '#src/officehang.ts';
import type { AskHost } from '#src/officehang.ts';
import type { Session } from '#src/session.ts';

interface Kept {
  version: number;
  generation: number;
  offered: OfficeLayout | null;
  arranged: OfficeLayout | null;
  /** A desk put in for who joined was taken back: no other is put in until someone else joins. */
  declined: boolean;
  /** The arrangement the last reset set aside, with its `declined`. */
  aside: { arranged: OfficeLayout; declined: boolean; generation: number } | null;
  changes: OfficeChange[];
  /** Each change's office before and after it, for its undo; `joined`: a desk put in for who joined. */
  made: Map<number, { before: OfficeLayout; after: OfficeLayout; joined: boolean }>;
}
const unkept = (): Kept => ({
  version: 0,
  generation: 0,
  offered: null,
  arranged: null,
  declined: false,
  aside: null,
  changes: [],
  made: new Map(),
});
interface Host extends AskHost {
  iso(): string;
  sessions: Map<string, Pick<Session, 'fx' | 'renamed'>>;
  emit(topic: 'office', type: string, f?: { data?: Record<string, unknown> }): void;
}
type Ok = (said: string, extra?: object) => object;
type Change = { ws: string; k: Kept; from: OfficeLayout; next: OfficeLayout; row: Pick<OfficeChange, 'by' | 'ops' | 'said'> };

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
    const k = this.kept.get(ws) ?? unkept();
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
        k.generation = k.version + 1;
        return this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, ok('The office is kept as drawn.'));
      case 'office.reset':
        if (!owner) throw refused({ gate: 'role', reason: 'only the founder resets an office' });
        if (k.arranged) k.aside = { arranged: k.arranged, declined: k.declined, generation: k.generation };
        k.arranged = null;
        k.generation = k.version + 1;
        k.declined = false;
        return this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, ok('The office is drawn as generated again.'));
      case 'office.restore':
        if (!owner) throw refused({ gate: 'role', reason: 'only the founder brings an arrangement back' });
        if (!k.aside) throw refused({ gate: 'state', reason: 'no arrangement of this office is set aside' });
        if (k.arranged) throw refused({ gate: 'state', reason: 'the office is arranged now: it was arranged again since the reset' });
        ({ arranged: k.arranged, declined: k.declined, generation: k.generation } = k.aside);
        k.aside = null;
        this.moved({ ws, k, what: { change: null, by: actor.name, said: '' } }, null);
        this.fillDesks(ws, k);
        return ok('The office is arranged as it was.');
      case 'office.change':
        return this.change({ ws, k, p, actor, owner });
      default:
        return this.undo({ ws, k, p, by: owner ? OWNER : actor.name });
    }
  }

  /** Puts `layout` in as `ws`'s arranged office, as a change by the founder would: a test or demo of an arranged office. */
  arrange(ws: string, layout: OfficeLayout): void {
    const k = this.kept.get(ws) ?? unkept();
    k.arranged = layout;
    k.generation = k.version + 1;
    k.version++;
    this.kept.set(ws, k);
    this.host.emit('office', 'office.changed', {
      data: { workspace: ws, version: k.version, change: null, by: 'founder', said: '', aside: k.aside !== null },
    });
  }

  /** An agent joined `ws`: its office, once arranged, gets the desks it is short. */
  joined(ws: string): void {
    const k = this.kept.get(ws);
    if (!k) return;
    k.declined = false;
    if (k.aside) k.aside.declined = false;
    this.fillDesks(ws, k);
  }

  /** Puts in `ws`'s office, once arranged, a desk for each agent that has none, oldest first, each a change by the person who added the
   * agent, as far as there is room. */
  private fillDesks(ws: string, k: Kept): void {
    if (!k.arranged || k.declined) return;
    for (const agent of this.team(ws).slice(desksOf(k.arranged))) {
      const { name, owner } = identOf(agent);
      const from: OfficeLayout = k.arranged;
      const put = oneMoreDesk(from, { key: owner, at: this.host.iso() });
      if (!put) return;
      this.keep({
        ws,
        k,
        from,
        next: put.next,
        row: { by: owner, ops: [put.op], said: `A desk for ${this.host.sessions.get(agent)?.renamed ?? name}` },
        joined: true,
      });
    }
  }

  /** The agents of `ws` that have a desk of their own, in the order they joined: a temp sits by the agent it helps. */
  private team(ws: string): string[] {
    const { sessions } = this.host;
    return [...sessions].flatMap(([a, s]) => (!s.fx.view?.hired_from && identOf(a).workspace === ws ? [a] : []));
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
    const ops = (p.ops ?? []) as OfficeOp[];
    if (!owner) mayAsk(ws, actor, ops);
    if (p.base !== k.version) throw refused({ gate: 'state', reason: 'the office changed since it was read: read it again' });
    const by = owner ? OWNER : actor.name;
    const { from, after } = this.tried({ ws, k, ops, by });
    const said = typeof p.said === 'string' ? p.said : '';
    if (!owner) {
      const asked = { version: k.version, change: null, placed: [], said: 'it fits; the owner is asked before it hangs' };
      if (p.dry_run === true) return asked;
      const { id } = askToHang(this.host, { ws, agent: by, op: ops[0], said });
      return { ...asked, proposal: id, said: `the owner is asked: proposal ${id}. It hangs when they allow it, and you are told.` };
    }
    const placed = after.placed;
    if (p.dry_run === true) return { version: k.version, change: null, placed, said: '' };
    return { ...this.keep({ ws, k, from, next: kept(after), row: { by, ops, said } }), placed, said };
  }

  /** What `ops` by `by` make of the office as it is, refused when they break a rule. */
  private tried({ ws, k, ops, by, exactAt }: { ws: string; k: Kept; ops: OfficeOp[]; by: string; exactAt?: number[] }): {
    from: OfficeLayout;
    after: Working;
  } {
    const from = k.arranged ?? k.offered;
    if (!from) throw refused({ gate: 'state', reason: 'nothing was offered to start from' });
    const after = changed({ from, ops, by: { key: by, at: this.host.iso(), exactAt } });
    const few = tooFew(from, after, this.team(ws).length);
    if (few) throw refused({ gate: 'state', reason: few });
    for (const id of after.moved) {
      const why = misplaced(after, id);
      if (why) throw refused({ gate: 'state', reason: why });
    }
    return { from, after };
  }

  /** What the same hang would do on the office's current layout. */
  hangPreview(p: Proposal): Proposal {
    return previewOfHang(
      p,
      () => {
        const { k, from, after } = this.tryHang(p);
        return { from, at: after.standAt, generation: String(k.generation) };
      },
      (p) => standing(p, p.bounds),
    );
  }

  /** Makes a hang at the place the owner saw, or at the current free place without an answer. */
  hangAllowed(p: Proposal, place?: HangPlace): string | null {
    try {
      const { ws, k, from, after, ops } = this.tryHang(p, place);
      this.keep({ ws, k, from, next: kept(after), row: { by: p.agent, ops, said: p.reason ?? '' } });
      return null;
    } catch (e) {
      if (e instanceof Failure) return place ? HANG_PLACE_CHANGED : e.message;
      throw e;
    }
  }

  private tryHang(p: Proposal, place?: HangPlace) {
    if (!p.hang) throw refused({ gate: 'state', reason: 'the proposal names nothing to hang' });
    const { workspace: ws, piece, at, kind, ref, title } = p.hang;
    const k = this.kept.get(ws) ?? unkept();
    const matches = piece
      ? place?.piece === piece && place.generation === String(k.generation)
      : !place?.piece && place?.stand === STANDS[kind].kind && place.at?.length === 2 && place.at.every(Number.isInteger);
    if (place && !matches) {
      throw refused({ gate: 'proposal_changed', reason: HANG_PLACE_CHANGED });
    }
    const ops: OfficeOp[] = [{ op: 'hang', ...(piece && { piece }), ...(at && { at }), pin: { kind, ref, ...(title && { title }) } }];
    return { ws, k, ops, ...this.tried({ ws, k, ops, by: p.agent, exactAt: place?.at }) };
  }

  /** Keeps `next` as the arranged office, a change of `from`. */
  private keep({ ws, k, from, next, row, joined = false }: Change & { joined?: boolean }) {
    k.arranged = next;
    const id = this.nextChange++;
    k.made.set(id, { before: from, after: next, joined });
    const pieces = touchedBy(from, next);
    k.changes.unshift({ id, version: k.version + 1, at: this.host.iso(), ...row, pieces, undoes: null, undone_by: null });
    return this.moved({ ws, k, what: { change: id, by: row.by, said: row.said } }, { version: k.version + 1, change: id });
  }

  private undo({ ws, k, p, by }: { ws: string; k: Kept; p: Record<string, unknown>; by: string }) {
    const made = k.made.get(Number(p.change));
    if (!made || !k.arranged) throw refused({ gate: 'state', reason: 'nothing of that change stands' });
    const next = takenBack(k.arranged, made);
    const few = made.joined ? null : tooFew(k.arranged, next, this.team(ws).length);
    if (few) throw refused({ gate: 'state', reason: few });
    if (made.joined) k.declined = true;
    const was = k.arranged;
    k.arranged = next;
    k.made.delete(Number(p.change));
    const id = this.nextChange++;
    // An undo is a change of its own, so it can be undone in turn (Redo).
    k.made.set(id, { before: was, after: next, joined: false });
    const row = {
      id,
      version: k.version + 1,
      by,
      at: this.host.iso(),
      ops: [],
      said: '',
      pieces: touchedBy(was, next),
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

type Working = OfficeLayout & { placed: string[]; moved: string[]; standAt?: number[] };
type By = { key: string; at: string; exactAt?: number[] };

const changed = ({ from, ops, by }: { from: OfficeLayout; ops: OfficeOp[]; by: By }): Working =>
  ops.reduce((l, op) => applied(l, op, by), { ...from, placed: [] as string[], moved: [] as string[] });
const kept = ({ placed: _p, moved: _m, standAt: _at, ...l }: Working): OfficeLayout => l;

/** `from` with a desk on the first free place, and the op that put it there; null when there is none. The live one picks a nicer place. */
function oneMoreDesk(from: OfficeLayout, by: By): { op: OfficeOp; next: OfficeLayout } | null {
  for (const at of squares(from)) {
    const op: OfficeOp = { op: 'place', kind: 'desk', at };
    const l = changed({ from, ops: [op], by });
    if (!misplaced(l, l.placed[0])) return { op, next: kept(l) };
  }
  return null;
}

/** `l` with a change taken back piece by piece, so later changes of other pieces stay; refused when one no longer stands as it left it. */
function takenBack(l: OfficeLayout, { before, after }: { before: OfficeLayout; after: OfficeLayout }): OfficeLayout {
  const at = (of: OfficeLayout, id: string) => of.pieces.find((p) => p.id === id);
  const same = (a?: OfficePiece, b?: OfficePiece) => JSON.stringify(a) === JSON.stringify(b);
  const ids = [...new Set([...before.pieces, ...after.pieces].map((p) => p.id))].filter((id) => !same(at(before, id), at(after, id)));
  let pieces = l.pieces;
  for (const id of ids) {
    if (!same(at(l, id), at(after, id))) throw refused({ gate: 'state', reason: `${id} changed since: undo the later change first` });
    const was = at(before, id);
    if (!was) pieces = pieces.filter((p) => p.id !== id);
    else if (!at(l, id)) {
      const i = before.pieces.indexOf(was);
      pieces = [...pieces.slice(0, i), was, ...pieces.slice(i)];
    } else pieces = pieces.map((p) => (p.id === id ? was : p));
  }
  const next = { ...l, pieces };
  const why =
    sharedSeat(pieces, ids) ??
    ids.filter((id) => !same(at(l, id), at(next, id))).reduce<string | null>((w, id) => w ?? misplaced(next, id), null);
  if (why) throw refused({ gate: 'state', reason: why });
  return next;
}

/** The pieces that differ between an office before and after a change, but for a desk whose seat alone moved, each with its kind. */
const touchedBy = (before: OfficeLayout, after: OfficeLayout) => {
  const now = new Map(after.pieces.map((p) => [p.id, p]));
  const were = new Map(before.pieces.map((p) => [p.id, p]));
  return [...new Map([...were, ...now]).values()]
    .filter(({ id }) => were.get(id) !== now.get(id) && !reseated(were.get(id), now.get(id)))
    .map(({ id, kind }) => ({ id, kind }));
};

const shifted = (r: OfficeRect, [sx, sz]: number[]): OfficeRect => ({
  x0: r.x0 + sx * OFFICE_SQUARE,
  z0: r.z0 + sz * OFFICE_SQUARE,
  x1: r.x1 + sx * OFFICE_SQUARE,
  z1: r.z1 + sz * OFFICE_SQUARE,
});

/** `r` turned `p.turn` quarters clockwise about `p.pivot`, seen from above with x to the right and z toward the front. */
function turned(p: OfficePiece, r: OfficeRect): OfficeRect {
  if (!p.pivot) return r;
  const [px, pz] = p.pivot as [number, number];
  for (let i = 0; i < (p.turn ?? 0) % 4; i++)
    r = { x0: px - (r.z1 - pz), z0: pz + (r.x0 - px), x1: px - (r.z0 - pz), z1: pz + (r.x1 - px) };
  return r;
}
const standing = (p: OfficePiece, r: OfficeRect): OfficeRect => shifted(turned(p, r), p.shift);

/** `p` a quarter turn clockwise as `l` shows it, so three as kept when mirrored; the pivot is the centre of the floor square under its
 *  bounds' centre, kept from the first turn and dropped when the turns come round to none. */
function turnedOnce(l: OfficeLayout, p: OfficePiece): OfficePiece {
  if (!OFFICE_CATALOG.some((c) => c.piece === p.kind && 'turns' in c && c.turns))
    throw refused({ gate: 'state', reason: `${p.id} does not turn` });
  const mid = (lo: number, hi: number) => (Math.floor((lo + hi) / 2 / OFFICE_SQUARE) + 0.5) * OFFICE_SQUARE;
  const turn = ((p.turn ?? 0) + (l.flip ? 3 : 1)) % 4;
  const { turn: _t, pivot: _p, ...rest } = p;
  if (turn === 0) return rest;
  return { ...rest, turn, pivot: p.pivot ?? [mid(p.bounds.x0, p.bounds.x1), mid(p.bounds.z0, p.bounds.z1)] };
}

/** `l` with `op` done by `by`: a move by squares as shown (the other way along x when mirrored), a quarter turn clockwise as shown, a kind
 *  placed with its footprint's left back square on `at`, a removal, a thing hung or taken down, a lock or a share. */
function applied(l: Working, op: OfficeOp, by: By): Working {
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
  if (op.op === 'hang' && !op.piece) return hungOnStand(l, op, by);
  if (!l.pieces.some((x) => x.id === op.piece)) throw refused({ gate: 'state', reason: `there is no piece ${String(op.piece)}` });
  if (op.op === 'remove') return { ...l, pieces: without(l.pieces, op.piece!) };
  if (op.op === 'turn') {
    const pieces = l.pieces.map((x) => (x.id === op.piece ? turnedOnce(l, x) : x));
    return { ...l, pieces, moved: [...l.moved, op.piece!] };
  }
  if (op.op !== 'move') {
    const now = { ...l, ...pinned(l, op, by) };
    const p = now.pieces.find((x) => x.id === op.piece)!;
    return op.op === 'unhang' && p.stand && !p.lock && !p.pins?.length ? { ...now, pieces: without(now.pieces, p.id) } : now;
  }
  if (!op.by) throw badRequest('move needs by', 'ops');
  const [dc, dr] = [l.flip ? -op.by[0] : op.by[0], op.by[1]];
  const pieces = l.pieces.map((x) => (x.id === op.piece ? { ...x, shift: [(x.shift[0] ?? 0) + dc, (x.shift[1] ?? 0) + dr] } : x));
  return { ...l, pieces, moved: [...l.moved, op.piece!] };
}

/** `l` with a stand for the op's pin on the free place nearest its square, or nearest the door, and the pin hung there. */
function hungOnStand(l: Working, op: OfficeOp, by: By): Working {
  const stand = op.pin && STANDS[op.pin.kind];
  if (!stand) throw refused({ gate: 'state', reason: 'hang needs a pin {kind, ref}' });
  for (const at of by.exactAt ? [by.exactAt] : nearestFirst(l, op.at)) {
    const put = applied(l, { op: 'place', kind: stand.kind, at }, by);
    const id = put.placed.at(-1)!;
    if (misplaced(put, id) || crowded(put, id)) continue;
    const held = { ...put, pieces: put.pieces.map((p) => (p.id === id ? { ...p, stand: true } : p)) };
    return { ...held, ...pinned(held, { ...op, piece: id }, by), standAt: at };
  }
  throw refused({ gate: 'state', reason: `there is no free place for ${stand.named}: move or take something away first` });
}

/** The office's pieces and next pin with `op` done on its piece: hang, unhang, lock, unlock or share. */
function pinned(l: Working, op: OfficeOp, by: By): Pick<OfficeLayout, 'pieces' | 'next_pin'> {
  const p = l.pieces.find((x) => x.id === op.piece)!;
  const pins = p.pins ?? [];
  const holds = OFFICE_CATALOG.find((c) => c.piece === (p.kind === 'teamBoard' ? 'board' : p.kind) && 'holds' in c);
  let next = l.next_pin ?? 0;
  let now: OfficePiece;
  if (op.op === 'hang') {
    if (!holds || !op.pin) throw refused({ gate: 'state', reason: `nothing hangs on ${p.id}` });
    const { kind, ref } = op.pin;
    if (kind === 'link' && !/^https?:\/\//.test(ref)) throw refused({ gate: 'state', reason: 'a link is an http or https URL' });
    if (kind === 'page' && !ref.startsWith('/')) throw refused({ gate: 'state', reason: 'a page is a path of the app, starting with /' });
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

const overlaps = (a: OfficeRect, b: OfficeRect) => a.x0 < b.x1 - 0.1 && b.x0 < a.x1 - 0.1 && a.z0 < b.z1 - 0.1 && b.z0 < a.z1 - 0.1;

/** `r` out to the edges of the floor squares it lies on: a board is thinner than what two footprints may share. */
const onSquares = (r: OfficeRect): OfficeRect => {
  const lo = (m: number) => Math.floor(m / OFFICE_SQUARE + 1e-6) * OFFICE_SQUARE;
  const hi = (m: number) => Math.ceil(m / OFFICE_SQUARE - 1e-6) * OFFICE_SQUARE;
  return { x0: lo(r.x0), z0: lo(r.z0), x1: hi(r.x1), z1: hi(r.z1) };
};

/** Whether stand `id` of `l` is within another thing's whole footprint, or by the door. */
function crowded(l: OfficeLayout, id: string): boolean {
  const stand = l.pieces.find((p) => p.id === id)!;
  const mine = onSquares(standing(stand, stand.bounds));
  const [x, z] = l.entry;
  const door = { x0: x - 1.5 * OFFICE_SQUARE, z0: z - 1.5 * OFFICE_SQUARE, x1: x + 1.5 * OFFICE_SQUARE, z1: z + 1.5 * OFFICE_SQUARE };
  const things = l.pieces.filter((p) => p.id !== id && p.solid.length).map((p) => onSquares(standing(p, p.bounds)));
  return [door, ...l.fixed_solid, ...things].some((r) => overlaps(mine, r));
}

/** Why piece `id` cannot stand where it is in `l`: off the floor or on another's footprint; null when it can. */
function misplaced(l: OfficeLayout, id: string): string | null {
  const p = l.pieces.find((x) => x.id === id);
  if (!p) return null;
  const mine = p.solid.map((r) => standing(p, r));
  const f = l.floor;
  const off = (r: OfficeRect) => r.x0 < f.x0 - 0.06 || r.z0 < f.z0 - 0.06 || r.x1 > f.x1 + 0.06 || r.z1 > f.z1 + 0.06;
  const b = standing(p, p.bounds);
  const outside = b.x0 < -0.06 || b.z0 < -0.06 || b.x1 > l.w + 0.06 || b.z1 > l.d;
  if (outside || mine.some(off)) return `${id} would stand off the floor`;
  const others = [...l.fixed_solid, ...l.pieces.filter((x) => x.id !== id).flatMap((x) => x.solid.map((r) => standing(x, r)))];
  return mine.some((r) => others.some((o) => overlaps(r, o))) ? `${id} would stand on something` : null;
}
