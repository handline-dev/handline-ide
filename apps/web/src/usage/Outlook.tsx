import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { shownLeft } from '@handline/app-core/usage';
import { Segmented } from '#src/ui/Segmented.tsx';
// The head of Usage, as the legacy page had it: "Week 43% left" and the accounts' week left together, recorded to now and guessed after
// it (dashed), each account's weekly reset under the axis, and the part lost at the last reset as a bar. Moving over the plot reads a point.
// Every number is the daemon's (stats.outlook); the drawing is the legacy one in this app's tokens.
import { dateTime } from '@handline/app-core/shared';
import {
  budgetLeftWords,
  creditsMonthWords,
  creditsThenWords,
  poolRunsOut,
  resetAfter,
  guessLine,
  lostAtLastReset,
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

/** "All accounts · 8% behind pace", and when the accounts together run out first, when. */
function Readout({ o }: { o: Data }) {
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
        {left === null || pace === null ? 'Week: no reading' : pace}
        {left !== null && out && <span className="text-warning">{` · runs out ${dayClock(out)}`}</span>}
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

/** A guessed amount at a reset still to come is left then; one at a reset already passed went unused. */
const lostWord = (at: string, now: string) => (Date.parse(at) > Date.parse(now) ? 'left at reset' : 'unused at reset');

function Plot({ o, lost, labels }: { o: Data; lost: Lost; labels: Labels }) {
  // The range back from now to the end of the daemon's guess, a week ahead, readings or not: a span with none stays empty.
  const from = Date.parse((o.past[0] ?? { at: o.now }).at);
  const to = Date.parse((o.future.at(-1) ?? { at: o.now }).at);
  const past = o.past.map(levelOf);
  const inSpan = !!lost && Date.parse(lost.at) >= from && Date.parse(lost.at) <= to;
  // A whole week unused is a week just reset with no pace yet: no loss to mark, and a full bar would hide the guess line.
  const marked = inSpan && lost.pct < 99.5 ? lost : null;
  const right = marked ? ((to - Date.parse(marked.at)) / Math.max(1, to - from)) * 100 : 0;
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
        {marked && (
          <>
            <span className="absolute bottom-px w-3 bg-accent" style={{ right: `${right}%`, height: `${marked.pct}%` }} />
            <span
              className="absolute -translate-y-full pr-4 text-right text-xs whitespace-nowrap text-accent"
              style={{ right: `${right}%`, bottom: `${Math.min(marked.pct, 88)}%` }}
              title={`${named(labels, marked.account)}: ${Math.round(marked.pct)}% ${lostWord(marked.at, o.now)} ${dateTime(marked.at)}`}
            >
              {Math.round(marked.pct)}% {lostWord(marked.at, o.now)}
              {marked.usd != null && ` · $${marked.usd.toFixed(2)}`}
            </span>
          </>
        )}
      </LeftPlot>
      <PlotLegend />
    </div>
  );
}
