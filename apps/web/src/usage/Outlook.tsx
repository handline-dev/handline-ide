import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { shownLeft } from '@handline/app-core/usage';
import { Segmented } from '#src/ui/Segmented.tsx';
// The head of Usage, as the legacy page had it: "Week 43% left" and the accounts' week left together, recorded to now and guessed after
// it (dashed), each account's weekly reset under the axis, and what goes unused at a reset as an outlined box on its line. Every number is the daemon's (stats.outlook); the drawing is the legacy one in this app's tokens.
import {
  budgetLeftWords,
  creditsMonthWords,
  creditsThenWords,
  poolRunsOut,
  resetAfter,
  guessLine,
  unusedAtResets,
  weekResets,
} from '@handline/app-core/usage';
import { usePace } from '#src/usage/usePace.ts';
import type { Outlook as Data } from '@handline/client';
import { useOutlook } from '@handline/app-data';
import { usePersisted } from '#src/persist/kv.ts';
import { dayClock } from '#src/usage/clock.ts';
import { LeftPlot } from '#src/usage/LeftPlot.tsx';
import { PlotLegend } from '#src/usage/PlotLegend.tsx';
import type { ReactNode } from 'react';

type Range = Data['range'];
const RANGES: Range[] = ['12h', '24h', '3d', '7d', '14d'];

type Labels = Record<string, string>;
const named = (l: Labels, a: string) => l[a] ?? a;
const levelOf = (p: Data['past'][number]) => ({ at: p.at, left: p.left_pct });

type Unused = ReturnType<typeof unusedAtResets>;
export function Outlook({ labels }: { labels: Labels }) {
  const [range, setRange] = usePersisted<Range>('usage:range', '7d');
  const q = useOutlook(range);
  const view = q.data && { o: q.data, unused: unusedAtResets(q.data) };
  return (
    <section aria-label="Week left" className="flex flex-col gap-3">
      {/* Two lines always, each cut short rather than wrapped, so the graph under them never moves when the read lands. */}
      {view ? (
        <Readout
          o={view.o}
          unused={view.unused.sum}
          range={<Segmented label="Range" value={range} options={RANGES} word={(r) => r} onChange={setRange} />}
        />
      ) : (
        <div className={`flex flex-col ${q.isError ? '[&>*>span]:invisible' : ''}`}>
          <div className="flex h-7 items-center justify-between gap-3">
            <span className="h-5 w-64 min-w-0 shrink animate-pulse rounded-sm bg-surface" />
            <Segmented label="Range" value={range} options={RANGES} word={(r) => r} onChange={setRange} />
          </div>
          <span className="flex h-5 items-center">
            <span className="h-3 w-48 animate-pulse rounded-sm bg-surface" />
          </span>
        </div>
      )}
      {q.isError && <LoadFailed what="Outlook" retry={q.refetch} error={q.error} busy={q.isFetching} />}
      {view ? <Plot o={view.o} marks={view.unused.marks} labels={labels} /> : !q.isError && <PlotFrame />}
    </section>
  );
}

const usd = (n: number) => `$${n.toFixed(2)}`;

/** "All accounts · 8% behind pace", and when the accounts together run out first, when; else what goes unused at the resets. */
function Readout({ o, unused, range }: { o: Data; unused: Unused['sum']; range: ReactNode }) {
  // The week left weighted by each account's budget, and that in plan money.
  const recorded = o.past.filter((p) => p.left_pct !== null).at(-1)?.left_pct ?? null;
  const left = o.budget?.left_pct ?? recorded;
  const money = budgetLeftWords(o.budget);
  const out = left === null ? null : poolRunsOut(o);
  const reset = out && resetAfter(o, out);
  const then =
    out && (creditsThenWords((o.budget?.accounts ?? []).map((a) => a.extra)) ?? (reset && `Then wait for reset ${dayClock(reset)}`));
  const credits = creditsMonthWords(o.budget?.extra_spent);
  const pace = usePace();
  const next = then ?? credits;
  const lost = !out && unused ? `${usd(unused.usd)} goes unused ${unused.several ? 'by' : 'at reset'} ${dayClock(unused.at)}` : null;
  const line2 = [money, next, lost].filter(Boolean).join(' · ');
  return (
    <div className="flex min-w-0 flex-col">
      <div className="flex h-7 items-center justify-between gap-3">
        <strong
          title={left === null ? undefined : `Week ${shownLeft(left)}% left`}
          className="min-w-0 truncate text-xl font-semibold text-fg tabular-nums"
        >
          {'All accounts · '}
          {left === null || pace === null ? (
            'Week: no reading'
          ) : (
            <span className={pace.ahead ? 'text-warning' : undefined}>{pace.text}</span>
          )}
          {left !== null && out && <span className="text-warning">{` · runs out ${dayClock(out)}`}</span>}
        </strong>
        {range}
      </div>
      <span title={line2 || undefined} className="h-5 truncate text-sm text-muted tabular-nums">
        {money}
        {money && next && ' · '}
        {next && <span className="text-warning">{next}</span>}
        {(money || next) && lost && ' · '}
        {lost && <span className="text-fg">{lost}</span>}
      </span>
    </div>
  );
}

/** Past this share of the plot's width a mark's words go on its left, where there is room. */
const WORDS_LEFT_FROM = 80;

function Plot({ o, marks, labels }: { o: Data; marks: Unused['marks']; labels: Labels }) {
  // The range back from now to the end of the daemon's guess, a week ahead, readings or not: a span with none stays empty.
  const from = Date.parse((o.past[0] ?? { at: o.now }).at);
  const to = Date.parse((o.future.at(-1) ?? { at: o.now }).at);
  const past = o.past.map(levelOf);
  const shown = marks.filter((m) => Date.parse(m.at) >= from && Date.parse(m.at) <= to);
  return (
    <div className="flex flex-col">
      <LeftPlot
        label="Week left, recorded and guessed"
        height="h-60"
        from={from}
        to={to}
        now={o.now}
        line={o.trace?.length ? o.trace : past}
        read={past}
        guess={guessLine(o).map(levelOf)}
        resets={weekResets(o).map((r) => ({ at: r.at, read: `${named(labels, r.account)} resets ${dayClock(r.at)}` }))}
      >
        {shown.map((m) => {
          const left = ((Date.parse(m.at) - from) / Math.max(1, to - from)) * 100;
          const onLeft = left > WORDS_LEFT_FROM;
          const hover = `${named(labels, m.account)} · resets ${dayClock(m.at)}`;
          return (
            <span
              key={`${m.account}-${m.at}`}
              className="absolute -translate-x-1/2"
              style={{ left: `${left}%`, bottom: `${m.top - m.height}%`, height: `${m.height}%` }}
            >
              <span title={hover} className="absolute inset-y-0 left-0 w-1.5 -translate-x-1/2 border border-accent bg-bg" />
              <span
                title={hover}
                className={`absolute top-1/2 -translate-y-1/2 text-xs whitespace-nowrap text-accent tabular-nums ${onLeft ? 'right-2' : 'left-2'}`}
              >
                {`${usd(m.usd)} unused`}
              </span>
            </span>
          );
        })}
      </LeftPlot>
      <PlotLegend />
    </div>
  );
}

/** The graph before its read: the gridlines, the axis's room and the legend in place, so only the lines and words arrive later. */
function PlotFrame() {
  return (
    <div className="flex flex-col" aria-busy="true">
      <LeftPlot label="Week left, loading" height="h-60" frame from={0} to={1} now="" line={[]} guess={[]} resets={[]} />
      <PlotLegend />
    </div>
  );
}
