// The work an agent runs beside its own right now, held at the top of its chat box while it runs: one row per task, which opens the
// task's page. It leaves when the work ends; the chat keeps the task's card as the record.
import { activityOf, agoOrDate } from '@handline/app-core/shared';
import { AlertCircle, ChevronRight } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { useRead, useTask, type NoRoom } from '@handline/app-data';
import { Spinner } from '#src/ui/Loading.tsx';
import type { AgentView } from '@handline/client';
import { useNow } from '@handline/app-react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { HelperTag } from '#src/ui/HelperTag.tsx';
import { look, STATE, type Lookable } from '#src/ui/taskLook.tsx';

/** A row's mark by the one rule every task card uses (look): the turning mark and its clock only while the task is doing; a task
 *  that waits on the founder shows the hand, and no clock. */
export const alongsideMark = (t: Lookable | undefined) => {
  const s = t ? look(t) : STATE.doing;
  return { working: s === STATE.doing, s };
};

type Todo = NonNullable<ReturnType<typeof useTask>['data']>['todo'];

/** Where the plan stands: `2/3` and the step in hand, else only the count; null with neither. */
function stepText(todo: Todo): string | null {
  if (!todo || todo.total < 1) return null;
  if (todo.index && todo.current) return `${todo.index}/${todo.total} ${todo.current}`;
  return `${todo.done}/${todo.total}`;
}

function Row({
  task,
  at,
  who,
  doing,
  stopped,
  saysStopped,
  now,
  onWorking,
}: Running & { now: number; onWorking?: (task: number, on: boolean) => void }) {
  const t = useTask(task).data;
  const title = t?.title;
  const open = useOpenable(taskOf(task));
  const { working: taskWorking, s } = alongsideMark(t);
  // The task stays doing while the agent holding it has stopped answering.
  const working = taskWorking && !stopped;
  // Where the agent's plan stands (2/3 and the step in hand), else the count of its progress notes; none before either.
  const todo = t?.todo;
  const stepNow = stepText(todo);
  const right = stepNow ? (
    <span className="max-w-1/2 shrink-0 truncate text-xs text-muted tabular-nums">{stepNow}</span>
  ) : (
    <span className="shrink-0 text-xs text-muted tabular-nums">{agoOrDate(at, now)}</span>
  );
  useEffect(() => onWorking?.(task, working), [onWorking, task, working]);
  return (
    <button
      type="button"
      {...open}
      title={`${stopped ? 'Stopped' : s.word}: T${task}`}
      className="flex w-full min-w-0 flex-col rounded-md px-1 py-1 text-left text-sm hover:bg-hover"
    >
      <span className="flex h-5 w-full min-w-0 items-center gap-2">
        <span className="grid size-4 shrink-0 place-items-center">
          {stopped ? (
            <AlertCircle size={14} className="text-danger" aria-label="Stopped" />
          ) : working ? (
            <ActivityIcon act="working" />
          ) : (
            <s.icon size={14} className="text-muted" aria-label={s.word} />
          )}
        </span>
        {who === 'sub' && <HelperTag />}
        <span className="shrink-0 font-mono text-xs text-muted">T{task}</span>
        <span className="min-w-0 flex-1 truncate text-fg">{title}</span>
        {saysStopped && <span className="shrink-0 text-xs text-danger">Stopped answering</span>}
        {working && right}
        <ChevronRight size={14} className="shrink-0 text-muted" aria-hidden />
      </span>
      {working && doing && (
        <span className="flex w-full min-w-0 items-center pl-6 text-xs text-muted">
          <span className="min-w-0 flex-1 truncate">{doing}</span>
        </span>
      )}
    </button>
  );
}

/** The task an agent or a helper holds now, as a row: the chat box's strip and the sidebar hover card both draw it first. */
export const ownRunning = (a: AgentView | undefined): Running[] =>
  a?.task
    ? [
        {
          task: a.task.id,
          at: a.state_since,
          ...(a.hired_from ? { who: 'sub' } : {}),
          ...(activityOf(a) === 'error' ? { stopped: true, saysStopped: !!a.hired_from } : {}),
        },
      ]
    : [];

