import { useEffect, useState, useSyncExternalStore } from 'react';
import { ActivityIndicator, Linking, Text, View } from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import { Link } from '#link';
import { Board } from '#src/Board.tsx';
import { TextButton } from '#src/Button.tsx';
import { Clusters } from '#src/clusters.ts';
import { Join } from '#src/Join.tsx';
import { isPairingLink } from '#src/pairingLink.ts';
import { s } from '#src/styles.ts';
import { transportOver } from '#src/transport.ts';

const clusters = new Clusters(Link);
const connect = transportOver(Link);

/** The pairing link the app was opened with, newest last; `n` tells the same link opened twice apart. */
function useOpenedLink(): { link: string; n: number } {
  const [opened, setOpened] = useState({ link: '', n: 0 });
  useEffect(() => {
    const take = (url: string | null | undefined) => {
      if (url && isPairingLink(url)) setOpened((was) => ({ link: url, n: was.n + 1 }));
    };
    void Linking.getInitialURL().then(take);
    const sub = Linking.addEventListener('url', (e) => take(e.url));
    return () => sub.remove();
  }, []);
  return opened;
}

export function App() {
  return (
    <SafeAreaProvider>
      <SafeAreaView style={s.root}>
        <Root />
      </SafeAreaView>
    </SafeAreaProvider>
  );
}

function Root() {
  const { list, unreadable, removed } = useSyncExternalStore(clusters.subscribe, clusters.snapshot);
  const opened = useOpenedLink();
  const [joining, setJoining] = useState(false);
  const [seen, setSeen] = useState(0); // the opened link that was joined or cancelled
  useEffect(() => void clusters.read(), []);

  if (!list)
    return (
      <View style={s.middle}>{unreadable ? <TextButton label="Retry" onPress={() => void clusters.read()} /> : <ActivityIndicator />}</View>
    );
  const picked = list.find((c) => c.picked);
  const asked = opened.n > seen;
  const join = !picked || joining || asked;
  const done = () => {
    setSeen(opened.n);
    setJoining(false);
  };
  const gone = removed && (
    <View style={s.strip}>
      <Text style={s.fail}>{removed.name ? `Removed from ${removed.name}` : 'Removed from the cluster'}</Text>
      <TextButton label="Dismiss" onPress={() => clusters.dismissRemoved()} />
    </View>
  );
  return (
    <View style={s.fill}>
      {gone}
      {join && (
        <Join
          key={asked ? opened.n : 0}
          link={asked ? opened.link : ''}
          join={(link) => clusters.join(link).then(done)}
          cancel={picked ? done : undefined}
        />
      )}
      {picked && ( // kept under a join: a message still to be sent goes with its board
        <View style={[s.fill, join && s.hidden]}>
          <Board key={picked.id} cluster={picked} connect={connect} join={() => setJoining(true)} />
        </View>
      )}
    </View>
  );
}
