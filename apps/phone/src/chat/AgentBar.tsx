// Over the message box: the one bar for whatever stops or holds the agent. What it says and which one shows is app-core's agentBarOf, the Mac's too.
import { useNavigation } from '@react-navigation/native';
import { AlertCircle, ArrowRightLeft, Ban, Clock, CloudOff, KeyRound, Pause, PowerOff, type LucideIcon } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { agentBarOf, type AgentBar as Bar, type BarAction, type BarContext } from '@handline/app-core/agents';
import { agoOrDate, clockOrDay, loginExpired } from '@handline/app-core/shared';
import { accountLabel, switchRows } from '@handline/app-core/usage';
import {
  toolName,
  useAccounts,
  useAgentDevice,
  useAgentPlace,
  useAgents,
  usePending,
  useRead,
  useTask,
  useUnstall,
  useWrite,
} from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { HeldLine } from '#src/chat/HeldLine.tsx';
import { TakeOverPill } from '#src/task/TakeOver.tsx';
import { Pill } from '#src/ui/Pill.tsx';
import { SIDE, useTheme, wash } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

let ids = 0;
/** A fresh id for a write the daemon may be asked twice. */
const uuid = () => `ios-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}-${++ids}`;

const WAIT_MARK: Record<string, LucideIcon> = {
  seat_machine: PowerOff,
  seat_allowed: Ban,
  machine_silent: CloudOff,
  device_offline: CloudOff,
  login_on: KeyRound,
  task_move_failed: ArrowRightLeft,
  pending_move: ArrowRightLeft,
  paused: Pause,
};

/** The bar to show for `agent`; null when nothing stops or holds it. `moves` false: without a task's move or a missing login, which the
 *  chat may have dismissed. */
export function useAgentBar(agent: string, { moves = true } = {}) {
  const a = useAgents().data?.agents.find((x) => x.key === agent);
  const accounts = useAccounts().data?.accounts;
  const now = useNow();
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === a?.workspace);
  const device = useAgentDevice(agent);
  const [dismissed, setDismissed] = useState('');
  const [dismissedTask, setDismissedTask] = useState<number | null>(null);
  const { at, loginOn } = useAgentPlace(agent);
  const context: BarContext = {
    account: (name) => accountLabel(accounts, name),
    tool: toolName,
    loginExpired: !!a && loginExpired(a, accounts),
    dismissedMove: dismissed || null,
    place: moves ? at?.place : null,
    loginOn: moves ? loginOn : null,
    dismissedTaskMove: dismissedTask,
    vendorOf: (name) => accounts?.find((x) => x.name === name)?.vendor,
    device: device?.name ?? null,
    workspace: ws?.name ?? null,
    pausedTitle: null,
    clock: clockOrDay,
    ago: (seconds) => agoOrDate(new Date(seconds * 1000).toISOString(), now),
  };
  // The bar says which task it names; its title is read, then the bar is said with it.
  const namedTask = a ? (agentBarOf(a, context)?.task ?? null) : null;
  const pausedTitle = useTask(namedTask ?? 0, { enabled: namedTask !== null }).data?.title ?? null;
  if (!a) return { a, bar: null, spare: null, at: null, dismiss: () => undefined, dismissTaskMove: () => undefined };
  const spare = a.limit_wait ? (switchRows(accounts ?? [], a.limit_wait, now).find((r) => !r.current) ?? null) : null;
  const moved = at?.place.state;
  return {
    a,
    bar: agentBarOf(a, { ...context, pausedTitle }),
    spare,
    at,
    dismiss: () => setDismissed(a.move_failed?.at ?? ''),
    dismissTaskMove: () => setDismissedTask(moved?.kind === 'failed' ? moved.action : null),
  };
}

export type BarState = ReturnType<typeof useAgentBar>;

