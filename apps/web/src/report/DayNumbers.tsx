// The three daily numbers over the daily report: decisions asked of the person, the median cost of a finished task and the machines that
// worked, each with its last 30 days and today against the week before (report.numbers).
import { useRead } from '@handline/app-data';
import { usd } from '#src/tools/taskCost.tsx';
import { type Trend, trendVs7d } from '#src/report/trend.ts';

const DAYS = 30;
const TONE = { good: 'text-success', bad: 'text-danger', flat: 'text-muted' } as const;

function Spark({ series }: { series: (number | null)[] }) {
  const w = 96;
  const h = 24;
  const max = Math.max(1, ...series.map((v) => v ?? 0));
  const step = w / Math.max(1, series.length - 1);
  const pts = series.map((v, i) => [i * step, h - 2 - ((v ?? 0) / max) * (h - 4)] as const);
  const last = pts.at(-1);
  return (
    <svg width={w} height={h} className="shrink-0 text-muted" aria-hidden="true">
      <polyline points={pts.map((p) => p.join(',')).join(' ')} fill="none" stroke="currentColor" strokeWidth={1} />
      {last && <circle cx={last[0]} cy={last[1]} r={2} fill="currentColor" />}
    </svg>
  );
}

function Figure({ label, value, series, trend }: { label: string; value: string; series: (number | null)[]; trend: Trend | null }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <span className="text-xs text-muted">{label}</span>
      <span className="flex items-center gap-3">
        <b className="text-2xl tabular-nums">{value}</b>
        <Spark series={series} />
      </span>
      <span className={`text-xs ${trend ? TONE[trend.tone] : 'text-muted'}`}>{trend ? `${trend.arrow} ${trend.words}` : '–'}</span>
    </div>
  );
}

function NumbersLoading() {
  return (
    <div aria-busy="true" aria-label="Loading" className="grid animate-pulse grid-cols-3 gap-6 motion-reduce:animate-none">
      {[0, 1, 2].map((i) => (
        <div key={i} className="flex flex-col gap-1.5">
          <span className="h-3 w-20 rounded-sm bg-border" />
          <span className="h-7 w-32 rounded-sm bg-border" />
          <span className="h-3 w-16 rounded-sm bg-border/60" />
        </div>
      ))}
    </div>
  );
}

export function DayNumbers() {
  const r = useRead('report.numbers', { days: DAYS }).data;
  if (!r) return <NumbersLoading />;
  const asked = r.days.map((d) => d.decisions);
  const cost = r.days.map((d) => d.median_usd);
  const machines = r.days.map((d) => d.machines);
  const today = r.days.at(-1);
  return (
    <div className="grid grid-cols-3 gap-6">
      <Figure label="Asked today" value={String(today?.decisions ?? 0)} series={asked} trend={trendVs7d(asked, { lowerIsBetter: true })} />
      <Figure
        label="Per finished task"
        value={today?.median_usd == null ? '–' : usd(today.median_usd)}
        series={cost}
        trend={trendVs7d(cost, { lowerIsBetter: true })}
      />
      <Figure
        label="Devices worked"
        value={`${today?.machines ?? 0}/${r.working_machines}`}
        series={machines}
        trend={trendVs7d(machines, { lowerIsBetter: false })}
      />
    </div>
  );
}
