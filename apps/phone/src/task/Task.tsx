import { useHeaderHeight } from '@react-navigation/elements';
// A task whole, the same from wherever it is opened: its title and where it stands, what changed, the earlier lines folded, what it asks the
// person, then what was said since, with its answers at the foot.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ChevronDown, ChevronUp, ClipboardCheck } from 'lucide-react-native';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react';
import {
  FlatList,
  Pressable,
  StyleSheet,
  View,
  type LayoutChangeEvent,
  type NativeScrollEvent,
  type NativeSyntheticEvent,
} from 'react-native';
import { isPerson } from '@handline/app-core/shared';
import { useNameOf, usePendingVerdicts, useTagOf, useTask, useTaskSeen } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { Activity } from '#src/task/Activity.tsx';
import { ChangeRow, changeKey, useChangeItems, type ChangeItem } from '#src/task/ChangesOpen.tsx';
import { Ask, TaskTitle } from '#src/task/Ask.tsx';
import { FoldRow } from '#src/task/FoldRow.tsx';
import { taskLayout, TaskShape } from '#src/task/Shape.tsx';
import { State } from '#src/task/State.tsx';
import { hasMenu, TaskMenu } from '#src/task/TaskMenu.tsx';
import { TaskBar, taskBox } from '#src/task/TaskBar.tsx';
import { threadOf, type Asked, type ThreadItem } from '#src/task/thread.ts';
import { AgentLink } from '#src/ui/AgentLink.tsx';
import { Face } from '#src/ui/Face.tsx';
import { SendBox } from '#src/marks/held.ts';
import { FilesOf, Markdown } from '#src/ui/Markdown.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function Task({ route }: StaticScreenProps<{ task: number }>) {
  const { task } = route.params;
  const read = useTask(task);
  useTaskSeen(task);
  if (!read.data)
    return (
      <Screen>
        <Waiting failed={read.isError} retry={() => void read.refetch()}>
          <TaskShape id={task} />
        </Waiting>
      </Screen>
    );
  return <Whole t={read.data} />;
}

function Whole({ t }: { t: TaskDetail }) {
  const me = useMe();
  const nameOf = useNameOf();
  const pending = usePendingVerdicts().get(t.id);
  const files = useMemo(() => ({ task: t.id, agent: t.to }), [t.id, t.to]);
  const { asked, ask, run, earlier, since } = threadOf(t, { me, nameOf, pending });
  const [open, setOpen] = useState(false);
  const changes = useChangeItems(asked ? t.id : null);
  // A result to approve keeps its whole block under the title; any other ask is a line of the thread, under the earlier ones.
  const full = !!asked?.review;
  const shown: Shown[] = [
    ...changes,
    ...(earlier.length ? [{ part: 'earlier' as const, open, count: earlier.length }] : []),
    ...(open ? earlier : []).map((item, at) => ({ part: 'thread' as const, item, n: at - earlier.length })),
    ...(ask && !full ? [{ part: 'thread' as const, item: ask, n: 0, ask: true }] : []),
    ...since.map((item, n) => ({ part: 'thread' as const, item, n: n + 1 })),
  ];
  const { list, grown } = useOwnLineShown(since, me);
  // The list holds the first line in view from the ask on, or from its first row where no line is the ask.
  const askAt = shown.findIndex((x) => x.part === 'thread' && x.ask);
  const toggle = () => setOpen((was) => !was);
  const title = useTitleScrolledOut();
  const { holds, held, scroll } = useHeldPlace(list, title.scrolled);
  useHeader(t, asked, title.past);
  const ended = t.state === 'done' || t.state === 'discarded';
  return (
    <Screen bar={!ended && <TaskBar t={t} />}>
      <SendBox.Provider value={taskBox(t.id)}>
        <FilesOf.Provider value={files}>
          <FlatList
            ref={list}
            onContentSizeChange={grown}
            {...scroll}
            maintainVisibleContentPosition={holds ? { minIndexForVisible: Math.max(0, askAt) } : undefined}
            scrollEventThrottle={32}
            data={shown}
            keyExtractor={(x) =>
              x.part === 'thread'
                ? `${x.item.kind}${x.item.comment ?? ''}${x.item.at}${x.n}`
                : x.part === 'earlier'
                  ? 'earlier'
                  : changeKey()
            }
            keyboardDismissMode="on-drag"
            keyboardShouldPersistTaps="handled"
            ListHeaderComponent={
              asked ? <AskHead t={t} asked={asked} full={full} onTitle={title.laid} /> : <Head t={t} onTitle={title.laid} />
            }
            renderItem={({ item }) =>
              item.part === 'thread' ? (
                <Activity i={item.item} asks={item.ask === true || item.item === run} brief={item.item === earlier[0]} />
              ) : item.part === 'earlier' ? (
                <EarlierLine open={item.open} toggle={askAt < 0 ? toggle : () => held(toggle)} count={item.count} />
              ) : (
                <ChangeRow i={item} />
              )
            }
            contentContainerStyle={s.end}
          />
        </FilesOf.Provider>
      </SendBox.Provider>
    </Screen>
  );
}

