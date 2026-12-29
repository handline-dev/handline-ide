import { Info } from 'lucide-react-native';
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { ActivityIndicator, Animated, Pressable, StyleSheet, useAnimatedValue, View } from 'react-native';
import { SafeAreaInsetsContext, useSafeAreaInsets } from 'react-native-safe-area-context';
import { motion } from '@handline/tokens';
import { clockOrDay } from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { useSelected, useStore } from '@handline/app-react';
import { useHeld } from '#src/ui/held.ts';
import { nav } from '#src/shell/nav.ts';
import { usePhoneNetwork } from '#src/shell/session.ts';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type NetworkState = 'relay' | 'offline' | 'lost' | 'back' | null;

/** The bar's height below the status bar. */
export const BAR = 32;

/** What the bar says now: a drop under 1.5 s says nothing, and a return says so for 1.5 s. */
export function useNetworkState(cluster: string): NetworkState {
  const { hasNetworkPath, way } = usePhoneNetwork(cluster);
  const offline = useHeld(hasNetworkPath === false, 1500);
  const lost = useSelected((store) => store.lost && !store.client.refusal);
  const now: NetworkState = offline ? 'offline' : lost ? 'lost' : way === 'relay' ? 'relay' : null;
  const [was, setWas] = useState<NetworkState>(null);
  const [back, setBack] = useState(false);
  if (now !== was) {
    setWas(now);
    if (!now && (was === 'offline' || was === 'lost')) setBack(true);
    else if (now && back) setBack(false);
  }
  useEffect(() => {
    if (!back) return;
    const timer = setTimeout(() => setBack(false), 1500);
    return () => clearTimeout(timer);
  }, [back]);
  return now ?? (back ? 'back' : null);
}

const DARK = '#1f2126';

const Pushed = createContext(0);

/** How far the bar pushes the screens down from the window's top: a keyboard's room is counted from there. */
export const usePushedDown = () => useContext(Pushed);

/** The one thin bar under the status bar, which takes its colour; `retry` runs the Retry of a Mac that does not answer, `device` its name once known. */
export function NetworkBar({
  state,
  device = 'Handline',
  top,
  retry,
}: {
  state: Exclude<NetworkState, null>;
  device?: string;
  top: number;
  retry: () => void;
}) {
  const theme = useTheme();
  const heard = useSelected((x) => x.heardAt);
  const { client } = useStore();
  const [trying, setTrying] = useState(false);
  // A try ends when it fails (the bar then offers Retry again) or when the connection opens (the bar goes away).
  useEffect(() => (trying ? client.onRetry(() => setTrying(false)) : undefined), [trying, client]);
  const tryAgain = () => {
    setTrying(true);
    retry();
  };
  const at = heard ? clockOrDay(new Date(heard).toISOString()) : null;
  const ground = state === 'relay' ? theme.accentWash : state === 'back' ? theme.ok : DARK;
  const white = state === 'relay' ? null : s.white;
  const words = { relay: 'Relay · Limited', offline: 'No internet', lost: `Can't reach ${device}`, back: 'Connected' }[state]; // copy-ok: the bar's own words
  const open = () => nav.navigate('Relay');
  const body = (
    <View style={[s.bar, { backgroundColor: ground, paddingTop: top, height: top + BAR }]}>
      <View style={s.row}>
        <Txt kind="meta" bold numberOfLines={1} style={[s.words, white]}>
          {words}
        </Txt>
        {state === 'relay' && <Info size={16} color={theme.ink} />}
        {state === 'offline' && at && <Txt kind="meta" style={white}>{`as of ${at}`}</Txt>}
        {state === 'lost' && (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Retry"
            hitSlop={{ top: 12, bottom: 12, left: 16, right: 16 }}
            disabled={trying}
            onPress={tryAgain}
          >
            {trying ? (
              <ActivityIndicator size="small" color="#fff" />
            ) : (
              <Txt kind="meta" bold style={white}>
                Retry
              </Txt>
            )}
          </Pressable>
        )}
      </View>
    </View>
  );
  return state === 'relay' ? (
    <Pressable accessibilityRole="button" accessibilityLabel="Relay, limited. Details" onPress={open}>
      {body}
    </Pressable>
  ) : (
    body
  );
}

const s = StyleSheet.create({
  bar: { justifyContent: 'flex-end' },
  row: { height: BAR, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8, paddingHorizontal: 16 },
  words: { flex: 1 },
  white: { color: '#ffffff' },
  fill: { flex: 1 },
});

/** The screens, pushed down by the bar while it is there: nothing is covered, and they keep no top inset of their own then. */
export function WithNetworkBar({ cluster, retry, children }: { cluster: string; retry: () => void; children: ReactNode }) {
  const insets = useSafeAreaInsets();
  const state = useNetworkState(cluster);
  // Read while connected, so the name is there once the device stops answering.
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.self)?.name;
  const [last, setLast] = useState<Exclude<NetworkState, null> | null>(state);
  if (state && state !== last) setLast(state);
  const grown = useAnimatedValue(0);
  const on = !!state;
  useEffect(() => {
    Animated.timing(grown, { toValue: on ? 1 : 0, duration: motion.slow, useNativeDriver: false }).start();
  }, [grown, on]);
  const full = insets.top + BAR;
  return (
    <View style={s.fill}>
      <Animated.View
        style={{
          height: grown.interpolate({ inputRange: [0, 1], outputRange: [0, full] }),
          overflow: 'hidden',
          justifyContent: 'flex-end',
        }}
      >
        {last && <NetworkBar key={last} state={last} device={device} top={insets.top} retry={retry} />}
      </Animated.View>
      <SafeAreaInsetsContext.Provider value={on ? { ...insets, top: 0 } : insets}>
        <Pushed.Provider value={on ? full : 0}>
          <View style={s.fill}>{children}</View>
        </Pushed.Provider>
      </SafeAreaInsetsContext.Provider>
    </View>
  );
}
