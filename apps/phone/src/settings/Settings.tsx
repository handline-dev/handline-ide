import { useNavigation } from '@react-navigation/native';
import { Check } from 'lucide-react-native';
import { useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { clusters } from '#src/shell/session.ts';
import { saidBy, type Cluster } from '#src/clusters.ts';
import { withCamera } from '#src/join/joining.ts';
import { LEAVING } from '#src/join/words.ts';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The clusters this phone joined: which one it shows, another to join, and the way out. */
export function Settings() {
  const nav = useNavigation();
  const theme = useTheme();
  const { list } = useSyncExternalStore(clusters.subscribe, clusters.snapshot);
  const [busy, setBusy] = useState('');
  useEffect(() => void clusters.read(), []); // a name the computer told since
  const picked = list?.find((c) => c.picked);
  const run = (id: string, act: () => Promise<unknown>) => {
    setBusy(id);
    act()
      .catch((e: unknown) => Alert.alert('Not done', saidBy(e)))
      .finally(() => setBusy(''));
  };
  const pick = (c: Cluster) => (c.picked ? nav.goBack() : run(c.id, () => clusters.pick(c.id)));
  const leave = (c: Cluster) =>
    Alert.alert(`Leave ${nameOf(c)}?`, LEAVING, [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Leave', style: 'destructive', onPress: () => run('leave', () => leaveIt(c)) },
    ]);
  return (
    <View style={[s.sheet, { backgroundColor: theme.dark ? theme.bg : theme.raised }]}>
      <SheetHead title="Settings" close={() => nav.goBack()} ground={theme.dark ? theme.raised : theme.bg} />
      <ScrollView contentContainerStyle={s.groups}>
        <View>
          <Txt kind="meta" tone="muted" style={s.label}>
            CLUSTER
          </Txt>
          <Group>
            {list?.map((c) => (
              <Line
                key={c.id}
                label={nameOf(c)}
                checked={c.picked}
                end={busy === c.id ? <ActivityIndicator /> : c.picked && <Check size={20} color={theme.link} />}
                onPress={() => pick(c)}
                last={false}
              />
            ))}
            <Line label="Join a cluster" tone="link" onPress={() => void withCamera(() => nav.navigate('Scan'))} last />
          </Group>
        </View>
        {picked && (
          <Group>
            <Line
              label={`Leave ${nameOf(picked)}`}
              tone="block"
              end={busy === 'leave' && <ActivityIndicator />}
              onPress={() => leave(picked)}
              last
            />
          </Group>
        )}
      </ScrollView>
    </View>
  );
}

const nameOf = (c: Cluster) => c.name || 'Cluster';

async function leaveIt(c: Cluster): Promise<void> {
  if (await clusters.leave(c.id)) return;
  Alert.alert(`Left ${nameOf(c)}`, 'Mac not reached · still listed there');
}

function Group({ children }: { children: ReactNode }) {
  const theme = useTheme();
  return <View style={[s.group, { backgroundColor: theme.dark ? theme.raised : theme.bg }]}>{children}</View>;
}

interface LineProps {
  label: string;
  tone?: 'ink' | 'link' | 'block';
  checked?: boolean;
  end?: ReactNode;
  onPress: () => void;
  last: boolean;
}

function Line({ label, tone = 'ink', checked, end, onPress, last }: LineProps) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={checked === undefined ? {} : { selected: checked }}
      onPress={onPress}
      style={({ pressed }) => [
        s.line,
        !last && { borderColor: theme.line, borderBottomWidth: StyleSheet.hairlineWidth },
        pressed && s.pressed,
      ]}
    >
      <Txt tone={tone} numberOfLines={1} style={s.fill}>
        {label}
      </Txt>
      {end}
    </Pressable>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  sheet: { flex: 1, paddingHorizontal: SIDE },
  groups: { gap: 28, paddingTop: 12, paddingBottom: 32 },
  label: { paddingLeft: 16, paddingBottom: 6 },
  group: { borderRadius: 22, overflow: 'hidden' },
  line: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 52, marginLeft: 16, paddingRight: 16 },
  pressed: { opacity: 0.5 },
});
