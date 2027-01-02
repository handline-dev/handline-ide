// Over the message box: the one bar for whatever stops or holds the agent (what it says is app-core's agentBarOf, shared with the phone).
import { agentBarOf, type AgentBar as Bar, type BarAction, type BarContext } from '@handline/app-core/agents';
import { activityOf, standbyOf } from '@handline/app-core/shared';
import {
  useAgentDevice,
  useAgentDevicePick,
  useAgentPlace,
  useAgents,
  moveConfirmOf,
  unlessTooLate,
  usePending,
  useHelperStart,
  useHoldNames,
  useNameOf,
  useRead,
  useSwitchNames,
  switchSaid,
  useTask,
  useWrite,
} from '@handline/app-data';
import { usePersisted } from '#src/persist/kv.ts';
import type { AgentView } from '@handline/client';
import {
  AlertCircle,
  ArrowLeftRight,
  ArrowRightLeft,
  Ban,
  Clock,
  CloudOff,
  Gauge,
  Hourglass,
  KeyRound,
  Pause,
  Play,
  PowerOff,
  RefreshCw,
  RotateCw,
  TriangleAlert,
  X,
} from 'lucide-react';
import { useEffect, useRef, type ReactNode } from 'react';
import { HeldLine } from '#src/chat/agent/HeldLine.tsx';
import { ChangeAccount } from '#src/chat/agent/SwitchPick.tsx';
import { useNeedsLogin } from '#src/chat/agent/HoldBar.tsx';
import { SetGoingButton, useLimitContext } from '#src/chat/agent/SetGoing.tsx';
import { isSwitchAction, SwitchAction } from '#src/chat/agent/SettingSwitch.tsx';
import { DeviceCliInstall } from '#src/chat/agent/DeviceCliInstall.tsx';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useDevices } from '#src/settings/data/devices.ts';
import { ModeMenu } from '#src/settings/ThisMacMode.tsx';
import { useLost } from '#src/connection/lost.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { Bar as BarFrame, BarWords } from '#src/ui/Bar.tsx';
import { LoginActions } from '#src/usage/LoginNeed.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { MoveMenu } from '#src/tools/RunsOn.tsx';

