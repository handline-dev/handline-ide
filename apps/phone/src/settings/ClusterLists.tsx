// Settings > the cluster's People and Devices, to view: acting on another person's accounts or a device is the desktop's.
import { Users } from 'lucide-react-native';
import { ScrollView, StyleSheet, View } from 'react-native';
import { useNameOf, useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Node } from '@handline/client';
import { Group, GroupShape, Line } from '#src/settings/Group.tsx';
import { Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const count = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

export function PeopleScreen() {
  const read = useRead('people.list', {});
  const people = (read.data?.people ?? []).filter((p) => !p.removed && p.invited_until === null);
  const nodes = useRead('node.status', {}).data?.nodes;
  const me = useMe();
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {read.data ? (
        <Group>
          {people.map((p, i) => (
            <Line
              key={p.key}
              label={p.key === me ? `${p.display_name} · You` : p.display_name}
              sub={[p.role === 'owner' ? 'Owner' : 'Member', nodes && count(nodes.filter((n) => n.person === p.key).length, 'device')]
                .filter(Boolean)
                .join(' · ')}
              last={i === people.length - 1}
            />
          ))}
        </Group>
      ) : (
        <Waiting failed={read.isError} retry={() => void read.refetch()}>
          <GroupShape lines={3} two />
        </Waiting>
      )}
    </ScrollView>
  );
}

/** Says that the device takes other people's work. */
function Shared() {
  const theme = useTheme();
  return (
    <View style={s.shared}>
      <Users size={14} color={theme.muted} />
      <Txt kind="meta" tone="muted">
        Shared
      </Txt>
    </View>
  );
}

export function DevicesScreen() {
  const read = useRead('node.status', {});
  const nodes = read.data?.nodes ?? [];
  const nameOf = useNameOf();
  const devices = useRead('devices.list', {}).data?.devices;
  const deviceOf = (n: Node) => devices?.find((d) => (n.self ? d.master : d.id === n.device));
  const subOf = (n: Node) =>
    [
      n.person ? nameOf(n.person) : 'No owner',
      deviceOf(n)?.share_approval?.state === 'waiting' && 'Waiting for approval',
      n.agents && `${n.agents.working} working / ${n.agents.total}`,
    ]
      .filter(Boolean)
      .join(' · ');
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {read.data ? (
        <Group>
          {nodes.map((n, i) => (
            <Line
              key={n.id}
              label={n.name}
              mark={nodes.length > 1 && n.shared && <Shared />}
              sub={subOf(n)}
              last={i === nodes.length - 1}
            />
          ))}
        </Group>
      ) : (
        <Waiting failed={read.isError} retry={() => void read.refetch()}>
          <GroupShape lines={3} two />
        </Waiting>
      )}
    </ScrollView>
  );
}

const s = StyleSheet.create({
  groups: { gap: 28, paddingTop: 12, paddingBottom: 32, paddingHorizontal: SIDE },
  shared: { flexDirection: 'row', alignItems: 'center', gap: 4 },
});
