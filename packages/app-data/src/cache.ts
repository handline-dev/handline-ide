// Small helpers for editing cached query data. Both the event bridge and the optimistic writes use them.
import type { InfiniteData, Query, QueryClient } from '@tanstack/react-query';
import type { Key } from '#src/reads.ts';

export type Pages<P> = InfiniteData<P, number | undefined>;

/** What an edit needs to know: the cache, which daemon's entries, who the person is, and the time. */
export interface Ctx {
  qc: QueryClient;
  d: string;
  me: string;
  /** The key the daemon records on this caller's comments: the person's for the founder's devices. */
  author: string;
  now: string;
}

/** The stream position a read answered at: the `cursor` of the result, or of the newest page of a paged one. */
export function readAt(data: unknown): number | undefined {
  const one = (x: unknown) => (typeof x === 'object' && x !== null ? (x as { cursor?: unknown }).cursor : undefined);
  const pages = (data as { pages?: unknown[] } | null)?.pages;
  const at = Array.isArray(pages) ? one(pages[0]) : one(data);
  return typeof at === 'number' ? at : undefined;
}

/** Whether an event at `cursor` is already in what a read answered: the read says so with its own cursor. */
export const inRead = (data: unknown, cursor: number | undefined): boolean => {
  const at = readAt(data);
  return cursor !== undefined && at !== undefined && cursor <= at;
};

/** Writes an entry. One marked stale stays stale: an edit brings only its own change, not what the entry still waits to be read for. */
export function replace({ qc, q, data }: { qc: QueryClient; q: Query; data: unknown }): void {
  const stale = q.state.isInvalidated;
  qc.setQueryData(q.queryKey, data);
  if (stale) q.invalidate();
}

interface EntryEdit<T> {
  qc: QueryClient;
  q: Query;
  fn: (data: T) => T;
  cursor?: number;
}

function lay<T>({ qc, q, fn, cursor }: EntryEdit<T>): void {
  const data = q.state.data as T | undefined;
  const dropped = qc.getQueryCache().get(q.queryHash) !== q;
  if (dropped || data === undefined || inRead(data, cursor)) return;
  const next = fn(data);
  if (next !== data) replace({ qc, q, data: next });
}

/** For each read now out, the edits made meanwhile to the entry it answers. */
const meanwhile = new WeakMap<Promise<unknown>, (() => void)[]>();

/** Edits one entry. A read of it still out may answer from before the edit, so the edit is laid again over that answer, unless the answer
 * says it holds it (its cursor). An edit laid twice changes nothing. */
export function editEntry<T>(e: EntryEdit<T>): void {
  lay(e);
  const read = e.q.promise;
  if (!read) return;
  const again = () => lay(e);
  const edits = meanwhile.get(read);
  if (edits) {
    edits.push(again);
    return;
  }
  const first = [again];
  meanwhile.set(read, first);
  // A read that failed or was cancelled wrote nothing over the edits.
  read.then(
    () => first.forEach((f) => f()),
    () => {},
  );
}

/** Edits every cached entry under `key`; one not read yet is left for its first read. An entry whose read already answered at or past the
 * event's `cursor` is left as it is. */
export function edit<T>({ qc, key, fn, cursor }: { qc: QueryClient; key: Key; fn: (data: T) => T; cursor?: number }): void {
  for (const q of qc.getQueryCache().findAll({ queryKey: key })) editEntry({ qc, q, fn, cursor });
}

/** Sets an entry to what an event says, unless a read of it already answered at or past the event's `cursor`. */
export function put<T>({ qc, key, value, cursor }: { qc: QueryClient; key: Key; value: T; cursor: number | undefined }): void {
  const q = qc.getQueryCache().find({ queryKey: key });
  if (q?.state.data === undefined) qc.setQueryData<T>(key, value);
  if (q) editEntry<T>({ qc, q, fn: () => value, cursor });
}

/** `list` with `item` in place of the entry `same` finds, or added at the end (or the start). */
export function upsert<T>({ list, item, same, at = 'end' }: { list: T[]; item: T; same: (x: T) => boolean; at?: 'end' | 'start' }): T[] {
  return list.some(same) ? list.map((x) => (same(x) ? item : x)) : at === 'end' ? [...list, item] : [item, ...list];
}

export const mapPages = <P>(data: Pages<P>, f: (page: P, index: number) => P): Pages<P> => ({ ...data, pages: data.pages.map(f) });

/** A negative id for a row the daemon has not numbered yet; each call gives a new one. */
let provisional = 0;
export const provisionalId = () => -(Date.now() * 1000 + (provisional++ % 1000));
