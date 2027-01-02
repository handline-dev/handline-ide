import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { Check } from 'lucide-react-native';
import { Animated, Pressable, StyleSheet, Text, useAnimatedValue, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { motion } from '@handline/tokens';
import { useSelected } from '@handline/app-react';
import { toasts, type Toast } from '#src/ui/toasts.ts';
import { useIsFocused } from '@react-navigation/native';

const Raise = createContext<(px: number) => void>(() => {});

/** Says how high the bar at this screen's bottom is, so the dark line stands above it. */
export function useBottomBar(height: number): void {
  const raise = useContext(Raise);
  const focused = useIsFocused();
  useEffect(() => {
    if (focused) raise(height);
  }, [raise, focused, height]);
}

/** The app's screens with the one dark line over them, above the bar at their bottom: an Undo or a notice first, else no connection. */
export function WithToast({ children }: { children: ReactNode }) {
  const [bar, setBar] = useState(0);
  const toast = useSyncExternalStore(toasts.subscribe, toasts.get);
  const refusal = useSelected((x) => x.client.refusal?.reason ?? x.client.refusal?.message ?? (x.conn === 'closed' ? x.error : null));
  const insets = useSafeAreaInsets();
  const line: Toast | null = toast ?? (refusal ? { label: refusal } : null);
  const [last, setLast] = useState(line);
  if (line && (line.who !== last?.who || line.label !== last?.label || line.check !== last?.check)) setLast(line);
  const shown = useAnimatedValue(0);
  const on = !!line;
  useEffect(() => {
    Animated.timing(shown, { toValue: on ? 1 : 0, duration: motion.slow, useNativeDriver: true }).start();
  }, [shown, on]);
  const drawn = line ?? last;
  return (
    <Raise.Provider value={setBar}>
      <View style={s.fill}>{children}</View>
      <Animated.View
        pointerEvents={on ? 'box-none' : 'none'}
        accessibilityLiveRegion="polite"
        style={[
          s.toast,
          { bottom: (bar || insets.bottom) + 10, opacity: shown },
          { transform: [{ translateY: shown.interpolate({ inputRange: [0, 1], outputRange: [12, 0] }) }] },
        ]}
      >
        {drawn?.check && <Check size={18} color="#6fcf97" />}
        {drawn?.who ? (
          <View accessible style={s.about}>
            <Text style={[s.text, s.who]} numberOfLines={1}>
              {drawn.who}
            </Text>
            <Text style={[s.text, s.what]} numberOfLines={1}>
              {` ${drawn.label}`}
            </Text>
          </View>
        ) : (
          <Text style={[s.text, s.words]} numberOfLines={1}>
            {drawn?.label}
          </Text>
        )}
        {toast?.undo && (
          <Pressable accessibilityRole="button" hitSlop={14} onPress={toast.undo}>
            <Text style={s.undo}>Undo</Text>
          </Pressable>
        )}
      </Animated.View>
    </Raise.Provider>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  toast: {
    position: 'absolute',
    left: 16,
    right: 16,
    minHeight: 48,
    borderRadius: 24,
    paddingHorizontal: 18,
    paddingVertical: 12,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    backgroundColor: '#1f2126',
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: '#ffffff2e',
  },
  text: { color: '#ffffff', fontSize: 15, lineHeight: 20, fontWeight: '600' },
  words: { flex: 1 },
  about: { flex: 1, flexDirection: 'row' },
  who: { flexShrink: 1 },
  what: { flexShrink: 0, maxWidth: '100%' }, // the largest text: cut too, before it reaches Undo
  undo: { color: '#86a6f5', fontSize: 15, fontWeight: '700' },
});
