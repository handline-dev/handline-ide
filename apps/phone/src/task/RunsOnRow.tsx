// The machine a task runs on, and what holds it there: offline, no login, a move under way or one that failed. The row opens the sheet that moves it.
import { useNavigation } from '@react-navigation/native';
import { ChevronRight, Server } from 'lucide-react-native';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { useTaskPlace } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { hasChoices } from '#src/task/RunOn.tsx';
import { TakeOverPill, useMoveSheet } from '#src/task/TakeOver.tsx';
import { Pill } from '#src/ui/Pill.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function RunsOnRow({ t }: { t: TaskDetail }) {
  const theme = useTheme();
  const nav = useNavigation();
  const openMove = useMoveSheet();
  const at = useTaskPlace(t);
  if (!at) return null;
  const { place, runOn } = at;
  const { line } = place;
  const opens = place.canMove && !runOn.moving && hasChoices(runOn, place.node);
  const need = place.state?.kind === 'login' ? place.state.need : null;
  const row = (
    <View style={s.row}>
      <Server size={16} color={theme.muted} style={line && s.top} />
      <View style={s.fill}>
        <Txt kind="sub" numberOfLines={1}>
          {place.device}
          {place.shared && (
            <Txt kind="sub" tone="muted">
              {' · shared'}
            </Txt>
          )}
        </Txt>
        {line && (
          <View style={s.line}>
            {place.state?.kind === 'moving' && <ActivityIndicator size="small" />}
            <Txt kind="meta" tone={line.tone} style={s.words}>
              {line.text}
            </Txt>
          </View>
        )}
      </View>
      {opens && !line && <ChevronRight size={16} color={theme.muted} />}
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
  top: { alignSelf: 'flex-start', marginTop: 2 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  words: { flexShrink: 1 },
});
