// The machine a task runs on, and what holds it there: offline, no login, a move under way or one that failed. The row opens the sheet that moves it.
import { useNavigation } from '@react-navigation/native';
import { ChevronRight, Server } from 'lucide-react-native';
import { ActivityIndicator, Pressable, StyleSheet, useWindowDimensions, View } from 'react-native';
import { useTaskPlace } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { MoveSteps } from '#src/task/MoveSteps.tsx';
import { hasChoices } from '#src/task/RunOn.tsx';
import { TakeOverPill, useMoveSheet } from '#src/task/TakeOver.tsx';
import { Pill } from '#src/ui/Pill.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { LINE_HEIGHT, Txt } from '#src/ui/Txt.tsx';

export function RunsOnRow({ t }: { t: TaskDetail }) {
  const theme = useTheme();
  const { fontScale } = useWindowDimensions();
  const nav = useNavigation();
  const openMove = useMoveSheet();
  const at = useTaskPlace(t);
  // One that is offline, or did not start the task, is said by the bar over this row.
  if (!at || at.place.state?.kind === 'offline' || at.place.state?.kind === 'unstarted') return null;
  const { place, runOn } = at;
  const { line } = place;
  // A waiting task is sent by its Start now.
  const opens = t.state !== 'queued' && place.canMove && !runOn.moving && hasChoices(runOn, place.node);
  const need = place.state?.kind === 'login' ? place.state.need : null;
  const move = place.state?.kind === 'moving' ? place.state : null;
  const starting = place.state?.kind === 'starting';
  // Said beside the device, not under it.
  const beside = move || starting ? line?.text : null;
  const row = (
    <View style={s.row}>
      <View style={[s.body, move && s.over]}>
        <View style={[s.mark, { height: LINE_HEIGHT.sub * fontScale }]}>
          {starting ? <ActivityIndicator size="small" /> : <Server size={16} color={theme.muted} />}
        </View>
        <View style={s.fill}>
          <Txt kind="sub" numberOfLines={beside ? undefined : 1}>
            {place.device}
            {(place.shared || beside) && (
              <Txt kind="sub" tone="muted">
                {[place.shared && ' · shared', beside && ` · ${beside}`].filter(Boolean).join('')}
              </Txt>
            )}
          </Txt>
          {line && !beside && (
            <Txt kind="meta" tone={line.tone}>
              {line.text}
            </Txt>
          )}
        </View>
      </View>
      {opens && !line && <ChevronRight size={16} color={theme.muted} />}
    </View>
  );
  if (move)
    return (
      <View>
        {row}
        <MoveSteps move={move} />
      </View>
    );
  return (
    <View style={s.row}>
      <View style={s.fill}>
        {opens ? (
          <Pressable accessibilityRole="button" accessibilityLabel={`Runs on ${place.device}`} onPress={() => openMove(t.id, place)}>
            {row}
          </Pressable>
        ) : (
          row
        )}
      </View>
      {line?.action === 'take_over' && <TakeOverPill task={t.id} place={place} runOn={runOn} />}
      {need && <Pill primary label="Log in" onPress={() => nav.navigate('Login', { need })} />}
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 32 },
  fill: { flex: 1 },
  body: { flex: 1, flexDirection: 'row', gap: 8 },
  // Words that wrap keep off the steps under them.
  over: { paddingVertical: 4 },
  mark: { width: 16, alignItems: 'center', justifyContent: 'center' },
});
