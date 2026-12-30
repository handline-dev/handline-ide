// The verdicts of the fake's rows: a 5-hour window's at its pace, as the live daemon's usage.WindowOutlook, and a week's by the accounts'
// guess, as usage.PoolWeek.WeekOutlook.
import type { Account } from '@handline/contract';

export const FIVE_S = 5 * 3600;
const MIN_SPAN_S = 3600;

const gone = (span: number, reset: number, now: number) => span - (reset - now);
const paceKnown = (span: number, reset: number, now: number) =>
  span > 0 && reset > now && gone(span, reset, now) >= Math.min(MIN_SPAN_S, Math.floor(span / 5));

type Window = NonNullable<Account['weekly']>;

/** The window with its outlook at `nowMs` (usage.WindowOutlook): a reading from before its reset is ok, a reset of 0 is unknown. */
export function withOutlook<W extends Window | null>(w: W, span: number, nowMs: number): W {
  if (!w) return w;
  const reset = w.resets_at ? Math.floor(Date.parse(w.resets_at) / 1000) : 0;
  const now = Math.floor(nowMs / 1000);
  const used = w.used_pct;
  let outlook: 'ok' | 'short' | 'out' = 'ok';
  if (reset !== 0 && reset <= now) outlook = 'ok';
  else if (used >= 100) outlook = 'out';
  else if (paceKnown(span, reset, now) && used * span > 100 * gone(span, reset, now)) outlook = 'short';
  return { ...w, outlook };
}

/** The week with its outlook at `nowMs` (usage.PoolWeek.WeekOutlook): short when the guess runs it out before its reset (`runsOut`, ms). */
export function withWeekOutlook<W extends Window | null>(w: W, runsOut: number | null, nowMs: number): W {
  if (!w) return w;
  const reset = w.resets_at ? Date.parse(w.resets_at) : 0;
  let outlook: 'ok' | 'short' | 'out' = 'ok';
  if (reset !== 0 && reset <= nowMs) outlook = 'ok';
  else if (w.used_pct >= 100) outlook = 'out';
  else if (runsOut !== null) outlook = 'short';
  return { ...w, outlook };
}

/** The Go defaults (go/accounts/usage/pace.go): the line ends the week at 98%, and an account may run 10 points ahead of it. */
const PACE_TARGET = 98;
const PACE_BURST = 10;

/** An account's pace as the daemon computes it for a weekly reading of `used` percent that resets `resetIn` hours from now, at the default
 * settings. The week is `week` hours long: less than 168 for one reset early. */
export function paceOf(used: number, resetIn: number, week = 168): NonNullable<Account['pace']> {
  const line = PACE_TARGET * Math.min(1, Math.max(0, (week - resetIn) / week));
  const ahead = used - line;
  const state = ahead <= 0 ? 'behind' : ahead <= PACE_BURST ? 'ahead' : 'over';
  return {
    state,
    line_pct: line,
    used_pct: used,
    rate_pct_h: Math.max(0, (PACE_TARGET - used) / resetIn),
  };
}

/** `patch` over an account holding `held` as its weekly reading, as the live daemon records and paces it (usage.earlyStart,
 * usage.PaceOf): a fall of 5 points under a kept reset time, over an hour before it, starts the week `at` the reading, later readings of
 * that week keep the start, and the pace follows the reading unless the patch says the pace itself. */
export function weekPatch(held: Window | null, patch: Partial<Account>, at: string): Partial<Account> {
  const nowMs = Date.parse(at);
  const next = patch.weekly;
  if (!next) return patch;
  const reset = next.resets_at ? Date.parse(next.resets_at) : 0;
  const same = !!held?.resets_at && Math.abs(Date.parse(held.resets_at) - reset) <= 60_000;
  const early = same && held.used_pct - next.used_pct >= 5 && reset - nowMs > MIN_SPAN_S * 1000;
  const started = next.started_at ?? (early ? new Date(nowMs).toISOString() : same ? held.started_at : undefined);
  const week = started ? (reset - Date.parse(started)) / 3_600_000 : undefined;
  const pace = reset > nowMs ? paceOf(next.used_pct, (reset - nowMs) / 3_600_000, week) : null;
  return { pace, ...patch, weekly: started ? { ...next, started_at: started } : next };
}
