import { useEffect, useState } from 'react';
import { ActivityIndicator, Text, View } from 'react-native';
import { Store } from '@handline/app-core/shared';
import { DataProvider } from '@handline/app-data';
import { DaemonProvider, useHello, useSelected, useStore } from '@handline/app-react';
import { ICON_SPEC } from '@handline/app-ui';
import { DaemonClient, type Transport } from '@handline/client';
import { Link } from '#link';
import { TextButton } from '#src/Button.tsx';
import { Chat } from '#src/Chat.tsx';
import type { Cluster } from '#src/clusters.ts';
import { s } from '#src/styles.ts';
import { Waiting } from '#src/Waiting.tsx';

type Props = { cluster: Cluster; connect: (cluster: string) => Promise<Transport>; join: () => void };

/** One cluster: its own store and connection, for as long as it is the one shown. */
export function Board({ cluster, connect, join }: Props) {
  const [store] = useState(() => new Store(new DaemonClient({ client: 'ios', connect: () => connect(cluster.id) })));
  useEffect(() => {
    const sub = Link.addListener('path', () => store.client.retryNow());
    return () => sub.remove();
  }, [store]);
  return (
    <DaemonProvider store={store} notify={false}>
      <DataProvider daemonId={cluster.id}>
        <Failed />
        <Shown name={cluster.name} join={join} />
      </DataProvider>
    </DaemonProvider>
  );
}

/** Why the last call failed, or why the computer takes this app no more. */
function Failed() {
  const store = useStore();
  const refusal = useSelected((x) => x.client.refusal?.reason ?? x.client.refusal?.message);
  const error = useSelected((x) => x.error);
  const text = refusal ?? error;
  return (
    text && (
      <View style={s.strip}>
        <Text style={[s.fail, { flexShrink: 1 }]}>{text}</Text>
        {!refusal && <TextButton label="Dismiss" onPress={() => store.dismissError()} />}
      </View>
    )
  );
}

/** `on` once it held for `ms`: a connection made again at once is not said. */
function useHeld(on: boolean, ms: number): boolean {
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

function Shown({ name: kept, join }: { name: string; join: () => void }) {
  const name = useHello()?.capabilities.cluster?.name || kept;
  const greeted = useSelected((x) => x.greeted);
  const unreachable = useSelected((x) => x.unreachable);
  const refused = useSelected((x) => !!x.client.refusal);
  const lost = useHeld(useSelected((x) => x.conn !== 'open') && greeted, 1500);
  const [agent, setAgent] = useState<string | null>(null);
  if (!greeted)
    return (
      <View style={s.fill}>
        <View style={s.bar}>
          <Text style={s.name}>{name || 'Handline'}</Text>
          <TextButton label="Join" onPress={join} />
        </View>
        <View style={s.middle}>
          {!refused && <ActivityIndicator />}
          {unreachable && <Text style={s.title}>{ICON_SPEC.offline[1]}</Text>}
        </View>
      </View>
    );
  return (
    <View style={s.fill}>
      {lost && (
        <View style={s.strip}>
          <Text style={s.sub}>{ICON_SPEC.offline[1]}</Text>
          {!refused && <ActivityIndicator size="small" />}
        </View>
      )}
      {agent ? <Chat agent={agent} back={() => setAgent(null)} /> : <Waiting name={name} open={setAgent} join={join} />}
    </View>
  );
}
