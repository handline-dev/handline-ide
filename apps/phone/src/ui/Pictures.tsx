import { useNavigation } from '@react-navigation/native';
import { Image } from 'expo-image';
import { useContext, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, useWindowDimensions, View } from 'react-native';
import Animated, { FadeIn } from 'react-native-reanimated';
import { useThumbnailUri } from '@handline/app-data';
import { SendBox } from '#src/marks/held.ts';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** An attached picture's small copy, filling its box. */
export function Thumb({ id, fit = 'cover' }: { id: string; fit?: 'cover' | 'contain' }) {
  const theme = useTheme();
  const { data: uri, isError } = useThumbnailUri(id);
  return (
    <View style={[s.fill, s.middle, { backgroundColor: theme.raised }]}>
      {uri ? (
        <Image source={{ uri }} style={s.whole} contentFit={fit} contentPosition="top" transition={120} accessible={false} />
      ) : (
        isError && (
          <Txt kind="meta" tone="muted">
            Did not load
          </Txt>
        )
      )}
    </View>
  );
}

/** Pictures in a row of small copies; each opens whole, and from it the others. `show` cuts the row to that many;
 * `going` marks them as on their way, once that takes a moment. */
export function Thumbs({
  ids,
  show = ids.length,
  width = 72,
  going = false,
}: {
  ids: string[];
  show?: number;
  width?: number;
  going?: boolean;
}) {
  const nav = useNavigation();
  const theme = useTheme();
  const box = useContext(SendBox) ?? undefined;
  if (!ids.length) return null;
  return (
    <View style={s.row}>
      {ids.slice(0, show).map((id, at) => (
        <Pressable
          key={`${at}${id}`}
          accessibilityRole="imagebutton"
          accessibilityLabel={`Picture ${at + 1} of ${ids.length}`}
          onPress={() => nav.navigate('Pictures', { ids, at, box })}
          style={[s.thumb, { width, height: width * 0.72, borderColor: theme.lineStrong }]}
        >
          <Thumb id={id} />
          {going && (
            <Animated.View entering={FadeIn.delay(300)} style={s.going} pointerEvents="none">
              <ActivityIndicator color="#ffffff" />
            </Animated.View>
          )}
        </Pressable>
      ))}
    </View>
  );
}

/** Pictures one at a time, swiped sideways, with which of them shows. */
export function Pager({ ids }: { ids: string[] }) {
  const nav = useNavigation();
  const theme = useTheme();
  const box = useContext(SendBox) ?? undefined;
  const width = useWindowDimensions().width - SIDE * 2;
  const [at, setAt] = useState(0);
  const turned = (x: number) => {
    const i = Math.round(x / width);
    if (i >= 0 && i < ids.length) setAt(i); // past either end while it bounces
  };
  if (!ids.length) return null;
  return (
    <View style={[s.pager, { borderColor: theme.lineStrong }]}>
      <ScrollView
        horizontal
        pagingEnabled
        showsHorizontalScrollIndicator={false}
        scrollEventThrottle={32}
        onScroll={(e) => turned(e.nativeEvent.contentOffset.x)}
      >
        {ids.map((id, i) => (
          <Pressable
            key={`${i}${id}`}
            accessibilityRole="imagebutton"
            accessibilityLabel={`Picture ${i + 1} of ${ids.length}`}
            onPress={() => nav.navigate('Pictures', { ids, at: i, box })}
            style={{ width, height: width * 0.72 }}
          >
            <Thumb id={id} fit="contain" />
          </Pressable>
        ))}
      </ScrollView>
      {ids.length > 1 && (
        <View style={s.count} pointerEvents="none">
          <Text style={s.countText}>{`${at + 1} / ${ids.length}`}</Text>
        </View>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  whole: { width: '100%', height: '100%' },
  middle: { alignItems: 'center', justifyContent: 'center' },
  row: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  going: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center', backgroundColor: '#00000066' },
  thumb: { borderRadius: 8, overflow: 'hidden', borderWidth: StyleSheet.hairlineWidth },
  pager: { borderRadius: 12, overflow: 'hidden', borderWidth: StyleSheet.hairlineWidth },
  count: { position: 'absolute', right: 10, bottom: 10, backgroundColor: '#000000a6', borderRadius: 10, paddingHorizontal: 8, height: 20 },
  countText: { color: '#ffffff', fontSize: 13, lineHeight: 20, fontVariant: ['tabular-nums'] },
});
