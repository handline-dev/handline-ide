// One window of an account as its chart draws it: the span, the recorded line, the guess after it, the resets and the verdict over it. Pure.
import type { Outlook } from '@handline/client';
import { resetMarks, type Point } from '#src/usage-lines.ts';

type AccountOutlook = NonNullable<Outlook['by_account']>[number];
type Known = { at: string; left: number };

const HOUR = 3_600_000;
const WINDOWS = {
  '5h': { back: 24 * HOUR, period: 5 * HOUR, left: 'five_left', trace: 'five_trace', out: 'five_runs_out_at' },
  '7d': { back: 7 * 24 * HOUR, period: 0, left: 'week_left', trace: 'week_trace', out: 'week_runs_out_at' },
} as const;
/** How far ahead a 5-hour chart goes when no reset is known. */
const FIVE_AHEAD = 8 * HOUR;

/** `null`: nothing to say (no reading, or it ends first); else it lasts to its reset, or runs out `at`. */
export type Verdict = { kind: 'pace' } | { kind: 'out'; at: string } | null;

export interface AccountPlot {
  from: number;
  to: number;
  line: Point[];
  /** What was read at even times, for the pointer: the line leaves out points a flat part does not need. */
  read: Point[];
  guess: Known[];
  /** The past resets and the next one, the ones named over the chart. */
  named: string[];
  resets: string[];
  verdict: Verdict;
}

/** The percent per millisecond the guess goes at: the steepest fall between two of its points, since one across a reset looks slower; with
 *  none (a window emptied between two points), a point's fall from its window's start. */
function paceOf({ now, left, ahead, resets }: { now: number; left: number; ahead: Known[]; resets: number[] }): number {
  const falls = (a: Known, b: Known | undefined) => (b && b.left > 0 ? (a.left - b.left) / (Date.parse(b.at) - Date.parse(a.at)) : 0);
  const steepest = Math.max(0, ...ahead.map((p, i) => falls(p, ahead[i + 1])));
  if (steepest > 0) return steepest;
  const starts = [{ at: now, full: left }, ...resets.map((at) => ({ at, full: 100 }))];
  const steps = ahead.map((p) => {
    const start = starts.filter((x) => x.at < Date.parse(p.at)).at(-1);
    return start && p.left > 0 ? (start.full - p.left) / (Date.parse(p.at) - start.at) : 0;
  });
  return Math.max(0, ...steps);
}

/** The daemon's guess points are hours apart, so a 5-hour line drawn through them would slant at a reset and miss where it runs out:
 *  the guess is those points with the corners between them, at the pace they go (0: only straight up at each reset). */
function guessWithCorners({
  pace,
  now,
  left,
  ahead,
  resets,
  to,
}: {
  pace: number;
  now: number;
  left: number;
  ahead: Known[];
  resets: number[];
  to: number;
}): Known[] {
  // A first point above what was last read: the window started again since, unread, and the guess counts from its new level.
  const first = ahead.find((p) => Date.parse(p.at) < (resets[0] ?? to));
  const renewed = first && first.left > left ? Math.min(100, first.left + pace * (Date.parse(first.at) - now)) : left;
  const spans = [now, ...resets].map((start, i) => {
    const end = resets[i] ?? to;
    return { start, end, full: i ? 100 : renewed, inside: ahead.filter((p) => Date.parse(p.at) > start && Date.parse(p.at) < end) };
  });
  const at = (t: number) => new Date(t).toISOString();
  return spans.flatMap(({ start, end, full, inside }) => {
    const empty = pace > 0 ? start + full / pace : Infinity;
    const last = Math.min(inside.at(-1)?.left ?? 100, Math.max(0, full - pace * (end - start)));
    const corner = empty > start && empty < end ? [{ at: at(empty), left: 0 }] : [];
    const points = [...inside, ...corner].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
    return [{ at: at(start), left: full }, ...points, { at: at(end), left: last }];
  });
}

