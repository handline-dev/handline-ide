// What the Outlook page says in words and sums, the same on every app. Pure.
import type { Outlook, VendorOutlook } from '@handline/client';
import { usd } from '#src/amounts.ts';
import { hourOfDay, span, weekday } from '#src/time.ts';

/** The agents with a cost in the window, each one's total in the same order, and the grand total. */
export function costByAgent(o: Outlook): { agents: string[]; sums: number[]; all: number } {
  const agents = [...new Set(o.cost_per_day.flatMap((d) => Object.keys(d.agents)))];
  const sums = agents.map((a) => o.cost_per_day.reduce((sum, d) => sum + (d.agents[a] ?? 0), 0));
  return { agents, sums, all: sums.reduce((a, b) => a + b, 0) };
}

/** The points of the guess line: it starts at the last recorded point, so the two lines join, then goes on with the guessed ones after it. */
export function guessLine(o: Pick<VendorOutlook, 'past' | 'future'>): VendorOutlook['future'] {
  const last = o.past.filter((p) => p.left_pct !== null).at(-1);
  return last ? [last, ...o.future.filter((p) => Date.parse(p.at) > Date.parse(last.at))] : o.future;
}

/** The weekly resets in the span, per account, oldest first; empty from a daemon that sends no `by_account`. */
export const weekResets = (o: Pick<Outlook, 'by_account'>): { account: string; at: string }[] =>
  (o.by_account ?? [])
    .flatMap((a) => a.resets.filter((r) => r.window === '7d').map((r) => ({ account: a.account, at: r.at })))
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at));

type Forecast = NonNullable<NonNullable<Outlook['by_account']>[number]['forecast']>;

/** The least guessed loss an account row names, or the graph marks: under it they stay quiet. */
export const UNUSED_SHOWN_PCT = 10;

/** A guessed loss at a weekly reset still to come, as the graph marks it: `top` is the guess line just before the reset, `height` the lost
 *  money as a share of all the accounts' weekly budget, both in points of the graph. */
type UnusedMark = { account: string; at: string; usd: number; top: number; height: number };

/** Each account's guessed loss at its next weekly reset (`forecast`), from UNUSED_SHOWN_PCT up, oldest first. One with no plan money, or
 *  with no budget to share it against, has none. */
function unusedMarks(
  o: Pick<Outlook, 'now' | 'by_account'> & Pick<VendorOutlook, 'future'> & { budget?: Pick<VendorOutlook['budget'], 'week_usd'> },
): UnusedMark[] {
  const all = o.budget?.week_usd ?? 0;
  if (!(all > 0)) return [];
  return (o.by_account ?? [])
    .flatMap((a) => {
      const f = a.forecast;
      if (!f || f.unused_usd === null || f.unused_pct < UNUSED_SHOWN_PCT || Date.parse(f.at) <= Date.parse(o.now)) return [];
      // The point at the reset has refilled: the line just before it is what is lost from.
      const before = o.future.filter((p) => p.left_pct !== null && Date.parse(p.at) < Date.parse(f.at)).at(-1);
      const top = before?.left_pct ?? 0;
      // With nothing left of the tool's week by then there is no loss to draw on its line.
      if (!(top > 0)) return [];
      return [{ account: a.account, at: f.at, usd: f.unused_usd, top, height: Math.min(top, (f.unused_usd / all) * 100) }];
    })
    .sort((x, y) => Date.parse(x.at) - Date.parse(y.at));
}

/** The marks, and what they lose together by the last of their resets (null with none; `several` when they fall at more than one reset). */
export function unusedAtResets(o: Parameters<typeof unusedMarks>[0]): {
  marks: UnusedMark[];
  sum: { usd: number; at: string; several: boolean } | null;
} {
  const marks = unusedMarks(o);
  const last = marks.at(-1);
  const sum = last && {
    usd: marks.reduce((s, m) => s + m.usd, 0),
    at: last.at,
    several: new Set(marks.map((m) => m.at)).size > 1,
  };
  return { marks, sum: sum ?? null };
}

/** An account row's line under its Week bar, "$3.28 unused in 5d 7h", in percent with no plan money; `resetIn` is how long to
 *  its reset in the bar's words. Null with no guess or one under UNUSED_SHOWN_PCT. */
