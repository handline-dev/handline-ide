// What a task draws while it loads: its number, and grey bars where its title, state, description and comments go.
import { StyleSheet, View } from 'react-native';
import { SkeletonLine, SkeletonMark, SkeletonProse } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** How a task's head and each line of its thread stand; the task and its shape both use it. */
export const taskLayout = StyleSheet.create({
  head: { paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 16, gap: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  title: { gap: 2 },
  state: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  pill: { borderRadius: 6, paddingHorizontal: 8, paddingVertical: 3 },
  item: { flexDirection: 'row', paddingHorizontal: SIDE, paddingVertical: 12, gap: 10, borderBottomWidth: StyleSheet.hairlineWidth },
  said: { flex: 1, gap: 6 },
  line: { paddingTop: 4 },
});

/** The comments' lines, in percent. */
const COMMENTS = [
  [94, 86, 44],
  [90, 60],
  [95, 82, 52],
];

export function TaskShape({ id }: { id: number }) {
  const theme = useTheme();
  const ruled = { borderColor: theme.line };
  return (
    <View accessibilityLabel="Loading">
      <View style={[taskLayout.head, ruled]}>
        <View style={taskLayout.title}>
          <Txt kind="sub" tone="muted">{`T${id}`}</Txt>
          <View>
            <SkeletonLine width="94%" kind="title" />
            <SkeletonLine width="56%" kind="title" />
          </View>
        </View>
        <View style={taskLayout.state}>
          <View style={[taskLayout.pill, s.pill, { backgroundColor: theme.line }]}>
            <SkeletonLine width={0} kind="sub" />
          </View>
          <View style={s.fill}>
            <SkeletonLine width="52%" kind="sub" />
          </View>
        </View>
        <SkeletonProse widths={[96, 88, 93, 62]} />
      </View>
      <View style={[taskLayout.item, ruled]}>
        <SkeletonMark size={28} />
        <View style={[taskLayout.said, taskLayout.line]}>
          <SkeletonLine width="58%" kind="sub" />
        </View>
      </View>
      {COMMENTS.map((widths, i) => (
        <View key={i} style={[taskLayout.item, ruled]}>
          <SkeletonMark size={28} />
          <View style={taskLayout.said}>
            <SkeletonLine width="34%" kind="head" />
            <SkeletonProse widths={widths} />
          </View>
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  pill: { width: 92 },
});
