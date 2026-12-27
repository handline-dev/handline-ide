// An office's changes as its history and an agent's bubble say them (History.tsx, Told.tsx): what each did in words, and whether it
// still stands or who took it back; in the history, with the changes to its workspace's groups.
import { OFFICE_CATALOG, type OfficeChange, type GroupChange } from '@handline/client';
import { labelOf } from '#src/town/arrange.ts';
import { titleOf } from '#src/town/pins.ts';

type Op = OfficeChange['ops'][number];

/** What one op did, as it follows its maker's name. */
function opSaid(op: Op, kindOf: (piece: string | undefined) => string | undefined): string {
  if (op.op === 'place') return `placed ${OFFICE_CATALOG.find((c) => c.id === op.kind)?.label ?? 'a piece'}`;
  // On a stand of its own, placed with it.
  if (op.op === 'hang' && !op.piece) return op.pin ? `hung “${titleOf(op.pin)}”` : 'hung something';
  const kind = kindOf(op.piece);
  const name = kind ? labelOf(kind) : 'a piece';
  switch (op.op) {
    case 'move':
      return `moved ${name}`;
    case 'turn':
      return `turned ${name}`;
    case 'remove':
      return `removed ${name}`;
    case 'hang':
      return op.pin ? `hung “${titleOf(op.pin)}” on ${name}` : `hung something on ${name}`;
    case 'unhang':
      return `took something off ${name}`;
    case 'lock':
      return `locked ${name}`;
    case 'unlock':
      return `unlocked ${name}`;
    case 'share':
      return op.on ? `shared ${name}` : `stopped sharing ${name}`;
    default:
      return `changed ${name}`;
  }
}

/** What `change` did, as it follows its maker's name: its first op and how many others, or for one that took another of `all` back, that. */
export function whatOf(change: OfficeChange, all: readonly OfficeChange[]): string {
  if (change.undoes !== null) {
    const was = all.find((c) => c.id === change.undoes);
    return was ? `undid: ${whatOf(was, all)}` : 'undid a change';
  }
  const kinds = new Map(change.pieces?.map((p) => [p.id, p.kind]));
  // One piece moved twice is told once; two plants moved are two.
  const each = [...new Map(change.ops.map((op, i) => [op.piece ? `${op.op} ${op.piece}` : i, op])).values()];
  const said = each.map((op) => opSaid(op, (id) => (id ? kinds.get(id) : undefined)));
  const [first = 'changed the office'] = said;
  return said.length > 1 ? `${first} and ${said.length - 1} more` : first;
}

/** A change that an undo, a change of its own, may take back. */
type Undoable = Pick<OfficeChange, 'id' | 'by' | 'at' | 'said' | 'undoes' | 'undone_by'>;

/** A change and where it stands: `undo` the change an undo of it names, or `undoneBy` who took it back. */
export type Row<C extends Undoable = OfficeChange> = { change: C; undo: number } | { change: C; undoneBy: string };

/** The history's rows, newest first: an undo is no row of its own but marks the one it took back, which stands again once that undo is
 *  itself undone. */
export function rowsOf<C extends Undoable>(all: readonly C[]): Row<C>[] {
  const by = new Map(all.map((c) => [c.id, c]));
  return all
    .filter((c) => c.undoes === null)
    .map((change) => {
      let last = change;
      let undone = false;
      for (let next = by.get(Number(change.undone_by)); next; next = by.get(Number(next.undone_by))) [last, undone] = [next, !undone];
      return undone ? { change, undoneBy: last.by } : { change, undo: last.id };
    });
}

/** A row of the history, of the office's changes or of its workspace's groups' (`of`), with what it did. */
export type Entry = { of: 'office' | 'groups'; row: Row<Undoable>; what: string };

/** The office's changes and its workspace's groups' as one history, newest first. */
export function historyOf(office: readonly OfficeChange[], groups: readonly GroupChange[]): Entry[] {
  const entries: Entry[] = [
    ...rowsOf(office).map((row) => ({ of: 'office' as const, row, what: whatOf(row.change, office) })),
    ...rowsOf(groups).map((row) => ({ of: 'groups' as const, row, what: row.change.what })),
  ];
  return entries.sort((a, b) => Date.parse(b.row.change.at) - Date.parse(a.row.change.at));
}
