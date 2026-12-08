// Under an account's 5-hour gauge: when its agents stop, if the window runs out before it resets. The time is the daemon's guess
// (stats.outlook by_account, the read the account's 5-hour history draws from); nothing is shown when it gives none.
import { APP_LOCALE } from '@handline/app-core/shared';
import { stopTime, windowRead } from '@handline/app-core/usage';
import { useAccountUsage, useAccounts, useOutlook } from '@handline/app-data';
import type { Account } from '@handline/client';
import { useNow } from '#src/format/time.ts';

/** "17:40", on the 24-hour clock whatever the locale, as the reset times of the Outlook graph. */
const clockOf = (iso: string) => new Date(iso).toLocaleTimeString(APP_LOCALE, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

/** The clock is read this often here, so the last minute says so and the line goes soon after the stop, not up to a minute late. */
const TICK_MS = 10_000;

export function StopTime({ account: a }: { account: Account }) {
  const now = useNow(TICK_MS);
  const outlook = useOutlook('24h').data;
  const read = windowRead(a.five_hour, a.age_s, now);
  const stop = read.kind === 'pct' ? stopTime({ o: outlook, account: a.name, usedPct: read.pct, now }) : null;
  // Another account a new start would pick takes its agents at the stop; with none, they wait for the reset.
  const room = useAccountUsage().data?.accounts.find((u) => u.name !== a.name && (!u.not_picked || u.not_picked.kind === 'unfit'));
  const to = useAccounts().data?.accounts.find((x) => x.name === room?.name)?.label ?? room?.name;
  if (!stop) return null;
  return (
    <span className={`mt-1 block text-xs ${stop.tone === 'bad' ? 'text-danger' : 'text-warning'}`}>
      {`agents ${to ? `move to ${to}` : 'stop'} at ${clockOf(stop.at)} at this rate (in ${stop.left})`}
    </span>
  );
}
