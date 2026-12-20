// Over the chat's message box: the agent's tasks that wait on the viewer, each with what it asks, so it is seen without a scroll.
import { useAskLine } from '#src/ui/refs.tsx';
import { useAgents, useTask } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ChevronRight } from 'lucide-react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { goToTurnOf } from '#src/tools/TaskTurn.ts';
import { YourTurnMark } from '#src/ui/activityIcon.tsx';
import { onViewer, type Waited } from '#src/ui/waitWords.ts';

const SHOWN = 2;

/** The tasks of `agent` that wait on the viewer now. */
export function useAskPins(agent: string): readonly Waited[] {
  const me = useMe();
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  return (a?.waits_on?.tasks ?? []).filter((t) => onViewer(t, me));
}

export function AskPins({ agent }: { agent: string }) {
  const pins = useAskPins(agent);
  if (!pins.length) return null;
  const more = pins.length - SHOWN;
  return (
    <ul aria-label="Your turn" className="-mb-2 mt-3 flex flex-col divide-y divide-border rounded-xl border border-border">
      {pins.slice(0, SHOWN).map((t) => (
        <AskPin key={t.task} task={t.task} />
      ))}
      {more > 0 && <li className="px-3 py-1.5 text-xs text-muted">+{more} more</li>}
    </ul>
  );
}

function AskPin({ task }: { task: number }) {
  const opens = useOpenable(taskOf(task), { onOpen: () => goToTurnOf(task) });
  const t = useTask(task).data;
  const line = useAskLine();
  const ask = line(t?.turns?.at(-1)?.ask);
  return (
    <li>
      <button
        type="button"
        {...opens}
        className="flex w-full items-start gap-2.5 rounded-xl px-3 py-1.5 text-left text-sm outline-none hover:bg-hover/30 focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
      >
        <span className="mt-0.5 grid size-4 shrink-0 place-items-center">
          <YourTurnMark />
        </span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="truncate">
            <span className="mr-1 text-muted">T{task}</span>
            {t?.title}
          </span>
          {ask && <span className="truncate text-xs text-waiting">{ask}</span>}
        </span>
        <ChevronRight size={14} aria-hidden className="mt-0.5 shrink-0 text-muted" />
      </button>
    </li>
  );
}
