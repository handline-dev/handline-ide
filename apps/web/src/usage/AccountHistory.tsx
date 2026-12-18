// An opened account's usage: what is left of its 5-hour window and of its week, recorded to now and guessed after it (stats.outlook
// by_account). An account with no 5-hour limit shows its week alone.
import { accountPlot, type Verdict } from '@handline/app-core/usage';
import { useOutlook, useRead } from '@handline/app-data';
import type { Outlook } from '@handline/client';
import { clockOf, dayClock } from '#src/usage/clock.ts';
import { LeftPlot } from '#src/usage/LeftPlot.tsx';

const WINDOWS = {
  '5h': { word: '5-hour', time: clockOf },
  '7d': { word: 'Week', time: dayClock },
} as const;

function VerdictWords({ v, time, amber }: { v: Verdict; time: (iso: string) => string; amber: boolean }) {
  if (!v) return null;
  if (v.kind === 'pace') return ' · On pace';
  return <span className={amber ? 'text-warning' : undefined}>{` · Runs out ${time(v.at)}`}</span>;
}

function History({ o, account, window }: { o: Outlook; account: string; window: '5h' | '7d' }) {
  const mine = o.by_account?.find((b) => b.account === account);
  const weekShort = useRead('daemon.status', {}).data?.week_short ?? false;
  const plot = mine && accountPlot({ account: mine, window, now: o.now });
  if (!plot) return null;
  const { word, time } = WINDOWS[window];
  // The week's run-out is a plain fact unless the accounts together run short, as its bar's colour.
  return (
    <figure className="flex min-w-0 flex-col gap-6">
      <figcaption className="text-sm font-medium text-fg tabular-nums">
        {word}
        <VerdictWords v={plot.verdict} time={time} amber={window === '7d' && weekShort} />
      </figcaption>
      <LeftPlot
        label={`${word} left, recorded and guessed`}
        height="h-40"
        from={plot.from}
        to={plot.to}
        now={o.now}
        line={plot.line}
        read={plot.read}
        guess={plot.guess}
        resets={plot.resets.map((at) => ({ at, top: plot.named.includes(at) ? time(at) : undefined }))}
      />
    </figure>
  );
}

export function AccountHistory({ account }: { account: string }) {
  const dayRead = useOutlook('24h');
  const weekRead = useOutlook('7d');
  if (dayRead.isPending || weekRead.isPending) return <div className="h-56 animate-pulse rounded-md bg-surface" />;
  const [day, week] = [dayRead.data, weekRead.data];
  const five = day?.by_account?.find((b) => b.account === account)?.five_hour;
  return (
    <div className="@container">
      <div className={`grid gap-x-8 gap-y-4 ${five ? '@2xl:grid-cols-2' : ''}`}>
        {day && <History o={day} account={account} window="5h" />}
        {week && <History o={week} account={account} window="7d" />}
      </div>
    </div>
  );
}
