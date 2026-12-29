// The person's own open requests that are not on their turn: the In progress section above Your turn.
import type { Task } from '@handline/client';
import { agoOrDate } from '@handline/app-core/shared';
import { askedByViewer, foundersTurn } from '@handline/app-core/tasks';
import { useAgents, useNameOf, useRead, useTasks } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import { look } from '#src/ui/taskLook.tsx';
import { waitingLine } from '#src/ui/waitWords.ts';
import { RowBox, useApart } from '#src/requests/SelectBox.tsx';
import { Section } from '#src/requests/Sections.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { LoaderCircle } from 'lucide-react';
import { onHold } from '#src/tools/TasksTab.tsx';

const waits = (t: Task) => !!(t.waiting || t.block_reason || t.hold_reason);
const running = (t: Task) => t.state === 'doing' && !waits(t);

/** Open requests of the person's that wait on no one but their agents, the nearest to Your turn first: moving, waiting, on hold. */
export function useOpenRequests(turnTasks: ReadonlySet<number>): {
  items: Task[];
  held: ReadonlySet<number>;
  /** No list has come yet: `items` says nothing. */
  unread: boolean;
  /** The read failed with nothing to show. */
  failed: boolean;
  retry: () => unknown;
} {
  const me = useMe();
  const now = useNow(60_000 * 10);
  const tasks = useTasks({ state: 'open' });
  const open = tasks.data?.items;
  const read = useRead('people.list', {});
  const people = read.data?.people.filter((p) => !p.removed && p.invited_until === null).length;
  const viewer = { me, alone: (people ?? (read.isError ? 1 : undefined)) !== undefined && (people ?? 1) < 2 };
  const mine = (open ?? []).filter((t) => askedByViewer(t, viewer) && !foundersTurn(t, me) && !turnTasks.has(t.id));
  const held = new Set(mine.filter((t) => onHold(t, now)).map((t) => t.id));
  const rank = (t: Task) => (held.has(t.id) ? 2 : running(t) ? 0 : 1);
  // Nearest Your turn is last in reading order, so the rows that move sit at the bottom of the open list.
  return {
    items: [...mine].sort((a, b) => rank(b) - rank(a)),
    held,
    unread: !open,
    failed: !open && tasks.isError,
    retry: tasks.refetch,
  };
}

/** The In progress section: `items` are the ones shown of what `requested` read. It states no count until that read has come. */
export function InProgress({
  requested,
  items,
  painted,
  onPick,
}: {
  requested: ReturnType<typeof useOpenRequests>;
  items: Task[];
  painted: (id: number) => boolean;
  onPick: (id: number) => void;
}) {
  return (
    <Section
      title="In progress"
      pin="progress"
      icon={<LoaderCircle size={14} aria-hidden className="spin-slow shrink-0 text-accent" />}
      rows={items.map((t) => ({ key: `progress:${t.id}`, scope: 'progress' as const, task: t.id }))}
      count={requested.unread ? null : items.length}
      empty=""
    >
      {requested.failed ? (
        <LoadFailed what="Tasks" retry={requested.retry} className="px-2" />
      ) : (
        requested.unread && <ListLoading rows={2} label="Loading tasks" />
      )}
      {items.map((t) => (
        <Line key={t.id} t={t} held={requested.held.has(t.id)} painted={painted(t.id)} onPick={() => onPick(t.id)} />
      ))}
    </Section>
  );
}

/** One open request: its mark, title, workspace and time, and under them where it stands. */
function Line({ t, held, painted, onPick }: { t: Task; held: boolean; painted: boolean; onPick: () => void }) {
  const agents = useAgents().data?.agents;
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  const workspaceKey = agents?.find((a) => a.key === t.to)?.workspace;
  const workspace = workspaces?.find((w) => w.key === workspaceKey)?.name ?? workspaceKey;
  const nameOf = useNameOf();
  const me = useMe();
  const s = look(t, me);
  let state = waitingLine(t) ?? 'Waiting';
  if (running(t)) state = `${nameOf(t.to)} is working on it`;
  if (held) state = `Paused · nothing moved for ${agoOrDate(t.delivered ?? t.created)}`;
  const row = { key: `progress:${t.id}`, scope: 'progress' as const, task: t.id };
  const apart = useApart(row);
  return (
    <div
      data-pick-key={row.key}
      className={`flex min-w-0 items-start gap-2.5 px-2 py-2 text-sm hover:bg-hover/30 ${painted ? 'bg-selected' : ''} ${apart ? 'opacity-40' : ''}`}
    >
      <RowBox row={row} label={t.title} className="mt-1.5" />
      <button type="button" onClick={onPick} className="flex min-w-0 flex-1 gap-2.5 text-left">
        <span className={`mt-0.5 grid size-5 shrink-0 place-items-center rounded-md ${s.tone}`}>
          <s.icon size={12} strokeWidth={3} />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate">
            <span className="font-medium text-fg">{t.title}</span>
            {workspace && <span className="ml-2 text-xs text-muted">{workspace}</span>}
          </span>
          <span className="block h-4 truncate text-xs leading-4 text-muted">{state}</span>
        </span>
        <span className="shrink-0 text-xs text-muted tabular-nums">{agoOrDate(t.delivered ?? t.created)}</span>
      </button>
    </div>
  );
}
