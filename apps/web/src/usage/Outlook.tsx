import { APP_LOCALE } from '@handline/app-core/shared';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { shownLeft } from '@handline/app-core/usage';
import { Segmented } from '#src/ui/Segmented.tsx';
// The head of Usage, as the legacy page had it: "Week 43% left" and the accounts' week left together, recorded to now and guessed after
// it (dashed), each account's weekly reset under the axis, and the part lost at the last reset as a bar. Moving over the plot reads a point.
// Every number is the daemon's (stats.outlook); the drawing is the legacy one in this app's tokens.
import { dateTime } from '@handline/app-core/shared';
import {
  axisTicks,
  budgetLeftWords,
  creditsMonthWords,
  creditsThenWords,
  poolRunsOut,
  resetAfter,
  guessLine,
  leftPath,
  lostAtLastReset,
  weekResets,
} from '@handline/app-core/usage';
import type { Outlook as Data } from '@handline/client';
import { useOutlook } from '@handline/app-data';
import { RotateCcw } from 'lucide-react';
import { useState, type PointerEvent } from 'react';
import { usePersisted } from '#src/persist/kv.ts';
import { PlotLegend } from '#src/usage/PlotLegend.tsx';

type Range = Data['range'];
const RANGES: Range[] = ['12h', '24h', '3d', '7d', '14d'];
const W = 560;
const H = 160;

