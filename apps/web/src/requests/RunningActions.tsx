// The actions still running, wherever their lists carry them: a workspace's move, a device's update or make-main, an agent's start or
// takeover of a chat. The bell's popover lists them above the alerts; a row opens where its job lives.
import { useAgents, useMovingTasks, useNameOf, useRead } from '@handline/app-data';
import { Spinner } from '#src/ui/Loading.tsx';
import { chatOf, taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { goPage } from '#src/layout/openTab.tsx';
import { openSettings } from '#src/settings/open.ts';
import { openInstall, toolLabel, useInstalls } from '#src/install/InstallModal.tsx';
import { openMoveWindow } from '#src/workspace/MoveTo.tsx';
import { percentOf } from '#src/workspace/moveRun.ts';

type Running = {
  key: string;
  /** What it is doing, as a short phrase ("Moving shop"). */
  name: string;
  /** 0..100 when it can count, else null: the stage's words stand in. */
  percent: number | null;
  stage: string;
  /** Where the job lives. */
  opens: { agent: string } | { go: () => void };
};

const share = (p: { done: number; of: number } | undefined) => (p && p.of > 0 ? Math.min(100, Math.floor((p.done / p.of) * 100)) : null);

/** Every action that runs now. Pairing and login wait on the person and failures stay on their rows, so neither is listed. */
export function useRunningActions(): Running[] {
  const nameOf = useNameOf();
  const workspaces = useRead('workspaces.list', {}).data?.workspaces ?? [];
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const agents = useAgents().data?.agents ?? [];
  const taskMoves = useMovingTasks().map((m): Running => ({
    key: `task_move:${m.task}`,
    name: `Moving T${m.task} to ${m.to}`,
    percent: null,
    stage: m.stage,
    opens: { go: () => goPage(taskOf(m.task), `T${m.task}`) },
  }));
  const installs = useInstalls().running.map((i): Running => ({
    key: `install:${i.tool}`,
    name: `Installing ${toolLabel(i.tool)}`,
    percent: null,
    stage: 'installing',
    opens: { go: () => openInstall(i.tool) },
  }));
  const moves = workspaces.flatMap((w): Running[] =>
    w.moving
      ? [
          {
            key: `move:${w.key}`,
            name: `Moving ${w.name}`,
            percent: percentOf(w.moving),
            stage: w.moving.stage,
            opens: { go: () => openMoveWindow(w.key) },
          },
        ]
      : [],
  );
  const devices = nodes.flatMap((n): Running[] => {
    const last = n.last_action;
    // A running update is the status bar's Updating item, so it is not listed here too.
    if (last?.state !== 'running' || last.kind !== 'make_main') return [];
    const word = 'Making main';
    return [
      {
        key: `${last.kind}:${n.id}`,
        name: `${word} ${n.name}`,
        percent: share(last.progress),
        stage: last.stage,
        opens: { go: () => openSettings({ section: 'devices', device: n.id }) },
      },
    ];
  });
  const chats = agents.flatMap((a): Running[] => {
    const last = a.last_action;
    if (last?.state !== 'running' || (last.kind !== 'agent_start' && last.kind !== 'continue_chat')) return [];
    const word = last.kind === 'agent_start' ? 'Starting' : 'Taking over the chat of';
    return [
      {
        key: `${last.kind}:${a.key}`,
        name: `${word} ${nameOf(a.key)}`,
        percent: share(last.progress),
        stage: last.stage,
        opens: { agent: a.key },
      },
    ];
  });
  return [...moves, ...taskMoves, ...devices, ...chats, ...installs];
}

const rowLook = 'flex min-h-8 w-full items-center gap-2 rounded-md px-2 text-left hover:bg-hover focus-visible:bg-hover';

function Body({ r }: { r: Running }) {
  return (
    <>
      <Spinner size={12} className="shrink-0 text-accent" />
      <span className="min-w-0 flex-1 truncate">{r.name}</span>
      {r.percent === null ? (
        <span className="shrink-0 text-xs text-muted">{r.stage}</span>
      ) : (
        <>
          <span className="h-1 w-14 shrink-0 overflow-hidden rounded-full bg-border">
            <span className="block h-full bg-accent" style={{ width: `${r.percent}%` }} />
          </span>
          <span className="w-8 shrink-0 text-right text-xs text-muted tabular-nums">{r.percent}%</span>
        </>
      )}
    </>
  );
}

function ChatRow({ r, agent, onOpened }: { r: Running; agent: string; onOpened: () => void }) {
  const open = useOpenable(chatOf(agent), { onOpen: onOpened });
  return (
    <button type="button" {...open} className={rowLook}>
      <Body r={r} />
    </button>
  );
}

function GoRow({ r, go, onOpened }: { r: Running; go: () => void; onOpened: () => void }) {
  const press = () => {
    onOpened();
    go();
  };
  return (
    <button type="button" className={rowLook} onClick={press}>
      <Body r={r} />
    </button>
  );
}

/** The bell popover's top section: one row per running action, a line under it. Nothing when none runs. */
export function RunningSection({ rows, onOpened }: { rows: Running[]; onOpened: () => void }) {
  if (!rows.length) return null;
  return (
    <div className="flex flex-col border-b border-border pb-1">
      <p className="py-1 pl-2 text-xs font-medium text-muted">Running</p>
      {rows.map((r) =>
        'agent' in r.opens ? (
          <ChatRow key={r.key} r={r} agent={r.opens.agent} onOpened={onOpened} />
        ) : (
          <GoRow key={r.key} r={r} go={r.opens.go} onOpened={onOpened} />
        ),
      )}
    </div>
  );
}
