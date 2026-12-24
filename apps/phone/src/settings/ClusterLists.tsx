// Settings > the cluster's People and Devices, to view: acting on another person's accounts or a device is the desktop's.
import { ScrollView, StyleSheet } from 'react-native';
import { useNameOf, useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Group, Line } from '#src/settings/Group.tsx';
import { SkeletonRows } from '#src/ui/Skeleton.tsx';
import { SIDE } from '#src/ui/theme.ts';

const count = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

export function PeopleScreen() {
  const read = useRead('people.list', {});
  const people = (read.data?.people ?? []).filter((p) => !p.removed && p.invited_until === null);
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const me = useMe();
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {read.isPending && <SkeletonRows count={3} />}
      <Group>
        {people.map((p, i) => (
          <Line
            key={p.key}
            label={p.key === me ? `${p.display_name} · You` : p.display_name}
            sub={`${p.role === 'owner' ? 'Owner' : 'Member'} · ${count(nodes.filter((n) => n.person === p.key).length, 'device')}`}
            last={i === people.length - 1}
          />
        ))}
      </Group>
    </ScrollView>
  );
}

export function DevicesScreen() {
  const read = useRead('node.status', {});
  const nodes = read.data?.nodes ?? [];
  const nameOf = useNameOf();
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {read.isPending && <SkeletonRows count={3} />}
      <Group>
        {nodes.map((n, i) => (
          <Line
            key={n.id}
            label={n.name}
            sub={`${n.person ? nameOf(n.person) : 'No owner'}${n.agents ? ` · ${n.agents.working} working / ${n.agents.total}` : ''}`}
            last={i === nodes.length - 1}
          />
        ))}
      </Group>
    </ScrollView>
  );
}

const s = StyleSheet.create({ groups: { gap: 28, paddingTop: 12, paddingBottom: 32, paddingHorizontal: SIDE } });
