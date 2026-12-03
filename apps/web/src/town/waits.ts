// What waits for the founder, as the HQ's screen says it (WaitsBoard.tsx): the Requests tab's Your turn rows, counted the same way, in
// the same order, with how many of each kind and the first few by title.
import type { PendingRequest } from '@handline/client';

type Row = Pick<PendingRequest, 'kind' | 'title' | 'task' | 'last_at' | 'source'>;
/** What a row is, as the summary counts it: a proposal by its source (Requests marks it so), anything else by its kind. */
type Sort = PendingRequest['kind'] | 'proposal';
const sortOf = (r: Row): Sort => (r.source === 'proposal' ? 'proposal' : r.kind);

/** Each kind's word, one and many, in the order the summary names them. */
const WORDS: [Sort, string, string][] = [
  ['decide', 'decision', 'decisions'],
  ['ask', 'question', 'questions'],
  ['proposal', 'proposal', 'proposals'],
  ['allow', 'permission', 'permissions'],
  ['warning', 'review', 'reviews'],
  ['comment', 'comment', 'comments'],
  ['note', 'note', 'notes'],
];

export type Waits = { count: number; summary: string; top: { lead: string; title: string }[]; more: number };

/** How a row is named on the board, as Requests names it: its title, and the word before it (its task, or what it is). */
export type Names<R> = { titleOf: (r: R) => string; leadOf: (r: R) => string };

/** The rows of every cluster (each list in its daemon's order, this Mac's first) as Requests lists them: one cluster's in its own order,
 *  several newest first; summed by kind, and the first `most` named as `names` says. */
export function waitsOf<R extends Row>(lists: readonly (readonly R[])[], names: Names<R>, most = 3): Waits {
  const rows = lists.flat();
  if (lists.length > 1) rows.sort((a, b) => b.last_at.localeCompare(a.last_at));
  const summary = WORDS.flatMap(([kind, one, many]) => {
    const n = rows.filter((r) => sortOf(r) === kind).length;
    return n ? [`${n} ${n === 1 ? one : many}`] : [];
  }).join(' · ');
  const top = rows.slice(0, most).map((r) => ({ lead: names.leadOf(r), title: names.titleOf(r) }));
  return { count: rows.length, summary, top, more: Math.max(0, rows.length - most) };
}
