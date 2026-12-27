// The person's own open requests that are not on their turn, grouped as the Mac app's In progress lists them.
import { stateKey } from '@handline/app-core/tasks';
import type { Task } from '@handline/client';

export type OpenGroup = 'doing' | 'waiting' | 'hold';
export interface OpenRow {
  task: Task;
  group: OpenGroup;
}

/** Top to bottom: the rows nearest Your turn, below them, are the ones moving. */
export const OPEN_ORDER: OpenGroup[] = ['hold', 'waiting', 'doing'];

/** A request nothing has moved for this long is on hold (the Mac app's rule). */
const HOLD_MS = 14 * 24 * 60 * 60 * 1000;
const onHold = (t: Task, now: number) => t.state !== 'doing' && !t.turns?.length && now - Date.parse(t.delivered ?? t.created) > HOLD_MS;
const waits = (t: Task) => !!(t.waiting || t.block_reason || t.hold_reason);

function groupOf(t: Task, me: string, now: number): OpenGroup | null {
  const key = stateKey(t, me);
  if (key === 'waiting' || key === 'draft' || t.state === 'done' || t.state === 'discarded') return null;
  if (onHold(t, now)) return 'hold';
  return t.state === 'doing' && !waits(t) ? 'doing' : 'waiting';
}

/** `turn`: the numbers of the tasks already on the person's turn, which show only there. */
export function openRows({ open, turn, me, now }: { open: Task[]; turn: ReadonlySet<number>; me: string; now: number }): OpenRow[] {
  const rows: OpenRow[] = [];
  for (const task of open) {
    const group = turn.has(task.id) ? null : groupOf(task, me, now);
    if (group) rows.push({ task, group });
  }
  return OPEN_ORDER.flatMap((g) => rows.filter((r) => r.group === g));
}
