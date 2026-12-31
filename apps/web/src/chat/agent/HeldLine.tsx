// The words of the bar that names the tasks a pause or a busy device holds: "<why> · T<n> <title> · +2 more", only the title cut. A
// press opens every one of them.
import type { AgentBar } from '@handline/app-core/agents';
import { ListSection, OpensList, TaskRow } from '#src/chat/agent/WaitsList.tsx';
import { Linked } from '#src/ui/Markdown.tsx';

export function HeldLine({ bar }: { bar: AgentBar }) {
  const more = bar.tasks.length - 1;
  return (
    <OpensList
      label="Stopped tasks"
      list={
        <ListSection heading={bar.subject}>
          {bar.tasks.map((task) => (
            <TaskRow key={task} task={task} />
          ))}
        </ListSection>
      }
    >
      <span className="flex min-w-0 items-center">
        <span className="shrink-0 whitespace-pre">{bar.subject}</span>
        <span className="shrink-0 whitespace-pre text-muted"> · </span>
        <span className="shrink-0 text-muted">
          <Linked text={`T${bar.task}`} />
        </span>
        {bar.title && <span className="min-w-0 truncate text-muted">&nbsp;{bar.title}</span>}
        {more > 0 && <span className="shrink-0 whitespace-pre text-muted"> · +{more} more</span>}
      </span>
    </OpensList>
  );
}
