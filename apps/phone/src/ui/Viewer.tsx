// Pictures whole, on black: swiped from one to the next, pinched larger, shared, pulled down to close.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Image } from 'expo-image';
import * as Sharing from 'expo-sharing';
import { Share, X } from 'lucide-react-native';
import { useState } from 'react';
import {
  ActivityIndicator,
  Animated,
  type NativeScrollEvent,
  type NativeSyntheticEvent,
  ScrollView,
  StyleSheet,
  Text,
  useWindowDimensions,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useAttachmentUrl, useThumbnailUri } from '@handline/app-data';
import { notice } from '#src/ui/toasts.ts';
import { RoundButton } from '#src/ui/Button.tsx';
import { newPull, pullDown } from '#src/ui/pullDown.ts';
import { useZoomTaps } from '#src/ui/zoomTaps.ts';

const OVER = { ground: '#ffffff33', ink: '#ffffff', size: 44 };

export function Viewer({ route }: StaticScreenProps<{ ids: string[]; at: number }>) {
  const { ids, at: first } = route.params;
  const nav = useNavigation();
  const { width } = useWindowDimensions();
  const { top, bottom } = useSafeAreaInsets();
  const [at, setAt] = useState(first);
  const { url } = useAttachmentUrl(ids[at], { thumb: false });
  const [pull] = useState(newPull);
  const [pulling, setPulling] = useState(false);
  const [zoomed, setZoomed] = useState(false); // a zoomed picture is panned by the finger: no swipe to the next one
  const close = () => nav.isFocused() && nav.goBack(); // once: a second would close the screen under it
  return (
    <View style={s.fill}>
      <Animated.View style={[s.black, pull.behind]} />
      <Animated.FlatList
        style={pull.picture}
        horizontal
        pagingEnabled
        scrollEnabled={!pulling && !zoomed}
        data={ids}
        initialScrollIndex={first}
        getItemLayout={(_, index) => ({ length: width, offset: width * index, index })}
        keyExtractor={(id, i) => `${i}${id}`}
        showsHorizontalScrollIndicator={false}
        onMomentumScrollEnd={(e) => setAt(Math.round(e.nativeEvent.contentOffset.x / width))}
        renderItem={({ item }) => (
          <Whole id={item} pull={pull.at} close={close} pulling={pulling} setPulling={setPulling} setZoomed={setZoomed} />
        )}
      />
      <Animated.View style={[s.top, { top: top + 4 }, pull.buttons]} pointerEvents="box-none">
        <RoundButton label="Close" icon={X} onPress={close} {...OVER} />
        {ids.length > 1 && <Text style={s.count}>{`${at + 1} / ${ids.length}`}</Text>}
        <View style={s.even} />
      </Animated.View>
      <Animated.View style={[s.foot, { bottom: bottom + 8 }, pull.buttons]} pointerEvents="box-none">
        <RoundButton label="Share" icon={Share} disabled={!url} onPress={() => url && share(url)} {...OVER} />
      </Animated.View>
    </View>
  );
}

const share = (url: string) => void Sharing.shareAsync(url).catch((e: unknown) => notice(String(e)));

type Pulled = {
  pull: Animated.ValueXY;
  close: () => void;
  pulling: boolean;
  setPulling: (on: boolean) => void;
  setZoomed: (on: boolean) => void;
};

function Whole({ id, pull, close, pulling, setPulling, setZoomed }: { id: string } & Pulled) {
  const size = useWindowDimensions();
  const small = useThumbnailUri(id).data;
  const { url, failed, gone } = useAttachmentUrl(id, { thumb: false });
  const [touch] = useState(() => pullDown(pull, { close, pulling: setPulling }));
  const box = { width: size.width, height: size.height };
  const { scroll, whole, onLoad, touches, setZoom } = useZoomTaps(size);
  const onScroll = (e: NativeSyntheticEvent<NativeScrollEvent>) => {
    const zoom = e.nativeEvent.zoomScale ?? 1;
    setZoom(zoom);
    touch.zoomed(zoom);
    setZoomed(zoom > 1.01);
  };
  // The touches are the wrapper's: on the ScrollView they would also hear its own scrolls, and a zoomed picture would close.
  return (
    <View {...touch.panHandlers}>
      <ScrollView
        ref={scroll}
        style={box}
        contentContainerStyle={whole}
        {...touches}
        maximumZoomScale={5}
        pinchGestureEnabled={!pulling}
        centerContent
        alwaysBounceVertical={false}
        scrollEventThrottle={16}
        onScroll={onScroll}
        showsHorizontalScrollIndicator={false}
        showsVerticalScrollIndicator={false}
      >
        <Image
          source={url ?? small}
          placeholder={small}
          placeholderContentFit="contain"
          style={whole}
          contentFit="contain"
          onLoad={onLoad}
        />
        {!url && (
          <View style={s.over} pointerEvents="none">
            {failed || gone ? <Text style={s.count}>Did not load</Text> : <ActivityIndicator color="#ffffff" />}
          </View>
        )}
      </ScrollView>
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  black: { ...StyleSheet.absoluteFill, backgroundColor: '#000000' },
  top: { position: 'absolute', left: 16, right: 16, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  even: { width: 44 },
  foot: { position: 'absolute', right: 16 },
  count: { color: '#ffffff', fontSize: 15, fontWeight: '600', fontVariant: ['tabular-nums'] },
  over: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center' },
});
