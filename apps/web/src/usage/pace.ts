// How far the accounts' week is behind or ahead of an even pace, in points. Pure: the caller passes the time.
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

/** The accounts' pace in words: "8% behind pace", "8% ahead of pace", or "On pace" within ON_PACE_POINTS; null with no reading. */
export function paceWords(...args: Parameters<typeof pacePoints>): string | null {
  const points = pacePoints(...args);
  if (points === null) return null;
  if (Math.abs(points) <= ON_PACE_POINTS) return 'On pace';
  return points < 0 ? `${-points}% behind pace` : `${points}% ahead of pace`;
}
