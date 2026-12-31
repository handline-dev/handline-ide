// The chat foot's waits line, and the list a click on it opens: every task the agent waits on, under its own task each holds up.
import { useNameOf, useTask } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { Play } from 'lucide-react';
import type { ReactNode } from 'react';
import { useRun } from '#src/tools/RunPlan.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Linked } from '#src/ui/Markdown.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { TaskTitle } from '#src/ui/TaskCard.tsx';
import { useShownWaits, WaitsLine } from '#src/ui/WaitsOn.tsx';
import { groupBy, type Waited, wordOf } from '#src/ui/waitWords.ts';

export function WaitsFoot({ agent, tasks }: { agent: string; tasks: readonly Waited[] }) {
  return (
    <OpensList label="Tasks it waits on" list={<WaitsList agent={agent} tasks={tasks} />}>
      <WaitsLine agent={agent} tasks={tasks} />
    </OpensList>
  );
}

/** A line that opens its list of tasks above it. The button lies under the words, so a press anywhere on the line opens the list but
 * on a task number, which opens its task. */
export function OpensList({ label, list, children }: { label: string; list: ReactNode; children: ReactNode }) {
  return (
    <span className="relative block w-fit max-w-full">
      <Popover
        side="top"
        trigger={
          <button
            type="button"
            aria-label={label}
            className="absolute inset-0 rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
          />
        }
      >
        <div className="-m-3 flex max-h-(--available-height) w-140 max-w-(--available-width) flex-col divide-y divide-border overflow-y-auto">
          {list}
        </div>
      </Popover>
      <span className="pointer-events-none relative block truncate [&_a]:pointer-events-auto [&_button]:pointer-events-auto">
        {children}
      </span>
    </span>
  );
}

export function ListSection({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <section className="px-3 py-2">
      <h3 className="pb-1 text-xs font-medium text-muted">{heading}</h3>
      <ul>{children}</ul>
    </section>
  );
}

/** A task's number, which opens it, and its title; `children` stand at the right. */
export function TaskRow({ task, children }: { task: number; children?: ReactNode }) {
  return (
    <li className="flex h-8 items-center gap-3 text-sm">
      <span className="w-14 shrink-0 tabular-nums">
        <Linked text={`T${task}`} />
      </span>
      <span className="flex min-w-0 flex-1">
        <TaskTitle id={task} />
      </span>
      {children}
    </li>
  );
}

function WaitsList({ agent, tasks }: { agent: string; tasks: readonly Waited[] }) {
  const shown = useShownWaits(agent, tasks);
  return [...groupBy(shown, (t) => t.for)].map(([held, waited]) => (
    <ListSection key={held} heading={`T${held} waits on`}>
      {waited.map((t) => (
        <WaitedRow key={t.task} t={t} />
      ))}
    </ListSection>
  ));
}

function WaitedRow({ t: waited }: { t: Waited }) {
  const me = useMe();
  const nameOf = useNameOf();
  const task = useTask(waited.task).data;
  // A draft just Run says so in its own read before the agent's view says so.
  const ran = waited.state === 'draft' && !!task && task.state !== 'draft';
  const t: Waited = ran ? { ...waited, state: task.state === 'doing' ? 'doing' : 'queued', acting: task.to } : waited;
  const who = t.acting && t.acting !== me ? `${nameOf(t.acting)} · ` : '';
  return (
    <TaskRow task={t.task}>
      <span className="shrink-0 text-xs text-muted">
        {who}
        {wordOf(t, me)}
      </span>
      {t.state === 'draft' && <RunDraft draft={task} />}
    </TaskRow>
  );
}

function RunDraft({ draft }: { draft: TaskDetail | undefined }) {
  const { run, pending } = useRun();
  return (
    <Button
      size="sm"
      variant="primary"
      icon={<Play />}
      busy={pending}
      disabled={!draft}
      onClick={() => draft && run([draft], new Set(draft.blocked_by ?? []))}
    >
      Run
    </Button>
  );
}
