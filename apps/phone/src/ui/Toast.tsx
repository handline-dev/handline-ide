import { Wifi } from 'lucide-react-native';
import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { Animated, Pressable, StyleSheet, Text, useAnimatedValue, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { clockOrDay } from '@handline/app-core/shared';
import { motion } from '@handline/tokens';
import { useSelected } from '@handline/app-react';
import { toasts } from '#src/ui/toasts.ts';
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

/** `on` once it held for `ms`: a connection made again at once is not said. */
export function useHeld(on: boolean, ms: number): boolean {
  const [held, setHeld] = useState(false);
  useEffect(() => {
    if (!on) return;
    const timer = setTimeout(() => setHeld(true), ms);
    return () => {
      clearTimeout(timer);
      setHeld(false);
    };
  }, [on, ms]);
  return held;
}

/** The computer cannot be reached now, and that has lasted. */
export const useLost = () => useHeld(useSelected((x) => x.conn !== 'open' && !x.client.refusal) ?? false, 1500);

/** The line for a lost connection, the Mac's bar's words: until when what shows is true, when that is known. */
function useLostWords(): string {
  const heard = useSelected((x) => (x.conn === 'open' ? null : x.heardAt));
  const whom = "Can't reach Handline";
  const at = heard && clockOrDay(new Date(heard).toISOString());
  return at ? `${whom} · Showing what it was at ${at}` : whom; // copy-ok: the Mac's bar's words, on the one line the phone has for it
}

/** The app's screens with the one dark line over them, above the bar at their bottom: an Undo or a notice first, else no connection. */
export function WithToast({ children }: { children: ReactNode }) {
  const [bar, setBar] = useState(0);
  const toast = useSyncExternalStore(toasts.subscribe, toasts.get);
  const refusal = useSelected((x) => x.client.refusal?.reason ?? x.client.refusal?.message);
  const lost = useLost();
  const lostWords = useLostWords();
  const insets = useSafeAreaInsets();
  const line = toast ?? (refusal ? { label: refusal } : lost ? { label: lostWords, icon: true } : null);
  const [last, setLast] = useState(line);
  if (line && line.label !== last?.label) setLast(line);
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
        {drawn && 'icon' in drawn && <Wifi size={18} color="#e69f00" />}
        <Text style={s.words} numberOfLines={2}>
          {drawn?.label}
        </Text>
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
  words: { flex: 1, color: '#ffffff', fontSize: 15, lineHeight: 20, fontWeight: '600' },
  undo: { color: '#86a6f5', fontSize: 15, fontWeight: '700' },
});
