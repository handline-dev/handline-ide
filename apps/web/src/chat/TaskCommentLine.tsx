// A task comment between the founder and the agent, in the agent's chat at its own time: talk, with the task it is on above it.
import { isPerson } from '@handline/app-core/shared';
import { useTasks } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { MessageSquare } from 'lucide-react';
import { useContext } from 'react';
import { CopyButton } from '#src/chat/MessageActions.tsx';
import { ChatTasks } from '#src/chat/TaskActivity.tsx';
import { clock } from '#src/format/time.ts';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';

type Said = NonNullable<TranscriptItem['task_comment']>;

/** `named`: the card right above already names the task, so the line under it is left out. */
export function TaskCommentLine({ said, at, me, named = false }: { said: Said; at: string; me: string; named?: boolean }) {
  const mine = said.kind === 'answer' || isPerson(said.who, me);
  const read = useContext(ChatTasks);
  const own = useTasks({ ids: [said.task] }, { enabled: !read }).data?.items ?? [];
  const title = [...own, ...(read ?? [])].find((t) => t.id === said.task)?.title;
  return (
    <div className={`group flex flex-col ${mine ? 'items-end' : 'items-start'}`}>
      {!named && (
        <div className={`flex w-full ${mine ? 'justify-end' : ''}`}>
          <TaskName task={said.task} title={title} />
        </div>
      )}
      <div className={`max-w-150 min-w-0 text-base text-fg ${mine ? 'rounded-xl bg-selected px-4 py-2' : ''}`}>
        <Markdown text={said.text} />
      </div>
      <div className="flex h-6 items-center gap-1.5 text-xs text-muted opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
        <time dateTime={at} title={clock(at)}>
          <Ago at={at} />
        </time>
        <CopyButton text={said.text} />
      </div>
    </div>
  );
}

function TaskName({ task, title }: { task: number; title?: string }) {
  return (
    <button
      type="button"
      {...useOpenable(taskOf(task))}
      className="mb-1 flex max-w-150 min-w-0 items-center gap-1.5 rounded-md px-1 text-left text-xs text-muted hover:text-fg"
    >
      <MessageSquare size={12} className="shrink-0" aria-hidden />
      <span className="shrink-0">T{task}</span>
      {title && <span className="min-w-0 truncate">{title}</span>}
    </button>
  );
}
