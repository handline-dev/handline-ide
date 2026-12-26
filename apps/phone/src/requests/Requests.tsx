import { useNavigation } from '@react-navigation/native';
import { Clock, KeyRound, Undo2 } from 'lucide-react-native';
import Animated, { FadeIn, FadeOut, LayoutAnimationConfig, LinearTransition } from 'react-native-reanimated';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { askerName, foldTurn, GROUP_LABEL, turnKey, waitingMark } from '@handline/app-core/requests';
import { agoOrDate, count, findImageRefs, laterWhen, promptHead, previewText, YOUR_TURN, type LaterAt } from '@handline/app-core/shared';
import {
  agentsWait,
  showMoreDecided,
  useDirectory,
  useLoginNeed,
  useNameOf,
  useProposalWords,
  useRequests,
  useTask,
  type LoginNeed,
} from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { DeviceAsk, RequestsDecision, RequestsViewRow } from '@handline/client';
import { ActionRow } from '#src/chat/SwipeRow.tsx';
import { laterKeyOf, pressUntil, showLaterMenu, usePutOff } from '#src/requests/later.ts';
import { AllAnswered } from '#src/requests/AllAnswered.tsx';
import { MacDecidedRow, macKey, MacRow, useMacAsks } from '#src/requests/MacAsk.tsx';
import { DecidedHeading, decidedKey, DecidedRow } from '#src/requests/Decided.tsx';
import { CancelLogin, LoginButton } from '#src/login/LoginCard.tsx';
import { picturesOf } from '#src/task/taskPictures.ts';
import { Face } from '#src/ui/Face.tsx';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Listed =
  | { group: { kind: string; rows: RequestsViewRow[] } }
  | { mac: DeviceAsk }
  | { macDecided: DeviceAsk }
  | { row: RequestsViewRow }
  | { decided: RequestsDecision }
  | { off: RequestsViewRow; at: LaterAt }
  | 'later'
  | 'heading';
const keyOf = (x: Listed) => {
  if (x === 'heading' || x === 'later') return x;
  if ('off' in x) return `later:${turnKey(x.off)}`;
  if ('group' in x) return `group:${x.group.kind}`;
  if ('mac' in x) return macKey(x.mac);
  if ('macDecided' in x) return macKey(x.macDecided);
  return 'row' in x ? turnKey(x.row) : decidedKey(x.decided);
};

/** What waits on the person, then what they decided, both newest first. */
export function Requests() {
  const r = useRequests();
  const theme = useTheme();
  const macs = useMacAsks();
  const listed: Listed[] = [
    ...macs.waiting.map((mac) => ({ mac })),
    ...foldTurn(r.turn.map((p) => ({ p, cluster: '' }))).map((f) =>
      'one' in f ? { row: f.one.p } : { group: { kind: f.kind, rows: f.rows.map((x) => x.p) } },
    ),
    ...(r.decided.length || macs.settled.length ? (['heading'] as const) : []),
    ...macs.settled.map((macDecided) => ({ macDecided })),
    ...r.decided.map((decided) => ({ decided })),
  ];
  // Rows put off sit after the turn, before what was decided.
  const first = listed.indexOf('heading');
  listed.splice(
    first < 0 ? listed.length : first,
    0,
    ...(r.later.length ? (['later'] as const) : []),
    ...r.later.map((l) => ({ off: l.p, at: l.at })),
  );
  return (
    <LayoutAnimationConfig skipEntering>
      <Animated.FlatList
        itemLayoutAnimation={LinearTransition}
        contentInsetAdjustmentBehavior="automatic"
        style={{ backgroundColor: theme.bg }}
        data={listed}
        keyExtractor={keyOf}
        renderItem={({ item }) => (
          <Animated.View entering={FadeIn} exiting={FadeOut}>
            {rowOf(item)}
          </Animated.View>
        )}
        ListHeaderComponent={r.loaded && !r.turn.length && !macs.waiting.length ? <AllAnswered /> : undefined}
        ListEmptyComponent={r.loaded ? undefined : <Waiting failed={r.failed} retry={() => void r.retry()} />}
        onEndReached={r.decidedMore && !r.loadingMore ? showMoreDecided : undefined}
        ListFooterComponent={r.loadingMore ? <ActivityIndicator style={s.more} /> : undefined}
      />
    </LayoutAnimationConfig>
  );
}

function rowOf(item: Listed) {
  if (item === 'heading') return <DecidedHeading />;
  if (item === 'later') return <LaterHeading />;
  if ('off' in item) return <Row p={item.off} off={item.at} />;
  if ('group' in item) return <Row p={item.group.rows[0]} group={item.group} />;
  if ('mac' in item) return <MacRow a={item.mac} />;
  if ('macDecided' in item) return <MacDecidedRow a={item.macDecided} />;
  if (!('row' in item)) return <DecidedRow d={item.decided} />;
  return item.row.login_need ? <LoginRow p={item.row} need={item.row.login_need} /> : <Row p={item.row} />;
}

/** A row's title and the line under it: a command by why it is asked, over the command. */
export function useRowWords(): (p: RequestsViewRow) => { title: string; line: string } {
  const dir = useDirectory();
  const words = useProposalWords();
  return (p) => {
    const x = p.proposal;
    if (x?.run) return { title: words.decided(x), line: x.run.command };
    if (x) return { title: words.title(x), line: previewText(dir, x.reason) };
    if (p.prompt) {
      const head = promptHead(p.prompt);
      return { title: previewText(dir, head.title), line: head.line };
    }
    return { title: previewText(dir, p.title), line: previewText(dir, p.ask) };
  };
}

