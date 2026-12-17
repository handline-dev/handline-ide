// The pace verdicts of the fake's rows: a window's as the live daemon's usage.WindowOutlook. The live weeks go by what all accounts used
// over the last days (usage.PoolOf); the fake keeps no such samples, so its weeks go at their own pace.
import type { Account } from '@handline/contract';

export const FIVE_S = 5 * 3600;
export const WEEK_S = 7 * 86400;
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

/** Whether the accounts' weeks together, each weighed by its budget, run out before their resets at the pace so far. */
export function weekShort(
  budgets: readonly { account: string; week_usd: number; used_pct: number | null }[],
  resets: ReadonlyMap<string, number>,
  now: number,
): boolean {
  let budget = 0;
  let projected = 0;
  for (const b of budgets) {
    if (b.used_pct == null || b.week_usd <= 0) continue;
    budget += b.week_usd;
    const reset = resets.get(b.account) ?? 0;
    projected += paceKnown(WEEK_S, reset, now)
      ? ((b.week_usd * b.used_pct) / 100) * (WEEK_S / gone(WEEK_S, reset, now))
      : (b.week_usd * Math.min(b.used_pct, 100)) / 100;
  }
  return budget > 0 && projected > budget;
}
