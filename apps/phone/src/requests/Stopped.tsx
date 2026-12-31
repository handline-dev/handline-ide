// Agents that stopped answering while tasks wait on them: the row of one, the row they fold into, and the page that restarts several.
import { useNavigation } from '@react-navigation/native';
import { Check, Circle, CircleCheck, RotateCw } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { GROUP_LABEL } from '@handline/app-core/requests';
import { ago, count } from '@handline/app-core/shared';
import { NO_LONGER_WAITING, stoppedIn, stoppedWaits, tasksWait, useNameOf, useRestartStopped, why, type Stopped } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { RequestsViewRow } from '@handline/client';
import { EndedBar } from '#src/requests/EndedBar.tsx';
import { NeedRow } from '#src/requests/NeedRow.tsx';
import { requestLayout } from '#src/requests/Shapes.tsx';
import { Button } from '#src/ui/Button.tsx';
import { failureAlert } from '#src/ui/failureAlert.ts';
import { Screen } from '#src/ui/Screen.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Restart, with those that failed told in one alert. */
function useRestart(started?: (agents: string[]) => void) {
  const nameOf = useNameOf();
  return useRestartStopped(({ failed, asked, again }) => {
    const reasonOf = (error: unknown) => why(error) || 'No answer';
    const [first] = failed;
    if (asked === 1) failureAlert(`Couldn't restart ${nameOf(first.agent)}`, reasonOf(first.error), again);
    else
      failureAlert(
        `${failed.length} of ${asked} did not restart`,
        failed.map((x) => `${nameOf(x.agent)}: ${reasonOf(x.error)}`).join('\n'),
        again,
      );
  }, started);
}

const useWaitLine = () => {
  const now = useNow().valueOf();
  return ({ since, tasks }: Stopped) => `${ago(since, now)} · ${tasksWait(tasks.length)}`;
};

/** The words open the agent's chat. */
export function StoppedRow({ p, stopped }: { p: RequestsViewRow; stopped: Stopped }) {
  const nav = useNavigation();
  const { busy, run } = useRestart();
  const { agent } = stopped;
  return (
    <NeedRow who={agent} title={p.title} line={useWaitLine()(stopped)} onPress={() => nav.navigate('Chat', { agent })}>
      <Button label="Restart" icon={RotateCw} tone="primary" busy={busy(agent)} onPress={() => run([agent])} />
    </NeedRow>
  );
}

/** Several of them, folded: Restart all, and the words open their page. */
export function StoppedGroupRow({ kind, rows }: { kind: string; rows: RequestsViewRow[] }) {
  const nav = useNavigation();
  const { busy, run } = useRestart();
  const rest = stoppedIn(rows).filter((x) => !busy(x.agent));
  return (
    <NeedRow
      who={rows[0].agent ?? ''}
      title={GROUP_LABEL[kind]}
      line={`${count(rows.length, 'agent')} · ${tasksWait(stoppedWaits(rows))}`}
      onPress={() => nav.navigate('Group', { kind })}
    >
      <Button label="Restart all" icon={RotateCw} tone="primary" busy={!rest.length} onPress={() => run(rest.map((x) => x.agent))} />
    </NeedRow>
  );
}

/** `live`: those stopped now. The page restarts the ticked ones, and once none is left says how many it restarted. */
export function StoppedGroup({ kind, live }: { kind: string; live: RequestsViewRow[] }) {
  const [off, setOff] = useState<ReadonlySet<string>>(new Set());
  const [pressed, setPressed] = useState<ReadonlyMap<string, RequestsViewRow>>(new Map());
  const [started, setStarted] = useState<ReadonlySet<string>>(new Set());
  const { busy, run } = useRestart((agents) => setStarted((was) => new Set([...was, ...agents])));
  const keyOf = (p: RequestsViewRow) => p.agent ?? '';
  const picked = live.filter((p) => !off.has(keyOf(p)));
  const waiting = [...pressed.keys()].some(busy) || live.some((p) => busy(keyOf(p)));
  const ended = !live.length && !waiting;
  const done = [...pressed.values()].filter((p) => started.has(keyOf(p)));
  const rows = live.length ? live : ended ? done : [...pressed.values()];
  const restart = () => {
    setPressed(new Map([...pressed, ...picked.map((p) => [keyOf(p), p] as const)]));
    run(picked.map(keyOf));
  };
  const flip = (agent: string) =>
    setOff((was) => {
      const next = new Set(was);
      if (!next.delete(agent)) next.add(agent);
      return next;
    });
  if (!rows.length)
    return (
      <Screen>
        <Txt tone="muted" style={s.none}>
          {NO_LONGER_WAITING}
        </Txt>
      </Screen>
    );
  const bar = ended ? (
    <EndedBar icon={Check} ok said={`${done.length} restarted`} />
  ) : (
    <View style={s.bar}>
      <Button
        label={`Restart ${picked.length || ''}`.trim()}
        icon={RotateCw}
        tone="primary"
        busy={waiting}
        disabled={!picked.length}
        onPress={restart}
      />
    </View>
  );
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={[requestLayout.page, s.body]}>
        <Txt kind="title">
          {GROUP_LABEL[kind]} <Txt tone="muted">{rows.length}</Txt>
        </Txt>
        <View>
          {rows.map((p) => (
            <Line
              key={keyOf(p)}
              p={p}
              on={!off.has(keyOf(p))}
              ended={ended}
              flip={live.length && !waiting ? () => flip(keyOf(p)) : undefined}
            />
          ))}
        </View>
      </ScrollView>
    </Screen>
  );
}

function Line({ p, on, ended, flip }: { p: RequestsViewRow; on: boolean; ended: boolean; flip?: () => void }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const lineOf = useWaitLine();
  let lead = on ? <CircleCheck size={22} color={theme.link} /> : <Circle size={22} color={theme.muted} />;
  if (ended) lead = <Check size={20} color={theme.ok} />;
  return (
    <Pressable
      accessibilityRole={ended ? undefined : 'checkbox'}
      accessibilityState={ended ? undefined : { checked: on, disabled: !flip }}
      disabled={!flip}
      onPress={flip}
      style={[requestLayout.pick, { borderColor: theme.line }]}
    >
      <View style={requestLayout.lead}>{lead}</View>
      <View style={requestLayout.words}>
        <Txt bold={on} tone={on ? undefined : 'muted'}>
          {ended ? nameOf(p.agent ?? '') : p.title}
        </Txt>
        {p.stopped_agent && !ended && (
          <Txt kind="sub" tone="muted">
            {lineOf(p.stopped_agent)}
          </Txt>
        )}
      </View>
    </Pressable>
  );
}

const s = StyleSheet.create({
  body: { paddingBottom: 24 },
  none: { textAlign: 'center', paddingVertical: 64 },
  bar: { paddingHorizontal: 16, paddingVertical: 10 },
});
