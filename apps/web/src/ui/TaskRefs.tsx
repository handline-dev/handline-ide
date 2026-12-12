// Tasks named in a line ("Waits on", "Holds"): the first by number and title, the rest as a count.
import { Linked } from '#src/ui/Markdown.tsx';
import { TaskTitle } from '#src/ui/TaskCard.tsx';

/** `plain` inside a control that opens its own task: the number is text, not a link. */
export function TaskRefs({ lead, ids, plain = false }: { lead: string; ids: number[]; plain?: boolean }) {
  if (!ids.length) return null;
  return (
    <span className="inline-flex min-w-0 items-center gap-1">
      <span className="shrink-0">{lead}</span>
      <span className="shrink-0">{plain ? `T${ids[0]}` : <Linked text={`T${ids[0]}`} />}</span>
      <TaskTitle id={ids[0]} />
      {ids.length > 1 && (
        <span
          className="shrink-0"
          title={ids
            .slice(1)
            .map((n) => `T${n}`)
            .join(', ')}
        >
          +{ids.length - 1} more
        </span>
      )}
    </span>
  );
}
