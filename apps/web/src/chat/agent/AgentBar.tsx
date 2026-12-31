// Over the message box: the one bar for whatever stops or holds the agent (what it says is app-core's agentBarOf, shared with the phone).
import { agentBarOf, type AgentBar as Bar, type BarAction, type BarContext } from '@handline/app-core/agents';
import { agoOrDate } from '@handline/app-core/shared';
import {
  useAgentDevice,
  useAgentDevicePick,
  useAgentPlace,
  useAgents,
  usePending,
  useHelperStart,
  useRead,
  useTask,
  useWrite,
} from '@handline/app-data';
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
  RotateCw,
  X,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { HeldLine } from '#src/chat/agent/HeldLine.tsx';
import { SwitchPick } from '#src/chat/agent/SwitchPick.tsx';
import { useNeedsLogin } from '#src/chat/agent/HoldBar.tsx';
import { SetGoingButton, useLimitContext } from '#src/chat/agent/SetGoing.tsx';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useLost } from '#src/connection/lost.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { LoginActions } from '#src/usage/LoginNeed.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { MoveMenu } from '#src/tools/RunsOn.tsx';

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

/** The failed task move dismissed in `agent`'s chat, by its action id. */
export const useDismissedTaskMove = (agent: string) => usePersisted(`bar/dismissed-task-move/${agent}`, '');

/** The bar to show for `agent`, with the account a switch would take; null when nothing stops or holds it. */
export function useAgentBar(agent: string) {
  // useAgents leaves helpers out; the one bar a helper's chat has is its own start.
  const helper = useRead('agents.list', {}).data?.agents.find((x) => x.key === agent && x.hired_from);
  const starting = useHelperStart(helper);
  const listed = useAgents().data?.agents.find((x) => x.key === agent);
  const a = listed ?? helper;
  const limit = useLimitContext();
  const now = useNow();
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === a?.workspace);
  const device = useAgentDevice(agent);
  const { at, loginOn, task: ownTask } = useAgentPlace(agent);
  const own = useTask(ownTask ?? 0, { enabled: ownTask !== undefined }).data;
  const pick = useAgentDevicePick(agent);
  const sending = at?.place.state?.kind === 'starting' || at?.place.state?.kind === 'unstarted';
  const [dismissedTaskMove, dismissTaskMove] = useDismissedTaskMove(agent);
  const [dismissedMove, dismissMove] = usePersisted(`bar/dismissed-move/${agent}`, '');
  const loginExpired = useNeedsLogin(a);
  const context: BarContext = {
    ...limit,
    tool: (vendor) => vendorOf(vendor).name,
    loginExpired,
    dismissedMove: dismissedMove || null,
    device: device?.name ?? null,
    workspace: ws?.name ?? null,
    place: at?.place ?? null,
    // A waiting task's send says itself where it starts.
    deviceMove: sending ? null : (pick?.deviceMove ?? null),
    loginOn,
    helperStart: starting.start,
    dismissedTaskMove: dismissedTaskMove ? Number(dismissedTaskMove) : null,
    pausedTitle: null,
    ago: (seconds) => agoOrDate(new Date(seconds * 1000).toISOString(), now),
  };
  // The bar says which task it names; its title is read, then the bar is said with it.
  const namedTask = a ? (agentBarOf(a, context)?.task ?? null) : null;
  const pausedTitle = useTask(namedTask ?? 0, { enabled: namedTask !== null }).data?.title ?? null;
  if (!a)
    return {
      a,
      bar: null,
      at: null,
      retryMove: null,
      startTask: undefined,
      dismissMove: () => undefined,
      dismissTaskMove: () => undefined,
    };
  const move = context.deviceMove ?? at?.place.state;
  const failed = move?.kind === 'failed' ? move.action : null;
  return {
    a,
    bar: a === helper && !starting.start ? null : agentBarOf(a, { ...context, pausedTitle }),
    at,
    retryMove: pick && { run: pick.retry, busy: pick.retrying },
    startTask: starting.task ?? own,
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
  const { a, bar, at, retryMove, startTask, dismissMove, dismissTaskMove } = state;
  if (!a || !bar) return null;
  return (
    <div role="status" className={`mb-2 flex min-w-0 items-center gap-3 rounded-lg border px-3 py-2 text-sm ${TONE[bar.tone]}`}>
      <span className="grid size-4 shrink-0 place-items-center">
        <Mark bar={bar} />
      </span>
      {bar.tasks.length > 0 ? (
        <span className="min-w-0 flex-1">
          <HeldLine bar={bar} />
        </span>
      ) : (
        // The reason wraps under the subject when both do not fit; its dot then falls outside the box and is clipped.
        <span className="flex min-w-0 flex-1 flex-wrap gap-x-3 overflow-hidden">
          <span className="max-w-full truncate" title={bar.subject}>
            {bar.subject}
          </span>
          {bar.reason && (
            <span className="relative max-w-full text-muted">
              <span aria-hidden className="absolute -left-2">
                ·
              </span>
              <span className="block truncate" title={bar.reason}>
                {bar.reason}
              </span>
            </span>
          )}
        </span>
      )}
      {bar.actions.length > 0 && (
        <span className="flex shrink-0 items-center gap-2">
          {bar.actions.map((action) => (
            <Action
              key={action}
              action={action}
              agent={agent}
              view={a}
              task={bar.task}
              at={at}
              retryMove={retryMove}
              startTask={startTask}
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
  at,
  retryMove,
  startTask,
  dismiss,
}: {
  action: BarAction;
  agent: string;
  view: AgentView;
  task: number | null;
  at: ReturnType<typeof useAgentBar>['at'];
  retryMove: ReturnType<typeof useAgentBar>['retryMove'];
  startTask: ReturnType<typeof useAgentBar>['startTask'];
  dismiss: { move: () => void; taskMove: () => void };
}) {
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const resume = useWrite('daemon.resume');
  const forceStart = useWrite('agent.force_start', agent);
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
    ) : action === 'switch' || action === 'switch_tool' ? (
      <SwitchPick agent={agent} primary />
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
    ) : action === 'take_over' && at && view.task ? (
      <MoveMenu
        task={view.task.id}
        place={at.place}
        runOn={at.runOn}
        trigger={
          <Button variant="primary" icon={<ArrowLeftRight />} disabled={at.runOn.moving}>
            Take over
          </Button>
        }
      />
    ) : action === 'try_move' && retryMove ? (
      <Button variant="primary" icon={<RotateCw />} busy={retryMove.busy} disabled={lost} onClick={retryMove.run}>
        Try again
      </Button>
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
    ) : action === 'start_now' ? (
      <Button variant="primary" icon={<Play />} busy={forceStart.isPending} disabled={lost} onClick={() => forceStart.mutate({ agent })}>
        Start now
      </Button>
    ) : action === 'start_on' ? (
      <StartNow task={startTask} side="top" />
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
