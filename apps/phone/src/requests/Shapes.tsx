// What Requests and one request draw while they load: the real rows' padding, gaps and line heights, with grey bars where the words go.
import { StyleSheet, View } from 'react-native';
import { HEAD_HEIGHT } from '#src/requests/SectionHead.tsx';
import { SkeletonLine, SkeletonMark, SkeletonProse } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';

/** How a row of Requests, and one request's page, stand; the screens and their shapes both use it. */
export const requestLayout = StyleSheet.create({
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  words: { flex: 1, gap: 2 },
  /** A row to tick on a group's page, its mark first. */
  pick: { flexDirection: 'row', gap: 12, paddingVertical: 10, borderTopWidth: StyleSheet.hairlineWidth },
  lead: { width: 24, alignItems: 'center', paddingTop: 1 },
  page: { paddingHorizontal: SIDE, paddingTop: 12, gap: 14 },
  proposal: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  tile: { width: 40, height: 40, borderRadius: 10 },
});

/** Each row's title and line, in percent. */
const ROWS = [
  [78, 64],
  [62, 88],
  [84, 52],
  [70, 76],
  [58, 82],
  [80, 60],
] as const;

/** `headed`: under a section's header. */
export function RequestsShape({ headed = true }: { headed?: boolean }) {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading">
      {headed && (
        <View style={[s.head, { borderColor: theme.line }]}>
          <SkeletonLine width={96} kind="sub" />
        </View>
      )}
      {ROWS.map(([title, line]) => (
        <View key={title} style={[requestLayout.row, { borderColor: theme.line }]}>
          <SkeletonMark size={40} />
          <View style={requestLayout.words}>
            <SkeletonLine width="36%" kind="meta" />
            <SkeletonLine width={`${title}%`} kind="head" />
            <SkeletonLine width={`${line}%`} kind="sub" />
          </View>
        </View>
      ))}
    </View>
  );
}

/** One request. `proposal`: its title stands beside a tile, over who asks. */
export const ItemShape = ({ proposal }: { proposal: boolean }) => (
  <View accessibilityLabel="Loading" style={requestLayout.page}>
    {proposal ? (
      <View style={requestLayout.proposal}>
        <SkeletonMark size={requestLayout.tile.width} radius={requestLayout.tile.borderRadius} />
        <View style={s.fill}>
          <SkeletonLine width="64%" kind="title" />
          <SkeletonLine width="42%" kind="sub" />
        </View>
      </View>
    ) : (
      <View>
        <SkeletonLine width="88%" kind="title" />
        <SkeletonLine width="46%" kind="title" />
      </View>
    )}
    <SkeletonProse widths={[95, 88, 92, 54]} />
  </View>
);

const s = StyleSheet.create({
  fill: { flex: 1 },
  head: { height: HEAD_HEIGHT, paddingHorizontal: SIDE, justifyContent: 'center', borderBottomWidth: StyleSheet.hairlineWidth },
});