export function BarView({ agent, state }: { agent: string; state: BarState }) {
  const theme = useTheme();
  const { bar } = state;
  if (!bar) return null;
  const tint = bar.tone === 'stop' ? theme.block : bar.tone === 'wait' ? theme.wait : null;
  // Beside two buttons there is no room for the task: they go under it.
  const below = bar.tasks.length > 0 && bar.actions.length > 1;
  const Mark = bar.tone === 'stop' ? AlertCircle : (WAIT_MARK[bar.kind] ?? Clock);
  return (
    <View
      accessibilityRole="summary"
      style={[s.bar, below && s.wrap, { borderColor: tint ? `${tint}4d` : theme.line, backgroundColor: tint ? wash(tint) : 'transparent' }]}
    >
      {bar.tone === 'busy' ? <ActivityIndicator size="small" /> : <Mark size={16} color={tint ?? theme.muted} />}
      {/* Why a task did not move, and which limit holds the agent until when, are read whole. */}
      {bar.tasks.length > 0 ? (
        <HeldLine agent={agent} bar={bar} />
      ) : (
        <Txt kind="sub" numberOfLines={bar.kind === 'task_move_failed' || bar.kind === 'limit' ? undefined : 2} style={s.fill}>
          {bar.subject}
          {bar.reason && <Txt kind="sub" tone="muted">{` · ${bar.reason}`}</Txt>}
        </Txt>
      )}
      {bar.actions.length > 0 && (
        <View style={[s.actions, below && s.below]}>
          {bar.actions.map((action) => (
            <Action key={action} action={action} agent={agent} state={state} bar={bar} />
          ))}
        </View>
      )}
    </View>
  );
}

function Action({ action, agent, state, bar }: { action: BarAction; agent: string; state: BarState; bar: Bar }) {
  const nav = useNavigation();
  const unstall = useUnstall(agent);
  const switchNow = useWrite('agent.switch_now', agent);
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const resume = useWrite('daemon.resume');
  const forceStart = useWrite('agent.force_start', agent);
  const sendNow = useWrite('task.send_now');
  const accounts = useAccounts().data?.accounts;
  const unstalling = usePending('agent.unstall').some((w) => w.agent === agent);
  const { a, spare, at, dismiss, dismissTaskMove } = state;
  const login = a?.needs_login;
  if (!a) return null;
  if (action === 'retry') return <Pill primary label="Restart" busy={unstalling} onPress={() => void unstall().catch(() => undefined)} />;
  if ((action === 'login' || action === 'connect') && login)
    return <Pill primary label={login.accounts.length ? 'Log in' : 'Add account'} onPress={() => nav.navigate('Login', { need: login })} />;
  if (action === 'switch_tool') return <Pill primary label="Switch" onPress={() => nav.navigate('AgentAccount', { agent })} />;
  // The person's accounts are on their own page in Settings, opened with Settings to go back to.
  if (action === 'login' || action === 'accounts')
    return (
      <Pill
        primary
        label={action === 'login' ? 'Log in' : 'Accounts'}
        onPress={() => nav.navigate('Settings', { screen: 'You', initial: false })}
      />
    );
  if (action === 'switch' && spare)
    return (
      <Pill
        primary
        label={`Use ${accountLabel(accounts, spare.name)}`}
        busy={switchNow.isPending}
        onPress={() => switchNow.mutate({ agent, account: spare.name, request_id: uuid() })}
      />
    );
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
  if (action === 'dismiss_task_move') return <Pill label="Dismiss" onPress={dismissTaskMove} />;
  if (action === 'dismiss_move') return <Pill label="Dismiss" onPress={dismiss} />;
  if (action === 'run_one' && bar.task !== null) {
    const task = bar.task;
    return (
      <Pill primary label="Run this one" busy={sendNow.isPending} disabled={resume.isPending} onPress={() => sendNow.mutate({ task })} />
    );
  }
  if (action === 'start_now')
    return <Pill primary label="Start now" busy={forceStart.isPending} onPress={() => forceStart.mutate({ agent })} />;
  if (action === 'resume_all')
    return <Pill label="Resume all" busy={resume.isPending} disabled={sendNow.isPending} onPress={() => resume.mutate({})} />;
  return null;
}

const s = StyleSheet.create({
  bar: {
    marginHorizontal: SIDE,
    marginBottom: 8,
    minHeight: 44,
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 12,
    paddingVertical: 6,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  fill: { flex: 1 },
  wrap: { flexWrap: 'wrap', paddingVertical: 10 },
  actions: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  below: { width: '100%', justifyContent: 'flex-end' },
});
