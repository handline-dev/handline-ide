// A task whole, the same from wherever it is opened: what it asks the person on top, then what was said since, with its answers at the foot.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ClipboardCheck, History } from 'lucide-react-native';
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { FlatList, StyleSheet, View } from 'react-native';
import { agoOrDate, isPerson } from '@handline/app-core/shared';
import { useDirectory, useNameOf, usePendingVerdicts, useTask, useTaskSeen } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { Activity } from '#src/task/Activity.tsx';
import { ChangeRow, changeKey, useChangeItems, type ChangeItem } from '#src/task/ChangesOpen.tsx';
import { Ask, TaskTitle } from '#src/task/Ask.tsx';
import { FoldRow, type Fold } from '#src/task/FoldRow.tsx';
import { State } from '#src/task/State.tsx';
import { TaskBar } from '#src/task/TaskBar.tsx';
import { threadOf, type Asked, type ThreadItem } from '#src/task/thread.ts';
import { HeaderAgent } from '#src/ui/HeaderAgent.tsx';
import { FilesOf, Markdown } from '#src/ui/Markdown.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';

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
  useHeader(t, asked);
  const ended = t.state === 'done' || t.state === 'discarded';
  return (
    <Screen bar={!ended && <TaskBar t={t} />}>
      <FilesOf.Provider value={files}>
        <FlatList
          ref={list}
          onContentSizeChange={grown}
          data={shown}
          keyExtractor={(x) => (x.part === 'thread' ? `${x.item.kind}${x.item.comment ?? ''}${x.item.at}${x.n}` : changeKey(x))}
          keyboardDismissMode="on-drag"
          keyboardShouldPersistTaps="handled"
          ListHeaderComponent={
            asked ? <AskHead t={t} asked={asked} earlier={earlier.length > 0 && { open, toggle: () => setOpen(!open) }} /> : <Head t={t} />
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

/** The agent it is with, or the one who asks, with their team and when. */
function useHeader(t: TaskDetail, asked: Asked | null) {
  const nav = useNavigation();
  const now = useNow();
  const dir = useDirectory();
  const who = asked?.who ?? t.to;
  const team = dir.workspaces.find((w) => w.key === dir.agents.find((a) => a.key === who)?.workspace)?.name;
  const line = [team, agoOrDate(asked?.at ?? t.last_activity ?? t.created, now)].filter(Boolean).join(' · ');
  useLayoutEffect(() => {
    nav.setOptions({
      headerTitle: () => <HeaderAgent who={who} line={line} />,
    }); // the stack's options, not typed by the list of screens
  }, [nav, who, line]);
}

function Head({ t }: { t: TaskDetail }) {
  const theme = useTheme();
  return (
    <View style={[s.head, s.ruled, { borderColor: theme.line }]}>
      <TaskTitle t={t} />
      <State t={t} />
      {!!t.body.trim() && <Markdown text={t.body} />}
    </View>
  );
}

function AskHead({ t, asked, earlier }: { t: TaskDetail; asked: Asked; earlier: Fold | false }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const [open, setOpen] = useState(false);
  const report = asked.review?.summary ? asked.words.trim() : '';
  return (
    <>
      <View style={[s.head, s.ruled, { borderColor: theme.line }]}>
        <Ask t={t} asked={asked} />
        <State t={t} />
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
  fill: { flex: 1 },
  end: { paddingBottom: 24 },
  head: { paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 16, gap: 12 },
  ruled: { borderBottomWidth: StyleSheet.hairlineWidth },
  fold: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 46, paddingHorizontal: SIDE },
});
