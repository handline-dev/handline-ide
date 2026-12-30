import { useNavigation } from '@react-navigation/native';
import { useEffect, useMemo, useState } from 'react';
import { Clock, KeyRound, Undo2 } from 'lucide-react-native';
import Animated, { FadeIn, FadeOut, LayoutAnimationConfig } from 'react-native-reanimated';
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
import type { DeviceAsk, EndedRequest, RequestsDecision, RequestsViewRow } from '@handline/client';
import { ActionRow } from '#src/chat/SwipeRow.tsx';
import { laterKeyOf, pressUntil, showLaterMenu, usePutOff } from '#src/requests/later.ts';
import { AllAnswered } from '#src/requests/AllAnswered.tsx';
import { MacDecidedRow, macKey, MacRow, useMacAsks } from '#src/requests/MacAsk.tsx';
import { ShareDecidedRow, ShareRow, useSharesDecided, useSharesWaiting, type ShareAsk } from '#src/requests/ShareAsk.tsx';
import { shareKey, type ShareEnd } from '#src/requests/shareAsks.ts';
import { decidedKey, DecidedRow } from '#src/requests/Decided.tsx';
import { EndedRowView, OpenRowView, useOpenRequests } from '#src/requests/OpenRequests.tsx';
import { Cell, Marked, ScrollingList } from '#src/requests/LineCell.tsx';
import { PinnedHeads } from '#src/requests/PinnedHeads.tsx';
import { setRequestsBar } from '#src/requests/requestsBar.ts';
import { SectionHead, type Section } from '#src/requests/SectionHead.tsx';
import { requestLayout, RequestsShape } from '#src/requests/Shapes.tsx';
import { isMark, MARK, useSectionScroll, type Mark } from '#src/requests/useSectionScroll.ts';
import type { OpenRow as OpenListed } from '#src/requests/openRequestRows.ts';
import { CancelLogin, LoginButton } from '#src/login/LoginCard.tsx';
import { picturesOf } from '#src/task/taskPictures.ts';
import { Button } from '#src/ui/Button.tsx';
import { Face } from '#src/ui/Face.tsx';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Listed =
  | { group: { kind: string; rows: RequestsViewRow[] } }
  | { mac: DeviceAsk }
  | { macDecided: DeviceAsk }
  | { share: ShareAsk }
  | { shareDecided: ShareEnd }
  | { row: RequestsViewRow }
  | { decided: RequestsDecision }
  | { off: RequestsViewRow; at: LaterAt }
  | { open: OpenListed }
  | { ended: EndedRequest }
  | Mark
  | 'later'
  | 'decidedHead'
  | 'allAnswered'
  | 'more';
const keyOf = (x: Listed) => {
  if (typeof x === 'string') return x;
  if ('off' in x) return `later:${turnKey(x.off)}`;
  if ('open' in x) return `open:${x.open.task.id}`;
  if ('ended' in x) return `ended:${x.ended.task}`;
  if ('group' in x) return `group:${x.group.kind}`;
  if ('mac' in x) return macKey(x.mac);
  if ('macDecided' in x) return macKey(x.macDecided);
  if ('share' in x) return shareKey(x.share.device);
  if ('shareDecided' in x) return `decided:${shareKey(x.shareDecided.device)}`;
  return 'row' in x ? turnKey(x.row) : decidedKey(x.decided);
};

