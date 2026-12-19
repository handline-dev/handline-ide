// What waits for the founder, as the HQ's screen says it (WaitsBoard.tsx): the daemon's count, with the first few of the Requests tab's
// Your turn rows by title.
import type { PendingRequest } from '@handline/client';

type Row = Pick<PendingRequest, 'title' | 'task' | 'last_at'>;

export type Waits = { count: number; top: { lead: string; title: string }[]; more: number };

/** How a row is named on the board, as Requests names it: its title, and the word before it (its task, or what it is). */
export type Names<R> = { titleOf: (r: R) => string; leadOf: (r: R) => string };

const MOST = 3;

/** The rows of every cluster (each list in its daemon's order, this Mac's first) as Requests lists them: one cluster's in its own order,
 *  several newest first; the count as the daemon gives it, and the first few named as `names` says. */
export function waitsOf<R extends Row>(lists: readonly (readonly R[])[], count: number, names: Names<R>): Waits {
  const rows = lists.flat();
  if (lists.length > 1) rows.sort((a, b) => b.last_at.localeCompare(a.last_at));
  const top = rows.slice(0, MOST).map((r) => ({ lead: names.leadOf(r), title: names.titleOf(r) }));
  return { count, top, more: Math.max(0, count - top.length) };
}
