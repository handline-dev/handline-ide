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

/** A view that ends at the screen's bottom, with room under its content for the keyboard. The room is changed on the UI thread as the
 *  keyboard starts, which moves the content with the keyboard's own animation and under the finger that pulls it down. */
export function KeyboardRoom({ children, style, rest = 0, on = true }: Props) {
  const { height: up } = useReanimatedKeyboardAnimation(); // 0, and below it while the keyboard is up
  const room = useAnimatedStyle(() => ({ paddingBottom: on ? Math.max(rest, -up.value) : rest }), [rest, on]);
  return <Animated.View style={[style, room]}>{children}</Animated.View>;
}
