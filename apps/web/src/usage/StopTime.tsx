// In an account's short-window foot, in place of when it resets: when its agents stop, if the window runs out before it resets. The time
// is the daemon's guess (stats.outlook by_account, the read the account's 5-hour history draws from); nothing when it gives none.
import { stopTime, windowRead } from '@handline/app-core/usage';
import { useAccountUsage, useAccounts, useOutlook } from '@handline/app-data';
import type { Account } from '@handline/client';
import { ArrowRight } from 'lucide-react';
import { clockOf } from '#src/usage/clock.ts';
import { until } from '#src/usage/UsageBar.tsx';
import { useNow } from '@handline/app-react';

/** The clock is read this often here, so the last minute says so and the line goes soon after the stop, not up to a minute late. */
const TICK_MS = 10_000;

/** The 5-hour foot: "-> piotee 21:36" (the arrow an icon) or "Stops 21:36", the full sentence on hover; "resets in ..." when the window
 * lasts to its reset. A leaf, so only it re-renders on the clock. */
export function StopFoot({ account: a }: { account: Account }) {
  const now = useNow(TICK_MS);
  const outlook = useOutlook('24h').data;
  const read = windowRead(a.five_hour, a.age_s, now);
  const stop = read.kind === 'pct' ? stopTime({ o: outlook, account: a.name, usedPct: read.pct, now }) : null;
  // Another account a new start would pick takes its agents at the stop; with none, they wait for the reset.
  const room = useAccountUsage().data?.accounts.find(
    (u) => u.name !== a.name && u.vendor === a.vendor && (!u.not_picked || u.not_picked.kind === 'unfit'),
  );
  const to = useAccounts().data?.accounts.find((x) => x.name === room?.name)?.label ?? room?.name;
  const resets = until(a.five_hour?.resets_at ?? null, now);
  if (!stop) return read.kind === 'pct' && resets ? `resets in ${resets}` : '';
  const at = clockOf(stop.at);
  const tone = stop.tone === 'bad' ? 'text-danger' : 'text-warning-text';
  const title = `${to ? `Moves to ${to}` : 'Stops'} at ${at}, in ${stop.left}${resets ? ` · resets in ${resets}` : ''}`;
  return (
    <span title={title} className={`flex min-w-0 items-center gap-0.5 tabular-nums ${to ? '' : tone}`}>
      {to && <ArrowRight size={12} aria-label="Moves to" className={`shrink-0 ${tone}`} />}
      <span className="min-w-0 truncate">{to ? `${to} ${at}` : `Stops ${at}`}</span>
    </span>
  );
}
