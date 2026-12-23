// The words over the week graph: a line per tool (its pace and its money), then what goes unused at the resets.
import { budgetLeftWords, creditsMonthWords, creditsThenWords, poolRunsOut, resetAfter, unusedAtResets } from '@handline/app-core/usage';
import type { CSSProperties, ReactNode } from 'react';
import { clockOrDay } from '@handline/app-core/shared';
import { dayClock } from '@handline/app-core/shared';
import { unusedWords } from '#src/usage/toolOutlook.ts';
import { RUNS_SHORT_TEXT, type Pace } from '#src/usage/pace.ts';
import { ToolMark } from '#src/usage/ToolMark.tsx';
import { lookOf, type ToolView } from '#src/usage/tools.ts';
import { useToolPaces } from '#src/usage/usePace.ts';
import { useWidth } from '#src/usage/useWidth.ts';

/** Beside the range where there is room, under it in a narrow pane, where a tool's money is a line of its own. */
const HEAD = 'flex flex-col-reverse gap-x-3 gap-y-2 @2xl:flex-row @2xl:items-start @2xl:justify-between';
const TOOL = 'flex min-w-0 flex-col @2xl:h-7 @2xl:flex-row @2xl:items-center @2xl:gap-2';
/** In a narrow pane, room for a line per tool, loading or loaded, so the graph does not move. */
const NEXT = 'min-h-(--next-room) @2xl:min-h-5';
const nextRoom = (tools: number) => ({ '--next-room': `${Math.max(1, tools) * 1.25}rem` }) as CSSProperties;

export function OutlookHead({ tools, range }: { tools: ToolView[]; range: ReactNode }) {
  const paces = useToolPaces();
  const named = tools.map((t) => ({ ...t, name: tools.length > 1 ? lookOf(t.vendor).name : '', out: outOf(t) }));
  return (
    <div className={HEAD}>
      <div className="flex min-w-0 flex-col">
        {named.map((t) => (
          <ToolLine key={t.vendor} t={t} out={t.out} pace={paces.find((p) => p.vendor === t.vendor)?.pace ?? null} />
        ))}
        {!tools.length && <strong className="h-7 text-xl font-semibold text-fg">No reading yet</strong>}
        <NextLine tools={named} />
      </div>
      {range}
    </div>
  );
}

type Named = ToolView & { name: string; out: string | null };

/** What pays, or how long to wait, once a tool runs out (else the month's credits), and what goes unused, under its tool's name where
 *  there are several: one line for all the tools where it fits, else a line each. */
function NextLine({ tools }: { tools: Named[] }) {
  const [box, room] = useWidth();
  const [line, needs] = useWidth();
  const says = tools.map((t) => {
    const words = nextWords(t);
    const sum = t.outlook && !t.out ? unusedAtResets(t.outlook).sum : null;
    const paid = words && (t.name ? `${t.name}: ${words[0].toLowerCase()}${words.slice(1)}` : words);
    return { vendor: t.vendor, paid, lost: sum && { ...sum, name: t.name } };
  });
  const lost = says.flatMap((s) => s.lost ?? []);
  const fits = needs <= room + 1;
  return (
    <div ref={box} className={`${NEXT} overflow-hidden text-sm text-fg tabular-nums`} style={nextRoom(tools.length)}>
      <div ref={line} className={`w-max whitespace-nowrap ${fits ? 'h-5' : 'invisible h-0'}`}>
        <Said paid={says.flatMap((s) => s.paid || []).join(' · ')} lost={unusedWords(lost, dayClock)} />
      </div>
      {!fits &&
        says.map((s) => (
          <div key={s.vendor}>
            {/* The tool is named once in its line. */}
            <Said paid={s.paid} lost={s.lost && unusedWords([{ ...s.lost, name: s.paid ? '' : s.lost.name }], dayClock)} />
          </div>
        ))}
    </div>
  );
}

function Said({ paid, lost }: { paid: string | null; lost: string | null }) {
  return (
    <>
      {paid && <span className="text-warning-text">{paid}</span>}
      {paid && lost && ' · '}
      {lost}
    </>
  );
}

const outOf = ({ outlook }: ToolView) => (outlook && outlook.budget.left_pct !== null ? poolRunsOut(outlook) : null);

function nextWords({ outlook, out }: ToolView & { out: string | null }): string | null {
  if (!outlook) return null;
  const reset = out && resetAfter(outlook, out);
  const then =
    out && (creditsThenWords(outlook.budget.accounts.map((a) => a.extra)) ?? (reset && `Then wait for reset ${dayClock(reset)}`));
  return then || creditsMonthWords(outlook.budget.extra_spent);
}

/** The pace, and when the week runs out: a time says all that "Runs short" does. */
function paceAndEnd(pace: Pace, out: string | null): string {
  if (!out) return pace.text;
  const when = dayClock(out);
  return pace.text === RUNS_SHORT_TEXT ? `Runs out ${when}` : `${pace.text} · runs out ${when}`;
}

/** "Claude · 8% behind pace  $32.68 of $55.39 left this week". */
function ToolLine({ t, out, pace }: { t: ToolView; out: string | null; pace: Pace | null }) {
  const money = budgetLeftWords(t.outlook?.budget);
  return (
    <div className={TOOL}>
      <strong className="flex h-7 min-w-0 items-center gap-2 text-xl font-semibold text-fg tabular-nums">
        <ToolMark vendor={t.vendor} size={16} />
        <span className="truncate">
          {lookOf(t.vendor).name}
          {' · '}
          {pace ? (
            <span className={pace.ahead ? 'text-warning-text' : undefined}>{paceAndEnd(pace, out)}</span>
          ) : (
            <span className="font-normal text-muted">{t.outlook?.read_at ? 'No current reading' : 'No reading yet'}</span>
          )}
          {pace && t.readAt && <span className="font-normal text-muted">{` · read ${clockOrDay(t.readAt)}`}</span>}
        </span>
      </strong>
      {/* In a narrow pane its line is kept with no money too, as the loading head has it. */}
      <span title={money ?? undefined} className="h-5 min-w-0 truncate text-sm text-muted tabular-nums">
        {money}
      </span>
    </div>
  );
}

/** The head before its read, a line for each tool, so the graph under it never moves when the read lands. */
export function OutlookHeadLoading({ tools, still, range }: { tools: number; still: boolean; range: ReactNode }) {
  const bar = `animate-pulse rounded-sm bg-surface ${still ? 'invisible' : ''}`;
  return (
    <div className={HEAD}>
      <div className="flex min-w-0 flex-col">
        {Array.from({ length: Math.max(1, tools) }, (_, i) => (
          <div key={i} className={TOOL}>
            <span className="flex h-7 items-center">
              <span className={`h-5 w-56 ${bar}`} />
            </span>
            <span className="flex h-5 items-center">
              <span className={`h-3 w-44 ${bar}`} />
            </span>
          </div>
        ))}
        <div className={NEXT} style={nextRoom(tools)}>
          <span className="flex h-5 items-center">
            <span className={`h-3 w-48 ${bar}`} />
          </span>
        </div>
      </div>
      {range}
    </div>
  );
}
