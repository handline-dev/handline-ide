// The person's own open requests that are not on their turn, grouped as the list under "Your open requests" draws them.
import { stateKey } from '@handline/app-core/tasks';
import type { Task } from '@handline/client';

export type OpenGroup = 'doing' | 'waiting' | 'hold';
export interface OpenRow {
  task: Task;
  group: OpenGroup;
}

/** Top to bottom: the rows nearest Your turn, below them, are the ones moving. */
export const OPEN_ORDER: OpenGroup[] = ['hold', 'waiting', 'doing'];

function groupOf(t: Task, me: string): OpenGroup | null {
  const key = stateKey(t, me);
  if (key === 'waiting' || key === 'draft' || t.state === 'done' || t.state === 'discarded') return null;
  if (key === 'doing') return 'doing';
  return t.hold_reason && !t.waiting ? 'hold' : 'waiting';
}

/** `turn`: the numbers of the tasks already on the person's turn, which show only there. */
export function openRows({ open, turn, me }: { open: Task[]; turn: ReadonlySet<number>; me: string }): OpenRow[] {
  const rows: OpenRow[] = [];
  for (const task of open) {
    const group = turn.has(task.id) ? null : groupOf(task, me);
    if (group) rows.push({ task, group });
  }
  return OPEN_ORDER.flatMap((g) => rows.filter((r) => r.group === g).sort((a, b) => b.task.id - a.task.id));
}

export const countsOf = (rows: OpenRow[]) => {
  const n = (g: OpenGroup) => rows.filter((r) => r.group === g).length;
  return { total: rows.length, doing: n('doing'), waiting: n('waiting') };
};
