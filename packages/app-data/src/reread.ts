// Reading again on an event. A read still out may have started before the event, so it is not enough, but cancelling it starts a
// whole new read on the daemon each time: under a burst of events each read keeps one going and one queued behind it, never more.
import { isCancelledError, type InvalidateQueryFilters, type Query, type QueryClient } from '@tanstack/react-query';

/** The queries with a read queued. */
const queued = new WeakSet<Query>();

/** How many writes now hold each query, and the ones to read again when the last one lets go: their read was cancelled, or came due meanwhile. */
const holds = new WeakMap<Query, number>();
const lost = new WeakSet<Query>();

/** Whether a write holds the query's reads (holdReads). */
export const isHeld = (q: Query) => holds.has(q);

/** Marks what `filters` match stale and reads the open ones again; one already being read reads once more after it answers, and one a write
 * holds is read when the write lets go, since an answer from before the write would undo its guess. */
export function reread(qc: QueryClient, filters: InvalidateQueryFilters): void {
  // Not marked stale until it is let go: a screen that opens on a stale entry reads it at once.
  for (const q of qc.getQueryCache().findAll(filters)) if (holds.has(q)) lost.add(q);
  const free = { ...filters, predicate: (q: Query) => !holds.has(q) && (filters.predicate?.(q) ?? true) };
  const busy = qc
    .getQueryCache()
    .findAll(free)
    .filter((q) => q.state.fetchStatus === 'fetching');
  void qc.invalidateQueries(free, { cancelRefetch: false });
  for (const q of busy) {
    if (queued.has(q)) continue;
    queued.add(q);
    const exact = { queryKey: q.queryKey, exact: true };
    void q.fetch(undefined, { cancelRefetch: false }).then(
      () => {
        queued.delete(q);
        reread(qc, exact);
      },
      (e: unknown) => {
        queued.delete(q);
        // A write cancelled the read to lay its own guess, which a read sent now, before the write, would undo; it is only marked stale.
        if (isCancelledError(e)) void qc.invalidateQueries({ ...exact, refetchType: 'none' });
        else reread(qc, exact);
      },
    );
  }
}

/** Reads the open entries under `queryKey` again, resolving when they hold an answer from now; one a write holds is read when that lets go. */
export async function refetchFree(qc: QueryClient, queryKey: readonly unknown[]): Promise<void> {
  for (const q of qc.getQueryCache().findAll({ queryKey })) if (holds.has(q)) lost.add(q);
  await qc.refetchQueries({ queryKey, type: 'active', predicate: (q) => !holds.has(q) });
}

/** Call before a write cancels the reads of `keys` to lay its guess. A cancelled read is lost behind the write's entry, so the returned
 *  release reads each such query again once no write holds it; so is one that came due meanwhile (`reread`). */
export function holdReads(qc: QueryClient, keys: readonly (readonly unknown[])[]): () => void {
  const held = new Set(keys.flatMap((queryKey) => qc.getQueryCache().findAll({ queryKey })));
  for (const q of held) {
    holds.set(q, (holds.get(q) ?? 0) + 1);
    if (q.state.fetchStatus !== 'idle') lost.add(q);
  }
  return () => {
    const once = [...held];
    held.clear();
    for (const q of once) {
      const n = (holds.get(q) ?? 1) - 1;
      if (n > 0) {
        holds.set(q, n);
        continue;
      }
      holds.delete(q);
      if (!lost.delete(q)) continue;
      reread(qc, { queryKey: q.queryKey, exact: true });
    }
  };
}
