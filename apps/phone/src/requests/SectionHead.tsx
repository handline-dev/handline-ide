// The three section headers of Requests (In progress, Your turn, Done): an icon, the name and a count, the same look each.
import { ArrowUp, Check, CircleCheck, Circle, Hand, LoaderCircle } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import Animated, { type AnimatedStyle } from 'react-native-reanimated';
import type { StyleProp, ViewStyle } from 'react-native';
import { Spinning } from '#src/ui/Spinning.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Section = 'progress' | 'turn' | 'done';
export const HEAD_HEIGHT = 40;
const NAME: Record<Section, string> = { progress: 'In progress', turn: 'Your turn', done: 'Done' };

/** `arrow`: points to the section's rows while none of them is in view (an animated style, hidden when a row shows).
 *  `check`: the box that picks every row of the section, there only while rows are being picked. */
export function SectionHead({
  section,
  count,
  arrow,
  check,
  onPress,
}: {
  section: Section;
  count: number;
  arrow?: StyleProp<AnimatedStyle<ViewStyle>>;
  check?: { on: boolean; toggle: () => void };
  onPress: () => void;
}) {
  const theme = useTheme();
  return (
    <View style={[s.head, { backgroundColor: theme.bg, borderColor: theme.line }]} accessibilityRole="header">
      {check && (
        <Pressable
          accessibilityRole="checkbox"
          accessibilityState={{ checked: check.on }}
          accessibilityLabel={`Select ${NAME[section]}`}
          hitSlop={8}
          onPress={check.toggle}
        >
          {check.on ? <CircleCheck size={20} color={theme.accent} /> : <Circle size={20} color={theme.muted} />}
        </Pressable>
      )}
      <Pressable accessibilityRole="button" accessibilityLabel={`${NAME[section]} ${count}`} onPress={onPress} style={s.title}>
        {section === 'progress' && (
          <Spinning>
            <LoaderCircle size={16} color={theme.run} strokeWidth={2.5} />
          </Spinning>
        )}
        {section === 'turn' && <Hand size={16} color={theme.wait} />}
        {section === 'done' && <Check size={16} color={theme.ok} strokeWidth={2.5} />}
        <Txt kind="sub" bold>
          {NAME[section]}
        </Txt>
        <Txt kind="sub" tone="muted" style={s.figures}>
          {count}
        </Txt>
        <View style={s.fill} />
        {!!arrow && (
          <Animated.View style={arrow}>
            <ArrowUp size={16} color={theme.accent} />
          </Animated.View>
        )}
      </Pressable>
    </View>
  );
}

const s = StyleSheet.create({
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    height: HEAD_HEIGHT,
    paddingHorizontal: SIDE,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  title: { flex: 1, flexDirection: 'row', alignItems: 'center', gap: 8, height: '100%' },
  fill: { flex: 1 },
  figures: { fontVariant: ['tabular-nums'] },
});
