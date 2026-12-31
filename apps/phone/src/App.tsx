import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { ActivityIndicator, Alert, Linking, StyleSheet, View } from 'react-native';
import { KeyboardProvider } from 'react-native-keyboard-controller';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { givePort } from '@handline/app-data';
import { Board } from '#src/shell/Board.tsx';
import { Navigator } from '#src/shell/Navigator.tsx';
import { nav } from '#src/shell/nav.ts';
import { clusters } from '#src/shell/session.ts';
import { useNoticeTaps } from '#src/notices.ts';
import { useNoticeZone } from '#src/settings/noticeSettings.ts';
import { inviteLinkOf, isPairingLink } from '#src/pairingLink.ts';
import { phonePort } from '#src/port.ts';
import { TextButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';

givePort(phonePort);

type Opened = { screen: 'Paste' | 'Invite'; link: string };

/** Opens the paste sheet with the pairing link the app was opened with, or the invite sheet with an invite link; returns what to run
 * once the screens are up. */
function useOpenedLink(): () => void {
  const waiting = useRef<Opened | null>(null);
  const open = () => {
    if (!waiting.current || !nav.isReady()) return;
    const { screen, link } = waiting.current;
    nav.navigate(screen, { link });
    waiting.current = null;
  };
  useEffect(() => {
    const take = (url: string | null | undefined) => {
      if (!url) return;
      const invite = inviteLinkOf(url);
      if (invite) waiting.current = { screen: 'Invite', link: invite };
      else if (isPairingLink(url)) waiting.current = { screen: 'Paste', link: url };
      else return;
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
    Alert.alert(`Removed from ${removed.name || 'the team'}`, 'Off its list · new invite needed');
    clusters.dismissRemoved();
  }, [removed]);
}

export function App() {
  return (
    <SafeAreaProvider>
      <KeyboardProvider>
        <Root />
      </KeyboardProvider>
    </SafeAreaProvider>
  );
}

function Root() {
  const theme = useTheme();
  const { list, unreadable } = useSyncExternalStore(clusters.subscribe, clusters.snapshot);
  const [reading, setReading] = useState(false);
  const link = useOpenedLink();
  const notice = useNoticeTaps();
  const ready = () => {
    link();
    notice();
  };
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
      <NoticeZone />
      <Navigator joined ready={ready} />
    </Board>
  );
}

/** Keeps the daemon told of this phone's time zone, for its quiet hours. */
function NoticeZone() {
  useNoticeZone();
  return null;
}

const s = StyleSheet.create({ middle: { flex: 1, alignItems: 'center', justifyContent: 'center' } });
