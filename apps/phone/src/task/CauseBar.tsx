// What holds a task, under its state: the cause in one line and the button that gets past it, in the chat's bar.
import { Clock } from 'lucide-react-native';
import { StyleSheet, useWindowDimensions, View } from 'react-native';
import { standbyOf } from '@handline/app-core/shared';
import { sendOfTask } from '@handline/app-core/tasks';
import { useHoldNames, useRead, useSentTask, useStartNow, useTaskBar, useTaskPlace } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { AccountsPill, ChangeAccountPill, ForceStartPill, HOLD_MARK } from '#src/agent/HoldPills.tsx';
import { hasChoices } from '#src/task/RunOn.tsx';
import { StartNow } from '#src/task/StartOn.tsx';
import { TakeOverPill } from '#src/task/TakeOver.tsx';
import { Bar } from '#src/ui/Bar.tsx';
import { Txt } from '#src/ui/Txt.tsx';
import { useRunsOver } from '#src/ui/useRunsOver.ts';

type TaskCause = NonNullable<ReturnType<typeof useTaskBar>['bar']>;
/** `standby`: a Mac on Standby holds it, and `on` is that Mac. */
type Cause = Omit<TaskCause, 'kind'> & { kind: TaskCause['kind'] | 'standby'; on?: string };

/** The bar of `t` as its page shows it, and the task it waits behind. */
export function useCause(t: TaskDetail): { bar: Cause | null; behind: number | null } {
  const { bar, behind } = useTaskBar(t);
  const standby = useStandbyCause(t);
  const sentTask = useSentTask(t);
  const sent = !!sendOfTask(sentTask);
  // Once sent to a device it waits for none. A start that failed and a device that is offline say more than the mode does.
  return { bar: sent || bar?.kind === 'failed' || bar?.kind === 'offline' ? bar : (standby ?? bar), behind };
}

/** The bar of a task that waits because a Mac is on Standby, which its agent's status says. */
function useStandbyCause(t: TaskDetail): Cause | null {
  const names = useHoldNames();
  // Helpers too, which useAgents leaves out.
  const hold = useRead('agents.list', {}).data?.agents.find((a) => a.key === (t.acting ?? t.to))?.status?.standby;
  if (!hold || t.state !== 'queued' || hold.task !== t.id) return null;
  // A mode is changed on its own Mac, which this is not.
  const wait = standbyOf(hold, { here: null, device: names.device });
  return { kind: 'standby', says: wait.subject, reason: wait.reason, act: 'start', on: hold.device };
}

export function CauseBar({ t, bar }: { t: TaskDetail; bar: Cause }) {
  const { fontScale } = useWindowDimensions();
  const button = useButton(t, bar);
  const { words, over } = useRunsOver([bar.says, bar.reason, bar.act].join('|'), !!button);
  // At the largest text sizes the words need the whole width.
  const below = over || fontScale > 1.4;
  const mark = bar.kind === 'failed' || bar.kind === 'standby' ? Clock : HOLD_MARK[bar.kind];
  return (
    <Bar tone="wait" mark={mark} below={below} buttons={button} style={s.bar}>
      <View {...words} style={s.fill}>
        <Txt kind="sub">
          {bar.says}
          {bar.reason && <Txt kind="sub" tone="muted">{` · ${bar.reason}`}</Txt>}
        </Txt>
      </View>
    </Bar>
  );
}

/** Null where the person can do nothing about it. */
function useButton(t: TaskDetail, { act, kind, on }: Cause) {
  const at = useTaskPlace(t);
  const start = useStartNow(t);
  const agent = t.acting ?? t.to;
  switch (act) {
    case 'start':
      return start && <StartNow task={t} primary offline={kind === 'offline'} on={on} />;
    case 'force':
      return <ForceStartPill agent={agent} />;
    case 'device':
      return at && hasChoices(at.runOn, at.place.node) ? <TakeOverPill task={t.id} place={at.place} runOn={at.runOn} /> : null;
    case 'account':
      return <ChangeAccountPill agent={agent} />;
    case 'accounts':
      return <AccountsPill />;
    case null:
      return null;
  }
}

const s = StyleSheet.create({
  // With the column's gap, 12 from the state and 10 to the rows below.
  bar: { marginTop: 6, marginBottom: 4 },
  fill: { flex: 1 },
});
