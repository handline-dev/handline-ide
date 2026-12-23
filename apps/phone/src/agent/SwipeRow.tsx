// A row that slides left to show Remove, as iOS lists do. The platform's own PanResponder and Animated, since the app holds no gesture library.
import { useLayoutEffect, useState, type ReactNode } from 'react';
import { Animated, PanResponder, Pressable, StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const WIDTH = 88;

const sideways = (dx: number, dy: number) => {
  const across = Math.abs(dx);
  return across > 10 && across > Math.abs(dy) * 1.5;
};

const clamped = (x: number) => Math.max(-WIDTH, Math.min(0, x));

/** One swipe's state, held outside the render. */
class Swipe {
  x = new Animated.Value(0);
  private open = false;
  private start = 0;
  pan = PanResponder.create({
    onMoveShouldSetPanResponder: (_e, g) => sideways(g.dx, g.dy),
    onPanResponderGrant: () => {
      this.start = this.open ? -WIDTH : 0;
    },
    onPanResponderMove: (_e, g) => this.x.setValue(clamped(this.start + g.dx)),
    onPanResponderRelease: (_e, g) => this.settle(this.start + g.dx < -WIDTH / 2),
    onPanResponderTerminate: () => this.settle(this.open),
  });

  settle(open: boolean) {
    this.open = open;
    Animated.spring(this.x, { toValue: open ? -WIDTH : 0, useNativeDriver: true, bounciness: 0 }).start();
  }
}

/** `children` is the row; Remove stands behind it and runs `onRemove`. */
export function SwipeRow({ children, onRemove, label }: { children: ReactNode; onRemove: () => void; label: string }) {
  const theme = useTheme();
  const [swipe] = useState(() => new Swipe());
  const [touches] = useState(() => swipe.pan.panHandlers);
  useLayoutEffect(() => () => swipe.x.stopAnimation(), [swipe]);
  const remove = () => {
    swipe.settle(false);
    onRemove();
  };
  return (
    <View>
      <View style={[s.behind, { backgroundColor: theme.block }]}>
        <Pressable accessibilityRole="button" accessibilityLabel={label} style={s.remove} onPress={remove}>
          <Txt bold style={s.word}>
            Remove
          </Txt>
        </Pressable>
      </View>
      <Animated.View {...touches} style={{ backgroundColor: theme.dark ? theme.raised : theme.bg, transform: [{ translateX: swipe.x }] }}>
        {children}
      </Animated.View>
    </View>
  );
}

const s = StyleSheet.create({
  behind: { ...StyleSheet.absoluteFill, alignItems: 'flex-end' },
  remove: { width: WIDTH, flex: 1, alignItems: 'center', justifyContent: 'center' },
  word: { color: '#ffffff' },
});
