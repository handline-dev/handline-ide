// Later: the person puts an item of Requests off until a time or until a task is done (NavPrefs.later, by the `source:id` of its requests.view row). Pure.
import type { PendingRequest } from '@handline/client';
import { taskRef } from '#src/tasks.ts';
import { APP_LOCALE, clockTime, day } from '#src/time.ts';

/** Why an item is out of its group and when it returns: at `until` (ISO time), or when the task `after_task` ends. */
export type LaterAt = { until: string } | { after_task: number };

/** The kinds of row that can wait, as prefs.set takes them: a prompt, a proposal or a macOS ask holds up a running agent. */
const LATER_KINDS = ['task', 'comment', 'machine'];

/** The key of a row of the founder's turn (a row of requests.view), or null for one that cannot be put off. */
export const laterKey = (p: PendingRequest): string | null =>
  p.source && p.id && LATER_KINDS.includes(p.source) ? `${p.source}:${p.id}` : null;

/** 09:00 on the day `days` after `now`'s, as an ISO time. */
function at9(now: number, days: number): string {
  const t = new Date(now);
  t.setDate(t.getDate() + days);
  t.setHours(9, 0, 0, 0);
  return t.toISOString();
}

const part = (iso: string, o: Intl.DateTimeFormatOptions) => new Date(iso).toLocaleDateString(APP_LOCALE, o);
const weekday = (iso: string) => part(iso, { weekday: 'short' });

const HOUR = 3_600_000;
/** How many days one press of a row's clock puts it off. */
const PRESS_DAYS = 3;

/** When a row comes back after one press of its clock, 09:00 on the third day, and that day with its weekday: "Sun, Dec 20". */
export function laterPress(now: number): { until: string; date: string } {
  const until = at9(now, PRESS_DAYS);
  return { until, date: `${weekday(until)}, ${day(until)}` };
}

/** The choices of every Later menu from `now`, each with the time or the day it means ("19:55", "Sun 20"); a day means its 09:00. */
export function laterChoices(now: number): { label: string; until: string; means: string }[] {
  const days = (label: string, n: number) => {
    const until = at9(now, n);
    return { label, until, means: `${weekday(until)} ${part(until, { day: 'numeric' })}` };
  };
  const soon = new Date(now + 3 * HOUR).toISOString();
  return [{ label: '3 hours', until: soon, means: clockTime(soon) }, days('Tomorrow', 1), days('3 days', PRESS_DAYS), days('1 week', 7)];
}

/** When the item returns, as short as it can be said: the time when that is today, else the day, or the end of a task. */
export const laterWhen = (l: LaterAt, now: number): string => {
  if ('after_task' in l) return `after ${taskRef(l.after_task)}`;
  return new Date(l.until).toDateString() === new Date(now).toDateString() ? clockTime(l.until) : day(l.until);
};
