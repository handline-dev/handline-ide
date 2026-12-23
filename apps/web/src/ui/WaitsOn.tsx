// Why an agent at rest waits: one line at its chat's foot, rows in its hover cards, both naming the tasks in one order (waitOrder); and
// what it asks the viewer, a row per task with its ask.
import { useAskLine } from '#src/ui/refs.tsx';
import { useNameOf, useTasks } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import { isPerson, isPersonKey, type LaterAt, laterWhen } from '@handline/app-core/shared';
import type { Task } from '@handline/client';
import { Hourglass } from 'lucide-react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { goToTurnOf } from '#src/tools/TaskTurn.ts';
import { STATE } from '#src/ui/taskLook.tsx';
import { Linked } from '#src/ui/Markdown.tsx';
import { onViewer, type Shown, waitOrder, type Waited } from '#src/ui/waitWords.ts';

/** "Later · Sun 20" for a task the viewer put off, as its own page says it; null while it is not. */
function useLaterWord() {
  const now = useNow();
  return (t: Waited) => (t.later ? `Later · ${laterWhen(t.later as LaterAt, now)}` : null);
}

/** How many rows a hover card lists before "+N more". */
const CARD_ROWS = 4;

/** A waited task with its title, and, when only the agent's status named it, its state and who from the task's own read. */
function shownOf(w: Waited, t: Task | undefined): Shown {
  if (!t) return w;
  if (!w.fromStatus) return { ...w, title: t.title, blockedBy: t.blocked_by };
  const acting = t.acting ?? t.to;
  const state =
    t.state === 'draft'
      ? 'draft'
      : t.turns?.length && isPersonKey(acting)
        ? 'waiting'
        : t.state === 'doing' || t.state === 'blocked'
          ? t.state
          : 'queued';
  return { ...w, title: t.title, blockedBy: t.blocked_by, state, acting };
}

/** `tasks` read and put in the order every waits view names them. */
export function useShownWaits(agent: string, tasks: readonly Waited[]): Shown[] {
  const me = useMe();
  const read = useTasks({ ids: tasks.map((t) => t.task) }).data?.items;
  return waitOrder(
    tasks.map((w) =>
      shownOf(
        w,
        read?.find((t) => t.id === w.task),
      ),
    ),
    me,
    agent,
  );
}

/** "Waiting on <who> · <task> <title> · +3 more", or "Waits on you · Run <task> <title>": only the title is cut. */
export function WaitsLine({ agent, tasks }: { agent: string; tasks: readonly Waited[] }) {
  const me = useMe();
  const nameOf = useNameOf();
  const laterOf = useLaterWord();
  const [first, ...rest] = useShownWaits(agent, tasks);
  if (!first) return null;
  const later = laterOf(first);
  if (later)
    return (
      <span className="flex min-w-0 items-center text-xs text-muted">
        <span className="shrink-0 whitespace-pre">{later} · </span>
        <span className="shrink-0 whitespace-pre">
          <Linked text={`T${first.task}`} />
        </span>
        {first.title && <span className="min-w-0 truncate">&nbsp;{first.title}</span>}
        {rest.length > 0 && <span className="shrink-0 whitespace-pre"> · +{rest.length} more</span>}
      </span>
    );
  const mine = onViewer(first, me);
  const who = !mine && first.acting && first.acting !== agent ? nameOf(first.acting) : null;
  return (
    <span className="flex min-w-0 items-center text-xs text-muted">
      <span className={`shrink-0 whitespace-pre ${mine ? 'font-medium text-warning-text' : ''}`}>
        {/* eslint-disable-next-line handline/copy -- the approved words */}
        {mine ? 'Waits on you' : 'Waiting on'}
        {who ? ` ${who}` : ''}
        {mine || who ? ' · ' : ' '}
        {mine && first.state === 'draft' ? 'Run ' : ''}
      </span>
      <span className={`shrink-0 whitespace-pre ${mine ? 'text-fg' : ''}`}>
        <Linked text={`T${first.task}`} />
      </span>
      {first.title && <span className={`min-w-0 truncate ${mine ? 'text-fg' : ''}`}>&nbsp;{first.title}</span>}
      {rest.length > 0 && <span className="shrink-0 whitespace-pre"> · +{rest.length} more</span>}
    </span>
  );
}

