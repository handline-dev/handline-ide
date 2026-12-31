import { createContext, useContext, type Ref } from 'react';
import type { ScrollViewInstance, ScrollViewProps } from 'react-native';
import Animated, { useAnimatedProps, type SharedValue } from 'react-native-reanimated';

/** Where the keyboard's move takes the list, in points from its top (useRideKeyboard). */
export const RideTo = createContext<SharedValue<number> | null>(null);

/** The chat list's scroller. It goes to `RideTo` by its own property: a scroll command would stop at the end the list has before it is made
 *  shorter. */
export function RidingScroll({ ref, ...props }: ScrollViewProps & { ref?: Ref<ScrollViewInstance> }) {
  const to = useContext(RideTo);
  // Always given: a property missing from the first answer is not kept by React once the move is over, and the list would jump to its top.
  const at = useAnimatedProps<ScrollViewProps>(() => ({ contentOffset: { x: 0, y: to?.value ?? 0 } }));
  return <Animated.ScrollView {...props} ref={ref} animatedProps={at} />;
}