type Shown =
  { part: 'thread'; item: ThreadItem; n: number; ask?: boolean } | { part: 'earlier'; open: boolean; count: number } | ChangeItem;

/** What the person writes or decides here comes into view as it joins the thread. */
function useOwnLineShown(since: ThreadItem[], me: string) {
  const list = useRef<FlatList<Shown>>(null);
  const own = since.filter((i) => i.kind === 'comment' && isPerson(i.who, me)).length;
  const was = useRef(own);
  const owed = useRef(false);
  useEffect(() => {
    if (own > was.current) owed.current = true;
    was.current = own;
  }, [own]);
  // The new line is laid out after the count changes, so the end is only the end once the list has grown.
  const grown = () => {
    if (!owed.current) return;
    owed.current = false;
    list.current?.scrollToEnd();
  };
  return { list, grown };
}

type Scrolled = NativeSyntheticEvent<NativeScrollEvent>;

/** The list holds its place as rows come and go above once the person has scrolled, and through a change made with `held`; at its top the
 *  title stays. `scroll`: the list's scroll events, each told to `seen`. */
function useHeldPlace(list: RefObject<FlatList<Shown> | null>, seen: (e: Scrolled) => void) {
  const [holds, setHolds] = useState(false);
  const moving = useRef(false);
  const moves = () => {
    moving.current = true;
  };
  const at = (e: Scrolled) => {
    seen(e);
    setHolds(e.nativeEvent.contentOffset.y > 0);
  };
  const onScroll = (e: Scrolled) => {
    at(e);
    // Rows that go from above the held line can leave the list past its top, the title low on the page: it goes back, unless a finger
    // pulled it there and it springs back by itself.
    if (!moving.current && e.nativeEvent.contentOffset.y < 0) list.current?.scrollToOffset({ offset: 0, animated: false });
  };
  // The throttled scroll events can end short of where the list stopped.
  const onScrollEndDrag = (e: Scrolled) => {
    at(e);
    moving.current = e.nativeEvent.contentOffset.y < 0;
  };
  const onMomentumScrollEnd = (e: Scrolled) => {
    at(e);
    moving.current = false;
  };
  // iOS holds a line only when told before the rows change, so the change waits until that is on the screen: two frames, as two commits in
  // one frame can reach it as one. Holding the line scrolls the list, and that event says whether it still holds.
  const held = (change: () => void) => {
    setHolds(true);
    requestAnimationFrame(() => requestAnimationFrame(change));
  };
  const scroll = { onScroll, onScrollBeginDrag: moves, onScrollEndDrag, onMomentumScrollBegin: moves, onMomentumScrollEnd };
  return { holds, held, scroll };
}

