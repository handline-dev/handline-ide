// The four daily numbers over the daily report: how long work waited on the person, their visits that answered, the median cost of a
// finished task and the machines that worked, each with its last 30 days and today against the week before (report.numbers).
import { useRead } from '@handline/app-data';
import type { NumbersDay } from '@handline/client';
import { usd } from '#src/tools/taskCost.tsx';
import { type Trend, trendVs7d } from '#src/report/trend.ts';

const DAYS = 30;
const TONE = { good: 'text-success', bad: 'text-danger', flat: 'text-muted' } as const;
/** Four in a row where they fit, two by two below. */
const GRID = 'grid grid-cols-2 gap-6 @2xl:grid-cols-4';

/** Seconds, short: 9m (1m at least) under an hour, else 2h 5m; null is –. */
export const duration = (s: number | null | undefined) => {
  if (s == null) return '–';
  const m = Math.max(1, Math.round(s / 60));
  return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${m % 60}m`;
};

function Spark({ series }: { series: (number | null)[] }) {
  const w = 64;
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

type FigureProps = { label: string; value: string; series: (number | null)[]; trend: Trend | null; title?: string };

function Figure({ label, value, series, trend, title }: FigureProps) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5" title={title}>
      <span className="text-xs text-muted">{label}</span>
      <span className="flex items-center gap-3">
        <b className="text-2xl whitespace-nowrap tabular-nums">{value}</b>
        <Spark series={series} />
      </span>
      <span className={`text-xs ${trend ? TONE[trend.tone] : 'text-muted'}`}>{trend ? `${trend.arrow} ${trend.words}` : '–'}</span>
    </div>
  );
}

function NumbersLoading() {
  return (
    <div aria-busy="true" aria-label="Loading" className={`${GRID} animate-pulse motion-reduce:animate-none`}>
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="flex flex-col gap-1.5">
          <span className="h-3 w-20 rounded-sm bg-border" />
          <span className="h-7 w-28 rounded-sm bg-border" />
          <span className="h-3 w-16 rounded-sm bg-border/60" />
        </div>
      ))}
    </div>
  );
}

export function DayNumbers() {
  const r = useRead('report.numbers', { days: DAYS }).data;
  return <div className="@container">{r ? <Figures r={r} /> : <NumbersLoading />}</div>;
}

const waitsTitle = (d: NumbersDay) =>
  `${d.waits_in_visit.count} answered while you were in · ${duration(d.waits_in_visit.median_s)}\n${d.waits_later.count} waited for your next visit · ${duration(d.waits_later.median_s)}`; // copy-ok: the agreed hover words

function Figures({ r }: { r: NonNullable<ReturnType<typeof useRead<'report.numbers'>>['data']> }) {
  const waits = r.days.map((d) => d.wait_median_s);
  const visits = r.days.map((d) => (d.visits.count ? d.visits.median_s : null));
  const cost = r.days.map((d) => d.median_usd);
  const machines = r.days.map((d) => d.machines);
  const today = r.days.at(-1);
  return (
    <div className={GRID}>
      <Figure
        label="Waited on you"
        value={duration(today?.wait_median_s)}
        series={waits}
        trend={trendVs7d(waits, { lowerIsBetter: true })}
        title={today && waitsTitle(today)}
      />
      <Figure
        label="Your visits"
        value={today?.visits.count ? `${today.visits.count} × ${duration(today.visits.median_s)}` : '0'}
        series={visits}
        trend={trendVs7d(visits, { lowerIsBetter: true })}
      />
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
