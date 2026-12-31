// Which of its story's done lines a sub-task covers, as one short label; nothing when the story has no lines.
import { useTask } from '@handline/app-data';
import { TriangleAlert } from 'lucide-react';

export function Covers({ covers, className = '' }: { covers?: number[]; className?: string }) {
  if (!covers) return null;
  if (!covers.length)
    return (
      <span className={`flex shrink-0 items-center gap-1 text-xs text-warning-text ${className}`}>
        <TriangleAlert size={12} />
        No story line
      </span>
    );
  return (
    <span
      className={`shrink-0 text-xs text-muted tabular-nums ${className}`}
    >{`${covers.length === 1 ? 'Line' : 'Lines'} ${covers.join(', ')}`}</span>
  );
}

/** On a sub-task's own page: the lines of its story it covers, read from the story. */
export function CoversOfParent({ task, parent }: { task: number; parent: number }) {
  const covers = useTask(parent).data?.subtasks.find((s) => s.id === task)?.covers;
  if (!covers) return null;
  return (
    <>
      {' · '}
      <Covers covers={covers} className="inline-flex" />
    </>
  );
}