type Labels = Record<string, string>;
const named = (l: Labels, a: string) => l[a] ?? a;
/** "Fri 09:00". */
const resetAt = (at: string) =>
  new Date(at).toLocaleString(APP_LOCALE, { weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

type Lost = { account: string; at: string; pct: number; usd?: number | null } | null;
export function Outlook({ labels }: { labels: Labels }) {
  const [range, setRange] = usePersisted<Range>('usage:range', '7d');
  const q = useOutlook(range);
  const view = q.data && { o: q.data, lost: lostAtLastReset(q.data) };
  return (
    <section aria-label="Week left" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-baseline gap-3">
        <div className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-3">{view && <Readout o={view.o} />}</div>
        <Segmented label="Range" value={range} options={RANGES} word={(r) => r} onChange={setRange} />
      </div>
      {q.isError && <LoadFailed what="Outlook" retry={q.refetch} error={q.error} busy={q.isFetching} />}
      {!view && !q.isError && <div className="h-60 animate-pulse rounded-md bg-surface" />}
      {view && <Plot o={view.o} lost={view.lost} labels={labels} />}
    </section>
  );
}

/** "All accounts · On pace", or when the accounts together run out first, when. */
function Readout({ o }: { o: Data }) {
  // The week left weighted by each account's budget, and that in plan money.
  const recorded = o.past.filter((p) => p.left_pct !== null).at(-1)?.left_pct ?? null;
  const left = o.budget?.left_pct ?? recorded;
  const money = budgetLeftWords(o.budget);
  const out = left === null ? null : poolRunsOut(o);
  const reset = out && resetAfter(o, out);
  const then =
    out && (creditsThenWords((o.budget?.accounts ?? []).map((a) => a.extra)) ?? (reset && `Then wait for reset ${resetAt(reset)}`));
  const credits = creditsMonthWords(o.budget?.extra_spent);
  return (
    <span className="flex flex-wrap items-baseline gap-x-2">
      <strong title={left === null ? undefined : `Week ${shownLeft(left)}% left`} className="text-xl font-semibold text-fg tabular-nums">
        {'All accounts · '}
        {left === null ? 'Week: no reading' : out ? `Runs out before reset · ${resetAt(out)}` : 'On pace'}
      </strong>
      {money && <span className="text-sm text-muted tabular-nums">{money}</span>}
      {then ? (
        <span className="text-sm text-warning tabular-nums">{then}</span>
      ) : (
        credits && <span className="text-sm text-warning tabular-nums">{credits}</span>
      )}
    </span>
  );
}

function Plot({ o, lost, labels }: { o: Data; lost: Lost; labels: Labels }) {
  // The range back from now to the end of the daemon's guess, a week ahead, readings or not: a span with none stays empty.
  const t0 = Date.parse((o.past[0] ?? { at: o.now }).at);
  const t1 = Date.parse((o.future.at(-1) ?? { at: o.now }).at);
  const x = (at: string) => (t1 === t0 ? 0 : ((Date.parse(at) - t0) / (t1 - t0)) * W);
  const pct = (at: string) => (t1 === t0 ? 0 : ((Date.parse(at) - t0) / (t1 - t0)) * 100);
  const y = (p: number) => H - (p / 100) * H;
  const [cursor, setCursor] = useState<number | null>(null);
  const points = [...o.past.map((p) => ({ ...p, guess: false })), ...o.future.map((p) => ({ ...p, guess: true }))].filter(
    (p) => p.left_pct !== null,
  );
  const inSpan = !!lost && Date.parse(lost.at) >= t0 && Date.parse(lost.at) <= t1;
  // A whole week unused is a week just reset with no pace yet: no loss to mark, and a full bar would hide the guess line.
  const marked = inSpan && lost.pct < 99.5 ? lost : null;
  const near =
    cursor === null || !points.length ? null : points.reduce((b, p) => (Math.abs(x(p.at) - cursor) < Math.abs(x(b.at) - cursor) ? p : b));
  const resets = weekResets(o).filter((r) => Date.parse(r.at) >= t0 && Date.parse(r.at) <= t1);
  const path = (pts: Data['past']) =>
    pts
      .filter((p) => p.left_pct !== null)
      .map((p, i) => `${i ? 'L' : 'M'}${x(p.at).toFixed(1)},${y(p.left_pct!).toFixed(1)}`)
      .join(' ');
  const scrub = (e: PointerEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    const x = ((e.clientX - r.left) / (r.width || 1)) * W;
    const clamped = Math.min(W, Math.max(0, x));
    setCursor(clamped);
  };
  const thin = { vectorEffect: 'non-scaling-stroke' } as const;
  // Resets near the pointer (within 2% of the span) are read with the point: which accounts reset then, and when.
  const nearResets =
    cursor === null ? [] : resets.filter((r) => Math.abs(x(r.at) - cursor) <= W * 0.02).sort((a, b) => a.at.localeCompare(b.at));
  return (
    <div className="flex flex-col">
      <div className="relative pl-10">
        <div className="relative" onPointerMove={scrub} onPointerDown={scrub} onPointerLeave={() => setCursor(null)}>
          <svg
            viewBox={`0 0 ${W} ${H}`}
            preserveAspectRatio="none"
            className="h-60 w-full overflow-visible"
            role="img"
            aria-label="Week left, recorded and guessed"
          >
            {[0, 50, 100].map((g) => (
              <line key={g} x1={0} x2={W} y1={y(g)} y2={y(g)} stroke="var(--border)" style={thin} />
            ))}
            {resets.map((r) => (
              <line
                key={`${r.account}${r.at}`}
                x1={x(r.at)}
                x2={x(r.at)}
                y1={0}
                y2={H}
                stroke="var(--muted)"
                strokeDasharray="1 3"
                style={thin}
              />
            ))}
            <path
              d={o.trace?.length ? leftPath({ points: o.trace, from: t0, to: t1, w: W, h: H }) : path(o.past)}
              fill="none"
              stroke="var(--accent)"
              strokeWidth={2}
              style={thin}
            />
            <path d={path(guessLine(o))} fill="none" stroke="var(--accent)" strokeWidth={2} strokeDasharray="5 4" style={thin} />
            <line x1={x(o.now)} x2={x(o.now)} y1={0} y2={H} stroke="var(--fg)" strokeWidth={2} style={thin} />
            {near && <line x1={x(near.at)} x2={x(near.at)} y1={0} y2={H} stroke="var(--muted)" style={thin} />}
          </svg>
          <span className="absolute -top-5 -translate-x-1/2 text-xs text-muted" style={{ left: `${pct(o.now)}%` }}>
            now
          </span>
          {/* The point under the pointer, read beside it at its height: no room is kept for it under the plot. */}
          {near && (
            <span
              aria-live="polite"
              className="pointer-events-none absolute z-10 rounded-md border border-border bg-bg px-2 py-1 text-xs whitespace-nowrap text-fg shadow-popover"
              style={{
                left: `${(x(near.at) / W) * 100}%`,
                top: `${100 - near.left_pct!}%`,
                transform: `translate(${x(near.at) / W > 0.7 ? 'calc(-100% - 8px)' : '8px'}, -50%)`,
              }}
            >
              <span className="block">
                {dateTime(near.at)} · {shownLeft(near.left_pct!)}% left
                {near.guess && <span className="text-muted"> (guess)</span>}
              </span>
              {nearResets.map((r) => (
                <span key={`${r.account}${r.at}`} className="flex items-center gap-1 text-muted">
                  <RotateCcw size={11} className="shrink-0" />
                  {named(labels, r.account)} resets {resetAt(r.at)}
                </span>
              ))}
            </span>
          )}
          {[0, 50, 100].map((g) => (
            <span
              key={g}
              className="absolute -left-10 w-8 -translate-y-1/2 text-right text-xs text-muted tabular-nums"
              style={{ top: `${100 - g}%` }}
            >
              {g}%
            </span>
          ))}
          {marked && (
            <>
              <span
                className="absolute bottom-px w-3 -translate-x-full bg-accent"
                style={{ left: `${pct(marked.at)}%`, height: `${marked.pct}%` }}
              />
              <span
                className="absolute -translate-y-full pr-4 text-right text-xs whitespace-nowrap text-accent"
                style={{ right: `${100 - pct(marked.at)}%`, bottom: `${Math.min(marked.pct, 88)}%` }}
                title={`${named(labels, marked.account)}: ${Math.round(marked.pct)}% unused at reset ${dateTime(marked.at)}`}
              >
                {Math.round(marked.pct)}% unused{marked.usd != null && ` · $${marked.usd.toFixed(2)}`}
              </span>
            </>
          )}
        </div>
        {/* Under the plot: the day ticks, and each account's weekly reset with its time. */}
        <div className="relative mt-2 h-5 text-xs text-muted">
          {axisTicks(t0, t1).map((t) => (
            <span key={t.at} className="absolute -translate-x-1/2" style={{ left: `${((t.at - t0) / (t1 - t0 || 1)) * 100}%` }}>
              {t.label}
            </span>
          ))}
        </div>
      </div>
      <PlotLegend />
    </div>
  );
}
