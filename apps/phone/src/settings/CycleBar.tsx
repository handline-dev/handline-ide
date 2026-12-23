// A usage window as a bar: the filled part is what is used, a thin vertical tick is where now stands in the window.
import { StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';

export type CycleTone = 'ok' | 'wait' | 'block';

export function CycleBar({ used, now, tone, height = 4 }: { used: number; now: number | null; tone: CycleTone; height?: number }) {
  const theme = useTheme();
  const fill = tone === 'ok' ? theme.accent : theme[tone];
  const radius = height / 2;
  return (
    <View style={[s.bar, { height, borderRadius: radius, backgroundColor: theme.line }]} accessibilityLabel={`${used}% used`}>
      <View style={{ width: `${Math.min(100, used)}%`, height, borderRadius: radius, backgroundColor: fill }} />
      {now !== null && <View style={[s.tick, { left: `${now * 100}%`, top: -3, height: height + 6, backgroundColor: theme.ink }]} />}
    </View>
  );
}

const s = StyleSheet.create({
  bar: { flex: 1 },
  tick: { position: 'absolute', width: 2, marginLeft: -1, borderRadius: 1 },
});
