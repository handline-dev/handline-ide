// A revised text on the task page: the comment it revises folded to one line, and a quote in the founder's remark marked Changed or
// Unchanged once the text it was taken from has a newer version.
import { isPerson, quoteState, revisionChains, type ActivityItem, type Versions } from '@handline/app-core';
import { useNameOf, useTaskHistory } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ChevronDown, ChevronRight, Equal, PencilLine } from 'lucide-react';
import type { ReactNode } from 'react';
import { Disclosure } from '#src/ui/Disclosure.tsx';

type HistoryRow = NonNullable<ReturnType<typeof useTaskHistory>['data']>['rows'][number];

/** The brief's versions from its history rows, oldest first; none when it was never changed. */
export const briefVersions = (rows: readonly HistoryRow[] | undefined): Versions => {
  const edits = (rows ?? []).filter((r) => r.field === 'body').sort((a, b) => a.at.localeCompare(b.at));
  if (!edits.length) return [];
  return [{ at: new Date(0).toISOString(), text: edits[0].was }, ...edits.map((r) => ({ at: r.at, text: r.now }))];
};

/** What a task's Activity needs to draw revisions: the comments a later one revises, each revision's earlier text, and the mark
 * under each quote of the founder's own comment. */
export function useRevisions(task: number, items: readonly ActivityItem[]) {
  const me = useMe();
  const rows = useTaskHistory(task).data?.rows;
  const said = items.filter((i) => i.kind === 'comment' && i.comment != null);
  const text = new Map(said.map((i) => [i.comment!, i.note]));
  const revised = new Set(said.flatMap((i) => (i.revises != null ? [i.revises] : [])));
  const others = said.filter((i) => !isPerson(i.who, me));
  const sources = [
    ...revisionChains(others.map((i) => ({ id: i.comment!, at: i.at, text: i.note, revises: i.revises }))),
    briefVersions(rows),
  ];
  return {
    revised: (i: ActivityItem) => i.comment != null && revised.has(i.comment),
    earlierOf: (i: ActivityItem) => (i.revises != null ? text.get(i.revises) : undefined),
    quoteMark: (i: ActivityItem) =>
      isPerson(i.who, me) ? (raw: string) => <QuoteMark state={quoteState(raw, i.at, sources)} /> : undefined,
  };
}

/** Under a quote: whether the passage changed in the newest version of its text. */
function QuoteMark({ state }: { state: ReturnType<typeof quoteState> }) {
  if (!state) return null;
  const Icon = state === 'changed' ? PencilLine : Equal;
  return (
    <span className={`flex items-center gap-1 text-xs ${state === 'changed' ? 'text-accent' : 'text-muted'}`}>
      <Icon size={12} />
      {state === 'changed' ? 'Changed' : 'Unchanged'}
    </span>
  );
}

/** A comment a later one revises: one line that opens it whole. */
export function FoldedComment({ who, children }: { who: string; children: ReactNode }) {
  const nameOf = useNameOf();
  return (
    <div className="pb-3">
      <Disclosure
        className="flex items-center gap-1 self-start text-xs text-muted hover:text-fg"
        summary={(open) => (
          <>
            {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
            {nameOf(who)}&apos;s earlier version · revised below
          </>
        )}
      >
        <div className="pt-2 opacity-70">{children}</div>
      </Disclosure>
    </div>
  );
}
