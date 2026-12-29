// Settings > the cluster's People and Devices, to view: acting on another person's accounts or a device is the desktop's.
import { Users } from 'lucide-react-native';
import { ScrollView, StyleSheet, View } from 'react-native';
import { useNameOf, useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Group, Line } from '#src/settings/Group.tsx';
import { SkeletonRows } from '#src/ui/Skeleton.tsx';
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
      {read.isPending && <SkeletonRows count={3} />}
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
    </ScrollView>
  );
}

/** Says that the device takes other people's work; nothing on one that does not. */
function Shared({ node }: { node: string }) {
  const theme = useTheme();
  const share = useRead('settings.list', { device: node }).data?.settings.find((x) => x.key === 'share');
  if ((share?.value ?? share?.default ?? 'off') === 'off') return null;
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
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {read.isPending && <SkeletonRows count={3} />}
      <Group>
        {nodes.map((n, i) => (
          <Line
            key={n.id}
            label={n.name}
            mark={nodes.length > 1 && <Shared node={n.id} />}
            sub={`${n.person ? nameOf(n.person) : 'No owner'}${n.agents ? ` · ${n.agents.working} working / ${n.agents.total}` : ''}`}
            last={i === nodes.length - 1}
          />
        ))}
      </Group>
    </ScrollView>
  );
}

const s = StyleSheet.create({
  groups: { gap: 28, paddingTop: 12, paddingBottom: 32, paddingHorizontal: SIDE },
  shared: { flexDirection: 'row', alignItems: 'center', gap: 4 },
});
