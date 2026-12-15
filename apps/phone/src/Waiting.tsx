import { useState } from 'react';
import { FlatList, Pressable, Text, View } from 'react-native';
import { Link } from '../modules/handline-link';
import { useAgents, useRead } from '@handline/app-data';
import { s } from './App';
import { useTimings } from './timing';

export function Waiting({ open }: { open: (agent: string) => void }) {
  const pending = useRead('requests.pending', {});
  const agents = useAgents();
  const rows = pending.data?.answer ?? [];
  const meta = useTimings(pending.isSuccess, pending.refetch);
  const [down, setDownState] = useState(false);
  const setDown = (d: boolean) => {
    Link.setDirectDown(d);
    setDownState(d);
  };
  return (
    <View style={{ flex: 1 }}>
      <Pressable testID="wifi" onPress={() => setDown(!down)}>
        <Text testID="meta" style={s.meta}>
          {meta} · {down ? 'Wi-Fi off' : 'Wi-Fi on'}
        </Text>
      </Pressable>
      <FlatList
        data={rows}
        keyExtractor={(r, i) => `${r.task ?? r.id ?? i}`}
        ListHeaderComponent={<Text style={s.head}>Waiting · {rows.length}</Text>}
        renderItem={({ item }) => (
          <Pressable style={s.row} onPress={() => item.agent && open(item.agent)}>
            <Text style={s.title}>{item.task ? `T${item.task} ${item.title}` : item.title}</Text>
            {!!item.ask && <Text style={s.sub}>{item.ask}</Text>}
          </Pressable>
        )}
        ListFooterComponent={
          <View>
            <Text style={s.head}>Agents</Text>
            {(agents.data?.agents ?? []).map((a) => (
              <Pressable key={a.key} testID={`agent-${a.name}`} style={s.row} onPress={() => open(a.name)}>
                <Text style={s.title}>{a.name}</Text>
              </Pressable>
            ))}
          </View>
        }
      />
    </View>
  );
}