/** `account`'s chart of `window`; null when it has no such limit. */
export function accountPlot({ account, window, now }: { account: AccountOutlook; window: '5h' | '7d'; now: string }): AccountPlot | null {
  if (window === '5h' && !account.five_hour) return null;
  const w = WINDOWS[window];
  const t = Date.parse(now);
  const from = t - w.back;
  const runsOut = account[w.out];
  const points = account.future.flatMap((p) => {
    const left = p[w.left];
    return left === null ? [] : [{ at: p.at, left }];
  });
  // A week's points are drawn as given (below), so the moment it runs out is one of them.
  const out = window === '7d' && runsOut && Date.parse(runsOut) > t ? [{ at: runsOut, left: 0 }] : [];
  const ahead = [...points, ...out].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  const end = account.future.length ? Date.parse(account.future.at(-1)!.at) : t + WINDOWS['7d'].back;
  const next = account.resets.find((r) => r.window === window && Date.parse(r.at) > t)?.at;
  const to = window === '7d' ? end : Math.min(end, next ? Date.parse(next) + w.period : t + FIVE_AHEAD);
  const resets = resetMarks({ resets: account.resets, window, from, to }).filter((at) => Date.parse(at) < to);
  const line = account[w.trace];
  const left = line.at(-1)?.left ?? null;
  const known = left !== null && ahead.length > 0;
  // With no 5-hour window open the daemon guesses the next to start in a period, and lists no reset for it.
  const opens = t + w.period;
  const idle = window === '5h' && !next && ahead.some((p) => p.left > 0 && Date.parse(p.at) > opens);
  const starts = idle ? [opens] : resets.map((r) => Date.parse(r)).filter((r) => r > t);
  // A week has no pace of its own: it stays level until the accounts spend it, then falls, so its points are drawn as given.
  const pace = known && window === '5h' ? paceOf({ now: t, left, ahead, resets: starts }) : 0;
  const guess = known ? guessWithCorners({ pace, now: t, left, ahead, resets: starts, to }) : [];
  const emptied = guess.some((p) => p.left <= 0 && Date.parse(p.at) < (starts[0] ?? Infinity));
  const onPace: Verdict = known && !emptied ? { kind: 'pace' } : null;
  return {
    from,
    to,
    line,
    read: account.past.map((p) => ({ at: p.at, left: p[w.left] })),
    guess,
    resets,
    named: resets.filter((at) => Date.parse(at) <= t || at === next),
    verdict: known && runsOut ? { kind: 'out', at: runsOut } : onPace,
  };
}

/** About what a character of the labels' size takes, and the room kept between two, in pixels. */
const CHAR = 6.8;
const GAP = 4;

/** Where the words over a chart `width` pixels wide go: `now` at its place, the next mark moved right of it when they would touch, then the
 *  past ones newest first, each left out where it would touch one already placed. `x` is a label's middle. */
export function topLabels({
  marks,
  now,
  from,
  to,
  width,
}: {
  marks: readonly { at: string; text: string }[];
  now: number;
  from: number;
  to: number;
  width: number;
}): { text: string; x: number; now?: true }[] {
  if (!width) return [];
  const px = (t: number) => ((t - from) / Math.max(1, to - from)) * width;
  const half = (text: string) => (text.length * CHAR) / 2;
  const word = { text: 'now', x: px(now), now: true as const };
  const placed: { text: string; x: number; now?: true }[] = [word];
  const order = [...marks].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  const next = order.filter((m) => Date.parse(m.at) > now).at(-1);
  if (next) {
    const beside = word.x + half(word.text) + GAP + half(next.text);
    const inside = Math.min(px(Date.parse(next.at)), width - half(next.text));
    placed.push({ text: next.text, x: Math.max(inside, beside) });
  }
  for (const m of order.filter((o) => Date.parse(o.at) <= now)) {
    const x = px(Date.parse(m.at));
    if (placed.every((p) => Math.abs(p.x - x) >= half(p.text) + half(m.text) + GAP)) placed.push({ text: m.text, x });
  }
  return placed;
}