function LaterHeading() {
  const theme = useTheme();
  return (
    <View style={[s.heading, { borderColor: theme.line }]} accessibilityRole="header">
      <Txt kind="sub" bold>
        Later
      </Txt>
    </View>
  );
}

function Row({ p, group, off }: { p: RequestsViewRow; group?: { kind: string; rows: RequestsViewRow[] }; off?: LaterAt }) {
  const nav = useNavigation();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow();
  const words = useRowWords()(p);
  const title = group ? (GROUP_LABEL[group.kind] ?? group.kind) : words.title;
  const line = group ? count(group.rows.length, 'change') : words.line;
  const mark = waitingMark(p);
  const asker = askerName(p, { proposal: p.proposal, nameOf });
  const who = p.proposal?.requested_by ?? p.agent;
  const put = usePutOff();
  const key = group ? null : laterKeyOf(p);
  const open = () => {
    if (group) nav.navigate('Group', { kind: group.kind });
    else if (p.source === 'proposal' || p.source === 'prompt' || p.task === null) nav.navigate('Item', { row: turnKey(p) });
    else nav.navigate('Task', { task: p.task });
  };
  const body = (
    <Pressable
      accessibilityRole="button"
      onLongPress={key ? () => showLaterMenu({ off: !!off, put: (until) => put([key], until) }) : undefined}
      delayLongPress={400}
      accessibilityLabel={`${mark === YOUR_TURN ? '' : `${mark}, `}${title}, ${asker}`}
      onPress={open}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <Face who={p.proposal?.requested_by ?? p.agent ?? ''} size={40} />
      <View style={s.words}>
        <View style={s.meta}>
          <View style={s.byline}>
            <Txt
              kind="meta"
              tone="muted"
              numberOfLines={1}
              style={s.shrink}
              onPress={who ? () => nav.navigate('Chat', { agent: who }) : undefined}
              accessibilityRole={who ? 'link' : undefined}
              accessibilityLabel={who ? `Chat with ${asker}` : undefined}
            >
              {asker}
            </Txt>
            <Txt kind="meta" tone="muted" numberOfLines={1}>
              {off ? ` · until ${laterWhen(off, now.valueOf())}` : ` · ${agoOrDate(p.last_at, now)}`}
            </Txt>
          </View>
        </View>
        <Txt kind="head" numberOfLines={p.prompt ? 2 : 1}>
          {title}
        </Txt>
        {!!line && (
          <Txt kind="sub" tone="muted" numberOfLines={1}>
            {line}
          </Txt>
        )}
        <RowPictures p={p} />
      </View>
    </Pressable>
  );
  if (!key) return body;
  return off ? (
    <ActionRow word="Now" icon={Undo2} ground={theme.muted} onAct={() => put([key], new Date(0).toISOString())}>
      {body}
    </ActionRow>
  ) : (
    <ActionRow word="Later" icon={Clock} ground={theme.muted} onAct={() => put([key], pressUntil())}>
      {body}
    </ActionRow>
  );
}

/** A login agents wait for on a device. Its sheet opens from the row or its button: there is no page in between. */
function LoginRow({ p, need }: { p: RequestsViewRow; need: LoginNeed }) {
  const nav = useNavigation();
  const theme = useTheme();
  const { missing, accounts, running, failed, offline } = useLoginNeed(need);
  const only = need.accounts.length === 1 ? accounts.at(0)?.label : undefined;
  return (
    <Pressable
      accessible={false}
      disabled={!!running || !!offline}
      onPress={() => nav.navigate('Login', { need })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <View style={[s.key, { backgroundColor: theme.raised }]}>
        <KeyRound size={18} color={theme.ink} />
      </View>
      <View style={s.words}>
        <Txt kind="head">{missing}</Txt>
        <Txt kind="sub" tone="muted">
          {[only, agentsWait(p.agents?.length ?? 0)].filter(Boolean).join(' · ')}
        </Txt>
        {failed && (
          <Txt kind="sub" tone="block">
            {failed}
          </Txt>
        )}
        <View style={s.act}>
          {running ? (
            <View style={s.running}>
              <ActivityIndicator size="small" />
              <Txt tone="muted" style={s.fill}>
                Logging in
              </Txt>
              <CancelLogin account={running} />
            </View>
          ) : (
            <LoginButton need={need} />
          )}
        </View>
      </View>
    </Pressable>
  );
}

/** Up to three of the pictures it is asked with. A finished task's are its comment's, which only the task itself lists. */
function RowPictures({ p }: { p: RequestsViewRow }) {
  if (p.need === 'approval' && p.task !== null) return <ReadyPictures task={p.task} />;
  return <Pictures ids={findImageRefs(p.ask ?? '').map((x) => x.id)} />;
}
function ReadyPictures({ task }: { task: number }) {
  const t = useTask(task).data;
  return <Pictures ids={picturesOf(t?.comments.find((c) => c.id === t.review?.comment))} />;
}
const Pictures = ({ ids }: { ids: string[] }) =>
  ids.length > 0 && (
    <View style={s.pictures}>
      <Thumbs ids={ids} show={3} width={64} />
    </View>
  );

const s = StyleSheet.create({
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  words: { flex: 1, gap: 2 },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  byline: { flexShrink: 1, flexDirection: 'row' },
  shrink: { flexShrink: 1 },
  more: { paddingVertical: 16 },
  heading: { paddingHorizontal: SIDE, paddingTop: 20, paddingBottom: 8, borderBottomWidth: StyleSheet.hairlineWidth },
  pictures: { paddingTop: 6 },
  key: { width: 40, height: 40, borderRadius: 20, alignItems: 'center', justifyContent: 'center' },
  act: { paddingTop: 8, gap: 6 },
  running: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 50 },
  fill: { flex: 1 },
});
