// An account's two usage windows as a row draws them. Claude's are 5 hours and a week; another tool's are as long as its vendor says.
import type { Account, Window } from '@handline/client';

const HOUR = 60;
const DAY = 24 * HOUR;
const WEEK = 7 * DAY;

/** One bar: its name, its length, and its reading; `none` when the account has no such window. */
export type AccountWindow = { name: string; spanMs: number; w: Window | null; none: boolean };

/** A window of this many minutes as a person says it. */
export function windowName(minutes: number): string {
  if (minutes === DAY) return 'Day';
  if (minutes === WEEK) return 'Week';
  return minutes % DAY === 0 ? `${minutes / DAY}-day` : `${Math.round(minutes / HOUR)}-hour`;
}

const bar = (minutes: number, w: Window | null): AccountWindow => ({ name: windowName(minutes), spanMs: minutes * 60_000, w, none: false });
const noBar = (minutes: number): AccountWindow => ({ ...bar(minutes, null), none: true });

/** The short window and the long one. `windows` (accounts.list usage) says their lengths; unknown until read, they are Claude's. An account
 * whose one window is a week or longer has no short one. */
export function accountWindows(a: Pick<Account, 'five_hour' | 'weekly'>, windows?: Account['windows']): [AccountWindow, AccountWindow] {
  const [short, long] = (windows ?? []).map((w) => w.minutes).filter((m) => m > 0);
  if (!short) return [bar(5 * HOUR, a.five_hour), bar(WEEK, a.weekly)];
  if (long) return [bar(short, a.five_hour), bar(long, a.weekly)];
  if (short >= WEEK) return [noBar(5 * HOUR), bar(short, a.five_hour)];
  return [bar(short, a.five_hour), noBar(WEEK)];
}
