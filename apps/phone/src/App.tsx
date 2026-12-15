import { useEffect, useMemo, useState } from 'react';
import { AppState, Pressable, SafeAreaView, StyleSheet, Text, TextInput, View } from 'react-native';
import { DaemonClient } from '@handline/client';
import { Store } from '@handline/app-core/shared';
import { DaemonProvider } from '@handline/app-react';
import { DataProvider } from '@handline/app-data';
import { Link } from '../modules/handline-link';
import { connectNative } from './link';
import { Waiting } from './Waiting';
import { Chat } from './Chat';

export function App() {
  const [joined, setJoined] = useState(() => Link.joined());
  return <SafeAreaView style={s.root}>{joined ? <Board /> : <Join done={() => setJoined(true)} />}</SafeAreaView>;
}

function Join({ done }: { done: () => void }) {
  const [link, setLink] = useState('');
  const [err, setErr] = useState('');
  return (
    <View style={s.pad}>
      <TextInput testID="link" style={s.input} value={link} onChangeText={setLink} placeholder="Pairing link" autoCapitalize="none" />
      <Pressable
        testID="join"
        style={s.button}
        onPress={() => Link.join(link.trim(), 'iPhone').then(done, (e: Error) => setErr(e.message))}
      >
        <Text style={s.buttonText}>Join</Text>
      </Pressable>
      {!!err && <Text style={s.err}>{err}</Text>}
    </View>
  );
}

function Board() {
  const store = useMemo(() => new Store(new DaemonClient({ client: 'ios', connect: connectNative })), []);
  const [agent, setAgent] = useState<string | null>(null);
  useEffect(() => {
    const sub = AppState.addEventListener('change', (st) => {
      if (st === 'active') store.client.retryNow();
    });
    return () => sub.remove();
  }, [store]);
  return (
    <DaemonProvider store={store}>
      <DataProvider daemonId="phone">
        {agent ? <Chat agent={agent} back={() => setAgent(null)} /> : <Waiting open={setAgent} />}
      </DataProvider>
    </DaemonProvider>
  );
}

export const s = StyleSheet.create({
  root: { flex: 1, backgroundColor: '#fff' },
  pad: { padding: 16, gap: 12 },
  input: { borderWidth: StyleSheet.hairlineWidth, borderColor: '#999', borderRadius: 8, padding: 10, fontSize: 15 },
  button: { backgroundColor: '#2563eb', borderRadius: 8, padding: 12, alignItems: 'center' },
  buttonText: { color: '#fff', fontWeight: '600' },
  err: { color: '#b91c1c' },
  meta: { fontSize: 11, color: '#666', paddingHorizontal: 16, paddingVertical: 4 },
  row: { paddingHorizontal: 16, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth, borderColor: '#ddd' },
  title: { fontSize: 15, fontWeight: '600' },
  sub: { fontSize: 13, color: '#555', marginTop: 2 },
  head: { fontSize: 13, fontWeight: '700', color: '#666', paddingHorizontal: 16, paddingTop: 16, paddingBottom: 4 },
});
