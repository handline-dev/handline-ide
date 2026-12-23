import { ArrowDown } from 'lucide-react-native';
import { Pressable, StyleSheet } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Centred just above the message box while the chat is not at its bottom: down to the newest line. */
export function LatestPill({ onPress }: { onPress: () => void }) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel="Latest"
      onPress={onPress}
      style={[s.pill, { backgroundColor: theme.bg, borderColor: theme.line }]}
    >
      <ArrowDown size={14} color={theme.ink} strokeWidth={2.5} />
      <Txt kind="meta" bold>
        Latest
      </Txt>
    </Pressable>
  );
}

const s = StyleSheet.create({
  pill: {
    alignItems: 'center',
    alignSelf: 'center',
    borderRadius: 16,
    borderWidth: 1,
    bottom: 8,
    flexDirection: 'row',
    gap: 6,
    height: 32,
    paddingHorizontal: 12,
    position: 'absolute',
  },
});
