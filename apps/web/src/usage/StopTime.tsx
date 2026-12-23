// In an account's short-window foot, in place of when it resets: when its agents stop, if the window runs out before it resets. The time
// is the daemon's guess (stats.outlook by_account, the read the account's 5-hour history draws from); nothing when it gives none.
import { moveTarget, stopTime, stopWords, windowRead } from '@handline/app-core/usage';
import { useAccountUsage, useAccounts, useOutlook } from '@handline/app-data';
import type { Account } from '@handline/client';
import { clockTime, until } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';

/** The clock is read this often here, so the last minute says so and the line goes soon after the stop, not up to a minute late. */
const TICK_MS = 10_000;

/** The 5-hour foot: "Moves to piotee at 21:36" or "Stops at 21:36", the full sentence with how long on hover; "resets in ..." when the window
 * lasts to its reset. A leaf, so only it re-renders on the clock. */
export function StopFoot({ account: a }: { account: Account }) {
  const now = useNow(TICK_MS);
  const outlook = useOutlook('24h').data;
  const read = windowRead(a.five_hour, a.age_s, now);
  const stop = read.kind === 'pct' ? stopTime({ o: outlook, account: a.name, usedPct: read.pct, now }) : null;
  // Another account a new start would pick takes its agents at the stop; with none, they wait for the reset.
  const room = moveTarget(useAccountUsage().data?.accounts, a);
  const to = useAccounts().data?.accounts.find((x) => x.name === room)?.label ?? room;
  const resets = until(a.five_hour?.resets_at, now);
  if (!stop) return read.kind === 'pct' && resets ? `resets in ${resets}` : '';
  const at = clockTime(stop.at);
  const tone = stop.tone === 'bad' ? 'text-danger' : 'text-warning-text';
  const title = `${stopWords({ to, at })}, in ${stop.left}${resets ? ` · resets in ${resets}` : ''}`;
  return (
    <span title={title} className={`block min-w-0 truncate tabular-nums ${tone}`}>
      {stopWords({ to, at })}
    </span>
  );
}
