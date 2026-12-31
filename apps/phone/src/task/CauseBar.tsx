// What holds a task, under its state: the cause in one line and the button that gets past it, in the chat's bar.
import { Clock } from 'lucide-react-native';
import { StyleSheet, useWindowDimensions, View } from 'react-native';
import { useStartNow, useTaskPlace, type useTaskBar } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { AccountsPill, ChangeAccountPill, ForceStartPill, HOLD_MARK } from '#src/agent/HoldPills.tsx';
import { hasChoices } from '#src/task/RunOn.tsx';
import { StartNow } from '#src/task/StartOn.tsx';
import { TakeOverPill } from '#src/task/TakeOver.tsx';
import { Bar } from '#src/ui/Bar.tsx';
import { Txt } from '#src/ui/Txt.tsx';
import { useRunsOver } from '#src/ui/useRunsOver.ts';

type Cause = NonNullable<ReturnType<typeof useTaskBar>['bar']>;

export function CauseBar({ t, bar }: { t: TaskDetail; bar: Cause }) {
  const { fontScale } = useWindowDimensions();
  const button = useButton(t, bar);
  const { words, over } = useRunsOver([bar.says, bar.reason, bar.act].join('|'), !!button);
  // At the largest text sizes the words need the whole width.
  const below = over || fontScale > 1.4;
  return (
    <Bar tone="wait" mark={bar.kind === 'failed' ? Clock : HOLD_MARK[bar.kind]} below={below} buttons={button} style={s.bar}>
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
function useButton(t: TaskDetail, { act, kind }: Cause) {
  const at = useTaskPlace(t);
  const start = useStartNow(t);
  const agent = t.acting ?? t.to;
  switch (act) {
    case 'start':
      return start && <StartNow task={t} primary offline={kind === 'offline'} />;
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
