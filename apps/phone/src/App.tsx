import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { ActivityIndicator, Alert, Linking, StyleSheet, View } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { givePort } from '@handline/app-data';
import { Board } from '#src/shell/Board.tsx';
import { Navigator } from '#src/shell/Navigator.tsx';
import { nav } from '#src/shell/nav.ts';
import { clusters } from '#src/shell/session.ts';
import { isPairingLink } from '#src/pairingLink.ts';
import { phonePort } from '#src/port.ts';
import { TextButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';

givePort(phonePort);

/** Opens the paste sheet with the pairing link the app was opened with; returns what to run once the screens are up. */
function useOpenedLink(): () => void {
  const waiting = useRef<string | null>(null);
  const open = () => {
    if (!waiting.current || !nav.isReady()) return;
    nav.navigate('Paste', { link: waiting.current });
    waiting.current = null;
  };
  useEffect(() => {
    const take = (url: string | null | undefined) => {
      if (!url || !isPairingLink(url)) return;
      waiting.current = url;
      open();
    };
    void Linking.getInitialURL().then(take);
    const sub = Linking.addEventListener('url', (e) => take(e.url));
    return () => sub.remove();
    // once: `open` reads only the refs
  }, []);
  return open;
}

/** Says once that a computer removed this phone. */
function useRemoved(): void {
  const { removed } = useSyncExternalStore(clusters.subscribe, clusters.snapshot);
  useEffect(() => {
    if (!removed) return;
    Alert.alert(`Removed from ${removed.name || 'the cluster'}`);
    clusters.dismissRemoved();
  }, [removed]);
}

export function App() {
  return (
    <SafeAreaProvider>
      <Root />
    </SafeAreaProvider>
  );
}

function Root() {
  const theme = useTheme();
  const { list, unreadable } = useSyncExternalStore(clusters.subscribe, clusters.snapshot);
  const [reading, setReading] = useState(false);
  const ready = useOpenedLink();
  useRemoved();
  useEffect(() => void clusters.read(), []);
  if (!list) {
    const again = () => {
      setReading(true);
      void clusters.read().finally(() => setReading(false));
    };
    return (
      <View style={[s.middle, { backgroundColor: theme.bg }]}>
        {unreadable && !reading ? <TextButton label="Retry" onPress={again} /> : <ActivityIndicator />}
      </View>
    );
  }
  const picked = list.find((c) => c.picked);
  if (!picked) return <Navigator key="none" joined={false} ready={ready} />;
  return (
    <Board key={picked.id} cluster={picked}>
      <Navigator joined ready={ready} />
    </Board>
  );
}

const s = StyleSheet.create({ middle: { flex: 1, alignItems: 'center', justifyContent: 'center' } });
