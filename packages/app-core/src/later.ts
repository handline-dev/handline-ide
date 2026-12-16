// Later: the person puts an item of Requests off until a time or until a task is done (NavPrefs.later, by the `source:id` of its requests.view row). Pure.
import type { PendingRequest } from '@handline/client';
import { taskRef } from '#src/tasks.ts';
import { APP_LOCALE } from '#src/time.ts';

/** Why an item is out of its group and when it returns: at `until` (ISO time), or when the task `after_task` ends. */
export type LaterAt = { until: string } | { after_task: number };

/** The kinds of row that can wait, as prefs.set takes them: a prompt, a proposal or a macOS ask holds up a running agent. */
const LATER_KINDS = ['task', 'comment', 'machine'];

/** The key of a row of the founder's turn (a row of requests.view), or null for one that cannot be put off. */
export const laterKey = (p: PendingRequest): string | null =>
  p.source && p.id && LATER_KINDS.includes(p.source) ? `${p.source}:${p.id}` : null;

const at = (d: Date, hour: number): Date => {
  d.setHours(hour, 0, 0, 0);
  return d;
};

/** Tomorrow 09:00 from `now`, as an ISO time. */
export function tomorrowAt9(now: number): string {
  const t = at(new Date(now), 9);
  t.setDate(new Date(now).getDate() + 1);
  return t.toISOString();
}

/** The quick choices of the Later menu from `now`: this afternoon 15:00 (only before it), tomorrow 09:00, next Monday 09:00. */
export function laterChoices(now: number): { label: string; until: string }[] {
  const d = new Date(now);
  const afternoon = at(new Date(now), 15);
  const monday = at(new Date(now), 9);
  monday.setDate(d.getDate() + ((8 - d.getDay()) % 7 || 7));
  const iso = (x: Date) => x.toISOString();
  return [
    ...(afternoon.getTime() > now ? [{ label: 'This afternoon 15:00', until: iso(afternoon) }] : []),
    { label: 'Tomorrow 09:00', until: tomorrowAt9(now) },
    { label: 'Monday 09:00', until: iso(monday) },
  ];
}

/** When the item returns, in words: "Fri 09:00" or "when T9 is done". */
export const laterWords = (l: LaterAt): string =>
  'until' in l
    ? new Date(l.until).toLocaleString(APP_LOCALE, { weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
    : `when ${taskRef(l.after_task)} is done`;
