// Over the message box: the one bar for whatever stops or holds the agent (what it says is app-core's agentBarOf, shared with the phone).
import { agentBarOf, type AgentBar as Bar, type BarAction, type BarContext } from '@handline/app-core/agents';
import { agoOrDate, activityOf, clockTime } from '@handline/app-core/shared';
import { useAgentPlace, useAgents, usePending, useRead, useTask, useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { usePersisted } from '#src/persist/kv.ts';
import type { AgentView } from '@handline/client';
import {
  AlertCircle,
  ArrowLeftRight,
  ArrowRightLeft,
  Ban,
  Clock,
  CloudOff,
  Download,
  KeyRound,
  Pause,
  Play,
  PowerOff,
  X,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { SwitchPick } from '#src/chat/agent/AccountSwitch.tsx';
import { useNeedsLogin } from '#src/chat/agent/HoldBar.tsx';
import { SetGoingButton, useSwitchRows } from '#src/chat/agent/SetGoing.tsx';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useLost } from '#src/connection/lost.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { LoginActions } from '#src/usage/LoginNeed.tsx';
import { RunOnMenu } from '#src/tools/RunsOn.tsx';

const TONE = {
  stop: 'border-danger/30 bg-danger/10',
  wait: 'border-warning/30 bg-warning/10',
  busy: 'border-border',
} as const;

const WAIT_MARK: Record<string, typeof Clock> = {
  seat_machine: PowerOff,
  seat_allowed: Ban,
  machine_silent: CloudOff,
  pending_move: ArrowRightLeft,
  paused: Pause,
  login_on: KeyRound,
  device_offline: CloudOff,
  task_move_failed: ArrowRightLeft,
};

function Mark({ bar }: { bar: Bar }) {
  if (bar.tone === 'busy') return <Spinner size={16} />;
  if (bar.tone === 'stop') return <AlertCircle size={16} className="text-danger" aria-label="Stopped" />;
  const Icon = WAIT_MARK[bar.kind] ?? Clock;
  return <Icon size={16} className="text-warning-text" aria-label="Waiting" />;
}

/** The bar to show for `agent`, with the account a switch would take; null when nothing stops or holds it. */
export function useAgentBar(agent: string) {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const label = useAccountLabel();
  const now = useNow();
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === a?.workspace);
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.id === ws?.machine);
  const rows = useSwitchRows(agent);
  const { at, loginOn } = useAgentPlace(agent);
  const [dismissedTaskMove, dismissTaskMove] = usePersisted(`bar/dismissed-task-move/${agent}`, '');
  const [dismissedMove, dismissMove] = usePersisted(`bar/dismissed-move/${agent}`, '');
  const loginExpired = useNeedsLogin(a, a ? activityOf(a) : null);
  const heldTask = a?.status?.reason === 'paused' ? (a.status.tasks[0] ?? null) : null;
  const pausedTitle = useTask(heldTask ?? 0, { enabled: heldTask !== null }).data?.title ?? null;
  if (!a) return { a, bar: null, rows: [], at: null, dismissMove: () => undefined, dismissTaskMove: () => undefined };
  // A spare with no room left is no spare: only one with room, or not read yet.
  const best = rows.find((r) => !r.current && r.room !== 0);
  const context: BarContext = {
    name: a.name,
    account: label,
    tool: (vendor) => vendorOf(vendor).name,
    loginExpired,
    dismissedMove: dismissedMove || null,
    spare: best ? { account: best.name, room: best.room } : null,
    device: device?.name ?? null,
    workspace: ws?.name ?? null,
    place: at?.place ?? null,
    loginOn,
    dismissedTaskMove: dismissedTaskMove ? Number(dismissedTaskMove) : null,
    pausedTitle,
    clock: clockTime,
    ago: (seconds) => agoOrDate(new Date(seconds * 1000).toISOString(), now),
  };
  const failed = at?.place.state?.kind === 'failed' ? at.place.state.action : null;
  return {
    a,
    bar: agentBarOf(a, context),
    rows,
    at,
    dismissMove: () => dismissMove(a.move_failed?.at ?? ''),
    dismissTaskMove: () => dismissTaskMove(String(failed ?? '')),
  };
}

export function AgentBar({ agent }: { agent: string }) {
  const state = useAgentBar(agent);
  return <BarView agent={agent} state={state} />;
}

