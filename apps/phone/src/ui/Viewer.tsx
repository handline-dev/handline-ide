// Pictures whole, on black: swiped from one to the next, pinched larger, shared, pulled down to close.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Image } from 'expo-image';
import * as Sharing from 'expo-sharing';
import { PenLine, Share, Undo2, X } from 'lucide-react-native';
import { useReducer, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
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
import { initialMarks, keptMarks, marksReducer, seedMarks, type MarksAction, type MarksState } from '@handline/app-core/shared';
import { useAttachmentUrl, useThumbnailUri } from '@handline/app-data';
import { notice } from '#src/ui/toasts.ts';
import { RoundButton } from '#src/ui/Button.tsx';
import { holdMarks, markedIn } from '#src/marks/held.ts';
import { MarkLayer, NoteDock, Notes } from '#src/marks/Pen.tsx';
import { newPull, pullDown } from '#src/ui/pullDown.ts';
import { useZoomTaps } from '#src/ui/zoomTaps.ts';

const OVER = { ground: '#ffffff33', ink: '#ffffff', size: 44 };

type Size = { width: number; height: number };
type All = Record<string, MarksState>;
const mark = (all: All, a: { id: string; action: MarksAction }): All => ({
  ...all,
  [a.id]: marksReducer(all[a.id] ?? initialMarks(), a.action),
});

/** `box`: where a marked picture goes to be sent (the screen's message box); with none there is no pen. */
export function Viewer({ route }: StaticScreenProps<{ ids: string[]; at: number; box?: string }>) {
  const { ids, at: first, box } = route.params;
  const nav = useNavigation();
  const { width } = useWindowDimensions();
  const { top, bottom } = useSafeAreaInsets();
  const [at, setAt] = useState(first);
  const { url } = useAttachmentUrl(ids[at], { thumb: false });
  const [pull] = useState(newPull);
  const [pulling, setPulling] = useState(false);
  const [zoomed, setZoomed] = useState(false); // a zoomed picture is panned by the finger: no swipe to the next one
  const [pen, setPen] = useState(false);
  const held = box ? markedIn(box) : [];
  const seeded = (list: typeof held): All => Object.fromEntries(list.map((m) => [m.id, seedMarks(m.marks)]));
  const [all, change] = useReducer(mark, held, seeded);
  const known = held.map((m): [string, Size] => [m.id, { width: m.width, height: m.height }]);
  const sizes = useRef<Record<string, Size>>(Object.fromEntries(known));
  const id = ids[at];
  const state = all[id] ?? initialMarks();
  const dirty = Object.values(all).some((m) => m.past.length > 0);
  // The numbers run on across a message's pictures: this one's start after the marked ones before it.
  const heldBefore = held.filter((m) => m.id !== id);
  const from = heldBefore.reduce((n, m) => n + keptMarks(m.marks).length, 0);
  const dispatchFor = (picture: string) => (action: MarksAction) => change({ id: picture, action });
  const open = state.marks.find((m) => m.id === state.open);
  const close = () => nav.isFocused() && nav.goBack(); // once: a second would close the screen under it
  const leave = () => {
    if (!dirty) return close();
    Alert.alert('Discard the notes?', undefined, [
      { text: 'Keep editing', style: 'cancel' },
      { text: 'Discard', style: 'destructive', onPress: close },
    ]);
  };
  const add = () => {
    if (!box) return;
    for (const [picture, marks] of Object.entries(all)) {
      const size = sizes.current[picture];
      if (size) holdMarks(box, { id: picture, marks: marks.marks, ...size });
    }
    close();
  };
  const dispatch = dispatchFor(id);
  return (
    <View style={s.fill}>
      <Animated.View style={[s.black, pull.behind]} />
      <Animated.FlatList
        style={pull.picture}
        horizontal
        pagingEnabled
        scrollEnabled={!pulling && !zoomed && !pen}
        data={ids}
        extraData={[pen, all]}
        initialScrollIndex={first}
        getItemLayout={(_, index) => ({ length: width, offset: width * index, index })}
        keyExtractor={(picture, i) => `${i}${picture}`}
        showsHorizontalScrollIndicator={false}
        onMomentumScrollEnd={(e) => setAt(Math.round(e.nativeEvent.contentOffset.x / width))}
        renderItem={({ item }) => (
          <Whole
            id={item}
            pull={pull.at}
            close={leave}
            pulling={pulling}
            setPulling={setPulling}
            setZoomed={setZoomed}
            marking={
              box
                ? {
                    pen,
                    state: all[item] ?? initialMarks(),
                    dispatch: dispatchFor(item),
                    from,
                    size: (s) => void (sizes.current[item] = s),
                  }
                : undefined
            }
          />
        )}
      />
      <Animated.View style={[s.top, { top: top + 4 }, pull.buttons]} pointerEvents="box-none">
        <RoundButton label="Close" icon={X} onPress={leave} {...OVER} />
        {pen ? (
          <Text style={s.hint}>Drag over the part to change</Text>
        ) : (
          ids.length > 1 && <Text style={s.count}>{`${at + 1} / ${ids.length}`}</Text>
        )}
        {pen ? (
          <RoundButton label="Undo" icon={Undo2} disabled={!state.past.length} onPress={() => dispatch({ type: 'undo' })} {...OVER} />
        ) : (
          <View style={s.even} />
        )}
      </Animated.View>
      {!pen && (
        <Animated.View style={[s.foot, { bottom: bottom + 8 }, pull.buttons]} pointerEvents="box-none">
          {box && <RoundButton label="Mark up" icon={PenLine} disabled={!url} onPress={() => setPen(true)} {...OVER} />}
          <RoundButton label="Share" icon={Share} disabled={!url} onPress={() => url && share(url)} {...OVER} />
        </Animated.View>
      )}
      {pen && open && <NoteDock n={from + state.marks.indexOf(open) + 1} mark={open} dispatch={dispatch} />}
      {pen && !open && <Notes state={state} from={from} dispatch={dispatch} add={add} bottom={bottom} />}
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
  marking?: { pen: boolean; state: MarksState; dispatch: (a: MarksAction) => void; from: number; size: (s: Size) => void };
};

function Whole({ id, pull, close, pulling, setPulling, setZoomed, marking }: { id: string } & Pulled) {
  const size = useWindowDimensions();
  const small = useThumbnailUri(id).data;
  const { url, failed, gone } = useAttachmentUrl(id, { thumb: false });
  const [touch] = useState(() => pullDown(pull, { close, pulling: setPulling }));
  const box = { width: size.width, height: size.height };
  const { scroll, whole, onLoad: loaded, touches, setZoom } = useZoomTaps(size);
  const [natural, setNatural] = useState<Size>();
  const onLoad = (e: { source: Size }) => {
    loaded(e);
    setNatural(e.source);
    marking?.size(e.source);
  };
  const pen = marking?.pen;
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
        {...(pen ? {} : touches)}
        scrollEnabled={!pen}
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
        {marking && natural && (marking.pen || marking.state.marks.length > 0) && (
          <MarkLayer
            state={marking.state}
            dispatch={marking.dispatch}
            natural={natural}
            box={whole}
            pen={marking.pen}
            from={marking.from}
          />
        )}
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
  foot: { position: 'absolute', right: 16, flexDirection: 'row', gap: 12 },
  hint: {
    color: '#ffffff',
    fontSize: 15,
    fontWeight: '500',
    backgroundColor: '#ffffff33',
    paddingHorizontal: 14,
    paddingVertical: 8,
    borderRadius: 18,
    overflow: 'hidden',
  },
  count: { color: '#ffffff', fontSize: 15, fontWeight: '600', fontVariant: ['tabular-nums'] },
  over: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center' },
});
