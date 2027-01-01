// The one bar for what stops or holds work: over the message box, and on a task's page. A mark, the words, and the buttons at the right.
import type { LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { ActivityIndicator, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { useTheme, wash } from '#src/ui/theme.ts';

interface Props {
  tone: 'stop' | 'wait' | 'busy';
  mark: LucideIcon;
  /** The buttons go under the words, at the right. */
  below: boolean;
  buttons: ReactNode;
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}

export function Bar({ tone, mark: Mark, below, buttons, style, children }: Props) {
  const theme = useTheme();
  const tint = tone === 'stop' ? theme.block : tone === 'wait' ? theme.wait : null;
  const colours = { borderColor: tint ? `${tint}4d` : theme.line, backgroundColor: tint ? wash(tint) : 'transparent' };
  return (
    <View accessibilityRole="summary" style={[s.bar, below && s.wrap, colours, style]}>
      {tint ? <Mark size={16} color={tint} /> : <ActivityIndicator size="small" />}
      {children}
      {buttons && <View style={[s.buttons, below && s.below]}>{buttons}</View>}
    </View>
  );
}

const s = StyleSheet.create({
  bar: {
    minHeight: 44,
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 12,
    paddingVertical: 6,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  wrap: { flexWrap: 'wrap', paddingVertical: 10 },
  buttons: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  below: { width: '100%', flexWrap: 'wrap', justifyContent: 'flex-end' },
});
