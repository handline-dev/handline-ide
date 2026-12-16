// A task whole: who gave it to whom, its brief, and what was said and done on it, with its answers at the foot.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { CircleHelp } from 'lucide-react-native';
import { useLayoutEffect, useMemo } from 'react';
import { FlatList, StyleSheet, View } from 'react-native';
import { activityOf, askRowOf, withOpenTurn, type ActivityItem } from '@handline/app-core/tasks';
import { agoOrDate, runCommand, runOutcome } from '@handline/app-core/shared';
import { useDirectory, useNameOf, useTask, useTaskSeen } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { Command, ProposalBar } from '#src/requests/ProposalAsk.tsx';
import { TaskBar } from '#src/task/TaskBar.tsx';
import { Face } from '#src/ui/Face.tsx';
import { FileLinks } from '#src/ui/FileLinks.tsx';
import { FilesOf, Markdown } from '#src/ui/Markdown.tsx';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { useLost } from '#src/ui/Toast.tsx';
import { Txt } from '#src/ui/Txt.tsx';

export function Task({ route }: StaticScreenProps<{ task: number }>) {
  const { task } = route.params;
  const nav = useNavigation();
  const read = useTask(task);
  useTaskSeen(task);
  useLayoutEffect(() => nav.setOptions({ title: `T${task}` }), [nav, task]); // the stack's options, not typed by the list of screens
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
  const lost = useLost();
  const files = useMemo(() => ({ task: t.id, agent: t.to }), [t.id, t.to]);
  const { items, open } = withOpenTurn(activityOf({ comments: t.comments, timeline: t.timeline, me, nameOf }), t, { me, nameOf });
  const asks = open ?? (t.turns?.length ? askRowOf(items, t.turns.at(-1)?.comment) : null);
  const ended = t.state === 'done' || t.state === 'discarded';
  return (
    <Screen bar={!ended && <TaskBar t={t} />}>
      <FilesOf.Provider value={files}>
        <FlatList
          style={lost && s.dim}
          data={items}
          keyExtractor={(i, at) => `${i.kind}${i.comment ?? ''}${i.at}${at}`}
          keyboardDismissMode="on-drag"
          keyboardShouldPersistTaps="handled"
          ListHeaderComponent={<Head t={t} />}
          renderItem={({ item }) => <Activity i={item} asks={item === asks && !t.review?.ready} />}
          contentContainerStyle={s.end}
        />
      </FilesOf.Provider>
    </Screen>
  );
}

function Head({ t }: { t: TaskDetail }) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  const team = dir.workspaces.find((w) => w.key === dir.agents.find((a) => a.key === t.to)?.workspace)?.name;
  return (
    <View style={s.head}>
      <Txt kind="title">{t.title}</Txt>
      <Txt kind="sub" tone="muted">
        {[`${nameOf(t.from)} → ${nameOf(t.to)}`, team].filter(Boolean).join(' · ')}
      </Txt>
      {!!t.body.trim() && (
        <View style={s.brief}>
          <Markdown text={t.body} />
        </View>
      )}
    </View>
  );
}

function Activity({ i, asks }: { i: ActivityItem; asks: boolean }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow();
  const at = agoOrDate(i.at, now);
  const ask = asks && (
    <View style={s.asks}>
      <CircleHelp size={16} color={theme.wait} />
      <Txt kind="meta" tone="wait" bold>
        Asks you
      </Txt>
    </View>
  );
  if (i.kind === 'event')
    return (
      <View style={[s.item, { borderColor: theme.line }]}>
        <Txt kind="meta" tone="muted">{`${i.line} · ${at}`}</Txt>
        {asks && ask}
        {asks && !!i.note && <Markdown text={i.note} />}
      </View>
    );
  return (
    <View style={[s.item, s.comment, { borderColor: theme.line }]}>
      <Face who={i.who} size={28} />
      <View style={s.said}>
        <View style={s.by}>
          <Txt kind="head" numberOfLines={1} style={s.shrink}>
            {nameOf(i.who)}
          </Txt>
          <Txt kind="meta" tone="muted">
            {at}
          </Txt>
          {ask}
        </View>
        {i.proposal ? <Run p={i.proposal} /> : <Markdown text={i.note} />}
        <Thumbs ids={(i.images ?? []).filter((x) => x.mime.startsWith('image/')).map((x) => x.id)} width={84} />
        <FileLinks files={(i.images ?? []).map((x) => (x.video ? { ...x.video, mime: 'video/mp4' } : x))} />
      </View>
    </View>
  );
}

function Run({ p }: { p: NonNullable<ActivityItem['proposal']> }) {
  const end = runOutcome(p);
  return (
    <View style={s.run}>
      <Command text={runCommand(p)} />
      {end ? (
        <Txt kind="sub" tone="muted">
          {end.word}
        </Txt>
      ) : (
        <ProposalBar id={p.id} worktrees={{}} flush />
      )}
    </View>
  );
}

const s = StyleSheet.create({
  dim: { opacity: 0.45 },
  end: { paddingBottom: 24 },
  shrink: { flexShrink: 1 },
  head: { paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 16, gap: 4 },
  brief: { paddingTop: 12 },
  item: { paddingHorizontal: SIDE, paddingVertical: 12, gap: 8, borderTopWidth: StyleSheet.hairlineWidth },
  comment: { flexDirection: 'row' },
  said: { flex: 1, gap: 6 },
  by: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  asks: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  run: { gap: 8 },
});
