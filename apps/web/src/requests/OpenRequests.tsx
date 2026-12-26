// The person's own open requests that are not on their turn: the In progress section above Your turn.
import type { Task } from '@handline/client';
import { agoOrDate } from '@handline/app-core/shared';
import { askedByViewer, foundersTurn } from '@handline/app-core/tasks';
import { useAgents, useNameOf, useRead, useTasks } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import { look } from '#src/ui/taskLook.tsx';
import { RowBox, useApart } from '#src/requests/SelectBox.tsx';
import { onHold } from '#src/tools/TasksTab.tsx';

const waits = (t: Task) => !!(t.waiting || t.block_reason || t.hold_reason);
const running = (t: Task) => t.state === 'doing' && !waits(t);

/** Open requests of the person's that wait on no one but their agents, the nearest to Your turn first: moving, waiting, on hold. */
export function useOpenRequests(turnTasks: ReadonlySet<number>): {
  items: Task[];
  held: ReadonlySet<number>;
  agentOf: ReadonlyMap<number, string>;
} {
  const me = useMe();
  const now = useNow(60_000 * 10);
  const open = useTasks({ state: 'open' }).data?.items;
  const read = useRead('people.list', {});
  const people = read.data?.people.filter((p) => !p.removed && p.invited_until === null).length;
  const viewer = { me, alone: (people ?? (read.isError ? 1 : undefined)) !== undefined && (people ?? 1) < 2 };
  const mine = (open ?? []).filter((t) => askedByViewer(t, viewer) && !foundersTurn(t, me) && !turnTasks.has(t.id));
  const held = new Set(mine.filter((t) => onHold(t, now)).map((t) => t.id));
  const rank = (t: Task) => (held.has(t.id) ? 2 : running(t) ? 0 : 1);
  // Nearest Your turn is last in reading order, so the rows that move sit at the bottom of the open list.
  const agentOf = new Map((open ?? []).map((t) => [t.id, t.to] as const));
  return { items: [...mine].sort((a, b) => rank(b) - rank(a)), held, agentOf };
}

/** One open request: its mark, title, workspace and time, and under them where it stands. */
export function Line({ t, held, painted, onPick }: { t: Task; held: boolean; painted: boolean; onPick: () => void }) {
  const agents = useAgents().data?.agents;
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  const workspaceKey = agents?.find((a) => a.key === t.to)?.workspace;
  const workspace = workspaces?.find((w) => w.key === workspaceKey)?.name ?? workspaceKey;
  const nameOf = useNameOf();
  const me = useMe();
  const s = look(t, me);
  const why = t.waiting?.text ?? t.block_reason ?? t.hold_reason;
  let state =
    why
      ?.split(/[,;(]/)[0]
      .trim()
      .replace(/^blocked by\b/i, 'Waiting on') ?? 'Waiting';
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