const WAIT_MARK: Record<string, typeof Clock> = {
  load: Hourglass,
  limit: Gauge,
  seat_machine: PowerOff,
  seat_allowed: Ban,
  machine_silent: CloudOff,
  pending_move: ArrowRightLeft,
  pending_switch: ArrowRightLeft,
  switch_failed: ArrowRightLeft,
  task_move_waiting: ArrowRightLeft,
  paused: Pause,
  login_on: KeyRound,
  device_offline: CloudOff,
  task_move_failed: ArrowRightLeft,
  tool_old: TriangleAlert,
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
  // useAgents leaves helpers out; a helper's chat has its own start bar, and the stop bar when the daemon raised one.
  const helper = useRead('agents.list', {}).data?.agents.find((x) => x.key === agent && x.hired_from);
  const starting = useHelperStart(helper);
  const listed = useAgents().data?.agents.find((x) => x.key === agent);
  const a = listed ?? helper;
  const devices = useRead('devices.list', {}).data?.devices;
  const limit = useLimitContext();
  const switchNames = useSwitchNames(agent);
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === a?.workspace);
  const device = useAgentDevice(agent);
  const { at, loginOn, task: ownTask } = useAgentPlace(agent);
  const own = useTask(ownTask ?? 0, { enabled: ownTask !== undefined }).data;
  const pick = useAgentDevicePick(agent);
  // Start now on a Standby bar sends the task its hold names, which need not be the one the agent works on.
  const held = useTask(a?.status?.standby?.task ?? 0, { enabled: !!a?.status?.standby }).data;
  const sending = at?.place.state?.kind === 'starting' || at?.place.state?.kind === 'unstarted';
  const [dismissedTaskMove, dismissTaskMove] = useDismissedTaskMove(agent);
  const [dismissedMove, dismissMove] = usePersisted(`bar/dismissed-move/${agent}`, '');
  const loginExpired = useNeedsLogin(a);
  const hereNode = useDevices().rows.find((r) => r.here)?.node?.id ?? null;
  const names = useHoldNames();
  const hold = a?.status?.standby;
  const context: BarContext = {
    ...limit,
    toolUpdateAllowed: !!devices?.find((device) => device.id === a?.tool_update?.device)?.may?.includes('update'),
    tool: (vendor) => vendorOf(vendor).name,
    switchSaid: switchSaid(a?.setting_switch, switchNames),
    loginExpired,
    dismissedMove: dismissedMove || null,
    // A wait is on the device the session is on or was last on, which Automatic's next pick may not be.
    device: pick?.device ?? device?.name ?? null,
    workspace: ws?.name ?? null,
    place: at?.place ?? null,
    // A waiting task's send says itself where it starts.
    deviceMove: sending ? null : (pick?.deviceMove ?? null),
    loginOn,
    standby: hold ? standbyOf(hold, { here: hereNode, device: names.device }) : null,
    helperStart: starting.start,
    dismissedTaskMove: dismissedTaskMove ? Number(dismissedTaskMove) : null,
    pausedTitle: null,
  };
  // The bar says which task it names; its title is read, then the bar is said with it.
  const namedTask = a ? (agentBarOf(a, context)?.task ?? null) : null;
  const pausedTitle = useTask(namedTask ?? 0, { enabled: namedTask !== null }).data?.title ?? null;
  if (!a)
    return {
      a,
      bar: null,
      at: null,
      moveTo: null,
      moveEdits: null,
      retryMove: null,
      startTask: undefined,
      dismissMove: () => undefined,
      dismissTaskMove: () => undefined,
    };
  const move = context.deviceMove ?? at?.place.state;
  const failed = move?.kind === 'failed' ? move.action : null;
  const bar =
    a === helper && !starting.start && !a.tool_update && a.needs_you?.source !== 'daemon'
      ? null
      : agentBarOf(a, { ...context, pausedTitle });
  return {
    a,
    bar,
    at,
    moveTo: move?.kind === 'moving' ? move.to : null,
    moveEdits: at?.runOn.edits ?? pick?.edits ?? null,
    retryMove: pick && { run: pick.retry, busy: pick.retrying },
    startTask: starting.task ?? (bar?.kind === 'standby' ? held : own),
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
  const { a, bar, at, moveTo, moveEdits, retryMove, startTask, dismissMove, dismissTaskMove } = state;
  if (!a || !bar) return null;
  return (
    <div className="mb-2">
      <BarFrame
        tone={bar.tone}
        mark={<Mark bar={bar} />}
        buttons={
          bar.step !== null && bar.actions.length === 0 ? (
            <StepSegments step={bar.step} steps={bar.steps} />
          ) : (
            bar.actions.length > 0 &&
            bar.actions.map((action) =>
              isSwitchAction(action) ? (
                <SwitchAction key={action} agent={agent} action={action} />
              ) : (
                <Action
                  key={action}
                  action={action}
                  lone={bar.actions.length === 1}
                  kind={bar.kind}
                  agent={agent}
                  view={a}
                  task={bar.task}
                  at={at}
                  retryMove={retryMove}
                  startTask={startTask}
                  moveAsk={{ to: moveTo, edits: moveEdits }}
                  dismiss={{ move: dismissMove, taskMove: dismissTaskMove }}
                />
              ),
            )
          )
        }
      >
        {bar.tasks.length > 0 ? (
          <span className="min-w-0 flex-1">
            <HeldLine bar={bar} />
          </span>
        ) : (
          <BarWords subject={bar.subject} reason={bar.reason} />
        )}
      </BarFrame>
    </div>
  );
}

/** Four small segments for the steps of a move: done, under way (paler), to come. */
function StepSegments({ step, steps }: { step: number; steps: number }) {
  return (
    <span className="flex gap-0.5" role="progressbar" aria-valuemin={0} aria-valuemax={steps} aria-valuenow={step}>
      {Array.from({ length: steps }, (_, i) => (
        <span key={i} className={`h-1.5 w-3.5 rounded-full ${i > step ? 'bg-border' : i === step ? 'bg-accent/40' : 'bg-accent'}`} />
      ))}
    </span>
  );
}

