// Which cached tasks.list reads hold a task, decided as the daemon decides: the one rule both the event bridge and the writes follow.
import type { QueryClient } from '@tanstack/react-query';
import { TASK_STATE_GROUPS, type Task } from '@handline/client';
import { inRead } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { reread } from '#src/reread.ts';

export type TaskFilter = {
  owner?: string;
  acting?: string;
  reporter?: string;
  from?: string;
  state?: string;
  tags?: string[];
  parent?: number;
  under?: number;
  request?: number;
  my_requests?: boolean;
  decided_since?: string;
  ids?: number[];
  before?: number;
  order?: string;
  cursor?: string;
  limit?: number;
  all?: boolean;
  everyone?: boolean;
  my_turn?: boolean;
};
type TaskPage = { items: Task[]; more?: boolean };
const isPage = (x: unknown): x is TaskPage => typeof x === 'object' && x !== null && Array.isArray((x as TaskPage).items);

const CLOSED = TASK_STATE_GROUPS.closed ?? [];
/** Whether a task in state `st` is in the state a list asks for: the state itself, or a group of the contract's. */
export const stateIs = (want: string, st: string): boolean => TASK_STATE_GROUPS[want]?.includes(st) ?? st === want;

/** Whether a list read with `f` holds `t`; undefined when the row alone cannot tell (a task tree, the founder's decisions, the
 * caller's turn), so the list is read again. */
export function listHolds(f: TaskFilter, t: Task): boolean | undefined {
  if (f.under !== undefined || f.request !== undefined || f.decided_since !== undefined || f.my_turn) return undefined;
  const ended = CLOSED.includes(t.state);
  const withEnded = f.all || !!f.ids || (f.state !== undefined && (f.state === 'closed' || CLOSED.includes(f.state)));
  const is = (want: string | number | undefined, v: unknown) => want === undefined || want === v;
  const shown = (withEnded || !ended) && (f.state === undefined || stateIs(f.state, t.state));
  const people = is(f.owner, t.to) && is(f.acting, t.acting ?? t.to) && is(f.reporter, t.asker) && is(f.from, t.from);
  const place = is(f.parent, t.parent ?? undefined) && (f.before === undefined || t.id < f.before) && (!f.ids || f.ids.includes(t.id));
  const marks = (!f.my_requests || !!t.my_request) && (f.tags ?? []).every((g) => (t.tags ?? []).includes(g.trim().toLowerCase()));
  return shown && people && place && marks;
}

/** Lists the daemon pages; an open or draft list is every row. */
const paged = (f: TaskFilter) => f.state !== 'open' && f.state !== 'draft';
/** A list ordered by id: a row's place in it follows from its number. */
const byId = (f: TaskFilter) => (f.order ?? 'id') === 'id';

/** Puts `t` into every cached list as its filter says: changed in place, taken out, or added in its place by number (newest first).
 * A list that cannot place it is read again when `again` (an event), else left alone (a write, whose event follows). */
export function placeTask({
  qc,
  d,
  t,
  cursor,
  again,
  judged = t,
}: {
  qc: QueryClient;
  d: string;
  t: Task;
  cursor?: number;
  again: boolean;
  /** The row the filter is read against when `t` is drawn otherwise (a new task drawn pending is judged as the daemon will make it). */
  judged?: Task;
}): void {
  for (const [key, page] of qc.getQueriesData({ queryKey: qk.tasks(d) })) {
    const f = (key[3] ?? {}) as TaskFilter;
    if (page === undefined || inRead(page, cursor)) continue;
    const holds = isPage(page) ? listHolds(f, judged) : undefined;
    if (!isPage(page) || holds === undefined) {
      if (again) reread(qc, { queryKey: key, exact: true });
      else if (isPage(page)) qc.setQueryData(key, { ...page, items: page.items.map((x) => (x.id === t.id ? { ...x, ...t } : x)) });
      continue;
    }
    const has = page.items.some((x) => x.id === t.id);
    if (!has && !holds) continue;
    if (has) {
      const items = holds ? page.items.map((x) => (x.id === t.id ? { ...x, ...t } : x)) : page.items.filter((x) => x.id !== t.id);
      qc.setQueryData(key, { ...page, items });
      continue;
    }
    const fresh = t.id < 0; // a row the daemon has not numbered yet: the newest
    const last = page.items[page.items.length - 1];
    if (!fresh && (!byId(f) || (paged(f) && page.more && last && t.id < last.id))) {
      if (again && !byId(f)) reread(qc, { queryKey: key, exact: true });
      continue;
    }
    const newer = (x: Task) => x.id < 0 || x.id > t.id;
    const items = fresh ? [t, ...page.items] : [...page.items.filter(newer), t, ...page.items.filter((x) => !newer(x))];
    const limit = f.limit ?? 50;
    const over = paged(f) && items.length > limit;
    qc.setQueryData(key, { ...page, items: over ? items.slice(0, limit) : items, more: page.more || over });
  }
}