/** The bar for a state read once by the caller, so what sits beside it follows the same read. */
export function BarView({ agent, state }: { agent: string; state: ReturnType<typeof useAgentBar> }) {
  const { a, bar, rows, at, dismissMove, dismissTaskMove } = state;
  if (!a || !bar) return null;
  return (
    <div role="status" className={`mb-2 flex min-w-0 items-center gap-3 rounded-lg border px-3 py-2 text-sm ${TONE[bar.tone]}`}>
      <span className="grid size-4 shrink-0 place-items-center">
        <Mark bar={bar} />
      </span>
      <span className="min-w-0 flex-1 truncate">
        <span>{bar.subject}</span>
        {bar.reason && <span className="text-muted">{` · ${bar.reason}`}</span>}
      </span>
      {bar.actions.length > 0 && (
        <span className="flex shrink-0 items-center gap-2">
          {bar.actions.map((action) => (
            <Action
              key={action}
              action={action}
              agent={agent}
              view={a}
              task={bar.task}
              rows={rows}
              at={at}
              dismiss={{ move: dismissMove, taskMove: dismissTaskMove }}
            />
          ))}
        </span>
      )}
    </div>
  );
}

function Action({
  action,
  agent,
  view,
  task,
  rows,
  at,
  dismiss,
}: {
  action: BarAction;
  agent: string;
  view: AgentView;
  task: number | null;
  rows: ReturnType<typeof useSwitchRows>;
  at: ReturnType<typeof useAgentBar>['at'];
  dismiss: { move: () => void; taskMove: () => void };
}) {
  const switchNow = useWrite('agent.switch_now', agent);
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const resume = useWrite('daemon.resume');
  const sendNow = useWrite('task.send_now');
  const lost = useLost();
  const one = usePending('task.send_now').some((w) => w.task === task);
  const all = usePending('daemon.resume').length > 0;
  const runOne = useAction();
  const resumeAll = useAction();
  const login = view.needs_login;
  const none = { onClick: undefined };
  const node: ReactNode =
    action === 'retry' ? (
      <SetGoingButton agent={agent} going={{ go: 'retry', account: null, room: null }} terminal={none} primary />
    ) : action === 'login' && login ? (
      <LoginActions need={login} bare />
    ) : action === 'login' ? (
      <SetGoingButton agent={agent} going={{ go: 'login', account: null, room: null }} terminal={none} primary />
    ) : action === 'connect' && login ? (
      <LoginActions need={login} connect agent={agent} />
    ) : action === 'install' && login ? (
      <>
        <InstallButton tool={login.vendor} variant="primary" icon={<Download />}>
          Install
        </InstallButton>
        <Installing tool={login.vendor} />
      </>
    ) : action === 'accounts' ? (
      <Button variant="primary" icon={<KeyRound />} onClick={() => openSettings({ section: 'accounts' })}>
        Accounts
      </Button>
    ) : action === 'switch' ? (
      <SwitchPick rows={rows} pending={switchNow.isPending} go={(account) => switchNow.mutate({ agent, account, request_id: uuid() })} />
    ) : action === 'move_now' && view.pending_move ? (
      <Button
        variant="primary"
        icon={<ArrowRightLeft />}
        busy={moveNow.isPending}
        disabled={moveCancel.isPending}
        onClick={() => moveNow.mutate({ agent, account: view.pending_move!.to, request_id: uuid() })}
      >
        Move now
      </Button>
    ) : action === 'dismiss_move' || action === 'dismiss_task_move' ? (
      <Button icon={<X />} onClick={action === 'dismiss_move' ? dismiss.move : dismiss.taskMove}>
        Dismiss
      </Button>
    ) : action === 'take_over' && at ? (
      <RunOnMenu
        runOn={at.runOn}
        trigger={
          <Button variant="primary" icon={<ArrowLeftRight />} disabled={at.runOn.moving}>
            Take over
          </Button>
        }
      />
    ) : action === 'run_one' && task !== null ? (
      <Button
        variant="primary"
        icon={<Play />}
        busy={one || runOne.busy}
        disabled={lost || all || resumeAll.busy}
        onClick={() => void runOne.go(() => sendNow.mutateAsync({ task }))}
      >
        Run this one
      </Button>
    ) : action === 'resume_all' ? (
      <Button
        busy={all || resumeAll.busy}
        disabled={lost || one || runOne.busy}
        onClick={() => void resumeAll.go(() => resume.mutateAsync({}))}
      >
        Resume all
      </Button>
    ) : action === 'cancel_move' ? (
      <Button busy={moveCancel.isPending} disabled={moveNow.isPending} onClick={() => moveCancel.mutate({ agent, request_id: uuid() })}>
        Cancel
      </Button>
    ) : null;
  return node;
}
