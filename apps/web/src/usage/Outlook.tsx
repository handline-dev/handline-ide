// The head of Usage: each tool's week in words and one graph with a line per tool, recorded to now and guessed after it (dashed), each
// account's weekly reset dotted, and what goes unused at a reset as an outlined box on its tool's line. Every number is the daemon's.
import { partAtReading, toolOutlook } from '#src/usage/toolOutlook.ts';
import { guessLine, unusedAtResets, weekResets } from '@handline/app-core/usage';
import type { Outlook as Data } from '@handline/client';
import { useAccounts, useOutlook } from '@handline/app-data';
import { usePersisted } from '#src/persist/kv.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { dayClock } from '@handline/app-core/shared';
import { LeftPlot, type PlotLine } from '#src/usage/LeftPlot.tsx';
import { OutlookHead, OutlookHeadLoading } from '#src/usage/OutlookHead.tsx';
import { PlotLegend } from '#src/usage/PlotLegend.tsx';
import { lookOf, type ToolView } from '#src/usage/tools.ts';
import { UnusedMarks } from '#src/usage/UnusedMarks.tsx';

type Range = Data['range'];
const RANGES: Range[] = ['12h', '24h', '3d', '7d', '14d'];
const HOUR = 3_600_000;
const BACK: Record<Range, number> = { '12h': 12, '24h': 24, '3d': 72, '7d': 168, '14d': 336, '30d': 720 };
/** The guess goes a week ahead. */
const AHEAD = 168 * HOUR;

type Labels = Record<string, string>;
const named = (l: Labels, a: string) => l[a] ?? a;
/** A reading further back than this is not the line's: 30 minutes, or two of the graph's 240 reading slots if that is longer. */
const gapOf = (range: Range) => Math.max(30 * 60_000, (2 * BACK[range] * HOUR) / 240);
const levelOf = (p: { at: string; left_pct: number | null }) => ({ at: p.at, left: p.left_pct });

/** `tools`: the tools that have accounts, or had when last read. */
export function Outlook({ labels, tools }: { labels: Labels; tools: string[] }) {
  const [range, setRange] = usePersisted<Range>('usage:range', '7d');
  const q = useOutlook(range);
  // The words need the accounts too: without them a tool would say it was never read.
  const accounts = useAccounts();
  const o = q.data;
  const views = tools.map((vendor) => {
    const outlook = toolOutlook(o, vendor);
    const stretch = outlook && lookOf(vendor).atTurns ? partAtReading(outlook, gapOf(range)).unread.at(-1) : undefined;
    return { vendor, outlook, readAt: stretch?.to === outlook?.now ? stretch?.read : undefined };
  });
  const pick = (
    <span className="shrink-0 self-start">
      <Segmented label="Range" value={range} options={RANGES} word={(r) => r} onChange={setRange} />
    </span>
  );
  return (
    <section aria-label="Week left" className="@container flex flex-col gap-3">
      {o && accounts.data ? (
        <OutlookHead tools={views} range={pick} />
      ) : (
        <OutlookHeadLoading tools={tools.length} still={q.isError || accounts.isError} range={pick} />
      )}
      {q.isError && <LoadFailed what="Outlook" retry={q.refetch} error={q.error} busy={q.isFetching} />}
      {(o || !q.isError) && (
        <div className="mt-3 flex flex-col" aria-busy={!o}>
          {o ? (
            <Plot o={o} views={views} labels={labels} />
          ) : (
            <LeftPlot label="Week left, loading" height="h-60" frame from={0} to={1} now="" lines={[]} resets={[]} />
          )}
          <PlotLegend tools={tools} />
        </div>
      )}
    </section>
  );
}

function lineOf({ vendor, outlook: t }: ToolView, gap: number): PlotLine[] {
  if (!t) return [];
  const { color, atTurns } = lookOf(vendor);
  const past = t.past.map(levelOf);
  const parts = atTurns ? partAtReading(t, gap) : { line: t.trace.length ? t.trace : past, unread: [] };
  return [{ vendor, color, line: parts.line, unread: parts.unread, guess: guessLine(t).map(levelOf), read: past }];
}

function Plot({ o, views, labels }: { o: Data; views: ToolView[]; labels: Labels }) {
  // The range back from now to the end of the daemon's guess, readings or not: a span with none stays empty.
  const from = Date.parse(o.now) - BACK[o.range] * HOUR;
  const to = Date.parse(o.now) + AHEAD;
  const marks = views.flatMap(({ vendor, outlook }) =>
    (outlook ? unusedAtResets(outlook).marks : [])
      .filter((m) => Date.parse(m.at) <= to)
      .map((m) => ({
        vendor,
        at: (Date.parse(m.at) - from) / (to - from),
        top: m.top,
        height: m.height,
        usd: m.usd,
        hover: `${named(labels, m.account)} · resets ${dayClock(m.at)}`,
      })),
  );
  return (
    <LeftPlot
      label="Week left, recorded and guessed"
      height="h-60"
      from={from}
      to={to}
      now={o.now}
      lines={views.flatMap((v) => lineOf(v, gapOf(o.range)))}
      resets={weekResets(o).map((r) => ({ at: r.at, read: `${named(labels, r.account)} resets ${dayClock(r.at)}` }))}
    >
      <UnusedMarks marks={marks} now={(Date.parse(o.now) - from) / (to - from)} />
    </LeftPlot>
  );
}