export function unusedLine(f: Forecast | null | undefined, resetIn: string | null): string | null {
  const lost = unusedAmount(f);
  return lost && `${lost} unused${resetIn ? ` in ${resetIn}` : ''}`;
}

/** The guessed loss alone, "$3.28", in percent with no plan money; null with no guess or one under UNUSED_SHOWN_PCT. */
export function unusedAmount(f: Forecast | null | undefined): string | null {
  if (!f || f.unused_pct < UNUSED_SHOWN_PCT) return null;
  return f.unused_usd === null ? `${Math.round(f.unused_pct)}%` : usd(f.unused_usd);
}

/** Every tool's metered accounts in plan money. */
export const meteredAccounts = (o: Pick<Outlook, 'by_vendor'> | undefined): VendorOutlook['budget']['accounts'] =>
  (o?.by_vendor ?? []).flatMap((v) => v.budget.accounts);

/** Under this long to the stop, or from this much of the 5-hour window used, the stop time is red. */
const STOP_SOON_MS = 15 * 60_000;
const STOP_NEAR_PCT = 95;

/** When an account's agents stop: its 5-hour window running out before it resets, at its use over the last day. `left` is how long
 *  that is from now, in words. */
export type StopTime = { at: string; leftMs: number; left: string; tone: 'warn' | 'bad' };

/** How long until the stop, as the gauges word the time to a reset ("25m", "1h 52m"). The last minute is "under a minute": rounded to
 *  minutes it would read "0m", or "1m" with seconds to go. */
const stopLeft = (ms: number): string => (ms < 60_000 ? 'under a minute' : span(ms).replace(/ ([dhm])\b/g, '$1'));

/** The stop time of `account` as the daemon guesses it (five_runs_out_at) and how far from `now`: always a warning, red under 15
 *  minutes or from 95% used (`usedPct`). Null when the daemon gives none or once it has passed (the gauge says what is left then). */
export function stopTime({
  o,
  account,
  usedPct,
  now,
}: {
  o: Pick<Outlook, 'by_account'> | undefined;
  account: string;
  usedPct: number | null;
  now: number;
}): StopTime | null {
  const at = o?.by_account?.find((a) => a.account === account)?.five_runs_out_at;
  if (!at) return null;
  const leftMs = Date.parse(at) - now;
  // At the stop itself, and after it, there is nothing left to count down: no line, never "in 0m".
  if (!(leftMs > 0)) return null;
  return { at, leftMs, left: stopLeft(leftMs), tone: leftMs < STOP_SOON_MS || (usedPct ?? 0) >= STOP_NEAR_PCT ? 'bad' : 'warn' };
}

/** The labels under the time axis: every 6 hours (clock) over a day and a half or less, else each local midnight (weekday), thinned to at most `most`. */
export function axisTicks(t0: number, t1: number, most = 8): { at: number; label: string }[] {
  if (!(t1 > t0)) return [];
  const short = t1 - t0 <= 36 * 3_600_000;
  const d = new Date(t0);
  if (short) d.setMinutes(0, 0, 0);
  else d.setHours(0, 0, 0, 0);
  const ticks: { at: number; label: string }[] = [];
  for (; d.getTime() <= t1; short ? d.setHours(d.getHours() + 1) : d.setDate(d.getDate() + 1)) {
    if (d.getTime() < t0 || (short && d.getHours() % 6 !== 0)) continue;
    ticks.push({
      at: d.getTime(),
      label: short ? hourOfDay(d) : weekday(d.toISOString()),
    });
  }
  const every = Math.ceil(ticks.length / Math.max(1, most));
  return ticks.filter((_, i) => i % every === 0);
}

/** When a tool's accounts together run out of their week at this rate: the first guessed point at or under 0% left; null when it lasts. */
export const poolRunsOut = (o: Pick<Outlook, 'now'> & Pick<VendorOutlook, 'future'>): string | null =>
  o.future.find((p) => p.left_pct !== null && p.left_pct <= 0 && Date.parse(p.at) > Date.parse(o.now))?.at ?? null;

/** The first weekly reset after `at`, of any account; null with none in the span. */
export const resetAfter = (o: Pick<Outlook, 'by_account'>, at: string): string | null =>
  weekResets(o).find((r) => Date.parse(r.at) > Date.parse(at))?.at ?? null;
