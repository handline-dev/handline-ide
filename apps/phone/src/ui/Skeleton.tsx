import { StyleSheet, View, type DimensionValue, type StyleProp, type ViewStyle } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';

/** A grey bar where words will be: the real text's line height, so the page keeps its size when the words arrive. */
export function SkeletonBar({ width, height = 14, style }: { width: DimensionValue; height?: number; style?: StyleProp<ViewStyle> }) {
  const theme = useTheme();
  return <View style={[{ width, height, borderRadius: height / 2, backgroundColor: theme.line }, style]} />;
}

/** A list's place until its rows are there: a mark and two lines per row, each row the height a real row takes. */
export function SkeletonRows({ count = 6, height = 64 }: { count?: number; height?: number }) {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading" style={s.rows}>
      {Array.from({ length: count }, (_, i) => (
        <View key={i} style={[s.row, { height }]}>
          <View style={[s.mark, { backgroundColor: theme.line }]} />
          <View style={s.words}>
            <SkeletonBar width={i % 2 ? '45%' : '60%'} />
            <SkeletonBar width="80%" height={12} />
          </View>
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  rows: { alignSelf: 'stretch' },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 16 },
  mark: { width: 40, height: 40, borderRadius: 20 },
  words: { flex: 1, gap: 8 },
});
