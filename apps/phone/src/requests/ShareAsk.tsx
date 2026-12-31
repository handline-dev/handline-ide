// A team member's Mac asking to be shared: its row in Requests, and its screen where an owner reads what that copies and approves or
// denies it; once answered, by them or another owner, the screen stays and says how it ended.
import { useNavigation } from '@react-navigation/native';
import { Check, X } from 'lucide-react-native';
import { useLayoutEffect, useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';
import { agoOrDate } from '@handline/app-core/shared';
import { settledOf, useNameOf, useRead, useWrite, type Settled } from '@handline/app-data';
import { useHello, useMe, useNow } from '@handline/app-react';
import type { Methods } from '@handline/client';
import { AskBar, DeviceAskRow, MacIcon } from '#src/requests/DeviceAsk.tsx';
import { EndedBar, GoneBar } from '#src/requests/EndedBar.tsx';
import { SettledBar } from '#src/requests/SettledBar.tsx';
import { shareEnd, shareKey, sharesDecided, type ShareEnd } from '#src/requests/shareAsks.ts';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SkeletonLine, SkeletonMark } from '#src/ui/Skeleton.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { Txt } from '#src/ui/Txt.tsx';

export type ShareAsk = Methods['device.share_asks']['result']['asks'][number];

/** The Mac's icon over the ask. */
const ICON = 56;

const titleOf = (a: { name: string }) => `Share ${a.name}?`;

const useOwner = () => useHello()?.role === 'owner';

/** The asks that wait; none for a member, who may not read them. */
export function useSharesWaiting(): ShareAsk[] {
  const owner = useOwner();
  const asks = useRead('device.share_asks', {}, { enabled: owner }).data?.asks ?? [];
  return owner ? asks : [];
}

/** The asks answered in the last day; none for a member. */
export function useSharesDecided(): ShareEnd[] {
  const owner = useOwner();
  const now = useNow();
  const devices = useRead('devices.list', {}, { enabled: owner }).data?.devices ?? [];
  return owner ? sharesDecided(devices, now.valueOf()) : [];
}

export function ShareRow({ a }: { a: ShareAsk }) {
  const now = useNow();
  const by = `${useNameOf()(a.person)} · ${agoOrDate(a.at, now)}`;
  const devices = useRead('devices.list', {}).data?.devices;
  const keeps = devices?.find((d) => d.id === a.device)?.master;
  // eslint-disable-next-line handline/copy -- the agreed words, as the ask's own screen says it
  const line = keeps ? 'Teammates’ agents can run on it too' : 'Copies everyone’s chats and team data';
  return <DeviceAskRow row={shareKey(a.device)} by={by} byPerson title={titleOf(a)} of={{ line: devices && line }} />;
}

/** An answered ask under Decided. */
export function ShareDecidedRow({ e }: { e: ShareEnd }) {
  const now = useNow();
  const nameOf = useNameOf();
  const by = [e.person && nameOf(e.person), agoOrDate(e.at, now)].filter(Boolean).join(' · ');
  const end = { icon: e.approved ? Check : X, word: e.approved ? 'Approved' : 'Denied', ok: e.approved };
  return <DeviceAskRow row={shareKey(e.device)} by={by} byPerson={!!e.person} title={titleOf(e)} of={{ end }} />;
}

function Ended({ approved, by, at }: { approved: boolean; by: string; at: string }) {
  const nameOf = useNameOf();
  const who = by === useMe() ? 'you' : nameOf(by);
  return <EndedBar icon={approved ? Check : X} ok={approved} said={`${approved ? 'Approved' : 'Denied'} by ${who}`} at={at} />;
}

/** This phone's answer to the ask made at `asked`: a later ask about the same Mac waits again. */
type Answered = { asked: string; end: Settled | { approved: boolean; at: string } };

