// Pictures whole, on black: swiped from one to the next, pinched larger, shared.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Image } from 'expo-image';
import * as Sharing from 'expo-sharing';
import { Share, X } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, FlatList, ScrollView, StyleSheet, Text, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useAttachmentUrl, useThumbnailUri } from '@handline/app-data';
import { notice } from '#src/ui/toasts.ts';
import { RoundButton } from '#src/ui/Button.tsx';

const OVER = { ground: '#ffffff33', ink: '#ffffff', size: 44 };

export function Viewer({ route }: StaticScreenProps<{ ids: string[]; at: number }>) {
  const { ids, at: first } = route.params;
  const nav = useNavigation();
  const { width } = useWindowDimensions();
  const { top, bottom } = useSafeAreaInsets();
  const [at, setAt] = useState(first);
  const { url } = useAttachmentUrl(ids[at], { thumb: false });
  return (
    <View style={s.black}>
      <FlatList
        horizontal
        pagingEnabled
        data={ids}
        initialScrollIndex={first}
        getItemLayout={(_, index) => ({ length: width, offset: width * index, index })}
        keyExtractor={(id, i) => `${i}${id}`}
        showsHorizontalScrollIndicator={false}
        onMomentumScrollEnd={(e) => setAt(Math.round(e.nativeEvent.contentOffset.x / width))}
        renderItem={({ item }) => <Whole id={item} />}
      />
      <View style={[s.top, { top: top + 4 }]} pointerEvents="box-none">
        <RoundButton label="Close" icon={X} onPress={() => nav.goBack()} {...OVER} />
        {ids.length > 1 && <Text style={s.count}>{`${at + 1} / ${ids.length}`}</Text>}
        <View style={s.even} />
      </View>
      <View style={[s.foot, { bottom: bottom + 8 }]} pointerEvents="box-none">
        <RoundButton label="Share" icon={Share} disabled={!url} onPress={() => url && share(url)} {...OVER} />
      </View>
    </View>
  );
}

const share = (url: string) => void Sharing.shareAsync(url).catch((e: unknown) => notice(String(e)));

function Whole({ id }: { id: string }) {
  const size = useWindowDimensions();
  const small = useThumbnailUri(id).data;
  const { url, failed, gone } = useAttachmentUrl(id, { thumb: false });
  const box = { width: size.width, height: size.height };
  return (
    <ScrollView
      style={box}
      contentContainerStyle={box}
      maximumZoomScale={5}
      centerContent
      showsHorizontalScrollIndicator={false}
      showsVerticalScrollIndicator={false}
    >
      <Image source={url ?? small} placeholder={small} placeholderContentFit="contain" style={box} contentFit="contain" />
      {!url && (
        <View style={s.over} pointerEvents="none">
          {failed || gone ? <Text style={s.count}>Did not load</Text> : <ActivityIndicator color="#ffffff" />}
        </View>
      )}
    </ScrollView>
  );
}

const s = StyleSheet.create({
  black: { flex: 1, backgroundColor: '#000000' },
  top: { position: 'absolute', left: 16, right: 16, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  even: { width: 44 },
  foot: { position: 'absolute', right: 16 },
  count: { color: '#ffffff', fontSize: 15, fontWeight: '600', fontVariant: ['tabular-nums'] },
  over: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center' },
});
