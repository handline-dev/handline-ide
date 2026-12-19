// The work an agent runs beside its own right now, held at the top of its chat box while it runs: one row per task, which opens the
// task's page. It leaves when the work ends; the chat keeps the task's card as the record.
import { effortLabel, listedModel, modelWord, saysTool, toolOfModel, type ToolModel, agoOrDate } from '@handline/app-core/shared';
import { ChevronRight } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { useRead, useTask } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { useNow } from '@handline/app-react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { HelperTag } from '#src/ui/HelperTag.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { look, STATE, type Lookable } from '#src/ui/taskLook.tsx';

/** A row's mark by the one rule every task card uses (look): the turning mark and its clock only while the task is doing; a task
 *  that waits on the founder shows the hand, and no clock. */
export const alongsideMark = (t: Lookable | undefined) => {
  const s = t ? look(t) : STATE.doing;
  return { working: s === STATE.doing, s };
};

function Row({ task, at, who, runs, doing, now, onWorking }: Running & { now: number; onWorking?: (task: number, on: boolean) => void }) {
  const t = useTask(task).data;
  const title = t?.title;
  const open = useOpenable(taskOf(task));
  const { working, s } = alongsideMark(t);
  useEffect(() => onWorking?.(task, working), [onWorking, task, working]);
  return (
    <button
      type="button"
      {...open}
      title={`${s.word}: T${task}`}
      className="flex w-full min-w-0 flex-col rounded-md px-1 py-1 text-left text-sm hover:bg-hover"
    >
      <span className="flex h-5 w-full min-w-0 items-center gap-2">
        <span className="grid size-4 shrink-0 place-items-center">
          {working ? <ActivityIcon act="working" /> : <s.icon size={14} className="text-muted" aria-label={s.word} />}
        </span>
        {who === 'sub' && <HelperTag />}
        <span className="shrink-0 font-mono text-xs text-muted">T{task}</span>
        <span className="min-w-0 flex-1 truncate text-fg">{title}</span>
        {working && <span className="shrink-0 text-xs text-muted tabular-nums">{agoOrDate(at, now)}</span>}
        <ChevronRight size={14} className="shrink-0 text-muted" aria-hidden />
      </span>
      {(runs || (working && doing)) && (
        <span className="flex w-full min-w-0 items-center gap-2 pl-6 text-xs text-muted">
          {runs && (
            <span className="flex shrink-0 items-center gap-1">
              {runs.tool && <ToolLogo tool={runs.tool} size={12} />}
              {runs.words}
            </span>
          )}
          {working && doing && <span className="min-w-0 flex-1 truncate">{doing}</span>}
        </span>
      )}
    </button>
  );
}

/** The task an agent or a helper holds now, as a row: the chat box's strip and the sidebar hover card both draw it first. */
export const ownRunning = (a: AgentView | undefined): Running[] =>
  a?.task ? [{ task: a.task.id, at: a.state_since, ...(a.hired_from ? { who: 'sub' } : {}) }] : [];

/** What each of `agents` runs on, for their rows: the model and effort, and the tool's mark when more than one tool is in use. */
export function runsOf(agents: readonly AgentView[], { models, tools }: { models: readonly ToolModel[]; tools: readonly string[] }) {
  const toolOf = (a: AgentView) => (a.model ? toolOfModel(models, a.model) : undefined);
  const marked = saysTool(tools, agents.map(toolOf));
  return (a: AgentView): Running['runs'] => {
    const words = [a.model && modelWord(a.model, listedModel(models, a.model)), a.effort && effortLabel(a.effort)]
      .filter(Boolean)
      .join(' · ');
    return words ? { words, ...(marked ? { tool: toolOf(a) } : {}) } : undefined;
  };
}

/** The task the agent holds, then the ones its seats hold, as the sidebar's hover card lists them. */
export function useAlongside(agent: string): Running[] {
  // Helpers too: a helper's own chat shows the task it holds.
  const agents = useRead('agents.list', {}).data?.agents ?? [];
  const own = ownRunning(agents.find((a) => a.key === agent));
  const beside = agents
    .filter((a) => a.hired_from === agent)
    .flatMap((a) => (a.task && a.task.id !== own[0]?.task ? [{ task: a.task.id, at: a.state_since }] : []));
  return [...own, ...beside];
}

/** `who` marks a helper's row; `runs` and `doing`, what works it and its step now, show under the title. */
export type Running = { task: number; at: string; who?: 'sub'; runs?: { words: string; tool?: string }; doing?: string };

/** `ruled`: a line under the list, where the chat box's own rows follow it; there the list shows one row, the task being worked (else
 *  the first), and the rest behind "N more". */
export function AlongsideStrip({ running, ruled = true }: { running: Running[]; ruled?: boolean }) {
  const now = useNow();
  const [all, setAll] = useState(false);
  const [working, setWorking] = useState<ReadonlySet<number>>(new Set());
  const onWorking = useCallback(
    (task: number, on: boolean) =>
      setWorking((w) => (w.has(task) === on ? w : new Set(on ? [...w, task] : [...w].filter((x) => x !== task)))),
    [],
  );
  const lead = running.find((r) => working.has(r.task)) ?? running[0];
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
    </div>
  );
}
