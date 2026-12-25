// A new Mac of the person's asking to join: its row at the top of Requests, and its screen where they compare the number and
// approve or refuse it; once answered, here or on a Mac, the screen stays and says how it ended.
import { useNavigation } from '@react-navigation/native';
import { Check, Clock, Laptop, X } from 'lucide-react-native';
import { useLayoutEffect, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { agoOrDate } from '@handline/app-core/shared';
import { settledOf, useRead, useWrite, type Settled } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { DeviceAsk } from '@handline/client';
import { EndedBar, GoneBar } from '#src/requests/EndedBar.tsx';
import { SettledBar } from '#src/requests/SettledBar.tsx';
import { Button, TextButton } from '#src/ui/Button.tsx';
import { Screen } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export const MAC_ROW = 'device_ask:';
export const macKey = (a: DeviceAsk) => `${MAC_ROW}${a.id}`;

const TITLE = 'Is this your new Mac?';
const SAME = 'The same number shows on the Mac'; // copy-ok: the agreed words, as the Mac window says them
/** The six digits in two threes, as the Mac shows them. */
const spaced = (code: string) => `${code.slice(0, 3)} ${code.slice(3)}`;

/** The ask that waits, and those settled in the last day, newest first. */
export function useMacAsks(): { waiting: DeviceAsk[]; settled: DeviceAsk[] } {
  const asks = useRead('device.asks', {}).data?.asks ?? [];
  return { waiting: asks.filter((a) => a.state === 'waiting'), settled: asks.filter((a) => a.state !== 'waiting') };
}

/** The laptop where an agent's face goes, in a light accent circle. */
function MacIcon({ size = 40 }: { size?: number }) {
  const theme = useTheme();
  return (
    <View style={[s.icon, { width: size, height: size, borderRadius: size / 2, backgroundColor: theme.accentWash }]}>
      <Laptop size={size / 2} color={theme.link} />
    </View>
  );
}

export function MacRow({ a }: { a: DeviceAsk }) {
  const nav = useNavigation();
  const theme = useTheme();
  const now = useNow();
  const started = new Date(new Date(a.at).getTime() - 600_000).toISOString();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Approve, ${TITLE}, ${a.name}`}
      onPress={() => nav.navigate('Item', { row: macKey(a) })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <MacIcon />
      <View style={s.words}>
        <View style={s.meta}>
          <Txt kind="meta" tone="muted" numberOfLines={1} style={s.shrink}>
            {`${a.name} · ${agoOrDate(started, now)}`}
          </Txt>
          <View style={[s.mark, { backgroundColor: theme.accentWash }]}>
            <Txt kind="meta" bold style={{ color: theme.link }}>
              Approve
            </Txt>
          </View>
        </View>
        <Txt kind="head" numberOfLines={1}>
          {TITLE}
        </Txt>
        <Txt kind="sub" tone="muted" numberOfLines={1}>
          {`Signed in as ${a.email}`}
        </Txt>
      </View>
    </Pressable>
  );
}

type State = DeviceAsk['state'];

/** How a settled ask ended, at the foot of its screen. */
function Ended({ state, name }: { state: State; name: string }) {
  if (state === 'approved') return <EndedBar icon={Check} ok said={`Approved · ${name} joined`} />;
  if (state === 'refused') return <EndedBar icon={X} said="Refused" />;
  return <EndedBar icon={Clock} said="Ended · not answered in 10 minutes" />;
}

export function MacItem({ row }: { row: string }) {
  const nav = useNavigation();
  const theme = useTheme();
  const read = useRead('device.asks', {});
  const listed = read.data?.asks.find((a) => macKey(a) === row);
  // The number is read only while it waits: the screen keeps the last one it showed.
  const [code, setCode] = useState(listed?.code);
  if (listed?.code && listed.code !== code) setCode(listed.code);
  const [kept, setKept] = useState(listed);
  if (listed && listed !== kept) setKept(listed);
  const [mine, setMine] = useState<State | null>(null);
  // Answered on another device first: its own sentence, where the buttons were.
  const [settled, setSettled] = useState<Settled | null>(null);
  const decide = useWrite('device.ask_decide');
  useLayoutEffect(() => {
    nav.setOptions({ headerTitle: '' });
  }, [nav]);
  if (!kept) return <Screen>{read.data ? <GoneBar /> : null}</Screen>;
  const state = kept.state === 'waiting' && mine ? mine : kept.state;
  const answer = (approve: boolean) =>
    decide.mutate(
      { ask: kept.id, approve },
      { onSuccess: () => setMine(approve ? 'approved' : 'refused'), onError: (e) => setSettled(settledOf(e)) },
    );
  let bar = <AskBar busy={decide.isPending ? decide.variables?.approve : undefined} answer={answer} />;
  if (settled) bar = <SettledBar settled={settled} />;
  else if (state !== 'waiting') bar = <Ended state={state} name={kept.name} />;
  else if (read.data && !listed) bar = <GoneBar />;
  const shown = state === 'ended' ? undefined : code;
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={s.body}>
        <MacIcon size={56} />
        <Txt kind="title" style={s.center}>
          {TITLE}
        </Txt>
        <Txt tone="muted" style={s.center}>
          {`${kept.name}, signed in as ${kept.email}`}
        </Txt>
        {shown && (
          <View style={s.number}>
            <Txt style={[s.code, { color: state === 'waiting' ? theme.ink : theme.muted }]} accessibilityLabel={shown.split('').join(' ')}>
              {spaced(shown)}
            </Txt>
            <Txt kind="sub" tone="muted">
              {SAME}
            </Txt>
          </View>
        )}
      </ScrollView>
    </Screen>
  );
}

/** A settled ask under Decided: the same icon and title, and how it ended. */
export function MacDecidedRow({ a }: { a: DeviceAsk }) {
  const nav = useNavigation();
  const theme = useTheme();
  const now = useNow();
  const word = a.state === 'approved' ? 'Approved' : a.state === 'refused' ? 'Refused' : 'Ended';
  const Icon = a.state === 'approved' ? Check : a.state === 'refused' ? X : Clock;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${TITLE}, ${word}`}
      onPress={() => nav.navigate('Item', { row: macKey(a) })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <MacIcon />
      <View style={s.words}>
        <Txt kind="meta" tone="muted" numberOfLines={1}>
          {`${a.name} · ${agoOrDate(a.at, now)}`}
        </Txt>
        <Txt kind="head" numberOfLines={1}>
          {TITLE}
        </Txt>
        <View style={s.meta}>
          <Icon size={16} color={a.state === 'approved' ? theme.ok : theme.muted} />
          <Txt kind="sub" tone="muted" numberOfLines={1}>
            {word}
          </Txt>
        </View>
      </View>
    </Pressable>
  );
}

