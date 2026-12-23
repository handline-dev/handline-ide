import * as Haptics from 'expo-haptics';
import { Pin, PinOff } from 'lucide-react-native';
import { useLayoutEffect, useState, type ReactNode } from 'react';
import { Animated, PanResponder, Pressable, StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const ACTION = 88;
const FULL = 200;

/** One row's swipe, held outside the render: how far it is open, and what a full swipe does. */
class Swipe {
  x = new Animated.Value(0);
  private toggle: () => void = () => {};
  use = (toggle: () => void) => void (this.toggle = toggle);
  private open = false;

  private at = (dx: number) => (this.open ? -ACTION : 0) + dx;

  settle = (to: number) => {
    this.open = to !== 0;
    Animated.spring(this.x, { toValue: to, useNativeDriver: true, bounciness: 0 }).start();
  };

  press = () => {
    this.toggle();
    this.settle(0);
  };

  private release(dx: number) {
    const at = this.at(dx);
    if (at >= -FULL) return this.settle(at < -ACTION / 2 ? -ACTION : 0);
    void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium);
    this.press();
  }

  private drag(dx: number) {
    const to = Math.max(-420, this.at(dx));
    this.x.setValue(Math.min(0, to));
  }

  /** Touches that move more across than down are the row's, so the list still scrolls. */
  pan = PanResponder.create({
    onMoveShouldSetPanResponder: (_, g) => Math.abs(g.dx) > 12 && Math.abs(g.dx) > Math.abs(g.dy) * 2,
    onPanResponderMove: (_, g) => this.drag(g.dx),
    onPanResponderRelease: (_, g) => this.release(g.dx),
    onPanResponderTerminate: () => this.settle(this.open ? -ACTION : 0),
  });
}

/** A row that swipes left to show one orange Pin (Unpin on a pinned row) beside it; a full swipe does it at once. */
export function SwipeRow({ pinned, onToggle, children }: { pinned: boolean; onToggle: () => void; children: ReactNode }) {
  const theme = useTheme();
  const [swipe] = useState(() => new Swipe());
  useLayoutEffect(() => {
    swipe.use(onToggle);
  });
  const Icon = pinned ? PinOff : Pin;
  const word = pinned ? 'Unpin' : 'Pin';
  return (
    <View>
      <View accessibilityElementsHidden importantForAccessibility="no-hide-descendants" style={[s.under, { backgroundColor: theme.wait }]}>
        <Pressable onPress={swipe.press} style={s.action}>
          <Icon size={20} color="#fff" />
          <Txt kind="meta" bold style={s.word}>
            {word}
          </Txt>
        </Pressable>
      </View>
      <Animated.View
        accessibilityActions={[{ name: 'activate', label: word }]}
        onAccessibilityAction={swipe.press}
        style={{ backgroundColor: theme.bg, transform: [{ translateX: swipe.x }] }}
        {...swipe.pan.panHandlers}
      >
        {children}
      </Animated.View>
    </View>
  );
}

const s = StyleSheet.create({
  under: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, alignItems: 'flex-end' },
  action: { width: ACTION, flex: 1, alignItems: 'center', justifyContent: 'center', gap: 2 },
  word: { color: '#fff' },
});
