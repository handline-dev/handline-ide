// An agent page's Spend: this week's money at list prices (spend.week), and a bar for each day from Monday (stats.outlook's cost per day).
import { count, usd } from '@handline/app-core/shared';
import { useOutlook, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { CircleDollarSign } from 'lucide-react';
import { Section } from '#src/settings/RegistryRow.tsx';

const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
const DAY_S = 86_400;

/** The week's dates from its start, which is midnight in the daemon's zone: 13.5 hours on, the UTC date is that day's in every zone
 *  from UTC-10 to UTC+13.5. */
const datesFrom = (since: number) => DAYS.map((_, i) => new Date((since + i * DAY_S + 13.5 * 3600) * 1000).toISOString().slice(0, 10));

export function SpendWeek({ agent }: { agent: string }) {
  const w = useRead('spend.week', {}).data;
  const days = useOutlook('7d').data?.cost_per_day;
  const now = useNow(60_000);
  if (!w) return null;
  const mine = w.agents.find((a) => a.agent === agent);
  const median = typeof mine?.median_task_usd === 'number' && mine.median_task_usd > 0 ? mine.median_task_usd : null;
  const cost = datesFrom(w.since).map((date) => days?.find((d) => d.day === date)?.agents[agent] ?? 0);
  const top = Math.max(0.01, ...cost);
  const today = Math.floor((now / 1000 - w.since) / DAY_S);
  return (
    <Section title="Spend" icon={<CircleDollarSign size={16} />}>
      <div className="flex flex-col gap-4 px-4 py-4">
        <div className="flex items-baseline gap-3">
          <span className="font-semibold tabular-nums text-fg">{usd(mine?.usd ?? 0)}</span>
          <span className="text-sm text-muted">this week at list prices</span>
          <span className="ml-auto text-sm text-muted tabular-nums">
            {[count(mine?.tasks_done ?? 0, 'task'), median != null && `median ${usd(median)}`].filter(Boolean).join(' · ')}
          </span>
        </div>
        <div className="flex gap-2" role="group" aria-label="Spend each day this week">
          {DAYS.map((name, i) => (
            <div key={name} className="flex min-w-0 flex-1 flex-col items-center gap-1 text-xs tabular-nums">
              <span className="h-4 text-muted">{cost[i] ? usd(cost[i]) : ''}</span>
              <span className="flex h-16 w-full items-end border-b border-border">
                <span className="w-full rounded-t-sm bg-series-1" style={{ height: `${((cost[i] ?? 0) / top) * 100}%` }} />
              </span>
              <span className={i === today ? 'font-medium text-fg' : 'text-muted'}>{i === today ? 'Today' : name}</span>
            </div>
          ))}
        </div>
      </div>
    </Section>
  );
}
