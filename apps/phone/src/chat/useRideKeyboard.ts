// The chat's end stays on the message box while the keyboard moves: the list is scrolled on the UI thread in the step that moves the box,
// so both go with the keyboard's own animation.
import { useKeyboardHandler } from 'react-native-keyboard-controller';
import { useSharedValue } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

const HAIR = 0.1;

/** `to`: where the list goes with the keyboard (RidingScroll). `tell`: where it stands, and whether it goes along with its end. */
export function useRideKeyboard() {
  const { bottom } = useSafeAreaInsets();
  const to = useSharedValue(0);
  const end = useSharedValue(0);
  const rides = useSharedValue(false);
  const up = useSharedValue(0);
  useKeyboardHandler(
    {
      onStart: (e) => {
        'worklet';
        const more = Math.max(bottom, e.height) - Math.max(bottom, up.value);
        up.value = e.height;
        if (!rides.value || !more) return;
        const at = Math.max(0, end.value + more);
        // The place it was sent to last is no change, wherever the list is by now: a hair beside it is one.
        to.value = at === to.value ? Math.max(0, at - HAIR) : at;
      },
      onInteractive: (e) => {
        'worklet';
        up.value = e.height;
      },
    },
    [bottom],
  );
  return {
    to,
    tell: (place: { content: number; view: number; pulls: boolean }) => {
      end.set(place.content - place.view);
      rides.set(place.pulls);
    },
  };
}
