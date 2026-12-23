// A row that a swipe to the left opens onto buttons, and a long press opens as the system's menu of the same choices.
import { useState, type ReactNode } from 'react';
import { ActionSheetIOS, Animated, PanResponder, Pressable, StyleSheet, Text, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';

export interface SwipeAction {
  label: string;
  press: () => void;
}

const WIDTH = 88;
const REACH = -WIDTH * 2;

/** The row's place and the pan that moves it, between closed (0) and open (REACH). */
function makeSwipe() {
  const x = new Animated.Value(0);
  let at = 0;
  const settle = (to: number) => {
    at = to;
    Animated.spring(x, { toValue: to, useNativeDriver: true, bounciness: 0 }).start();
  };
  const pan = PanResponder.create({
    onMoveShouldSetPanResponder: (_, g) => Math.abs(g.dx) > 10 && Math.abs(g.dx) > Math.abs(g.dy) * 1.5,
    onPanResponderMove: (_, g) => {
      const to = Math.max(REACH, at + g.dx);
      x.setValue(Math.min(0, to));
    },
    onPanResponderRelease: (_, g) => settle(at + g.dx < REACH / 2 ? REACH : 0),
    onPanResponderTerminate: () => settle(at),
  });
  return { x, pan, settle, isOpen: () => at !== 0 };
}

export function SwipeRow({ actions, children }: { actions: [SwipeAction, SwipeAction]; children: ReactNode }) {
  const theme = useTheme();
  const [{ x, pan, settle, isOpen }] = useState(makeSwipe);
  const options = [...actions.map((a) => a.label), 'Cancel'];
  const pick = (i: number) => actions[i]?.press();
  const menu = () => ActionSheetIOS.showActionSheetWithOptions({ options, cancelButtonIndex: actions.length }, pick);
  const choose = (a: SwipeAction) => {
    settle(0);
    a.press();
  };
  return (
    <View>
      <View style={s.behind}>
        {actions.map((a, i) => (
          <Pressable
            key={a.label}
            accessibilityRole="button"
            style={[s.action, { backgroundColor: i ? theme.accent : theme.raised }]}
            onPress={() => choose(a)}
          >
            <Text style={[s.word, { color: i ? theme.accentInk : theme.ink }]}>{a.label}</Text>
          </Pressable>
        ))}
      </View>
      <Animated.View style={{ transform: [{ translateX: x }], backgroundColor: theme.bg }} {...pan.panHandlers}>
        <Pressable onPress={() => isOpen() && settle(0)} onLongPress={menu} delayLongPress={400}>
          {children}
        </Pressable>
      </Animated.View>
    </View>
  );
}

const s = StyleSheet.create({
  behind: { position: 'absolute', top: 0, bottom: 0, left: 0, right: 0, flexDirection: 'row', justifyContent: 'flex-end' },
  action: { width: WIDTH, alignItems: 'center', justifyContent: 'center' },
  word: { fontSize: 15, fontWeight: '600' },
});
