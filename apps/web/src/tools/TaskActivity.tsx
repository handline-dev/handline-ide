// A task's comments and changes in one list.
import type { ActivityItem } from '@handline/app-core/tasks';
import { useTaskHistory } from '@handline/app-data';
import { useState, type ReactNode } from 'react';
import { RunAsk } from '#src/chat/RunAsk.tsx';
import { CommentRow, EventRow, type Turn } from '#src/tools/TaskEvents.tsx';
import { showHistory, type Version } from '#src/tools/TaskDiff.tsx';
import type { Summary } from '#src/tools/ReadySummary.tsx';
import { Section } from '#src/tools/TaskSection.tsx';

/** A line's key: a comment by its number and words, so an edit draws it again; an event by its time and words. */
const keyOf = (i: ActivityItem) => (i.kind === 'comment' ? `c${i.comment}:${i.note}` : `e${i.at}${i.line}`);

/** Comments and changes in one list, oldest first, all shown; the page opens at the newest. */
export function TaskActivity({
  task,
  items,
  open,
  turn,
  onReply,
  bare,
  okFrom,
  verdict,
}: {
  /** The row that asks to finish the task, and what stands under it. */
  verdict?: { row: ActivityItem; node: ReactNode; summary?: Summary };
  /** No Activity heading: the story's chat is only this. */
  bare?: boolean;
  task: number;
  /** The founder's comment its agent took as their OK, merge. */
  okFrom?: number;
  items: ActivityItem[];
  /** The row of the founder's open turn. */
  open?: ActivityItem;
  turn?: Turn;
  onReply: (comment: number) => void;
}) {
  // The texts an edited comment had: its history rows. Its 'edited' mark opens them in a window.
  const rows = useTaskHistory(task).data?.rows;
  const earlierOf = (comment?: number | null) =>
    (rows ?? []).filter((r) => r.field === 'comment' && r.comment === comment && r.was && r.now).sort((a, b) => a.at.localeCompare(b.at));
  // A comment an agent revised (--revises) shows once, as its newest version; its earlier ones open from 'edited' with in-place edits.
  const byId = new Map(items.flatMap((i) => (i.comment != null ? [[i.comment, i] as const] : [])));
  const revised = new Set(items.flatMap((i) => (i.revises != null ? [i.revises] : [])));
  const own = (c: ActivityItem): Version[] => {
    const e = earlierOf(c.comment);
    if (!e.length) return [{ text: c.note, at: c.at, by: c.who }];
    return [{ text: e[0].was, at: c.at, by: c.who }, ...e.map((r) => ({ text: r.now, at: r.at, by: r.by }))];
  };
  const versionsOf = (i: ActivityItem): Version[] => {
    const all: Version[] = [];
    for (let c: ActivityItem | undefined = i; c; c = c.revises != null ? byId.get(c.revises) : undefined) all.unshift(...own(c));
    return all;
  };
  // What was there when the task opened just shows; a comment or event that comes later, or a comment's new words, flash.
  const [first] = useState(() => new Set(items.map(keyOf)));
  const fresh = (i: ActivityItem) => (first.has(keyOf(i)) ? '' : 'just-changed');
  const isOpen = (i: ActivityItem) => i === open;
  if (!items.length) return null;
  return (
    <Section title={bare ? null : 'Activity'}>
      <div className="flex flex-col">
        {items.map((i) =>
          i.comment != null && revised.has(i.comment) ? null : i.kind === 'run' && i.proposal ? (
            <RunAsk key={keyOf(i)} p={i.proposal} who={i.who} at={i.at} turn={isOpen(i)} />
          ) : i.kind === 'comment' ? (
            <CommentRow
              key={i.comment != null ? `c${i.comment}` : keyOf(i)}
              i={versionsOf(i).length > 1 ? { ...i, edited: true } : i}
              fresh={fresh(i)}
              turn={isOpen(i)}
              quoted={i.replyTo != null ? (items.find((r) => r.comment === i.replyTo)?.note ?? '(deleted)') : undefined}
              onReply={onReply}
              task={task}
              okTaken={okFrom != null && i.comment === okFrom}
              verdict={verdict?.row === i ? verdict.node : undefined}
              summary={verdict?.row === i ? verdict.summary : undefined}
              onEdited={versionsOf(i).length > 1 ? () => showHistory('Versions of this comment', versionsOf(i)) : undefined}
            />
          ) : (
            <EventRow
              key={keyOf(i)}
              i={i}
              fresh={fresh(i)}
              turn={isOpen(i) ? turn : undefined}
              verdict={verdict?.row === i ? verdict.node : undefined}
              summary={verdict?.row === i ? verdict.summary : undefined}
            />
          ),
        )}
      </div>
    </Section>
  );
}
