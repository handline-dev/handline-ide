// Picking rows of Requests, and what can be done to all the picked rows at once. Pure.
import type { PendingRequest } from '@handline/client';
import { count } from '#src/count.ts';
import { laterKey } from '#src/later.ts';

/** A row the person picked: one of their turn, or (`scope`) one of their open requests or of their finished ones, by its `task`. */
export type Picked = { key: string; p?: PendingRequest; scope?: 'progress' | 'done'; task?: number };
export const turnKey = (p: PendingRequest) => `turn:${p.source ?? ''}:${p.id ?? p.task ?? p.items[0]}`;
export const turnRow = (p: PendingRequest): Picked => ({ key: turnKey(p), p });
/** Which rows can be picked together: open requests (Discard), finished ones (Mark read) and proposals (Allow or Deny) each apart
 * from everything else, so a pick holds one kind. */
export const pickGroup = (x: Picked): 'proposal' | 'progress' | 'done' | 'other' =>
  x.scope ?? (x.p?.source === 'proposal' && x.p.id ? 'proposal' : 'other');

// @sort-keys
const NOUN: Record<PendingRequest['kind'], string> = {
  allow: 'permission',
  ask: 'question',
  decide: 'decision',
  warning: 'warning',
};
/** Turns counted by their kind, "3 questions"; turns of several kinds are "items". */
export function turnsCounted(ps: PendingRequest[]): string {
  const kinds = new Set(ps.map((p) => NOUN[p.kind]));
  const [only] = kinds;
  return count(ps.length, kinds.size === 1 && only ? only : 'item');
}

/** Several rows can stand for one task: a task takes each write once, or the second would fail on what the first did. The write
 * carries the keys of all its rows, as it acts on all of them. */
function perTask<T extends { keys: string[]; task: number }>(on: T[]): T[] {
  const byTask = new Map<number, T>();
  for (const x of on) {
    const first = byTask.get(x.task);
    if (first) first.keys.push(...x.keys);
    else byTask.set(x.task, x);
  }
  return [...byTask.values()];
}
const rowsIn = (on: { keys: string[] }[]) => on.reduce((n, x) => n + x.keys.length, 0);

/** What several picked rows share: the turns to give back (`mine`: the tasks whose top turn the founder holds), the rows to put off,
 * and the proposals to answer (not those in `reviewed`). */
export function bulkOf(rows: Picked[], mine: ReadonlySet<number>, reviewed: ReadonlySet<number> = new Set()) {
  return {
    giveBack: perTask(rows.flatMap((x) => (x.p?.task != null && mine.has(x.p.task) ? [{ keys: [x.key], task: x.p.task }] : []))),
    later: rows.flatMap(({ key, p }) => {
      const later = p ? laterKey(p) : null;
      return p && later ? [{ keys: [key], later, p }] : [];
    }),
    discard: rows.flatMap((x) => (x.scope === 'progress' && x.task !== undefined ? [{ keys: [x.key], task: x.task }] : [])),
    markRead: rows.flatMap((x) => (x.scope === 'done' && x.task !== undefined ? [{ keys: [x.key], task: x.task }] : [])),
    // `reviewed`: proposals only their open card decides (preferences), never answered from a list.
    answer: rows.flatMap((x) =>
      x.p && pickGroup(x) === 'proposal' && !reviewed.has(Number(x.p.id)) ? [{ keys: [x.key], proposal: Number(x.p.id), p: x.p }] : [],
    ),
  };
}

/** What each action of several rows is called, naming the rows it acts on: "Discard 3 tasks". */
export function bulkNames(b: ReturnType<typeof bulkOf>) {
  return {
    later: `Put ${turnsCounted(b.later.map((x) => x.p))} off`,
    giveBack: `Give ${count(rowsIn(b.giveBack), 'turn')} back`,
    discard: `Discard ${b.discard.length}`,
    markRead: `Mark ${b.markRead.length} read`,
    allow: `Allow ${b.answer.length}`,
    deny: `Deny ${b.answer.length}`,
  };
}

/** How the select-all box stands over the rows shown. */
export function pickAllState(shown: Picked[], picked: ReadonlyMap<string, Picked>): 'none' | 'some' | 'all' {
  const n = shown.filter((x) => picked.has(x.key)).length;
  return n === 0 ? 'none' : n === shown.length ? 'all' : 'some';
}

/** A close refusal as one plain line plus the task to open; other messages pass through. */
export function refusalLine(message: string): { text: string; open: number | null } {
  const kids = /task T(?<task>\d+) still has open child tasks \((?<list>[^)]*)\)/.exec(message)?.groups;
  if (kids) {
    const first = /T(?<n>\d+)/.exec(kids.list ?? '')?.groups?.n;
    return { text: `T${kids.task} has open sub-tasks (${kids.list})`, open: first ? Number(first) : null };
  }
  return { text: message, open: null };
}
