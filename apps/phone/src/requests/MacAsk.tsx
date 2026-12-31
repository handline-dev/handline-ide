// A new Mac of the person's asking to join: its row at the top of Requests, and its screen where they compare the number and
// approve or refuse it; once answered, here or on a Mac, the screen stays and says how it ended.
import { useNavigation } from '@react-navigation/native';
import { Check, Clock, X } from 'lucide-react-native';
import { useEffect, useLayoutEffect, useState, useSyncExternalStore } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';
import { agoOrDate } from '@handline/app-core/shared';
import { settledOf, useRead, useWrite, type Settled } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { DeviceAsk } from '@handline/client';
import { AskBar, DeviceAskRow, MacIcon } from '#src/requests/DeviceAsk.tsx';
import { EndedBar, GoneBar } from '#src/requests/EndedBar.tsx';
import { SettledBar } from '#src/requests/SettledBar.tsx';
import { clusters } from '#src/shell/session.ts';
import { Screen } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export const MAC_ROW = 'device_ask:';
export const macKey = (a: DeviceAsk) => `${MAC_ROW}${a.id}`;

const titleOf = (a: { name: string }) => `Does ${a.name} show this code?`;

/** The ask that waits, and those settled in the last day, newest first. */
export function useMacAsks(): { waiting: DeviceAsk[]; settled: DeviceAsk[] } {
  const asks = useRead('device.asks', {}).data?.asks ?? [];
  return { waiting: asks.filter((a) => a.state === 'waiting'), settled: asks.filter((a) => a.state !== 'waiting') };
}

export function MacRow({ a }: { a: DeviceAsk }) {
  const now = useNow();
  const started = new Date(new Date(a.at).getTime() - 600_000).toISOString();
  const by = `${a.name} · ${agoOrDate(started, now)}`;
  return <DeviceAskRow row={macKey(a)} by={by} title={titleOf(a)} of={{ line: `Signed in as ${a.email}` }} />;
}

type State = DeviceAsk['state'];

/** How a settled ask ended, at the foot of its screen. */
function Ended({ state, at }: { state: State; at?: string }) {
  if (state === 'approved') return <EndedBar icon={Check} ok said="Approved" at={at} />;
  if (state === 'refused') return <EndedBar icon={X} said="Refused" at={at} />;
  return <EndedBar icon={Clock} said="Ended · not answered in 10 minutes" />;
}

export function MacItem({ row }: { row: string }) {
  const nav = useNavigation();
  const read = useRead('device.asks', {});
  const listed = read.data?.asks.find((a) => macKey(a) === row);
  // The number is read only while it waits: the screen keeps the last one it showed.
  const [code, setCode] = useState(listed?.code);
  if (listed?.code && listed.code !== code) setCode(listed.code);
  const [kept, setKept] = useState(listed);
  if (listed && listed !== kept) setKept(listed);
  const [mine, setMine] = useState<{ state: State; at: string } | null>(null);
  // Answered on another device first: its own sentence, where the buttons were.
  const [settled, setSettled] = useState<Settled | null>(null);
  const decide = useWrite('device.ask_decide');
  const { list } = useSyncExternalStore(clusters.subscribe, clusters.snapshot);
  const team = list?.find((c) => c.picked)?.name;
  useEffect(() => void clusters.read(), []); // a name the computer told since
  useLayoutEffect(() => {
    nav.setOptions({ headerTitle: '' });
  }, [nav]);
  if (!kept) return <Screen>{read.data ? <GoneBar /> : null}</Screen>;
  const state = kept.state === 'waiting' && mine ? mine.state : kept.state;
  const answer = (approve: boolean) =>
    decide.mutate(
      { ask: kept.id, approve },
      {
        onSuccess: () => setMine({ state: approve ? 'approved' : 'refused', at: new Date().toISOString() }),
        onError: (e) => setSettled(settledOf(e)),
      },
    );
  let bar = <AskBar no="Not me" busy={decide.isPending ? decide.variables?.approve : undefined} answer={answer} />;
  if (settled) bar = <SettledBar settled={settled} />;
  else if (state !== 'waiting') bar = <Ended state={state} at={mine?.at} />;
  else if (read.data && !listed) bar = <GoneBar />;
  const shown = state === 'ended' ? undefined : code;
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={s.body}>
        <MacIcon size={56} />
        <Txt kind="title" style={s.center}>
          {titleOf(kept)}
        </Txt>
        {shown && <CodeBoxes code={shown} dim={state !== 'waiting'} />}
        <Txt tone="muted" style={s.center}>
          {`${kept.name} asks to join your team`}
          {team ? <Txt bold>{` ${team}`}</Txt> : null}
          {`, signed in as ${kept.email}`}
        </Txt>
      </ScrollView>
    </Screen>
  );
}

/** The six digits in two threes, each in its own box, as the Mac shows them. */
function CodeBoxes({ code, dim }: { code: string; dim: boolean }) {
  const theme = useTheme();
  return (
    <View style={s.boxes} accessible accessibilityLabel={code.split('').join(' ')}>
      {[code.slice(0, 3), code.slice(3)].map((three, i) => (
        <View key={i} style={s.three}>
          {three.split('').map((digit, j) => (
            <View key={j} style={[s.box, { backgroundColor: theme.raised }]}>
              <Txt style={[s.digit, { color: dim ? theme.muted : theme.ink }]}>{digit}</Txt>
            </View>
          ))}
        </View>
      ))}
    </View>
  );
}

/** A settled ask under Decided: the same icon and title, and how it ended. */
export function MacDecidedRow({ a }: { a: DeviceAsk }) {
  const now = useNow();
  const ok = a.state === 'approved';
  const end = ok
    ? { icon: Check, word: 'Approved', ok }
    : a.state === 'refused'
      ? { icon: X, word: 'Refused', ok }
      : { icon: Clock, word: 'Ended', ok };
  return <DeviceAskRow row={macKey(a)} by={`${a.name} · ${agoOrDate(a.at, now)}`} title={titleOf(a)} of={{ end }} />;
}

const s = StyleSheet.create({
  body: { paddingHorizontal: SIDE, paddingTop: 32, paddingBottom: 32, gap: 10, alignItems: 'center' },
  center: { textAlign: 'center' },
  boxes: { flexDirection: 'row', alignItems: 'center', gap: 16, paddingVertical: 12 },
  three: { flexDirection: 'row', gap: 6 },
  box: { width: 40, height: 52, borderRadius: 8, alignItems: 'center', justifyContent: 'center' },
  digit: { fontFamily: 'Menlo', fontSize: 28, lineHeight: 34, fontWeight: '600' },
});
