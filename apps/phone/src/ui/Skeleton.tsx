import { PixelRatio, View, type DimensionValue, type StyleProp, type ViewStyle } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { LINE_HEIGHT } from '#src/ui/Txt.tsx';

/** A grey bar where words will be: the real text's line height, so the page keeps its size when the words arrive. */
export function SkeletonBar({ width, height = 14, style }: { width: DimensionValue; height?: number; style?: StyleProp<ViewStyle> }) {
  const theme = useTheme();
  return <View style={[{ width, height, borderRadius: height / 2, backgroundColor: theme.line }, style]} />;
}

const BAR: Record<keyof typeof LINE_HEIGHT, number> = { title: 18, head: 14, body: 14, prose: 14, sub: 12, meta: 10, code: 10 };

/** The height `lines` lines of a kind take, at the text size the phone is set to. */
export const linesHeight = (kind: keyof typeof LINE_HEIGHT, lines = 1) => LINE_HEIGHT[kind] * lines * PixelRatio.getFontScale();

/** One line of text to come: as high as the line, with a bar in its middle. */
export const SkeletonLine = ({ width, kind = 'body' }: { width: DimensionValue; kind?: keyof typeof LINE_HEIGHT }) => (
  <View style={{ height: linesHeight(kind), justifyContent: 'center' }}>
    <SkeletonBar width={width} height={BAR[kind]} />
  </View>
);

/** A paragraph to come: each line as wide as its percentage. */
export const SkeletonProse = ({ widths }: { widths: readonly number[] }) => (
  <View>
    {widths.map((w, i) => (
      <SkeletonLine key={i} width={`${w}%`} kind="prose" />
    ))}
  </View>
);

/** Where a face, a tile or an icon will be; a circle unless `radius` says otherwise. */
export function SkeletonMark({ size, radius = size / 2 }: { size: number; radius?: number }) {
  const theme = useTheme();
  return <View style={{ width: size, height: size, borderRadius: radius, backgroundColor: theme.line }} />;
}