/** A hover card's "Waiting on": a row per task, number, title and who, the viewer's own as Your turn or Draft. */
export function WaitsRows({ agent, tasks }: { agent: string; tasks: readonly Waited[] }) {
  const me = useMe();
  const nameOf = useNameOf();
  const shown = useShownWaits(agent, tasks);
  const laterOf = useLaterWord();
  const whoOf = (t: Shown) => {
    const later = laterOf(t);
    if (later) return later;
    if (onViewer(t, me)) return <span className="text-warning-text">{t.state === 'draft' ? 'Draft' : 'Your turn'}</span>;
    return t.acting && t.acting !== agent ? nameOf(t.acting) : null;
  };
  return (
    <div className="flex flex-col text-xs">
      <span className="flex items-center gap-1.5 text-muted">
        <Hourglass size={12} aria-hidden />
        Waiting on
      </span>
      {shown.slice(0, CARD_ROWS).map((t) => (
        <span key={t.task} className="flex h-6 items-center gap-2">
          <span className="shrink-0 text-muted tabular-nums">
            <Linked text={`T${t.task}`} />
          </span>
          <span className="min-w-0 flex-1 truncate text-fg">{t.title}</span>
          <span className="shrink-0 text-muted">{whoOf(t)}</span>
        </span>
      ))}
      {shown.length > CARD_ROWS && <span className="text-muted">+{shown.length - CARD_ROWS} more</span>}
    </div>
  );
}

/** How many asks a hover card lists before "+N more". */
const ASK_ROWS = 2;

/** What a task's open turn asks the viewer `me`, as `line` writes it; none while the turn on top is not theirs. */
export const askOf = (t: Task | undefined, me: string, line: (ask: string | undefined) => string): string | undefined =>
  t?.turns?.length && isPerson(t.acting ?? '', me) ? line(t.turns.at(-1)?.ask) || undefined : undefined;

/** A hover card's "Your turn · N": a row per task on the viewer, its number and title over its ask; a click opens it at the ask. */
export function AsksRows({ tasks }: { tasks: readonly Waited[] }) {
  const Hand = STATE.waiting.icon;
  const read = useTasks({ ids: tasks.map((t) => t.task) }).data?.items;
  return (
    <div className="flex flex-col text-xs">
      <span className="flex items-center gap-1.5 font-medium text-waiting">
        <Hand size={12} aria-hidden />
        {STATE.waiting.word} · {tasks.length}
      </span>
      {tasks.slice(0, ASK_ROWS).map((w) => (
        <AskRow key={w.task} id={w.task} task={read?.find((t) => t.id === w.task)} />
      ))}
      {tasks.length > ASK_ROWS && <span className="pl-4.5 text-muted">+{tasks.length - ASK_ROWS} more</span>}
    </div>
  );
}

function AskRow({ id, task }: { id: number; task: Task | undefined }) {
  const opens = useOpenable(taskOf(id), { onOpen: () => goToTurnOf(id) });
  const me = useMe();
  const line = useAskLine();
  const ask = askOf(task, me, line);
  return (
    <button
      type="button"
      {...opens}
      className="-mx-1 flex min-w-0 flex-col rounded-sm py-0.5 pr-1 pl-5.5 text-left outline-none hover:bg-hover focus-visible:bg-hover"
    >
      <span className="w-full truncate">
        <span className="mr-1 text-muted tabular-nums">T{id}</span>
        <span className="text-fg">{task?.title}</span>
      </span>
      {ask && <span className="line-clamp-2 w-full text-waiting">{ask}</span>}
    </button>
  );
}
