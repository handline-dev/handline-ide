import { useEffect, useState, type ReactNode } from 'react';
import { Keyboard, StyleSheet, View, type LayoutChangeEvent } from 'react-native';
import { useReanimatedKeyboardAnimation } from 'react-native-keyboard-controller';
import Animated, { useAnimatedStyle } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { ICON_SPEC } from '@handline/app-ui';
import { TextButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { useBottomBar } from '#src/ui/Toast.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** The keyboard's height while it is up, else 0. */
function useKeyboard(): number {
  const [height, setHeight] = useState(0);
  useEffect(() => {
    const on = [
      Keyboard.addListener('keyboardWillShow', (e) => setHeight(e.endCoordinates.height)),
      Keyboard.addListener('keyboardWillHide', () => setHeight(0)),
    ];
    return () => on.forEach((x) => x.remove());
  }, []);
  return height;
}

/** A pushed screen: its content, and a bar that stands on the keyboard while one is up. The room is changed on the UI thread as the keyboard
 *  starts, which moves the bar with the keyboard's own animation and under the finger that pulls it down. */
export function Screen({ children, bar }: { children: ReactNode; bar?: ReactNode }) {
  const theme = useTheme();
  const { bottom } = useSafeAreaInsets();
  const keyboard = useKeyboard();
  const { height: up } = useReanimatedKeyboardAnimation(); // 0, and below it while the keyboard is up
  const [height, setHeight] = useState(0);
  const rest = bar ? bottom : 0;
  const room = useAnimatedStyle(() => ({ paddingBottom: Math.max(rest, -up.value) }), [rest]);
  useBottomBar(bar ? height + (keyboard || bottom) : 0);
  return (
    <Animated.View style={[s.fill, { backgroundColor: theme.bg }, room]}>
      <View style={s.fill}>{children}</View>
      {bar && <View onLayout={(e: LayoutChangeEvent) => setHeight(e.nativeEvent.layout.height)}>{bar}</View>}
    </Animated.View>
  );
}

/** A read's place until it is there: the grey shape of what it brings (`children`), or why not with Retry. */
export function Waiting({ failed, retry, children }: { failed: boolean; retry: () => void; children: ReactNode }) {
  if (!failed) return children;
  return (
    <View style={s.middle}>
      <Txt tone="muted">Did not load</Txt>
      <TextButton label={ICON_SPEC.retry[1]} onPress={retry} />
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  middle: { flexGrow: 1, minHeight: 160, alignItems: 'center', justifyContent: 'center', gap: 12 },
});
