// Under the person's own message, how far it got: one lit tick once the daemon has it, both once the agent was told.
import { Check } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';

export function Ticks({ level }: { level: 0 | 1 | 2 }) {
  const theme = useTheme();
  const tone = (on: boolean) => (on ? theme.ok : theme.muted);
  // The lit check is drawn in front, with a page-coloured border so the two do not run together, as on the desktop.
  const [back, front] = level === 1 ? [s.right, s.left] : [s.left, s.right];
  return (
    <View accessible accessibilityLabel={['Sending', 'Sent', 'Read'][level]} style={s.ticks}>
      <Check size={14} strokeWidth={3} color={tone(level === 2)} style={[s.tick, back]} />
      <Check size={14} strokeWidth={7} color={theme.bg} style={[s.tick, front]} />
      <Check size={14} strokeWidth={3} color={tone(level >= 1)} style={[s.tick, front]} />
    </View>
  );
}

const s = StyleSheet.create({
  ticks: { width: 20, height: 14 },
  tick: { position: 'absolute', top: 0 },
  left: { left: 0 },
  right: { left: 6 },
});
