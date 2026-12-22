import { ChevronDown, ChevronRight, type LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Fold = { open: boolean; toggle: () => void };

/** A row that opens in place: what it holds under it, or the lines that follow it in the list.
 *  `held: false` lets the children run the full width and bring their own indent. */
export function FoldRow(p: Fold & { icon: LucideIcon; label: string; children?: ReactNode; held?: boolean }) {
  const theme = useTheme();
  const Mark = p.open ? ChevronDown : ChevronRight;
  return (
    <View style={[s.ruled, { borderColor: theme.line }]}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: p.open }}
        onPress={p.toggle}
        style={({ pressed }) => [s.fold, pressed && { backgroundColor: theme.press }]}
      >
        <p.icon size={20} color={theme.muted} />
        <Txt bold={p.open} style={s.fill}>
          {p.label}
        </Txt>
        <Mark size={20} color={theme.muted} />
      </Pressable>
      {p.open && p.children && <View style={p.held === false ? s.bare : s.held}>{p.children}</View>}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ruled: { borderBottomWidth: StyleSheet.hairlineWidth },
  fold: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 46, paddingHorizontal: SIDE },
  held: { paddingLeft: SIDE + 32, paddingRight: SIDE, paddingBottom: 14 },
  bare: { paddingBottom: 8 },
});
