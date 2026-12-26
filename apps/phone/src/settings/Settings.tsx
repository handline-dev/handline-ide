import { useNavigation } from '@react-navigation/native';
import { Check } from 'lucide-react-native';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { ActivityIndicator, Alert, AppState, Linking, ScrollView, StyleSheet, Switch, View } from 'react-native';
import { useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ChevronRight } from 'lucide-react-native';
import type { SettingsNav } from '#src/settings/SettingsStack.tsx';
import { Link } from '#link';
import type { NoticeLeave } from '#src/native.ts';
import { clusters } from '#src/shell/session.ts';
import { saidBy, type Cluster } from '#src/clusters.ts';
import { withCamera } from '#src/join/joining.ts';
import { LEAVING } from '#src/join/words.ts';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SkeletonBar } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';

/** The clusters this phone joined: which one it shows, another to join, and the way out. */
export function Settings() {
  const nav = useNavigation<SettingsNav>();
  const me = useMe();
  const people = useRead('people.list', {});
  const mine = people.data?.people.find((p) => p.key === me);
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
  const join = () =>
    void withCamera(
      () => nav.navigate('Scan'),
      () => nav.navigate('Paste'),
    );
  const leave = (c: Cluster) =>
    Alert.alert(`Leave ${nameOf(c)}?`, LEAVING, [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Leave', style: 'destructive', onPress: () => run('leave', () => leaveIt(c)) },
    ]);
  return (
    <View style={[s.sheet, { backgroundColor: theme.dark ? theme.bg : theme.raised }]}>
      <SheetHead title="Settings" close={() => nav.goBack()} ground={theme.dark ? theme.raised : theme.bg} />
      <ScrollView contentContainerStyle={s.groups}>
        <Group>
          <Line
            label={mine?.display_name ?? 'You'}
            sub={mine ? mine.account?.email : people.isPending ? NBSP : undefined}
            end={<ChevronRight size={16} color={theme.hint} />}
            onPress={() => nav.navigate('You')}
            last
          />
        </Group>
        <View>
          <Label text="CLUSTER" />
          <Group>
            {!list && <Hold lines={1} />}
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
            <Line label="Join a cluster" tone="link" onPress={join} last />
          </Group>
        </View>
        {!list && (
          <>
            <Group>
              <Hold lines={2} />
            </Group>
            <View>
              <Label text="NOTIFICATIONS" />
              <Group>
                <Hold lines={2} />
              </Group>
            </View>
            <Group>
              <Hold lines={1} />
            </Group>
          </>
        )}
        {picked && (
          <Group>
            {(['People', 'Devices'] as const).map((to) => (
              <Line
                key={to}
                label={to}
                end={<ChevronRight size={16} color={theme.hint} />}
                onPress={() => nav.navigate(to)}
                last={to === 'Devices'}
              />
            ))}
          </Group>
        )}
        {picked && <Notices />}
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

const NBSP = '\u00a0';

/** Lines' places until the list of clusters is read: bars as tall as the lines that follow, so what is below does not move. */
function Hold({ lines }: { lines: number }) {
  return (
    <>
      {Array.from({ length: lines }, (_, i) => (
        <View key={i} style={s.hold}>
          <SkeletonBar width={i % 2 ? '35%' : '50%'} />
        </View>
      ))}
    </>
  );
}

/** This phone's two notice switches, kept by the daemon; when iOS was told no, the way to its settings in their place. */
function Notices() {
  const theme = useTheme();
  const mine = useRead('devices.list', {}).data?.devices.find((d) => d.current)?.notices;
  const save = useWrite('device.notices');
  const leave = useLeave();
  // Requests is the level: off is nothing, on is needs_me (all but done).
  const on = { requests: mine?.level !== 'nothing', replies: mine?.replies ?? true };
  const flip = (k: 'requests' | 'replies') =>
    mine && save.mutate(k === 'requests' ? { level: on.requests ? 'nothing' : 'needs_me' } : { replies: !on.replies });
  return (
    <View>
      <Label text="NOTIFICATIONS" />
      <Group>
        {leave === undefined ? (
          <Hold lines={2} />
        ) : leave === 'denied' ? (
          <Line label="Off in iOS Settings" tone="link" onPress={() => void Linking.openSettings()} last />
        ) : (
          <>
            {(['requests', 'replies'] as const).map((k) => (
              <Line
                key={k}
                label={k === 'requests' ? 'Requests' : 'Chat replies'}
                end={
                  <Switch value={on[k]} disabled={!mine} onValueChange={() => flip(k)} trackColor={{ true: theme.ok }} style={s.switch} />
                }
                onPress={() => flip(k)}
                last={k === 'replies'}
              />
            ))}
          </>
        )}
      </Group>
    </View>
  );
}

/** What iOS says of notices now, read again when the app comes back from its settings. */
function useLeave(): NoticeLeave | undefined {
  const [leave, setLeave] = useState<NoticeLeave>();
  useEffect(() => {
    // Never asked yet (a phone that joined before the ask moved here): iOS asks now, on this calm screen.
    const read = () =>
      void Link.noticeLeave()
        .then((now) => (now === 'undecided' ? Link.askNotices() : now))
        .then(setLeave);
    read();
    const sub = AppState.addEventListener('change', (a) => a === 'active' && read());
    return () => sub.remove();
  }, []);
  return leave;
}

const nameOf = (c: Cluster) => c.name || 'Cluster';

async function leaveIt(c: Cluster): Promise<void> {
  if (await clusters.leave(c.id)) return;
  Alert.alert(`Left ${nameOf(c)}`, 'Mac not reached · still listed there');
}

const s = StyleSheet.create({
  sheet: { flex: 1, paddingHorizontal: SIDE },
  groups: { gap: 28, paddingTop: 12, paddingBottom: 32 },
  hold: { minHeight: 52, justifyContent: 'center', paddingLeft: 16 },
  switch: { alignSelf: 'center' }, // React Native's Switch sets flex-start on itself, over the row's alignItems
});
