// Pulling a picture down to close it: the picture follows the finger and shrinks, and what is behind it fades.
import { Animated, PanResponder } from 'react-native';

/** How far down, or how fast (points per ms), a picture let go of closes. */
const FAR = 110;
const FAST = 0.9;

/** The pull itself and the looks that follow it. */
export function newPull() {
  const at = new Animated.ValueXY();
  const over = (to: number, end: number) => at.y.interpolate({ inputRange: [0, end], outputRange: [1, to], extrapolate: 'clamp' });
  return {
    at,
    picture: { transform: [...at.getTranslateTransform(), { scale: over(0.7, 500) }] },
    behind: { opacity: over(0, 400) },
    buttons: { opacity: over(0, 80) },
  };
}

/** One picture's touches over `at`. A zoomed picture (`zoomed`) is moved by the finger itself, so nothing is pulled.
 * `pulling` hears a pull start and end: the scroll views are held still during one. */
export function pullDown(at: Animated.ValueXY, { close, pulling }: { close: () => void; pulling: (on: boolean) => void }) {
  let scale = 1;
  const back = () => {
    pulling(false);
    Animated.spring(at, { toValue: { x: 0, y: 0 }, bounciness: 0, useNativeDriver: false }).start();
  };
  const { panHandlers } = PanResponder.create({
    onMoveShouldSetPanResponderCapture: (_, g) => g.numberActiveTouches === 1 && scale < 1.01 && g.dy > 8 && g.dy > Math.abs(g.dx) * 1.5,
    onPanResponderGrant: () => pulling(true),
    onPanResponderMove: (_, g) => at.setValue({ x: g.dx, y: g.dy }),
    onPanResponderTerminationRequest: () => false,
    onPanResponderRelease: (_, g) => {
      if (g.dy < FAR && !(g.dy > 0 && g.vy > FAST)) return back();
      Animated.timing(at, { toValue: { x: g.dx, y: g.dy + 500 }, duration: 180, useNativeDriver: false }).start(close);
    },
    onPanResponderTerminate: back,
  });
  return { panHandlers, zoomed: (to: number) => void (scale = to) };
}
