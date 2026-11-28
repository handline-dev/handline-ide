// Reading again on an event. A read still out may have started before the event, so it is not enough, but cancelling it starts a
// whole new read on the daemon each time: under a burst of events each read keeps one going and one queued behind it, never more.
import { isCancelledError, type InvalidateQueryFilters, type Query, type QueryClient } from '@tanstack/react-query';

type Patch = (data: unknown) => unknown;
/** Each query with a read queued, and the event patches its older answer must not undo. */
const queued = new WeakMap<Query, Patch[]>();

/**
 * Marks what `filters` match stale and reads the open ones again; one already being read reads once more after it answers. `patch` is
 * what the event already wrote into the entry: it is laid again over the older answer until the queued read brings its own.
 */
export function reread<T>(qc: QueryClient, filters: InvalidateQueryFilters, patch?: (data: T) => T): void {
  const busy = qc
    .getQueryCache()
    .findAll(filters)
    .filter((q) => q.state.fetchStatus === 'fetching');
  void qc.invalidateQueries(filters, { cancelRefetch: false });
  for (const q of busy) {
    const held = queued.get(q);
    if (held) {
      if (patch) held.push(patch as Patch);
      continue;
    }
    const patches = patch ? [patch as Patch] : [];
    queued.set(q, patches);
    const exact = { queryKey: q.queryKey, exact: true };
    void q.fetch(undefined, { cancelRefetch: false }).then(
      () => {
        queued.delete(q);
        if (patches.length) qc.setQueryData(q.queryKey, (d: unknown) => (d === undefined ? d : patches.reduce<unknown>((x, f) => f(x), d)));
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

/** How many writes now hold each query, and the ones whose read a write cancelled. */
const holds = new WeakMap<Query, number>();
const lost = new WeakSet<Query>();

/**
 * Call before a write cancels the reads of `keys` to lay its guess. A read it cancels is lost, and the write's own entry hides that, so the
 * returned release reads each such query again once no write holds it any more.
 */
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
