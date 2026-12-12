// A task number explained where it is written: its title beside it, or a card on hover with title, state, assignee and what it waits on.
import { useNameOf, useTask } from '@handline/app-data';
import { Hourglass } from 'lucide-react';
import { TaskState } from '#src/ui/taskLook.tsx';

/** A task's title, read once it is shown; nothing while it loads. */
export function TaskTitle({ id, className = '' }: { id: number; className?: string }) {
  const title = useTask(id).data?.title;
  return title ? <span className={`min-w-0 truncate ${className}`}>{title}</span> : null;
}

/** The card a task number opens on hover. */
export function TaskCard({ id }: { id: number }) {
  const t = useTask(id).data;
  const nameOf = useNameOf();
  if (!t) return <div className="h-12 w-72 animate-pulse rounded-sm bg-surface" />;
  const waits = t.waiting?.tasks ?? [];
  return (
    <div className="flex w-72 flex-col gap-1.5 p-1.5 text-sm">
      <p className="line-clamp-2">
        <span className="text-muted tabular-nums">T{id}</span> <span className="font-medium">{t.title}</span>
      </p>
      <p className="flex min-w-0 items-center text-xs text-muted">
        <TaskState t={t} />
        <span className="truncate">{nameOf(t.to)}</span>
      </p>
      {waits.length > 0 && (
        <p className="flex min-w-0 items-center gap-1 border-t border-border pt-1.5 text-xs text-muted">
          <Hourglass size={12} className="shrink-0" />
          <span className="shrink-0 tabular-nums">T{waits[0]}</span>
          <TaskTitle id={waits[0]} />
          {waits.length > 1 && <span className="shrink-0">+{waits.length - 1}</span>}
        </p>
      )}
    </div>
  );
}
