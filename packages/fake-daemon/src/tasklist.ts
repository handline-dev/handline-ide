// tasks.list as the daemon answers it: the filters, the orders and their pages.
import { TASK_STATE_GROUPS, type Task } from '@handline/contract';
import type { Row } from '#src/taskrow.ts';
import { invalidParams } from '#src/errors.ts';
import { tagsOf } from '#src/tags.ts';

/** What the query reads of the store. */
interface Board {
  rows: readonly Row[];
  below(top: number, r: Row): boolean;
  view(r: Row): Task;
}

export function listTasks(p: Record<string, unknown>, { rows: all, below, view }: Board): { items: Task[]; more: boolean; next?: string } {
  const byClose = p.order === 'closed';
  const byDecided = p.order === 'decided';
  const keyed = byClose || byDecided;
  const since = p.decided_since === undefined ? null : String(p.decided_since);
  if (byDecided && since === null) throw invalidParams('order decided needs decided_since', 'order');
  let ids: Set<number> | null = null;
  if (p.ids !== undefined) {
    if (!Array.isArray(p.ids) || p.ids.length > 200 || !p.ids.every((n) => Number.isInteger(n)))
      throw invalidParams('ids is a list of at most 200 task numbers', 'ids');
    for (const k of ['before', 'cursor'] as const) if (p[k] !== undefined) throw invalidParams(`ids does not go with ${k}`, k);
    if (keyed) throw invalidParams(`ids does not go with order ${String(p.order)}`, 'order');
    ids = new Set(p.ids as number[]);
  }
  if (p.limit !== undefined && !(Number.isInteger(p.limit) && Number(p.limit) >= 1))
    throw invalidParams('limit is a whole number of at least 1', 'limit');
  const limit = Math.min(Number(p.limit ?? (ids ? ids.size : 50)), 200);
  if (byClose && p.state !== 'done' && p.state !== 'discarded' && p.state !== 'closed')
    throw invalidParams('order closed needs state done, discarded or closed', 'order');
  if (p.state === 'closed' && !byClose) throw invalidParams('state closed needs order closed', 'order');
  const whole = p.state === 'open' || p.state === 'draft';
  if (keyed && p.before !== undefined) throw invalidParams(`order ${String(p.order)} pages by cursor, not before`, 'before');
  if (!keyed && p.cursor !== undefined) throw invalidParams('cursor goes with order closed or decided', 'cursor');
  const key = (r: Row) => (byDecided ? (r.decided?.at ?? '') : (r.done ?? ''));
  const from = keyed && p.cursor !== undefined ? keyFrom(String(p.cursor)) : null;
  const asksClosed = ['done', 'discarded', 'closed'].includes(p.state as string);
  const narrowed = ids !== null || since !== null || p.under !== undefined;
  const withClosed = p.all === true || narrowed || asksClosed;
  const wanted = tagsOf(p.tags, 'tags');
  let rows = all.filter((r) => {
    const open = r.state !== 'done' && r.state !== 'discarded';
    const owned =
      p.my_turn === true ? r.to === 'human' && ['queued', 'doing'].includes(r.state) : p.owner === undefined || r.to === p.owner;
    const inState = p.state === undefined || (TASK_STATE_GROUPS[p.state as string]?.includes(r.state) ?? r.state === p.state);
    const placed = (p.parent === undefined || r.parent === p.parent) && (p.under === undefined || below(Number(p.under), r));
    const picked = (!ids || ids.has(r.id)) && (p.from === undefined || r.from === p.from) && placed;
    const chosen = picked && wanted.every((t) => r.tags?.includes(t));
    const decided = since === null || (!!r.decided && r.decided.at >= since);
    const paged =
      (p.before === undefined || r.id < Number(p.before)) && (!from || key(r) < from.at || (key(r) === from.at && r.id < from.id));
    const kept = (withClosed || open) && owned && inState;
    return kept && chosen && decided && paged;
  });
  rows = rows.sort((a, b) => (keyed ? key(b).localeCompare(key(a)) : 0) || b.id - a.id);
  const page = whole ? rows : rows.slice(0, limit);
  const last = page[page.length - 1];
  const more = !whole && rows.length > limit;
  return {
    items: page.map(view),
    more,
    ...(keyed && more && last ? { next: btoa(`${key(last)}|${last.id}`) } : {}),
  };
}

/** The close or decision time and id a closed- or decided-order cursor stands for. */
function keyFrom(cursor: string): { at: string; id: number } {
  try {
    const [at, id] = atob(cursor).split('|');
    if (at !== undefined && Number(id) > 0) return { at, id: Number(id) };
  } catch {
    /* falls to the refusal */
  }
  throw invalidParams('cursor is not one this daemon gave', 'cursor');
}