export function ShareItem({ device }: { device: string }) {
  const nav = useNavigation();
  const me = useMe() ?? '';
  const asks = useRead('device.share_asks', {});
  const devices = useRead('devices.list', {});
  const row = devices.data?.devices.find((d) => d.id === device);
  const listed = asks.data?.asks.find((a) => a.device === device);
  const [kept, setKept] = useState(listed);
  if (listed && listed !== kept) setKept(listed);
  const [answered, setAnswered] = useState<Answered | null>(null);
  const decide = useWrite('device.share_decide');
  useLayoutEffect(() => {
    nav.setOptions({ headerTitle: '' });
  }, [nav]);
  const end = row && shareEnd(row);
  const ask = kept ?? end;
  // The devices say which one keeps the team's data, which the text needs, so nothing is asked before both are read.
  const loaded = asks.data && devices.data;
  if (!ask || !loaded) {
    const retry = () => void Promise.all([asks.refetch(), devices.refetch()]);
    return (
      <Screen>
        {loaded ? (
          <GoneBar />
        ) : (
          <Waiting failed={asks.isError || devices.isError} retry={retry}>
            <ShareShape />
          </Waiting>
        )}
      </Screen>
    );
  }
  const answer = (approve: boolean) => {
    if (!listed) return;
    const ended = (to: Answered['end']) => setAnswered({ asked: listed.at, end: to });
    decide.mutate(
      { device, approve },
      {
        onSuccess: () => ended({ approved: approve, at: new Date().toISOString() }),
        onError: (e) => {
          const settled = settledOf(e);
          if (settled) ended(settled);
        },
      },
    );
  };
  const mine = answered && answered.asked === kept?.at ? answered.end : null;
  let bar = <GoneBar />;
  if (mine) bar = 'reason' in mine ? <SettledBar settled={mine} /> : <Ended approved={mine.approved} by={me} at={mine.at} />;
  else if (listed) bar = <AskBar no="Deny" busy={decide.isPending ? decide.variables?.approve : undefined} answer={answer} />;
  else if (end) bar = <Ended approved={end.approved} by={end.by} at={end.at} />;
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={s.body}>
        <MacIcon size={ICON} />
        <Txt kind="title" style={s.center}>
          {titleOf(ask)}
        </Txt>
        <Asker person={ask.person} at={kept?.at} />
        <Meaning ask={ask} keeps={devices.data?.devices.find((d) => d.id === device)?.master} />
      </ScrollView>
    </Screen>
  );
}

/** The ask while it loads: its icon, title, asker and text, centred as they are. */
const ShareShape = () => (
  <View accessibilityLabel="Loading" style={s.body}>
    <SkeletonMark size={ICON} />
    <SkeletonLine width={220} kind="title" />
    <View style={s.asker}>
      <SkeletonLine width={140} kind="sub" />
    </View>
    <View style={s.points}>
      {[340, 210, 180].map((width) => (
        <SkeletonLine key={width} width={width} />
      ))}
    </View>
  </View>
);

/** Who asks, and when while that is known: an answered ask keeps only the time of its answer. */
function Asker({ person, at }: { person: string | null; at?: string }) {
  const now = useNow();
  const nameOf = useNameOf();
  if (!person) return null;
  return (
    <NameTxt width={128} kind="sub" tone="muted" style={[s.center, s.asker]}>
      {at ? `${nameOf(person)} asks · ${agoOrDate(at, now)}` : `${nameOf(person)} asked`}
    </NameTxt>
  );
}

/* eslint-disable handline/copy -- the owner-approved words */
/** What approving means, point by point; the device that keeps the team's data already gets no copy. */
function Meaning({ ask, keeps }: { ask: { name: string; person: string | null }; keeps?: boolean }) {
  const nameOf = useNameOf();
  const reader = ask.person && nameOf(ask.person).split(' ')[0];
  const points = keeps
    ? [`Teammates’ agents can run on ${ask.name} too`, 'It already keeps the team’s tasks and chats']
    : ['It keeps a copy of everyone’s chats and the team’s data', reader && `${reader} can read that copy`, 'It runs the team’s work'];
  return (
    <View style={s.points}>
      {points.filter(Boolean).map((point) => (
        <View key={point} style={s.point}>
          <Txt>•</Txt>
          <Txt style={s.text}>{point}</Txt>
        </View>
      ))}
    </View>
  );
}
/* eslint-enable handline/copy */

const s = StyleSheet.create({
  body: { paddingHorizontal: SIDE, paddingTop: 32, paddingBottom: 32, gap: 10, alignItems: 'center' },
  center: { textAlign: 'center' },
  asker: { paddingBottom: 12 },
  points: { alignSelf: 'stretch', gap: 6 },
  point: { flexDirection: 'row', gap: 8 },
  text: { flex: 1 },
});
