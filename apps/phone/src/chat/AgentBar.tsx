// Over the message box: the one bar for whatever stops or holds the agent. What it says and which one shows is app-core's agentBarOf, the Mac's too.
import { useNavigation } from '@react-navigation/native';
import {
  AlertCircle,
  ArrowRightLeft,
  Ban,
  Clock,
  KeyRound,
  Pause,
  PowerOff,
  RefreshCw,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react-native';
import { useState } from 'react';
import { Alert, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { agentBarOf, type AgentBar as Said, type BarAction, type BarContext } from '@handline/app-core/agents';
import { clockOrDay, loginExpired, standbyOf } from '@handline/app-core/shared';
import { accountLabel } from '@handline/app-core/usage';
import {
  moveConfirmOf,
  switchConfirmOf,
  switchSaid,
  toolName,
  useAccounts,
  useAgentDevice,
  useAgentDevicePick,
  useAgentPlace,
  useAgents,
  useHelperStart,
  useHoldNames,
  useNameOf,
  usePending,
  useRead,
  useSettingSwitch,
  useStartNow,
  useTask,
  useUnstall,
  useWrite,
} from '@handline/app-data';
import { AccountsPill, ChangeAccountPill, ForceStartPill, HOLD_MARK } from '#src/agent/HoldPills.tsx';
import { HeldLine } from '#src/chat/HeldLine.tsx';
import { StartNow } from '#src/task/StartOn.tsx';
import { TakeOverPill } from '#src/task/TakeOver.tsx';
import { Bar } from '#src/ui/Bar.tsx';
import { Pill } from '#src/ui/Pill.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';
import { useRunsOver } from '#src/ui/useRunsOver.ts';

let ids = 0;
/** A fresh id for a write the daemon may be asked twice. */
const uuid = () => `ios-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}-${++ids}`;

const WAIT_MARK: Record<string, LucideIcon> = {
  seat_machine: PowerOff,
  seat_allowed: Ban,
  load: HOLD_MARK.busy,
  limit: HOLD_MARK.limit,
  machine_silent: HOLD_MARK.offline,
  device_offline: HOLD_MARK.offline,
  login_on: KeyRound,
  task_move_failed: ArrowRightLeft,
  task_move_waiting: ArrowRightLeft,
  pending_move: ArrowRightLeft,
  pending_switch: ArrowRightLeft,
  switch_failed: ArrowRightLeft,
  paused: Pause,
  tool_old: TriangleAlert,
};

/** A change of model or effort: the agent's page shows these bars too. */
export const SWITCH_BARS = new Set(['pending_switch', 'switching', 'switch_failed']);

/** How a move or a switch stands, why one or a start failed, which limit holds the agent and which Mac is on Standby, are read whole. */
const WHOLE = new Set(['task_moving', 'task_move_waiting', 'task_move_failed', 'start_failed_on', 'limit', 'standby', ...SWITCH_BARS]);

/** The bar to show for `agent`; null when nothing stops or holds it. `moves` false: without a task's move or a missing login, which the
 *  chat may have dismissed. */
export function useAgentBar(agent: string, { moves = true } = {}) {
  const listed = useAgents().data?.agents.find((x) => x.key === agent);
  // useAgents leaves helpers out; a helper's chat has a bar for its own start and for a stop.
  const helper = useRead('agents.list', {}).data?.agents.find((x) => x.key === agent && x.hired_from);
  const starting = useHelperStart(helper);
  const a = listed ?? helper;
  const accounts = useAccounts().data?.accounts;
  const devices = useRead('devices.list', {}).data?.devices;
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === a?.workspace);
  const device = useAgentDevice(agent);
  const [dismissed, setDismissed] = useState('');
  const [dismissedTask, setDismissedTask] = useState<number | null>(null);
  const { at, loginOn, task: ownTask } = useAgentPlace(agent);
  const own = useTask(ownTask ?? 0, { enabled: ownTask !== undefined }).data;
  const pick = useAgentDevicePick(agent);
  const names = useHoldNames();
  const change = useSettingSwitch(agent);
  const hold = a?.status?.standby;
  // Start now on a Standby bar sends the task its hold names, which need not be the one the agent works on.
  const held = useTask(hold?.task ?? 0, { enabled: !!hold }).data;
  // A waiting task's send says itself where it starts.
  const sending = at?.place.state?.kind === 'starting' || at?.place.state?.kind === 'unstarted';
  const context: BarContext = {
    toolUpdateAllowed: !!devices?.find((item) => item.id === a?.tool_update?.device)?.may?.includes('update'),
    account: (name) => accountLabel(accounts, name),
    tool: toolName,
    switchSaid: switchSaid(a?.setting_switch, change.names),
    loginExpired: !!a && loginExpired(a, accounts),
    dismissedMove: dismissed || null,
    place: moves ? at?.place : null,
    deviceMove: moves && !sending ? pick?.deviceMove : null,
    loginOn: moves ? loginOn : null,
    // A mode is changed on its own Mac, which this is not.
    standby: hold ? standbyOf(hold, { here: null, device: names.device }) : null,
    helperStart: starting.start,
    dismissedTaskMove: dismissedTask,
    vendorOf: (name) => accounts?.find((x) => x.name === name)?.vendor,
    // A wait is on the device the session is on or was last on, which Automatic's next pick may not be.
    device: pick?.device ?? device?.name ?? null,
    workspace: ws?.name ?? null,
    pausedTitle: null,
    clock: clockOrDay,
  };
  // The bar says which task it names; its title is read, then the bar is said with it.
  const namedTask = a ? (agentBarOf(a, context)?.task ?? null) : null;
  const pausedTitle = useTask(namedTask ?? 0, { enabled: namedTask !== null }).data?.title ?? null;
  if (!a)
    return {
      a,
      bar: null,
      at: null,
      pick: null,
      change,
      startTask: undefined,
      dismiss: () => undefined,
      dismissTaskMove: () => undefined,
    };
  const moved = context.deviceMove ?? at?.place.state;
  const bar =
    a === helper && !starting.start && !a.tool_update && a.needs_you?.source !== 'daemon'
      ? null
      : agentBarOf(a, { ...context, pausedTitle });
  return {
    a,
    bar,
    at,
    pick,
    change,
    startTask: starting.task ?? (bar?.kind === 'standby' ? held : own),
    dismiss: () => setDismissed(a.move_failed?.at ?? ''),
    dismissTaskMove: () => setDismissedTask(moved?.kind === 'failed' ? moved.action : null),
  };
}

/** A start passes no account's limit: another account does. */
const atLimit = (bar: Said) => bar.kind === 'limit';

export type BarState = ReturnType<typeof useAgentBar>;

export function BarView({ agent, state, style = s.bar }: { agent: string; state: BarState; style?: StyleProp<ViewStyle> }) {
  const { bar } = state;
  const offered = useStartNow(state.startTask) !== null;
  // A start the reader is not offered draws nothing, so it takes no room beside the words.
  const actions = bar?.actions.filter((action) => action !== 'start_on' || offered || atLimit(bar)) ?? [];
  const { words, over } = useRunsOver([bar?.subject, bar?.reason, ...actions].join('|'), actions.length > 0);
  if (!bar) return null;
  // Beside two buttons there is no room for the task: they go under it, as under any words they would squeeze.
  const below = over || (bar.tasks.length > 0 && actions.length > 1);
  // Words beside a button are whole to be measured.
  const whole = WHOLE.has(bar.kind) || (actions.length > 0 && !below);
  // When a limit ends is on the Account page.
  const reason = bar.kind === 'limit' ? null : bar.reason;
  const buttons = actions.map((action) => <Action key={action} action={action} agent={agent} state={state} bar={bar} />);
  return (
    <Bar
      tone={bar.tone}
      mark={bar.tone === 'stop' ? AlertCircle : (WAIT_MARK[bar.kind] ?? Clock)}
      below={below}
      buttons={buttons.length > 0 && buttons}
      style={style}
    >
      {bar.tasks.length > 0 ? (
        <HeldLine agent={agent} bar={bar} />
      ) : (
        <View {...words} style={s.words}>
          <Txt kind="sub" numberOfLines={whole ? undefined : 2}>
            {bar.subject}
            {reason && <Txt kind="sub" tone="muted">{` · ${reason}`}</Txt>}
          </Txt>
        </View>
      )}
      {bar.step !== null && <Segments step={bar.step} of={bar.steps} />}
    </Bar>
  );
}

/** How far a device move or a switch has got; the words beside it say the step. */
function Segments({ step, of }: { step: number; of: number }) {
  const theme = useTheme();
  return (
    <View style={s.segments}>
      {Array.from({ length: of }, (_, i) => (
        <View key={i} style={[s.segment, { backgroundColor: i > step ? theme.line : theme.accent }, i === step && s.now]} />
      ))}
    </View>
  );
}

function Action({ action, agent, state, bar }: { action: BarAction; agent: string; state: BarState; bar: Said }) {
  const nav = useNavigation();
  const unstall = useUnstall(agent);
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const resume = useWrite('daemon.resume');
  const sendNow = useWrite('task.send_now');
  const updateTool = useWrite('device.update_cli');
  const devices = useRead('devices.list', {}).data?.devices;
  const unstalling = usePending('agent.unstall').some((w) => w.agent === agent);
  const { a, at, pick, change, startTask, dismiss, dismissTaskMove } = state;
  const login = a?.needs_login;
  if (!a) return null;
  if (action === 'update_tool' && a.tool_update && devices?.find((item) => item.id === a.tool_update?.device)?.may?.includes('update')) {
    const update = a.tool_update;
    return (
      <Pill
        primary
        icon={RefreshCw}
        label="Update"
        busy={updateTool.isPending}
        onPress={() => updateTool.mutate({ device: update.device, vendor: update.vendor, request_id: uuid() })}
      />
    );
  }
  if (action === 'retry') return <Pill primary label="Restart" busy={unstalling} onPress={() => void unstall().catch(() => undefined)} />;
  if ((action === 'login' || action === 'connect') && login)
    return <Pill primary label={login.accounts.length ? 'Log in' : 'Add account'} onPress={() => nav.navigate('Login', { need: login })} />;
  if (action === 'login') return <AccountsPill label="Log in" />;
  if (action === 'accounts') return <AccountsPill />;
  if ((action === 'start_on' && atLimit(bar)) || action === 'switch' || action === 'switch_tool')
    return <ChangeAccountPill agent={agent} />;
  if (action === 'move_now' && a.pending_move)
    return (
      <Pill
        primary
        label="Move now"
        busy={moveNow.isPending}
        disabled={moveCancel.isPending}
        onPress={() => moveNow.mutate({ agent, account: a.pending_move!.to, request_id: uuid() })}
      />
    );
  if (action === 'cancel_move')
    return (
      <Pill
        label="Cancel"
        busy={moveCancel.isPending}
        disabled={moveNow.isPending}
        onPress={() => moveCancel.mutate({ agent, request_id: uuid() })}
      />
    );
  // The same move as the bar's words: the task's own says it first when another device began it.
  const move = pick?.deviceMove ?? at?.place.state;
  if (action === 'move_device_now' && pick && move?.kind === 'moving') return <MoveDeviceNow agent={agent} to={move.to} pick={pick} />;
  if (action === 'cancel_device_move' && pick) return <CancelDeviceMove agent={agent} pick={pick} />;
  if (action === 'take_over' && at && a.task) return <TakeOverPill task={a.task.id} place={at.place} runOn={at.runOn} />;
  if (action === 'try_move' && pick) return <Pill primary label="Try again" busy={pick.retrying} onPress={pick.retry} />;
  if (action === 'switch_now') return <SwitchNow agent={agent} change={change} />;
  if (action === 'cancel_switch')
    return <Pill label="Cancel" busy={change.cancelBusy} disabled={change.nowBusy} onPress={() => void change.cancel(uuid())} />;
  const failed = change.switch;
  if (action === 'try_switch' && failed)
    return <Pill primary label="Try again" busy={change.held} disabled={change.dismissBusy} onPress={() => change.again(failed)} />;
  if (action === 'dismiss_switch' && failed?.action !== undefined) {
    const id = failed.action;
    return <Pill label="Dismiss" busy={change.dismissBusy} disabled={change.held} onPress={() => change.dismiss(id)} />;
  }
  if (action === 'dismiss_task_move') return <Pill label="Dismiss" onPress={dismissTaskMove} />;
  if (action === 'dismiss_move') return <Pill label="Dismiss" onPress={dismiss} />;
  if (action === 'run_one' && bar.task !== null) {
    const task = bar.task;
    return (
      <Pill primary label="Run this one" busy={sendNow.isPending} disabled={resume.isPending} onPress={() => sendNow.mutate({ task })} />
    );
  }
  if (action === 'start_now') return <ForceStartPill agent={agent} />;
  if (action === 'start_on') {
    const on = bar.kind === 'standby' ? a.status?.standby?.device : undefined;
    return <StartNow task={startTask} primary offline={bar.kind === 'device_offline'} on={on} />;
  }
  if (action === 'resume_all')
    return <Pill label="Resume all" busy={resume.isPending} disabled={sendNow.isPending} onPress={() => resume.mutate({})} />;
  return null;
}

/** Asks first: it ends the conversation, and the turn it waits for. */
function SwitchNow({ agent, change }: { agent: string; change: BarState['change'] }) {
  const name = useNameOf()(agent);
  const ask = () => askSwitch({ agent: name, to: change.to, turn: change.turn }, () => void change.now(uuid()));
  return <Pill primary label="Switch now" busy={change.nowBusy} disabled={change.cancelBusy} onPress={ask} />;
}

/** The question before a switch goes now, from its bar or from the pick itself. */
export function askSwitch(to: Parameters<typeof switchConfirmOf>[0], go: () => void) {
  const { title, message, confirmText } = switchConfirmOf(to);
  Alert.alert(title, message, [
    { text: 'Cancel', style: 'cancel' },
    { text: confirmText, isPreferred: true, onPress: go },
  ]);
}

type Pick = NonNullable<BarState['pick']>;

/** Asks first: it stops the turn the move waits for. */
function MoveDeviceNow({ agent, to, pick }: { agent: string; to: string; pick: Pick }) {
  const now = useWrite('agent.device.move_now', agent);
  const cancelling = usePending('agent.device.move_cancel').some((w) => w.agent === agent);
  const name = useNameOf()(agent);
  const ask = () => {
    const { title, message, confirmText } = moveConfirmOf({ agent: name, device: to, turn: true, edits: pick.edits });
    Alert.alert(title, message, [
      { text: 'Cancel', style: 'cancel' },
      { text: confirmText, isPreferred: true, onPress: () => now.mutate({ agent, request_id: uuid() }) },
    ]);
  };
  // Until the daemon answered the pick there is no move to speed up.
  return <Pill primary label="Move now" busy={now.isPending} disabled={cancelling || pick.retrying} onPress={ask} />;
}

function CancelDeviceMove({ agent, pick }: { agent: string; pick: Pick }) {
  const cancel = useWrite('agent.device.move_cancel', agent);
  const moving = usePending('agent.device.move_now').some((w) => w.agent === agent);
  return (
    <Pill
      label="Cancel"
      busy={cancel.isPending}
      disabled={moving || pick.retrying}
      onPress={() => cancel.mutate({ agent, request_id: uuid() })}
    />
  );
}

const s = StyleSheet.create({
  segments: { flexDirection: 'row', gap: 2 },
  segment: { width: 14, height: 6, borderRadius: 3 },
  now: { opacity: 0.4 },
  bar: { marginHorizontal: SIDE, marginBottom: 8 },
  // Words that large buttons leave no width would have no height to measure, and the buttons would not go under them.
  words: { flex: 1, minWidth: 1 },
});