/** Approve, wide and blue, loading until the daemon answers; Not me under it refuses. `busy`: the answer being sent. */
function AskBar({ busy, answer }: { busy: boolean | undefined; answer: (approve: boolean) => void }) {
  const sending = busy !== undefined;
  return (
    <View style={s.bar}>
      <Button label="Approve" icon={Check} tone="primary" busy={busy === true} disabled={sending} onPress={() => answer(true)} />
      <View style={s.notMe}>
        <TextButton label="Not me" disabled={sending} onPress={() => answer(false)} />
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  icon: { alignItems: 'center', justifyContent: 'center' },
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  words: { flex: 1, gap: 2 },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  shrink: { flexShrink: 1 },
  mark: { borderRadius: 6, paddingHorizontal: 7, paddingVertical: 1 },
  body: { paddingHorizontal: SIDE, paddingTop: 32, paddingBottom: 32, gap: 10, alignItems: 'center' },
  center: { textAlign: 'center' },
  number: { alignItems: 'center', gap: 6, paddingTop: 20 },
  code: { fontFamily: 'Menlo', fontSize: 40, lineHeight: 48, letterSpacing: 2 },
  bar: { paddingHorizontal: 16, paddingTop: 10, paddingBottom: 6, gap: 4 },
  notMe: { alignItems: 'center', paddingVertical: 10 },
});
