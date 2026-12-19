// A temp's chat opens on its last task; the tasks before it are one muted row at the top that opens them in place.
import { count } from '@handline/app-core/shared';
import { ChevronRight } from 'lucide-react-native';
import { Pressable, StyleSheet } from 'react-native';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function EarlierTasks({ n, open, toggle }: { n: number; open: boolean; toggle: () => void }) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ expanded: open }}
      onPress={toggle}
      style={[s.row, { borderBottomColor: theme.line }]}
    >
      <ChevronRight size={14} color={theme.muted} style={open ? s.down : undefined} />
      <Txt kind="meta" tone="muted">
        {count(n, 'earlier task')}
      </Txt>
    </Pressable>
  );
}

const s = StyleSheet.create({
  row: {
    alignItems: 'center',
    borderBottomWidth: StyleSheet.hairlineWidth,
    flexDirection: 'row',
    gap: 6,
    marginHorizontal: SIDE,
    paddingVertical: 10,
  },
  down: { transform: [{ rotate: '90deg' }] },
});