/** Whether the title row has scrolled under the bar, so the bar can carry the title: its bottom edge on the screen against the bar's. */
function useTitleScrolledOut() {
  const [past, setPast] = useState(false);
  const title = useRef<{ measureInWindow: (done: (...frame: number[]) => void) => void } | null>(null);
  const bar = useHeaderHeight();
  const laid = useCallback((e: LayoutChangeEvent) => {
    title.current = e.currentTarget as unknown as typeof title.current;
  }, []);
  // A page that fits the screen cannot scroll away its title: a swipe on it only bounces.
  const scrolled = useCallback(
    (e: NativeSyntheticEvent<NativeScrollEvent>) => {
      const { contentSize, layoutMeasurement } = e.nativeEvent;
      if (contentSize.height <= layoutMeasurement.height) return setPast(false);
      title.current?.measureInWindow((...[, y, , height]) => setPast(y + height < bar));
    },
    [bar],
  );
  return { past, laid, scrolled };
}

/** The bar is the back button alone until the title scrolls away; then the title, and who has the task under it. */
function useHeader(t: TaskDetail, asked: Asked | null, past: boolean) {
  const nav = useNavigation();
  const who = asked?.who ?? t.to;
  const title = t.title;
  useLayoutEffect(() => {
    nav.setOptions({
      headerTitle: () => (past ? <BarTitle title={title} who={who} /> : null),
      // An element that draws nothing still gets iOS's round glass.
      headerRight: hasMenu(t) ? () => <TaskMenu t={t} /> : undefined,
    }); // the stack's options, not typed by the list of screens
  }, [nav, who, title, past, t]);
}

function BarTitle({ title, who }: { title: string; who: string | null }) {
  const tagOf = useTagOf();
  return (
    <View style={s.bar}>
      <Txt kind="head" numberOfLines={1} style={s.barTitle}>
        {title}
      </Txt>
      {who && (
        <AgentLink inBar who={who} style={s.barWho}>
          <Face who={who} size={14} />
          <NameTxt kind="meta" tone="muted" numberOfLines={1} style={s.whoName}>
            {tagOf(who)}
          </NameTxt>
        </AgentLink>
      )}
    </View>
  );
}

function Head({ t, onTitle }: { t: TaskDetail; onTitle: (e: LayoutChangeEvent) => void }) {
  const theme = useTheme();
  return (
    <View style={[taskLayout.head, { borderColor: theme.line }]}>
      <TaskTitle t={t} onLayout={onTitle} />
      <State t={t} who={t.acting ?? t.to} />
      {!!t.body.trim() && <Markdown text={t.body} />}
    </View>
  );
}

/** The earlier lines, folded: a quiet line that opens them upward, above the ask, which stays where it is. */
function EarlierLine({ open, toggle, count }: { open: boolean; toggle: () => void; count: number }) {
  const theme = useTheme();
  const Mark = open ? ChevronDown : ChevronUp;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ expanded: open }}
      onPress={toggle}
      style={({ pressed }) => [s.earlier, pressed && { backgroundColor: theme.press }]}
    >
      <Mark size={16} color={theme.muted} />
      <Txt kind="sub" tone="muted">
        {open ? 'Hide earlier' : `${count} earlier`}
      </Txt>
    </Pressable>
  );
}

function AskHead({ t, asked, full, onTitle }: { t: TaskDetail; asked: Asked; full: boolean; onTitle: (e: LayoutChangeEvent) => void }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const [open, setOpen] = useState(false);
  const report = asked.review?.summary ? asked.words.trim() : '';
  return (
    <>
      <View style={[taskLayout.head, { borderColor: theme.line }]}>
        {full ? <Ask t={t} asked={asked} onTitle={onTitle} /> : <TaskTitle t={t} onLayout={onTitle} />}
        <State t={t} who={asked.who} />
      </View>
      {!!report && (
        <FoldRow icon={ClipboardCheck} label={`Report from ${nameOf(asked.who)}`} open={open} toggle={() => setOpen(!open)}>
          <Markdown text={report} pictures={false} />
        </FoldRow>
      )}
    </>
  );
}

const s = StyleSheet.create({
  bar: { alignItems: 'center', maxWidth: 240 },
  barTitle: { lineHeight: 20 },
  barWho: { flexDirection: 'row', alignItems: 'center', gap: 4, maxWidth: 240 },
  whoName: { flexShrink: 1 },
  fill: { flex: 1 },
  end: { paddingBottom: 24 },
  earlier: { flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 6, minHeight: 44 },
});