function Action({
  action,
  lone,
  kind,
  agent,
  view,
  task,
  at,
  retryMove,
  startTask,
  moveAsk,
  dismiss,
}: {
  action: BarAction;
  /** It is the bar's only button. */
  lone: boolean;
  kind: string;
  agent: string;
  view: AgentView;
  task: number | null;
  at: ReturnType<typeof useAgentBar>['at'];
  retryMove: ReturnType<typeof useAgentBar>['retryMove'];
  startTask: ReturnType<typeof useAgentBar>['startTask'];
  moveAsk: { to: string | null; edits: string | null };
  dismiss: { move: () => void; taskMove: () => void };
}) {
  const nameOf = useNameOf();
  const deviceMoveNow = useWrite('agent.device.move_now', agent);
  const deviceMoveCancel = useWrite('agent.device.move_cancel', agent);
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const resume = useWrite('daemon.resume');
  const forceStart = useWrite('agent.force_start', agent);
  const sendNow = useWrite('task.send_now');
  const updateTool = useWrite('device.update_cli');
  const devices = useRead('devices.list', {}).data?.devices;
  const lost = useLost();
  const one = usePending('task.send_now').some((w) => w.task === task);
  const all = usePending('daemon.resume').length > 0;
  const runOne = useAction();
  const resumeAll = useAction();
  const login = view.needs_login;
  const none = { onClick: undefined };
  // The bar moves on to its steps when the turn ends, and the question goes with the button it stands on.
  const asking = useRef<AbortController | null>(null);
  useEffect(() => () => asking.current?.abort(), []);
  const askMoveNow = (anchor: HTMLElement) => {
    asking.current = new AbortController();
    void confirmAt(anchor, {
      signal: asking.current.signal,
      ...moveConfirmOf({ agent: nameOf(agent), device: moveAsk.to ?? '', turn: activityOf(view) === 'working', edits: moveAsk.edits }),
      icon: <ArrowRightLeft />,
      run: () => deviceMoveNow.mutateAsync({ agent, request_id: uuid() }).catch(unlessTooLate),
    });
  };
  const node: ReactNode =
    action === 'update_tool' &&
    view.tool_update &&
    devices?.find((device) => device.id === view.tool_update?.device)?.may?.includes('update') ? (
      <Button
        variant="primary"
        icon={<RefreshCw />}
        busy={updateTool.isPending}
        onClick={() => updateTool.mutate({ device: view.tool_update!.device, vendor: view.tool_update!.vendor, request_id: uuid() })}
      >
        Update
      </Button>
    ) : action === 'retry' ? (
      <SetGoingButton agent={agent} going={{ go: 'retry', account: null, room: null }} terminal={none} primary />
    ) : action === 'login' && login ? (
      <LoginActions need={login} bare />
    ) : action === 'login' ? (
      <SetGoingButton agent={agent} going={{ go: 'login', account: null, room: null }} terminal={none} primary />
    ) : action === 'connect' && login ? (
      <LoginActions need={login} connect agent={agent} />
    ) : action === 'install' && login ? (
      <DeviceCliInstall need={login} />
    ) : action === 'accounts' ? (
      <Button variant="primary" icon={<KeyRound />} onClick={() => openSettings({ section: 'accounts' })}>
        Accounts
      </Button>
    ) : action === 'switch' || action === 'switch_tool' || (action === 'start_on' && kind === 'limit') ? (
      // A start passes no account's limit.
      <ChangeAccount agent={agent} side="top" />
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
            Change device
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
      <StartNow task={startTask} side="top" primary={kind !== 'standby' || lone} offline={kind === 'device_offline'} />
    ) : action === 'change_mode' ? (
      <ModeMenu
        trigger={
          <Button variant="primary" size="sm" icon={<ArrowLeftRight />}>
            Change mode
          </Button>
        }
      />
    ) : action === 'resume_all' ? (
      <Button
        busy={all || resumeAll.busy}
        disabled={lost || one || runOne.busy}
        onClick={() => void resumeAll.go(() => resume.mutateAsync({}))}
      >
        Resume all
      </Button>
    ) : action === 'move_device_now' ? (
      <Button
        variant="primary"
        icon={<ArrowRightLeft />}
        busy={deviceMoveNow.isPending}
        disabled={deviceMoveCancel.isPending || !moveAsk.to}
        onClick={(e) => askMoveNow(e.currentTarget)}
      >
        Move now
      </Button>
    ) : action === 'cancel_device_move' ? (
      <Button
        busy={deviceMoveCancel.isPending}
        disabled={deviceMoveNow.isPending}
        onClick={() => deviceMoveCancel.mutate({ agent, request_id: uuid() })}
      >
        Cancel
      </Button>
    ) : action === 'cancel_move' ? (
      <Button busy={moveCancel.isPending} disabled={moveNow.isPending} onClick={() => moveCancel.mutate({ agent, request_id: uuid() })}>
        Cancel
      </Button>
    ) : null;
  return node;
}
