import type { ReactNode } from 'react';
import type { StyleProp, ViewStyle } from 'react-native';
import { useReanimatedKeyboardAnimation } from 'react-native-keyboard-controller';
import Animated, { useAnimatedStyle } from 'react-native-reanimated';

interface Props {
  children: ReactNode;
  style?: StyleProp<ViewStyle>;
  /** The room under the content while no keyboard is up. */
  rest?: number;
  /** Off: the keyboard goes over the content. */
  on?: boolean;
}

/** Ends at the screen's bottom with room for the keyboard, changed on the UI thread so it moves with the keyboard. package.json keeps
 *  Reanimated from holding that change back during a redraw, so a redraw can wait behind animations: keep none endless. */
export function KeyboardRoom({ children, style, rest = 0, on = true }: Props) {
  const { height: up } = useReanimatedKeyboardAnimation(); // 0, and below it while the keyboard is up
  const room = useAnimatedStyle(() => ({ paddingBottom: on ? Math.max(rest, -up.value) : rest }), [rest, on]);
  return <Animated.View style={[style, room]}>{children}</Animated.View>;
}
