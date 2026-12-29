// The machine a task runs on, and what holds it there: offline, no login, a move under way or one that failed. The row opens Run on.
import { useNavigation } from '@react-navigation/native';
import { ChevronRight, Server } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { useTaskPlace } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { hasChoices, RunOnMenu } from '#src/task/RunOnMenu.tsx';
import { Pill, PillFace } from '#src/ui/Pill.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function RunsOnRow({ t }: { t: TaskDetail }) {
  const theme = useTheme();
  const nav = useNavigation();
  const [width, setWidth] = useState(0);
  const at = useTaskPlace(t);
  if (!at) return null;
  const { place, runOn } = at;
  const { line } = place;
  const opens = place.canMove && !runOn.moving && hasChoices(runOn);
  const need = place.state?.kind === 'login' ? place.state.need : null;
  const takeOver = line?.action === 'take_over' && hasChoices(runOn);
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
  const label = `Runs on ${place.device}`;
  return (
    <View style={s.row}>
      <View style={s.fill} onLayout={(e) => setWidth(e.nativeEvent.layout.width)}>
        {opens && width > 0 ? (
          <RunOnMenu runOn={runOn} label={label} style={{ width }}>
            {row}
          </RunOnMenu>
        ) : (
          row
        )}
      </View>
      {takeOver && !runOn.moving && (
        <RunOnMenu runOn={runOn} label="Take over">
          <PillFace primary label="Take over" />
        </RunOnMenu>
      )}
      {takeOver && runOn.moving && <PillFace primary busy label="Take over" />}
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
