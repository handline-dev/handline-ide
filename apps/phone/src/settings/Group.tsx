// The grouped rows of the Settings sheet, as iOS's own Settings draws them: a label over a rounded group of lines.
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { useTheme, type Theme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Where the words over a group stand. */
export const label = { paddingLeft: 16, paddingBottom: 6 };

/** The words over a group, or under it as its footnote. */
export const Label = ({ text, foot }: { text: string; foot?: boolean }) => (
  <Txt kind="meta" tone="muted" style={foot ? s.foot : label}>
    {text}
  </Txt>
);

export function Group({ children }: { children: ReactNode }) {
  const theme = useTheme();
  return <View style={[s.group, { backgroundColor: theme.dark ? theme.raised : theme.bg }]}>{children}</View>;
}

export interface LineProps {
  label: string;
  /** Right after the label, never cut by a long one. */
  mark?: ReactNode;
  tone?: 'ink' | 'link' | 'block';
  /** A second line under the label. */
  sub?: string;
  subTone?: 'muted' | 'wait';
  /** Before the label: a tool's mark. */
  start?: ReactNode;
  checked?: boolean;
  end?: ReactNode;
  /** None: a line that only shows. */
  onPress?: () => void;
  last: boolean;
}

export function Line({ label, mark, tone = 'ink', sub, subTone = 'muted', start, checked, end, onPress, last }: LineProps) {
  const theme = useTheme();
  const words = (
    <View style={s.fill}>
      <View style={s.name}>
        <Txt tone={tone} numberOfLines={1} style={s.words}>
          {label}
        </Txt>
        {mark}
      </View>
      {!!sub && (
        <Txt kind="meta" tone={subTone} numberOfLines={1}>
          {sub}
        </Txt>
      )}
    </View>
  );
  if (!onPress)
    return (
      <View style={[s.line, divider(theme, last)]}>
        {start}
        {words}
        {end}
      </View>
    );
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={checked === undefined ? {} : { selected: checked }}
      onPress={onPress}
      style={({ pressed }) => [s.line, divider(theme, last), pressed && s.pressed]}
    >
      {start}
      {words}
      {end}
    </Pressable>
  );
}

type GroupShapeProps = {
  lines: number;
  /** A second line under each label. */
  two?: boolean;
  /** A value at the right end. */
  value?: boolean;
};

/** A group while its lines load. */
export function GroupShape({ lines, two, value }: GroupShapeProps) {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading">
      <Group>
        {Array.from({ length: lines }, (_, i) => (
          <View key={i} style={[s.line, divider(theme, i === lines - 1)]}>
            <View style={s.fill}>
              <SkeletonLine width={`${[44, 32, 38, 28][i % 4]}%`} />
              {two && <SkeletonLine width={`${[52, 40, 46][i % 3]}%`} kind="meta" />}
            </View>
            {value && <SkeletonLine width={72} />}
          </View>
        ))}
      </Group>
    </View>
  );
}

const divider = (theme: Theme, last: boolean) => !last && { borderColor: theme.line, borderBottomWidth: StyleSheet.hairlineWidth };

const s = StyleSheet.create({
  fill: { flex: 1 },
  name: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  words: { flexShrink: 1 },
  foot: { paddingLeft: 16, paddingTop: 6 },
  group: { borderRadius: 22, overflow: 'hidden' },
  line: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 52, marginLeft: 16, paddingRight: 16, paddingVertical: 6 },
  pressed: { opacity: 0.5 },
});
