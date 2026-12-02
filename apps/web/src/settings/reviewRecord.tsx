// How an agent's finished work is reviewed, per kind of work: the words for its levels and kinds, and its record of first looks.
import type { Methods } from '@handline/client';
import { useRead } from '@handline/app-data';
import { AppWindow, ArrowRight, Database, FileText, Server, X } from 'lucide-react';
import { day } from '#src/format/time.ts';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';

export type Rung = Methods['agent.review']['result']['ladder'][number];
export type Level = Rung['level'];
export type Work = Rung['work'];
export const LEVEL_WORD: Record<Level, string> = {
  every: 'Every',
  one_in_two: '1 in 2',
  one_in_three: '1 in 3',
  one_in_five: '1 in 5',
  never: 'None',
};
export const LEVELS: Level[] = ['every', 'one_in_two', 'one_in_three', 'one_in_five', 'never'];
export const WORK_WORD: Record<Work, string> = {
  contract: 'Contract and data',
  screen: 'Screen',
  daemon: 'Daemon',
  docs: 'Docs and cleanup',
};
export const WORK_ICON: Record<Work, typeof Database> = { contract: Database, screen: AppWindow, daemon: Server, docs: FileText };
/** First-look OKs in a row that offer one step less. */
export const RUN = 10;

type Look = Rung['record'][number];

/** The last ten first looks, oldest first: a filled dot an approval, a cross a send back, a ring a look not had yet. */
export function Dots({ record }: { record: Rung['record'] }) {
  const last = record.slice(-RUN);
  return (
    <span
      className="flex items-center gap-1"
      role="img"
      aria-label={`${last.filter((x) => x.ok_first).length} of the last ${last.length} OK at first look`}
    >
      {Array.from({ length: RUN }, (_, i) => (
        <Mark key={i} look={last[i - (RUN - last.length)]} />
      ))}
    </span>
  );
}

function Mark({ look }: { look: Look | undefined }) {
  if (!look) return <span className="size-2 rounded-full border border-border" />;
  if (!look.ok_first) return <X size={12} strokeWidth={3} className="text-warning" aria-label="Missed" />;
  return <span className="size-2 rounded-full bg-success" aria-label="OK" />;
}

/** The last ten first looks, newest first: each its mark, task, title and day, a link to the task. */
export function Looks({ record, ok }: { record: Rung['record']; ok?: boolean }) {
  return (
    <ul className="flex flex-col">
      {record
        .slice(-RUN)
        .filter((x) => ok === undefined || x.ok_first === ok)
        .reverse()
        .map((x) => (
          <LookRow key={x.task} look={x} />
        ))}
    </ul>
  );
}

const MISS_WORD: Record<NonNullable<Look['miss']>, string> = {
  send_back: 'Sent back',
  comment: 'Commented',
  fix: 'Fixed later',
  replaced: 'Replaced',
};

function LookRow({ look }: { look: Look }) {
  const title = useRead('task.get', { task: look.task }).data?.title;
  return (
    <li className="border-t border-border first:border-t-0">
      <button
        type="button"
        {...useOpenable(taskOf(look.task))}
        className="flex w-full items-center gap-3 py-1.5 text-left text-sm hover:bg-hover/30"
      >
        <Mark look={look} />
        <span className="shrink-0 text-muted tabular-nums">T{look.task}</span>
        <span className="min-w-0 flex-1 truncate text-fg">{title}</span>
        {look.miss && <span className="shrink-0 text-xs text-warning">{MISS_WORD[look.miss]}</span>}
        <span className="shrink-0 text-xs text-muted tabular-nums">{day(look.at)}</span>
      </button>
    </li>
  );
}

/** The levels left to right: the one now filled, `to` ringed with an arrow from now. */
export function Ladder({ now, to }: { now: Level; to: Level }) {
  return (
    <span className="flex flex-wrap items-center gap-1.5 text-sm">
      {LEVELS.map((l, i) => (
        <span key={l} className="flex items-center gap-1.5">
          {i > 0 && (l === to ? <ArrowRight size={14} className="text-accent" /> : <span className="text-muted">·</span>)}
          <span
            className={`rounded-full px-2.5 py-0.5 ${l === now ? 'bg-selected font-medium text-fg' : l === to ? 'font-medium text-accent ring-2 ring-accent' : 'text-muted'}`}
          >
            {LEVEL_WORD[l]}
          </span>
        </span>
      ))}
    </span>
  );
}
