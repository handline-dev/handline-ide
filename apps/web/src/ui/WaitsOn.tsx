// An agent that waits on another's task: an hourglass for its mark, and under its name the task it waits on, who acts on it, and how many more.
import { useNameOf } from '@handline/app-data';
import { Linked } from '#src/ui/Markdown.tsx';
import { TaskTitle } from '#src/ui/TaskCard.tsx';

export type Waits = { task: number; holder: string | null; more: number };

/** "Waiting on <task> (holder) and 3 more tasks"; `short` (a sidebar row) drops the holder, which the number's hover card shows.
 * The number is the same task link as in chat text: it selects with the line, drags out as a tab and opens on click. */
export function WaitsLine({ w, short = false }: { w: Waits; short?: boolean }) {
  const nameOf = useNameOf();
  const holder = w.holder ? nameOf(w.holder) : null;
  const more = w.more > 0 && (short ? ` +${w.more} more` : ` and ${w.more} more ${w.more === 1 ? 'task' : 'tasks'}`);
  return (
    <span className="flex min-w-0 items-center gap-1 text-xs text-muted">
      <span className="shrink-0">Waiting on</span>
      <span className="shrink-0 tabular-nums">
        <Linked text={`T${w.task}`} />
      </span>
      <TaskTitle id={w.task} />
      <span className="shrink-0">
        {!short && holder && `(${holder})`}
        {more}
      </span>
    </span>
  );
}
