// The work an agent runs beside its own right now, held at the top of its chat box while it runs: one row per task, which opens the
// task's page. It leaves when the work ends; the chat keeps the task's card as the record.
import { ChevronRight } from 'lucide-react';
import { runningAlongside } from '@handline/app-core';
import { useAgents, useChat, useTask } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { ago, useNow } from '#src/format/time.ts';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { look, STATE, type Lookable } from '#src/ui/taskLook.tsx';

/** A row's mark by the one rule every task card uses (look): the turning mark and its clock only while the task is doing; a task
 *  that waits on the founder shows the hand, and no clock. */
export const alongsideMark = (t: Lookable | undefined) => {
  const s = t ? look(t) : STATE.doing!;
  return { working: s === STATE.doing, s };
};

function Row({ task, at, who, now }: Running & { now: number }) {
  const t = useTask(task).data;
  const title = t?.title;
  const open = useOpenable(taskOf(task));
  const { working, s } = alongsideMark(t);
  return (
    <button
      type="button"
      {...open}
      title={`${s.word}: T${task}`}
      className="flex h-7 w-full min-w-0 items-center gap-2 rounded-md px-1 text-left text-sm hover:bg-hover"
    >
      <span className="grid size-4 shrink-0 place-items-center">
        {working ? <ActivityIcon act="working" /> : <s.icon size={14} className="text-muted" aria-label={s.word} />}
      </span>
      {who === 'sub' && <span className="shrink-0 rounded-sm border border-border px-1 text-xs text-muted">Sub</span>}
      <span className="shrink-0 font-mono text-xs text-muted">T{task}</span>
      <span className="min-w-0 flex-1 truncate text-fg">{title}</span>
      {working && <span className="shrink-0 text-xs text-muted tabular-nums">{ago(at, now)}</span>}
      <ChevronRight size={14} className="shrink-0 text-muted" aria-hidden />
    </button>
  );
}

/** The task an agent holds now, as a row: the chat box's strip and the sidebar hover card both draw it first. */
export const ownRunning = (a: AgentView | undefined, who?: Running['who']): Running[] =>
  a?.task ? [{ task: a.task.id, at: a.state_since, ...(who ? { who } : {}) }] : [];

/** The task the agent holds, then the ones it runs beside it, oldest first. */
export function useAlongside(agent: string): Running[] {
  const own = ownRunning(useAgents().data?.agents.find((a) => a.key === agent));
  const beside = runningAlongside(useChat(agent).items).filter((r) => r.task !== own[0]?.task);
  return [...own, ...beside];
}

/** `who` marks whether the agent itself or one of its sub-agents works it, where both show. */
export type Running = { task: number; at: string; who?: 'main' | 'sub' };

/** `ruled`: a line under the list, where the chat box's own rows follow it. */
export function AlongsideStrip({ running, ruled = true }: { running: Running[]; ruled?: boolean }) {
  const now = useNow();
  return (
    <div aria-label="Working alongside" className={`flex flex-col ${ruled ? 'border-b border-border pb-1' : ''}`}>
      {running.map((r) => (
        <Row key={r.task} {...r} now={now} />
      ))}
    </div>
  );
}
