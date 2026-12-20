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
      <div className="flex flex-wrap items-baseline gap-3">
        <div className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-3">
          {view && <Readout o={view.o} unused={view.unused.sum} />}
        </div>
        <Segmented label="Range" value={range} options={RANGES} word={(r) => r} onChange={setRange} />
      </div>
      {q.isError && <LoadFailed what="Outlook" retry={q.refetch} error={q.error} busy={q.isFetching} />}
      {!view && !q.isError && <div className="h-60 animate-pulse rounded-md bg-surface" />}
      {view && <Plot o={view.o} marks={view.unused.marks} labels={labels} />}
    </section>
  );
}

const usd = (n: number) => `$${n.toFixed(2)}`;

/** "All accounts · 8% behind pace", and when the accounts together run out first, when; else what goes unused at the resets. */
function Readout({ o, unused }: { o: Data; unused: Unused['sum'] }) {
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
  return (
    <span className="flex flex-wrap items-baseline gap-x-2">
      <strong title={left === null ? undefined : `Week ${shownLeft(left)}% left`} className="text-xl font-semibold text-fg tabular-nums">
        {'All accounts · '}
        {left === null || pace === null ? 'Week: no reading' : <span className={pace.ahead ? 'text-warning' : undefined}>{pace.text}</span>}
        {left !== null && out && <span className="text-warning">{` · runs out ${dayClock(out)}`}</span>}
      </strong>
      {money && <span className="text-sm text-muted tabular-nums">{money}</span>}
      {then ? (
        <span className="text-sm text-warning tabular-nums">{then}</span>
      ) : (
        credits && <span className="text-sm text-warning tabular-nums">{credits}</span>
      )}
      {!out && unused && (
        <span className="basis-full text-sm text-fg tabular-nums">
          {`${usd(unused.usd)} goes unused ${unused.several ? 'by' : 'at reset'} ${dayClock(unused.at)}`}
        </span>
      )}
    </span>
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
