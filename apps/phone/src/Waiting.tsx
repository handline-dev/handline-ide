import { FlatList, Pressable, Text, View } from 'react-native';
import { previewText } from '@handline/app-core/shared';
import { proposalTitle, turnKey } from '@handline/app-core/requests';
import { useAgents, useDirectory, useFeed, useNameOf, useRead } from '@handline/app-data';
import { ICON_SPEC, TURN_ASKS, YOUR_TURN } from '@handline/app-ui';
import type { RequestsViewRow } from '@handline/client';
import { TextButton } from '#src/Button.tsx';
import { s } from '#src/styles.ts';

/** What waits on the person, then the agents; a row opens its agent's chat. `open` takes the agent's key. */
export function Waiting({ name, open, join }: { name: string; open: (agent: string) => void; join: () => void }) {
  useFeed('for_you');
  const view = useRead('requests.view', { decided_limit: 1 }, { keepRows: true });
  const agents = useAgents();
  const rows = view.data?.turn ?? [];
  return (
    <View style={s.fill}>
      <View style={s.bar}>
        <Text style={s.name} numberOfLines={1}>
          {name || 'Handline'}
        </Text>
        <TextButton label="Join" onPress={join} />
      </View>
      {view.isError && (
        <View style={s.strip}>
          <Text style={s.fail}>Did not load</Text>
          <TextButton label={ICON_SPEC.retry[1]} onPress={() => void view.refetch()} />
        </View>
      )}
      <FlatList
        data={rows}
        keyExtractor={turnKey}
        ListHeaderComponent={<Text style={s.head}>{view.data ? `${YOUR_TURN} · ${rows.length}` : YOUR_TURN}</Text>}
        renderItem={({ item }) => <Row row={item} open={open} />}
        ListFooterComponent={
          <View>
            <Text style={s.head}>Agents</Text>
            {(agents.data?.agents ?? []).map((a) => (
              <Pressable key={a.key} accessibilityRole="button" accessibilityLabel={a.name} style={s.row} onPress={() => open(a.key)}>
                <Text style={s.title}>{a.name}</Text>
              </Pressable>
            ))}
          </View>
        }
      />
    </View>
  );
}

function Row({ row, open }: { row: RequestsViewRow; open: (agent: string) => void }) {
  const directory = useDirectory();
  const nameOf = useNameOf();
  const { agent } = row;
  const line = [TURN_ASKS[row.kind], agent && nameOf(agent), row.task !== null && `T${row.task}`, previewText(directory, row.ask)];
  return (
    <Pressable accessibilityRole="button" style={s.row} disabled={!agent} onPress={() => agent && open(agent)}>
      <Text style={s.title} numberOfLines={2}>
        {row.proposal ? proposalTitle(row.proposal, nameOf) : previewText(directory, row.title)}
      </Text>
      <Text style={s.sub} numberOfLines={2}>
        {line.filter(Boolean).join(' · ')}
      </Text>
    </Pressable>
  );
}
