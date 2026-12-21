// How far the accounts' week is behind an even pace, in points. Pure: the caller passes the time.
import type { Account } from '@handline/client';

const WEEK_MS = 7 * 86400_000;

/** Within this many points either way the week reads On pace. */
const ON_PACE_POINTS = 5;

/** Used percent minus the share of the week gone, per account with a current week reading, averaged by weekly budget (equal weights
 *  when none has one), rounded. A logged-out account or one with no current reading is left out; null when none is left. */
function pacePoints(
  accounts: Pick<Account, 'name' | 'login_state' | 'weekly'>[],
  weekUsd: Map<string, number>,
  now: number,
): number | null {
  const rows = accounts.flatMap((a) => {
    const w = a.weekly;
    if (a.login_state === 'needs_login' || !w?.resets_at) return [];
    const left = Date.parse(w.resets_at) - now;
    if (!(left > 0)) return [];
    const gone = Math.min(100, Math.max(0, (1 - left / WEEK_MS) * 100));
    return [{ points: w.used_pct - gone, weight: weekUsd.get(a.name) ?? 0 }];
  });
  if (!rows.length) return null;
  const total = rows.reduce((s, r) => s + r.weight, 0);
  const sum = rows.reduce((s, r) => s + r.points * (total > 0 ? r.weight : 1), 0);
  return Math.round(sum / (total > 0 ? total : rows.length));
}

/** `worse` orders two of them: the higher one is the one to show where there is room for one. */
export type Pace = { text: string; ahead: boolean; worse: number };

/** The accounts' pace in words: "12% ahead" or "8% behind pace" past ON_PACE_POINTS either way, else "On pace"; null with no reading. */
export function paceWords(...args: Parameters<typeof pacePoints>): Pace | null {
  const points = pacePoints(...args);
  if (points === null) return null;
  if (points > ON_PACE_POINTS) return { text: aheadWords(points), ahead: true, worse: 100 + points };
  return points < -ON_PACE_POINTS ? { text: `${-points}% behind pace`, ahead: false, worse: -points } : ON_PACE;
}

const ON_PACE: Pace = { text: 'On pace', ahead: false, worse: 0 };
const RUNS_SHORT = 1000;
export const RUNS_SHORT_TEXT = 'Runs short';

/** One tool's word, after its guess: how far ahead past the on-pace band; else Runs short when its week runs out before it resets; behind
 *  pace only beside a loss the graph marks; else On pace. */
export function toolPace({ words, short, loses }: { words: Pace | null; short: boolean; loses: boolean }): Pace | null {
  if (words?.ahead) return short ? { ...words, worse: RUNS_SHORT } : words;
  if (short) return { text: RUNS_SHORT_TEXT, ahead: true, worse: RUNS_SHORT };
  return words && !loses ? ON_PACE : words;
}

/** The word of the tool in the worse state, its name in front when there are several and they are not all on pace; null with none read. */
export function worstPace(tools: readonly { name: string; pace: Pace | null }[]): Pace | null {
  const read = tools.flatMap((t) => (t.pace ? [{ name: t.name, pace: t.pace }] : []));
  if (!read.length) return null;
  const worst = read.reduce((a, b) => (b.pace.worse > a.pace.worse ? b : a));
  const same = read.length === tools.length && read.every((t) => t.pace.worse === 0);
  return tools.length > 1 && !same ? { ...worst.pace, text: `${worst.name} · ${worst.pace.text}` } : worst.pace;
}

const aheadWords = (points: number) => `${points}% ahead`;

/** One account's lead over its weekly pace line in words, past ON_PACE_POINTS ahead; else null. */
export function accountAhead(pace: { used_pct: number; line_pct: number } | null | undefined): string | null {
  const points = pace ? Math.round(pace.used_pct - pace.line_pct) : 0;
  return points > ON_PACE_POINTS ? aheadWords(points) : null;
}
