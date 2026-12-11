// A task a seat of an agent holds or held is that agent's work beside its main task: the task page marks its assignee Sub and folds what
// the seat did (chat.transcript with task) into one Work row, its current step live under it while the seat works.
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useRead, useWorkTranscript } from '@handline/app-data';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { useState } from 'react';
import { count } from '#src/format/count.ts';
import { ago, useNow } from '#src/format/time.ts';
import { activityOf } from '#src/layout/agentList.ts';
import { running, stepLine } from '#src/chat/StepGroup.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { StepRows } from '#src/chat/StepRows.tsx';
import { kindOf } from '#src/chat/agent/AlongsideStrip.tsx';

export interface Seat {
  key: string;
  /** The model and effort the seat runs on, which can differ from its agent's. */
  kind: string;
  /** Why it waits, while it does. */
  waits?: string;
  /** What it does now, while it works. */
  doing?: string;
}

/** The seat that holds or held a task, or null for a task no seat does. */
export function useSeat(holder: string | undefined): Seat | null {
  // useAgents hides seats; the full list has them.
  const agents = useRead('agents.list', {}).data?.agents;
  const seat = agents?.find((a) => a.key === holder && a.hired_from);
  if (!seat) return null;
  const act = activityOf(seat);
  const text = seat.status?.text;
  return {
    key: seat.key,
    kind: kindOf(seat),
    waits: act === 'held' ? text : undefined,
    doing: act === 'working' ? (text ?? '') : undefined,
  };
}

/** The Work row and, while the seat works, its current step. */
export function TaskAlongside({ task, seat, open }: { task: number; seat: Seat; open: boolean }) {
  const now = useNow(open ? 1000 : null);
  const [unfolded, setUnfolded] = useState(false);
  const keep = useKeepPlace(unfolded);
  const items = useWorkTranscript(seat.key, task).data?.items ?? [];
  const steps = items.filter((i) => i.kind !== 'reply');
  const first = items[0]?.at;
  const last = items.at(-1);
  const step = last?.kind === 'reply' ? undefined : last;
  const took = first && (open ? ago(first, now) : last && ago(first, Date.parse(last.at)));
  // What it does now in the agent's own words, or its status while no step of this task is read yet.
  const stepWords = step && (step.kind === 'thinking' ? 'Thinking' : step.description || running(stepLine(step)));
  const doing = seat.doing === undefined || !open ? '' : (stepWords ?? (steps.length ? '' : seat.doing));
  return (
    <div className="flex flex-col gap-0.5 text-sm text-muted empty:hidden">
      {steps.length > 0 && (
        <button
          type="button"
          {...keep}
          aria-expanded={unfolded}
          onClick={() => setUnfolded((u) => !u)}
          className="flex h-7 w-fit items-center gap-2 hover:text-fg"
        >
          {unfolded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
          Work · {count(steps.length, 'step')}
          {took && took !== 'now' && ` · ${took}`}
        </button>
      )}
      {steps.length > 0 && (
        <Unfold open={unfolded} className="border-l border-border pl-4">
          <StepRows agent={seat.key} items={items} />
        </Unfold>
      )}
      {/* One line that never wraps, so the page keeps its place. */}
      {doing && !unfolded && (
        <p className="flex h-7 min-w-0 items-center gap-2">
          <Spinner />
          <span className="min-w-0 truncate">{doing}</span>
        </p>
      )}
    </div>
  );
}
