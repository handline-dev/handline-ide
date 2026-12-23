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

/** An account's pace as the daemon computes it for a weekly reading of `used` percent that resets `resetIn` hours from now, at the default settings. */
export function paceOf(used: number, resetIn: number): NonNullable<Account['pace']> {
  const week = 168;
  const line = (PACE_TARGET * (week - resetIn)) / week;
  const ahead = used - line;
  const state = ahead <= 0 ? 'behind' : ahead <= PACE_BURST ? 'ahead' : 'over';
  return {
    state,
    line_pct: line,
    used_pct: used,
    rate_pct_h: Math.max(0, (PACE_TARGET - used) / resetIn),
  };
}
