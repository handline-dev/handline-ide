// Over the message box: the one bar for whatever stops or holds the agent. What it says and which one shows is app-core's agentBarOf, the Mac's too.
import { useNavigation } from '@react-navigation/native';
import { AlertCircle, ArrowRightLeft, Ban, Clock, KeyRound, Pause, PowerOff, type LucideIcon } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { agentBarOf, type AgentBar as Said, type BarAction, type BarContext } from '@handline/app-core/agents';
import { clockOrDay, loginExpired } from '@handline/app-core/shared';
import { accountLabel } from '@handline/app-core/usage';
import {
  toolName,
  useAccounts,
  useAgentDevice,
  useAgentDevicePick,
  useAgentPlace,
  useAgents,
  useHelperStart,
  usePending,
  useRead,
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
import { SIDE } from '#src/ui/theme.ts';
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
  pending_move: ArrowRightLeft,
  paused: Pause,
};

/** Why a task did not move or start, and which limit holds the agent, are read whole. */
const WHOLE = new Set(['task_move_failed', 'start_failed_on', 'limit']);

/** The bar to show for `agent`; null when nothing stops or holds it. `moves` false: without a task's move or a missing login, which the
 *  chat may have dismissed. */
export function useAgentBar(agent: string, { moves = true } = {}) {
  const listed = useAgents().data?.agents.find((x) => x.key === agent);
  // useAgents leaves helpers out; a helper's chat has a bar for its own start and for a stop.
  const helper = useRead('agents.list', {}).data?.agents.find((x) => x.key === agent && x.hired_from);
  const starting = useHelperStart(helper);
  const a = listed ?? helper;
  const accounts = useAccounts().data?.accounts;
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === a?.workspace);
  const device = useAgentDevice(agent);
  const [dismissed, setDismissed] = useState('');
  const [dismissedTask, setDismissedTask] = useState<number | null>(null);
  const { at, loginOn, task: ownTask } = useAgentPlace(agent);
  const own = useTask(ownTask ?? 0, { enabled: ownTask !== undefined }).data;
  const pick = useAgentDevicePick(agent);
  // A waiting task's send says itself where it starts.
  const sending = at?.place.state?.kind === 'starting' || at?.place.state?.kind === 'unstarted';
  const context: BarContext = {
    account: (name) => accountLabel(accounts, name),
    tool: toolName,
    loginExpired: !!a && loginExpired(a, accounts),
    dismissedMove: dismissed || null,
    place: moves ? at?.place : null,
    deviceMove: moves && !sending ? pick?.deviceMove : null,
    loginOn: moves ? loginOn : null,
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
      startTask: undefined,
      dismiss: () => undefined,
      dismissTaskMove: () => undefined,
    };
  const moved = context.deviceMove ?? at?.place.state;
  return {
    a,
    bar: a === helper && !starting.start && a.needs_you?.source !== 'daemon' ? null : agentBarOf(a, { ...context, pausedTitle }),
    at,
    pick,
    startTask: starting.task ?? own,
    dismiss: () => setDismissed(a.move_failed?.at ?? ''),
    dismissTaskMove: () => setDismissedTask(moved?.kind === 'failed' ? moved.action : null),
  };
}

/** A start passes no account's limit: another account does. */
const atLimit = (bar: Said) => bar.kind === 'limit';

export type BarState = ReturnType<typeof useAgentBar>;

export function BarView({ agent, state }: { agent: string; state: BarState }) {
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
      style={s.bar}
    >
      {bar.tasks.length > 0 ? (
        <HeldLine agent={agent} bar={bar} />
      ) : (
        <View {...words} style={s.fill}>
          <Txt kind="sub" numberOfLines={whole ? undefined : 2}>
            {bar.subject}
            {reason && <Txt kind="sub" tone="muted">{` · ${reason}`}</Txt>}
          </Txt>
        </View>
      )}
    </Bar>
  );
}

function Action({ action, agent, state, bar }: { action: BarAction; agent: string; state: BarState; bar: Said }) {
  const nav = useNavigation();
  const unstall = useUnstall(agent);
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const resume = useWrite('daemon.resume');
  const sendNow = useWrite('task.send_now');
  const unstalling = usePending('agent.unstall').some((w) => w.agent === agent);
  const { a, at, pick, startTask, dismiss, dismissTaskMove } = state;
  const login = a?.needs_login;
  if (!a) return null;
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
  if (action === 'take_over' && at && a.task) return <TakeOverPill task={a.task.id} place={at.place} runOn={at.runOn} />;
  if (action === 'try_move' && pick) return <Pill primary label="Try again" busy={pick.retrying} onPress={pick.retry} />;
  if (action === 'dismiss_task_move') return <Pill label="Dismiss" onPress={dismissTaskMove} />;
  if (action === 'dismiss_move') return <Pill label="Dismiss" onPress={dismiss} />;
  if (action === 'run_one' && bar.task !== null) {
    const task = bar.task;
    return (
      <Pill primary label="Run this one" busy={sendNow.isPending} disabled={resume.isPending} onPress={() => sendNow.mutate({ task })} />
    );
  }
  if (action === 'start_now') return <ForceStartPill agent={agent} />;
  if (action === 'start_on') return <StartNow task={startTask} primary offline={bar.kind === 'device_offline'} />;
  if (action === 'resume_all')
    return <Pill label="Resume all" busy={resume.isPending} disabled={sendNow.isPending} onPress={() => resume.mutate({})} />;
  return null;
}

const s = StyleSheet.create({
  bar: { marginHorizontal: SIDE, marginBottom: 8 },
  fill: { flex: 1 },
});