/** The task the agent holds, then the ones its seats hold, as the sidebar's hover card lists them. */
export function useAlongside(agent: string): Running[] {
  // Helpers too: a helper's own chat shows the task it holds.
  const agents = useRead('agents.list', {}).data?.agents ?? [];
  // A helper's own chat has the words in its stop bar.
  const own = ownRunning(agents.find((a) => a.key === agent)).map(({ saysStopped: _said, ...row }) => row);
  const beside = agents
    .filter((a) => a.hired_from === agent)
    .flatMap((a) => (a.task && a.task.id !== own[0]?.task ? ownRunning(a).map(({ who: _who, ...row }) => row) : []));
  return [...own, ...beside];
}

/** `who` marks a helper's row; `doing`, its step now, shows under the title. */
export type Running = { task: number; at: string; who?: 'sub'; doing?: string; stopped?: boolean; saysStopped?: boolean };

/** A task of the agent's that no helper has room for yet, with the way to start it elsewhere. Never folded away. */
function NoRoomRow({ task, send }: NoRoom) {
  const open = useOpenable(taskOf(task.id));
  const failed = !!send?.failed;
  const sent = !!send && !failed;
  return (
    <div className="flex min-h-7 min-w-0 items-center gap-2 px-1 text-sm">
      <button type="button" {...open} className="flex h-7 min-w-0 flex-1 items-center gap-2 rounded-md text-left hover:bg-hover">
        <span className="grid size-4 shrink-0 place-items-center">
          <STATE.queued.icon size={14} className="text-muted" aria-label={STATE.queued.word} />
        </span>
        <span className="shrink-0 font-mono text-xs text-muted">T{task.id}</span>
        <span className="truncate text-fg">{task.title}</span>
        {failed ? (
          <span className="shrink-0 text-xs text-warning-text">Did not start on {send?.device}</span>
        ) : (
          !sent && <span className="shrink-0 text-xs text-muted">No room for a helper</span>
        )}
      </button>
      {sent ? (
        <span className="flex shrink-0 items-center gap-2 text-xs text-muted">
          <Spinner size={14} />
          Starting a helper
        </span>
      ) : (
        <StartNow task={task} side="top" />
      )}
    </div>
  );
}

/** `ruled`: a line under the list, where the chat box's own rows follow it; there the list shows one row, a stopped one, else the task
 *  being worked, else the first, and the rest behind "N more". */
export function AlongsideStrip({ running, ruled = true, waiting }: { running: Running[]; ruled?: boolean; waiting?: NoRoom }) {
  const now = useNow();
  const [all, setAll] = useState(false);
  const [working, setWorking] = useState<ReadonlySet<number>>(new Set());
  const onWorking = useCallback(
    (task: number, on: boolean) =>
      setWorking((w) => (w.has(task) === on ? w : new Set(on ? [...w, task] : [...w].filter((x) => x !== task)))),
    [],
  );
  const lead = running.find((r) => r.stopped) ?? running.find((r) => working.has(r.task)) ?? running[0];
  const folded = ruled && !all;
  const more = folded ? running.length - 1 : 0;
  return (
    <div aria-label="Working alongside" className={`flex flex-col ${ruled ? 'border-b border-border pb-1' : ''}`}>
      {running.map((r) => (
        // Folded rows stay mounted, hidden, so each still says whether its task is being worked.
        <div key={r.task} className={`min-w-0 items-center gap-1 ${folded && r !== lead ? 'hidden' : 'flex'}`}>
          <div className="min-w-0 flex-1">
            <Row {...r} now={now} onWorking={onWorking} />
          </div>
          {r === lead && more > 0 && (
            <button type="button" onClick={() => setAll(true)} className="h-6 shrink-0 rounded-md px-1.5 text-xs text-muted hover:bg-hover">
              {more} more
            </button>
          )}
        </div>
      ))}
      {waiting && <NoRoomRow {...waiting} />}
    </div>
  );
}
