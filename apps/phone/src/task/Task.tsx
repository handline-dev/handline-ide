import { useHeaderHeight } from '@react-navigation/elements';
// A task whole, the same from wherever it is opened: what it asks the person on top, then what was said since, with its answers at the foot.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ClipboardCheck, History } from 'lucide-react-native';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { FlatList, StyleSheet, View, type LayoutChangeEvent, type NativeScrollEvent, type NativeSyntheticEvent } from 'react-native';
import { isPerson } from '@handline/app-core/shared';
import { useNameOf, usePendingVerdicts, useTagOf, useTask, useTaskSeen } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { Activity } from '#src/task/Activity.tsx';
import { ChangeRow, changeKey, useChangeItems, type ChangeItem } from '#src/task/ChangesOpen.tsx';
import { Ask, TaskTitle } from '#src/task/Ask.tsx';
import { FoldRow, type Fold } from '#src/task/FoldRow.tsx';
import { State } from '#src/task/State.tsx';
import { TaskBar } from '#src/task/TaskBar.tsx';
import { threadOf, type Asked, type ThreadItem } from '#src/task/thread.ts';
import { Face } from '#src/ui/Face.tsx';
import { SendBox } from '#src/marks/held.ts';
import { FilesOf, Markdown } from '#src/ui/Markdown.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function Task({ route }: StaticScreenProps<{ task: number }>) {
  const { task } = route.params;
  const read = useTask(task);
  useTaskSeen(task);
  if (!read.data)
    return (
      <Screen>
        <Waiting failed={read.isError} retry={() => void read.refetch()} />
      </Screen>
    );
  return <Whole t={read.data} />;
}

function Whole({ t }: { t: TaskDetail }) {
  const me = useMe();
  const nameOf = useNameOf();
  const pending = usePendingVerdicts().get(t.id);
  const files = useMemo(() => ({ task: t.id, agent: t.to }), [t.id, t.to]);
  const { asked, run, earlier, since } = threadOf(t, { me, nameOf, pending });
  const [open, setOpen] = useState(false);
  const changes = useChangeItems(asked ? t.id : null);
  const shown: Shown[] = [
    ...(open ? earlier : []).map((item, at) => ({ part: 'thread' as const, item, n: at - earlier.length })),
    ...changes,
    ...since.map((item, n) => ({ part: 'thread' as const, item, n })),
  ];
  const { list, grown } = useOwnLineShown(since, me);
  const title = useTitleScrolledOut();
  useHeader(t, asked, title.past);
  const ended = t.state === 'done' || t.state === 'discarded';
  return (
    <Screen bar={!ended && <TaskBar t={t} />}>
      <SendBox.Provider value={`task:${t.id}`}>
        <FilesOf.Provider value={files}>
          <FlatList
            ref={list}
            onContentSizeChange={grown}
            onScroll={title.scrolled}
            scrollEventThrottle={32}
            data={shown}
            keyExtractor={(x) => (x.part === 'thread' ? `${x.item.kind}${x.item.comment ?? ''}${x.item.at}${x.n}` : changeKey())}
            keyboardDismissMode="on-drag"
            keyboardShouldPersistTaps="handled"
            ListHeaderComponent={
              asked ? (
                <AskHead t={t} asked={asked} onTitle={title.laid} earlier={earlier.length > 0 && { open, toggle: () => setOpen(!open) }} />
              ) : (
                <Head t={t} onTitle={title.laid} />
              )
            }
            renderItem={({ item }) =>
              item.part === 'thread' ? (
                <Activity i={item.item} asks={item.item === run} brief={item.item === earlier[0]} />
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

type Shown = { part: 'thread'; item: ThreadItem; n: number } | ChangeItem;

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

/** Whether the title row has scrolled under the bar, so the bar can carry the title. */
function useTitleScrolledOut() {
  const [past, setPast] = useState(false);
  const end = useRef(Infinity);
  const bar = useHeaderHeight();
  const laid = useCallback(
    (e: LayoutChangeEvent) => {
      end.current = e.nativeEvent.layout.y + e.nativeEvent.layout.height - bar;
    },
    [bar],
  );
  // A page that fits the screen cannot scroll away its title: a swipe on it only bounces.
  const scrolled = useCallback((e: NativeSyntheticEvent<NativeScrollEvent>) => {
    const { contentOffset, contentSize, layoutMeasurement } = e.nativeEvent;
    setPast(contentSize.height > layoutMeasurement.height && contentOffset.y > end.current);
  }, []);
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
    }); // the stack's options, not typed by the list of screens
  }, [nav, who, title, past]);
}

function BarTitle({ title, who }: { title: string; who: string | null }) {
  const tagOf = useTagOf();
  return (
    <View style={s.bar}>
      <Txt kind="head" numberOfLines={1} style={s.barTitle}>
        {title}
      </Txt>
      {who && (
        <View style={s.barWho}>
          <Face who={who} size={14} />
          <Txt kind="meta" tone="muted" numberOfLines={1}>
            {tagOf(who)}
          </Txt>
        </View>
      )}
    </View>
  );
}

function Head({ t, onTitle }: { t: TaskDetail; onTitle: (e: LayoutChangeEvent) => void }) {
  const theme = useTheme();
  return (
    <View style={[s.head, s.ruled, { borderColor: theme.line }]}>
      <TaskTitle t={t} onLayout={onTitle} />
      <State t={t} who={t.acting ?? t.to} />
      {!!t.body.trim() && <Markdown text={t.body} />}
    </View>
  );
}

function AskHead({
  t,
  asked,
  earlier,
  onTitle,
}: {
  t: TaskDetail;
  asked: Asked;
  earlier: Fold | false;
  onTitle: (e: LayoutChangeEvent) => void;
}) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const [open, setOpen] = useState(false);
  const report = asked.review?.summary ? asked.words.trim() : '';
  return (
    <>
      <View style={[s.head, s.ruled, { borderColor: theme.line }]}>
        <Ask t={t} asked={asked} onTitle={onTitle} />
        <State t={t} who={asked.who} />
      </View>
      {!!report && (
        <FoldRow icon={ClipboardCheck} label={`Report from ${nameOf(asked.who)}`} open={open} toggle={() => setOpen(!open)}>
          <Markdown text={report} pictures={false} />
        </FoldRow>
      )}
      {earlier && <FoldRow icon={History} label="Earlier" {...earlier} />}
    </>
  );
}

const s = StyleSheet.create({
  bar: { alignItems: 'center', maxWidth: 240 },
  barTitle: { lineHeight: 20 },
  barWho: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  fill: { flex: 1 },
  end: { paddingBottom: 24 },
  head: { paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 16, gap: 12 },
  ruled: { borderBottomWidth: StyleSheet.hairlineWidth },
  fold: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 46, paddingHorizontal: SIDE },
});
