// The viewer's marking: the layer on the picture that takes one finger's drag, and the notes under it.
import { Check, Send } from 'lucide-react-native';
import { useRef, useState, type Dispatch } from 'react';
import {
  Animated,
  KeyboardAvoidingView,
  type GestureResponderEvent,
  PanResponder,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import Svg, { Path, Polyline, Text as SvgText } from 'react-native-svg';
import { keptMarks, marksToShapes, type Mark, type MarksAction, type MarksState } from '@handline/app-core/shared';
import { shapesToSvg } from '@handline/app-core/requests';
import { RoundButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';

type Size = { width: number; height: number };
const NOTE_INK = '#ffffff';

/** Over a picture as it sits on screen: the marks drawn on it, and with `pen` on, one finger's drag drawing a new one. A second finger
 * ends the drag, so two fingers stay the picture's own zoom. */
export function MarkLayer(p: { state: MarksState; dispatch: Dispatch<MarksAction>; natural: Size; box: Size; pen: boolean; from: number }) {
  const { state, dispatch, natural, box, pen, from } = p;
  const drawing = useRef(false);
  const k = natural.width / box.width; // the picture's pixels to a screen point
  const at = (e: GestureResponderEvent) => ({ x: e.nativeEvent.locationX * k, y: e.nativeEvent.locationY * k });
  const stop = () => {
    if (drawing.current) dispatch({ type: 'cancel' });
    drawing.current = false;
  };
  const touch = pen && {
    onTouchStart: (e: GestureResponderEvent) => {
      if (e.nativeEvent.touches.length !== 1) return stop();
      drawing.current = true;
      dispatch({ type: 'scale', slop: Math.max(4, 8 * k), radius: Math.max(12, 16 * k) });
      dispatch({ type: 'open', id: null });
      dispatch({ type: 'down', ...at(e) });
    },
    onTouchMove: (e: GestureResponderEvent) => {
      if (!drawing.current) return;
      if (e.nativeEvent.touches.length !== 1) return stop();
      dispatch({ type: 'move', ...at(e) });
    },
    onTouchEnd: (e: GestureResponderEvent) => {
      if (!drawing.current) return;
      drawing.current = false;
      dispatch({ type: 'up', ...at(e) });
    },
    onTouchCancel: stop,
  };
  const line = Math.max(2, 2.5 * k);
  const { elements } = shapesToSvg(marksToShapes(state.marks, line, { all: true, skip: from }), natural.width, natural.height);
  return (
    <View style={[StyleSheet.absoluteFill, box]} {...touch}>
      <Svg width={box.width} height={box.height} viewBox={`0 0 ${natural.width} ${natural.height}`} pointerEvents="none">
        {elements.map((e, i) =>
          e.type === 'path' ? (
            <Path key={i} d={e.d} stroke={e.stroke} strokeWidth={e.strokeWidth} fill="none" strokeLinecap="round" strokeLinejoin="round" />
          ) : (
            <SvgText key={i} x={e.x} y={e.baseline} fontSize={e.fontSize} fill={e.fill} fontWeight="bold">
              {e.text}
            </SvgText>
          ),
        )}
        {state.draft && (
          <Polyline points={state.draft.map((q) => `${q.x},${q.y}`).join(' ')} stroke="#e5322d" strokeWidth={line} fill="none" />
        )}
      </Svg>
    </View>
  );
}

function Badge({ n }: { n: number }) {
  const theme = useTheme();
  return (
    <View style={[s.badge, { backgroundColor: theme.accent }]}>
      <Text style={[s.badgeText, { color: theme.accentInk }]}>{n}</Text>
    </View>
  );
}

/** The words of the mark that is open, above the keyboard. */
export function NoteDock({ n, mark, dispatch }: { n: number; mark: Mark; dispatch: Dispatch<MarksAction> }) {
  return (
    <KeyboardAvoidingView behavior="padding" style={s.dock}>
      <View style={s.dockRow}>
        <Badge n={n} />
        <TextInput
          autoFocus
          value={mark.text}
          onChangeText={(text) => dispatch({ type: 'memo', id: mark.id, text })}
          onSubmitEditing={() => dispatch({ type: 'open', id: null })}
          placeholder="What should change here?"
          placeholderTextColor="#ffffff80"
          returnKeyType="done"
          style={[s.field, { color: NOTE_INK }]}
        />
        <RoundButton
          label="Done"
          icon={Check}
          size={40}
          tone="primary"
          disabled={!mark.text.trim()}
          onPress={() => dispatch({ type: 'open', id: null })}
        />
      </View>
    </KeyboardAvoidingView>
  );
}

const REMOVE_AT = -90;
/** A note's line: a tap changes it, a swipe to the left takes it away. */
function NoteRow({ n, mark, open, remove }: { n: number; mark: Mark; open: () => void; remove: () => void }) {
  const [x] = useState(() => new Animated.Value(0));
  const [pan] = useState(() =>
    PanResponder.create({
      onMoveShouldSetPanResponder: (_, g) => Math.abs(g.dx) > 10 && Math.abs(g.dx) > Math.abs(g.dy) * 1.5,
      onPanResponderMove: (_, g) => x.setValue(Math.min(0, g.dx)),
      onPanResponderRelease: (_, g) => {
        if (g.dx < REMOVE_AT) return remove();
        Animated.spring(x, { toValue: 0, useNativeDriver: true, bounciness: 0 }).start();
      },
      onPanResponderTerminate: () => Animated.spring(x, { toValue: 0, useNativeDriver: true, bounciness: 0 }).start(),
    }),
  );
  return (
    <View>
      <View style={s.behind}>
        <Text style={s.behindWord}>Delete</Text>
      </View>
      <Animated.View style={[s.note, { transform: [{ translateX: x }] }]} {...pan.panHandlers}>
        <Pressable accessibilityLabel={`Change note ${n}`} onPress={open} style={s.noteLine}>
          <Badge n={n} />
          <Text style={s.noteText} numberOfLines={3}>
            {mark.text}
          </Text>
        </Pressable>
      </Animated.View>
    </View>
  );
}

type NotesProps = {
  state: MarksState;
  from: number;
  dispatch: Dispatch<MarksAction>;
  add: () => void;
  bottom: number;
  onHeight: (height: number) => void;
};
const ADD = 50;
/** How high `Notes` stands with no note in it. */
export const notesHeight = (bottom: number) => 10 + ADD + bottom + 8;

/** Under the picture: the notes, and how many go with it. */
export function Notes({ state, from, dispatch, add, bottom, onHeight }: NotesProps) {
  const count = keptMarks(state.marks).length;
  const theme = useTheme();
  return (
    <View style={[s.notes, { paddingBottom: bottom + 8 }]} onLayout={(e) => onHeight(e.nativeEvent.layout.height)}>
      <ScrollView style={s.list} keyboardShouldPersistTaps="handled">
        {state.marks.map((m, i) =>
          m.text.trim() ? (
            <NoteRow
              key={m.id}
              n={from + i + 1}
              mark={m}
              open={() => dispatch({ type: 'open', id: m.id })}
              remove={() => dispatch({ type: 'remove', id: m.id })}
            />
          ) : null,
        )}
      </ScrollView>
      <View style={s.foot}>
        <Text style={s.count}>{count === 1 ? '1 note' : `${count} notes`}</Text>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Add to message"
          onPress={add}
          style={[s.add, { backgroundColor: theme.accent }]}
        >
          <Send size={20} color={theme.accentInk} />
          <Text style={[s.addWord, { color: theme.accentInk }]}>Add to message</Text>
        </Pressable>
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  dock: { position: 'absolute', left: 0, right: 0, bottom: 0, backgroundColor: '#1c1c1e' },
  dockRow: { flexDirection: 'row', alignItems: 'center', gap: 10, padding: 10 },
  field: { flex: 1, height: 40, borderRadius: 20, paddingHorizontal: 14, fontSize: 17, backgroundColor: '#ffffff1f' },
  badge: { width: 26, height: 26, borderRadius: 13, alignItems: 'center', justifyContent: 'center' },
  badgeText: { fontSize: 14, fontWeight: '700' },
  notes: { position: 'absolute', left: 0, right: 0, bottom: 0, paddingHorizontal: 16, backgroundColor: '#000000' },
  list: { maxHeight: 190 },
  note: { backgroundColor: '#000000' },
  noteLine: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingVertical: 12,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderColor: '#ffffff40',
  },
  noteText: { flex: 1, color: NOTE_INK, fontSize: 17, lineHeight: 22 },
  behind: { ...StyleSheet.absoluteFill, backgroundColor: '#c0342d', alignItems: 'flex-end', justifyContent: 'center', paddingRight: 24 },
  behindWord: { color: '#ffffff', fontSize: 15, fontWeight: '600' },
  foot: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingTop: 10 },
  count: { color: '#ffffffb3', fontSize: 17 },
  add: { flexDirection: 'row', alignItems: 'center', gap: 8, height: ADD, paddingHorizontal: 20, borderRadius: 25 },
  addWord: { fontSize: 17, fontWeight: '600' },
});