/** What the person's own requests are doing, what waits on them, and what ended that they have not opened; then what was put off and decided. */
export function Requests() {
  const r = useRequests();
  const theme = useTheme();
  const dir = useDirectory();
  const macs = useMacAsks();
  const shares = { waiting: useSharesWaiting(), decided: useSharesDecided() };
  const devicesWait = macs.waiting.length + shares.waiting.length;
  const [workspace, setWorkspace] = useState<string | null>(null);
  const inWorkspace = (agent: string | undefined, key?: string) =>
    !workspace || (key ?? dir.agents.find((a) => a.key === agent)?.workspace) === workspace;
  const onTurn = new Set(r.turn.flatMap((p) => (p.task === null ? [] : [p.task])));
  const progress = useOpenRequests(onTurn).filter((o) => inWorkspace(o.task.to));
  const ended = r.ended.filter((e) => inWorkspace(e.by));
  const turn = r.turn.filter((p) => inWorkspace(undefined, p.workspace ?? undefined));
  const allAnswered = !r.turn.length && !devicesWait;
  const body: Listed[] = [
    ...(allAnswered ? (['allAnswered'] as const) : []),
    ...macs.waiting.map((mac) => ({ mac })),
    ...shares.waiting.map((share) => ({ share })),
    ...foldTurn(turn.map((p) => ({ p, cluster: '' }))).map((f) =>
      'one' in f ? { row: f.one.p } : { group: { kind: f.kind, rows: f.rows.map((x) => x.p) } },
    ),
  ];
  const decidedCount = r.decided.length + macs.settled.length + shares.decided.length;
  const listed: Listed[] = [
    ...(progress.length ? [MARK.progress] : []),
    ...progress.map((open) => ({ open })),
    MARK.turn,
    ...body,
    ...(ended.length ? [MARK.done, ...ended.map((e) => ({ ended: e }))] : []),
    MARK.end,
    ...(r.later.length ? (['later'] as const) : []),
    ...r.later.map((l) => ({ off: l.p, at: l.at })),
    ...(decidedCount ? (['decidedHead'] as const) : []),
    ...macs.settled.map((macDecided) => ({ macDecided })),
    ...shares.decided.map((shareDecided) => ({ shareDecided })),
    ...r.decided.map((decided) => ({ decided })),
    ...(r.decidedMore ? (['more'] as const) : []),
  ];
  const { list, places, barProps, onLayout, onScroll, leaveEntry, marked, goTo, near, onContent } = useSectionScroll(
    listed.indexOf(MARK.turn),
    { hasProgress: progress.length > 0, hasDone: ended.length > 0 },
  );
  const workspaces = useMemo(() => dir.workspaces.map((w) => ({ key: w.key, name: w.name })), [dir.workspaces]);
  const counts = { progress: progress.length, turn: turn.length + devicesWait, done: ended.length };
  useEffect(() => {
    setRequestsBar({ workspaces, workspace, pickWorkspace: setWorkspace });
  }, [workspaces, workspace]);
  const head = (section: Section) => <SectionHead section={section} count={counts[section]} onPress={() => goTo(section)} />;
  const renderItem = ({ item }: { item: Listed }) => {
    if (item === MARK.progress) return head('progress');
    if (item === MARK.turn) return head('turn');
    if (item === MARK.done) return head('done');
    if (item === MARK.end) return <View />;
    return (
      <Animated.View entering={FadeIn} exiting={FadeOut}>
        {typeof item === 'object' && 'open' in item ? (
          <OpenRowView r={item.open} />
        ) : typeof item === 'object' && 'ended' in item ? (
          <EndedRowView r={item.ended} />
        ) : (
          rowOf(item)
        )}
      </Animated.View>
    );
  };
  // Until the first read the list is not drawn: its headers would count 0, and it opens on Your turn as it is first laid out.
  if (!r.loaded)
    return (
      <View style={[s.screen, { backgroundColor: theme.bg }]}>
        <Waiting failed={r.failed} retry={() => void r.retry()}>
          <RequestsShape />
        </Waiting>
      </View>
    );
  return (
    <Marked.Provider value={marked}>
      <View style={s.screen}>
        <LayoutAnimationConfig skipEntering>
          <ScrollingList
            contentInsetAdjustmentBehavior="automatic"
            animatedProps={barProps}
            onScroll={onScroll}
            onScrollBeginDrag={leaveEntry}
            ref={list}
            onLayout={(e) => onLayout(e.nativeEvent.layout.height)}
            onContentSizeChange={(_, height) => onContent(height)}
            CellRendererComponent={Cell as never}
            windowSize={100}
            initialNumToRender={60}
            scrollEventThrottle={16}
            style={{ backgroundColor: theme.bg }}
            data={listed}
            keyExtractor={keyOf}
            renderItem={renderItem}
            onScrollToIndexFailed={near}
          />
        </LayoutAnimationConfig>
        <PinnedHeads places={places} counts={counts} goTo={goTo} />
      </View>
    </Marked.Provider>
  );
}

function rowOf(item: Listed) {
  if (isMark(item)) return null;
  if (item === 'more') return <ShowMore />;
  if (item === 'later') return <Heading word="Later" />;
  if (item === 'decidedHead') return <Heading word="Decided" />;
  if (item === 'allAnswered') return <AllAnswered />;
  if ('off' in item) return <Row p={item.off} off={item.at} />;
  if ('group' in item) return <Row p={item.group.rows[0]} group={item.group} />;
  if ('mac' in item) return <MacRow a={item.mac} />;
  if ('macDecided' in item) return <MacDecidedRow a={item.macDecided} />;
  if ('share' in item) return <ShareRow a={item.share} />;
  if ('shareDecided' in item) return <ShareDecidedRow e={item.shareDecided} />;
  if ('open' in item || 'ended' in item) return null;
  if (!('row' in item)) return <DecidedRow d={item.decided} />;
  if (item.row.login_need) return <LoginRow p={item.row} need={item.row.login_need} />;
  return <Row p={item.row} />;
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

/** More of what was decided: ten at a time, under the last one. */
function ShowMore() {
  const r = useRequests();
  return <View style={s.more}>{r.loadingMore ? <ActivityIndicator /> : <Button label="Show more" onPress={showMoreDecided} />}</View>;
}

function Heading({ word }: { word: string }) {
  const theme = useTheme();
  return (
    <View style={[s.heading, { borderColor: theme.line }]} accessibilityRole="header">
      <Txt kind="sub" bold>
        {word}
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
      style={({ pressed }) => [requestLayout.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <Face who={p.proposal?.requested_by ?? p.agent ?? ''} size={40} />
      <View style={requestLayout.words}>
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
      style={({ pressed }) => [requestLayout.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <View style={[s.key, { backgroundColor: theme.raised }]}>
        <KeyRound size={18} color={theme.ink} />
      </View>
      <View style={requestLayout.words}>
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
  screen: { flex: 1 },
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
