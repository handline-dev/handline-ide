// A temp's chat opens on the task it holds now, or its last one: the tasks before it fold into one line at the top.
import type { ChatRow } from '@handline/app-core/chat';

const starts = (r: ChatRow) => ('events' in r ? r.events.filter((e) => e.kind === 'start').map((e) => e.id) : []);

/** Where the last task given to the chat's agent starts (`from`, a row index) and how many tasks were given before it; null when none was. */
export function earlierTasks(rows: readonly ChatRow[]): { from: number; count: number } | null {
  let from = rows.length - 1;
  while (from >= 0 && !starts(rows[from]).length) from--;
  if (from < 0) return null;
  const before = new Set(rows.slice(0, from).flatMap(starts));
  const last = starts(rows[from]).at(-1);
  for (const id of starts(rows[from])) if (id !== last) before.add(id);
  before.delete(last!);
  return before.size ? { from, count: before.size } : null;
}
