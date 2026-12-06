// A task a seat of an agent holds or held is that agent's work beside its main task: the task page says why in one line, and folds what
// the seat did (chat.transcript with task) into one Work row, its current step live under it while the task runs.
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useRead, useNameOf, useWorkTranscript } from '@handline/app-data';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { useState } from 'react';
import { count } from '#src/format/count.ts';
import { ago, useNow } from '#src/format/time.ts';
import { goAgent } from '#src/layout/openTab.tsx';
import { spaceOf, useCluster } from '#src/connection/clusters.tsx';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { running, stepLine } from '#src/chat/StepGroup.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { StepRows } from '#src/chat/StepRows.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { kindOf } from '#src/chat/agent/AlongsideStrip.tsx';

function MainTask({ id, title }: { id: number; title?: string }) {
  const open = useOpenable(taskOf(id));
  return (
    // A span, not a button: a button is one box and cannot flow or truncate inside the line.
    <span role="link" tabIndex={0} {...open} className="cursor-pointer text-fg hover:underline">
      T{id}
      {title && ` ${title}`}
    </span>
  );
}

/** The line and the Work row; nothing for a task no seat holds or held. */
export function TaskAlongside({ task, holder, open }: { task: number; holder?: string; open: boolean }) {
  // useAgents hides seats; the full list has them.
  const agents = useRead('agents.list', {}).data?.agents;
  const seat = agents?.find((a) => a.key === holder && a.hired_from);
  if (!seat?.hired_from) return null;
  const agent = agents?.find((a) => a.key === seat.hired_from);
  const main = agent?.task && agent.task.id !== task ? agent.task : null;
  return (
    <Alongside task={task} seat={seat.key} agent={seat.hired_from} kind={kindOf(seat)} doing={seat.status?.text} main={main} open={open} />
  );
}

function Alongside({
  task,
  seat,
  agent,
  kind,
  doing,
  main,
  open,
}: {
  task: number;
  seat: string;
  agent: string;
  /** The model and effort the seat runs on, which can differ from its agent's. */
  kind: string;
  /** The seat's live status line, shown while no step of this task is read yet. */
  doing?: string;
  main: { id: number; title?: string } | null;
  open: boolean;
}) {
  const nameOf = useNameOf();
  const cluster = useCluster();
  const now = useNow(open ? 1000 : null);
  const [unfolded, setUnfolded] = useState(false);
  const keep = useKeepPlace(unfolded);
  const items = useWorkTranscript(seat, task).data?.items ?? [];
  const steps = items.filter((i) => i.kind !== 'reply');
  const first = items[0]?.at;
  const last = items.at(-1);
  const step = last?.kind === 'reply' ? undefined : last;
  const took = first && (open ? ago(first, now) : last && ago(first, Date.parse(last.at)));
  const who = (
    <button type="button" onClick={() => goAgent(spaceOf(cluster, agent))} className="font-medium text-fg hover:underline">
      {nameOf(agent)}
    </button>
  );
  return (
    <div className="flex flex-col gap-2 text-sm text-muted">
      <p className="truncate" title={main ? `${nameOf(agent)} is busy on T${main.id}${main.title ? ` ${main.title}` : ''}` : undefined}>
        <span className="mr-1.5 inline-flex align-middle">
          <ActivityIcon act={open ? 'working' : 'resting'} />
        </span>
        <span className="mr-1.5 rounded-sm border border-border px-1 align-middle text-xs">Sub</span>
        {who}
        {kind && <span className="ml-1.5 font-mono text-xs">{kind}</span>}{' '}
        {main ? (
          <>
            is busy on <MainTask id={main.id} title={main.title} />, so it {open ? 'does' : 'did'} this alongside
          </>
        ) : (
          <>{open ? 'does' : 'did'} this alongside its main work</>
        )}
      </p>
      {open && steps.length === 0 && doing && (
        <p className="flex h-5 min-w-0 items-center gap-2 pl-5">
          <Spinner />
          <span className="min-w-0 truncate">{doing}</span>
        </p>
      )}
      {steps.length > 0 && (
        <div className="flex flex-col gap-2">
          <button
            type="button"
            {...keep}
            aria-expanded={unfolded}
            onClick={() => setUnfolded((u) => !u)}
            className="flex w-fit items-center gap-1.5 hover:text-fg"
          >
            {unfolded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            Work · {count(steps.length, 'step')}
            {took && took !== 'now' && ` · ${took}`}
          </button>
          <Unfold open={unfolded} className="border-l border-border pl-4">
            <StepRows agent={seat} items={items} />
          </Unfold>
          {/* While it runs, what it does now in the agent's own words: one line that never wraps, so the page keeps its place. */}
          {open && !unfolded && step && (
            <p className="flex h-5 min-w-0 items-center gap-2 pl-5">
              <Spinner />
              <span className="min-w-0 truncate">
                {step.kind === 'thinking' ? 'Thinking' : step.description || running(stepLine(step))}
              </span>
            </p>
          )}
        </div>
      )}
    </div>
  );
}
