// How an agent's finished work is reviewed, per kind of work: the words for its levels and kinds, and its record of first looks.
import type { Methods } from '@handline/client';
import { AppWindow, Database, FileText, Server, X } from 'lucide-react';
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
  never: 'Never',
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

/** The last ten first looks, oldest first: a filled dot an approval, a cross a send back, a ring a look not had yet.
 *  `linked`: each look also names its task and opens it. */
export function Dots({ record, linked }: { record: Rung['record']; linked?: boolean }) {
  const last = record.slice(-RUN);
  return (
    <span
      className={`flex items-center ${linked ? 'flex-wrap gap-x-3 gap-y-1.5' : 'gap-1'}`}
      role={linked ? undefined : 'img'}
      aria-label={linked ? undefined : `${last.filter((x) => x.ok_first).length} of the last ${last.length} OK at first look`}
    >
      {Array.from({ length: RUN }, (_, i) => {
        const x = last[i - (RUN - last.length)];
        if (linked) return x ? <LookLink key={i} look={x} /> : null;
        return <Mark key={i} look={x} />;
      })}
    </span>
  );
}

function Mark({ look }: { look: Look | undefined }) {
  if (!look) return <span className="size-2 rounded-full border border-border" />;
  if (!look.ok_first) return <X size={10} strokeWidth={3} className="text-warning" />;
  return <span className="size-2 rounded-full bg-success" />;
}

function LookLink({ look }: { look: Look }) {
  return (
    <button
      type="button"
      {...useOpenable(taskOf(look.task))}
      title={look.ok_first ? 'OK at first look' : 'Sent back at first look'}
      className="flex items-center gap-1.5 rounded-sm text-sm text-accent tabular-nums hover:underline"
    >
      <Mark look={look} />T{look.task}
    </button>
  );
}
