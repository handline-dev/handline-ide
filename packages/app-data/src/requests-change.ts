// A for_you event's RequestsChange patches the cached requests.view and requests.pending in place: each section is rebuilt from the
// daemon's order, a row taken from the change or else from the cached answer. One the cached answer does not hold is read again.
import type { Query, QueryClient } from '@tanstack/react-query';
import type { RequestsChange } from '@handline/client';
import { editEntry } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { isHeld, reread } from '#src/reread.ts';

/** The decided page the event's view is of. */
const DECIDED_PAGE = 10;

type Row = { task: number | null; source?: string; id?: string };
type Answer = Record<string, unknown>;
type Change = { order: Record<string, string[]>; rows: Record<string, Record<string, Row>> };

/** A Requests row's key, as the daemon keys it: t and its task, or for a row with no task its source and id. */
export const rowKey = (r: Row) => (r.task != null ? `t${r.task}` : `${r.source ?? ''}:${r.id ?? ''}`);

/** `old` with each section of `c` rebuilt from its order, or null when a row it keeps is not in `old`. */
function rebuilt<T extends Answer>(old: T, c: Change): T | null {
  const next: Answer = { ...old };
  for (const [name, keys] of Object.entries(c.order)) {
    const had = new Map(((old[name] as Row[] | undefined) ?? []).map((r) => [rowKey(r), r]));
    const rows: Row[] = [];
    for (const k of keys) {
      const r = c.rows[name]?.[k] ?? had.get(k);
      if (!r) return null;
      rows.push(r);
    }
    next[name] = rows;
  }
  return next as T;
}

interface Patch {
  qc: QueryClient;
  q: Query;
  cursor: number | undefined;
  /** The answer patched, or null when it cannot be. */
  fn: (old: Answer) => Answer | null;
}

/** Edits one cached answer; one that cannot be patched is read again, and so is one a write holds, whose guess the change would undo. */
function patch({ qc, q, cursor, fn }: Patch) {
  const again = () => reread(qc, { queryKey: q.queryKey, exact: true });
  if (isHeld(q)) return again();
  editEntry<Answer>({
    qc,
    q,
    cursor,
    fn: (old) => {
      const next = fn(old);
      if (next) return next;
      queueMicrotask(again);
      return old;
    },
  });
}

/** Lays the RequestsChange of the event at `cursor` over every cached requests.view and requests.pending. A view of a longer decided page
 * is read again: a decision past the tenth may have changed. */
export function applyRequestsChange({ qc, d }: { qc: QueryClient; d: string }, change: RequestsChange, cursor: number | undefined): void {
  const v = change.view;
  for (const q of qc.getQueryCache().findAll({ queryKey: qk.resource(d, 'requests.view') })) {
    const limit = (q.queryKey[3] as { decided_limit?: number } | undefined)?.decided_limit ?? DECIDED_PAGE;
    if (limit !== DECIDED_PAGE) {
      reread(qc, { queryKey: q.queryKey, exact: true });
      continue;
    }
    patch({
      qc,
      q,
      cursor,
      fn: (old) => {
        const next = rebuilt(old, v as unknown as Change);
        if (!next) return null;
        return v.decided
          ? { ...next, counts: v.counts, decided: v.decided, decided_more: v.decided_more ?? false }
          : { ...next, counts: v.counts };
      },
    });
  }
  for (const q of qc.getQueryCache().findAll({ queryKey: qk.resource(d, 'requests.pending') }))
    patch({ qc, q, cursor, fn: (old) => rebuilt(old, change.pending as unknown as Change) });
}
