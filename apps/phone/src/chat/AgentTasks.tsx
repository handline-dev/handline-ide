// An agent's tasks by where they stand: the person's turn first, then doing, waiting, up next, and what was done lately.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { useLayoutEffect } from 'react';
import { ListChecks } from 'lucide-react-native';
import { SectionList, StyleSheet, View } from 'react-native';
import { Pressable } from 'react-native';
import { shortLength } from '@handline/app-core/shared';
import { STATE_WORD, stateKey, timeLeft, turnChain, usdText } from '@handline/app-core/tasks';
import { useAgents, useLeaseWaits, useNameOf, useTagOf, useTasks } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import type { Task } from '@handline/client';
import { StateMark } from '#src/task/State.tsx';
import { BarButton } from '#src/ui/BarButton.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SkeletonLine, SkeletonMark } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const ORDER = ['waiting', 'doing', 'blocked', 'queued', 'done'] as const;
/** Where a state key sits in the list; drafts, pending and later wait behind the queue, failed and discarded end it. */
const GROUP: Record<string, (typeof ORDER)[number]> = {
  waiting: 'waiting',
  doing: 'doing',
  blocked: 'blocked',
  later: 'blocked',
  queued: 'queued',
  pending: 'queued',
  draft: 'queued',
  done: 'done',
  failed: 'done',
  discarded: 'done',
};

/** The tasks that stand on the person's turn in an agent's list. */
export function useYourTurn(agent: string): number {
  const me = useMe();
  const open = useTasks({ owner: agent }).data?.items ?? [];
  return open.filter((t) => stateKey(t, me) === 'waiting').length;
}

/** The nav bar's button to an agent's tasks, with how many stand on the person's turn. */
export function TasksButton({ agent }: { agent: string }) {
  const nav = useNavigation();
  const theme = useTheme();
  const turn = useYourTurn(agent);
  return (
    <BarButton label="Tasks" onPress={() => nav.navigate('AgentTasks', { agent })} style={s.button}>
      <ListChecks size={24} color={theme.ink} />
      {turn > 0 && (
        <View style={[s.badge, { backgroundColor: theme.block }]}>
          <Txt kind="meta" bold allowFontScaling={false} style={[s.count, { color: theme.onFill }]}>
            {turn > 99 ? '99+' : turn}
          </Txt>
        </View>
      )}
    </BarButton>
  );
}

export function AgentTasks({ route }: StaticScreenProps<{ agent: string }>) {
  const { agent } = route.params;
  const me = useMe();
  const tag = useTagOf()(agent);
  const nav = useNavigation();
  useLayoutEffect(() => nav.setOptions({ title: `${tag} · Tasks` }), [nav, tag]);
  const open = useTasks({ owner: agent });
  const closed = useTasks({ owner: agent, state: 'closed', limit: 10 });
  if (!open.data)
    return (
      <Screen>
        <Waiting failed={open.isError} retry={() => void open.refetch()}>
          <TasksShape />
        </Waiting>
      </Screen>
    );
  const by = new Map<string, Task[]>();
  for (const t of [...open.data.items, ...(closed.data?.items ?? [])]) {
    const g = GROUP[stateKey(t, me)] ?? 'queued';
    by.set(g, [...(by.get(g) ?? []), t]);
  }
  const sections = ORDER.filter((g) => by.get(g)?.length).map((g) => ({
    title: g === 'doing' ? STATE_WORD.doing : g === 'done' ? STATE_WORD.done : STATE_WORD[g === 'waiting' ? 'waiting' : g],
    data: g === 'done' ? [...new Map((by.get(g) ?? []).map((t) => [t.id, t])).values()] : (by.get(g) ?? []),
  }));
  return (
    <Screen>
      <SectionList
        sections={sections}
        keyExtractor={(t) => String(t.id)}
        stickySectionHeadersEnabled={false}
        renderSectionHeader={({ section }) => (
          <Txt kind="sub" tone="muted" bold style={s.head}>
            {section.title}
          </Txt>
        )}
        renderItem={({ item }) => <TaskRow t={item} />}
        ListEmptyComponent={<Txt tone="muted">No tasks</Txt>}
        contentContainerStyle={s.list}
      />
    </Screen>
  );
}

/** A task's row while it loads, its two lines as wide as their percentages. */
export const TaskRowShape = ({ title = 66, line = 34 }: { title?: number; line?: number }) => (
  <View style={s.row}>
    <SkeletonMark size={18} />
    <View style={s.fill}>
      <SkeletonLine width={`${title}%`} kind="sub" />
      <SkeletonLine width={`${line}%`} kind="meta" />
    </View>
  </View>
);

/** Two groups of tasks while they load. */
const TasksShape = () => (
  <View accessibilityLabel="Loading" style={s.list}>
    {[
      { head: 88, rows: [84, 66] },
      { head: 64, rows: [66, 92, 74, 58, 84] },
    ].map(({ head, rows }) => (
      <View key={head}>
        <View style={s.head}>
          <SkeletonLine width={head} kind="sub" />
        </View>
        {rows.map((title, i) => (
          <TaskRowShape key={title} title={title} line={[40, 28, 34][i % 3]} />
        ))}
      </View>
    ))}
  </View>
);

/** `open`: in place of opening the task's page over this one. */
export function TaskRow({ t, open }: { t: Task; open?: () => void }) {
  const nav = useNavigation();
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="link"
      onPress={open ?? (() => nav.navigate('Task', { task: t.id }))}
      style={({ pressed }) => [s.row, pressed && { backgroundColor: theme.press }]}
    >
      <StateMark t={t} />
      <View style={s.fill}>
        <Txt kind="sub" bold numberOfLines={1}>
          <Txt kind="sub" tone="muted">{`T${t.id}  `}</Txt>
          {t.title}
        </Txt>
        <Line t={t} />
      </View>
      {!!t.priority && <Txt kind="meta" tone="muted">{`P${t.priority}`}</Txt>}
    </Pressable>
  );
}

/** One muted line: time left and cost while doing; the turn chain or the run it waits for; that no helper has room; else who it is from. */
function Line({ t }: { t: Task }) {
  const me = useMe();
  const nameOf = useNameOf();
  const now = useNow(60_000);
  const lease = useLeaseWaits().get(t.id);
  const works = useAgents().data?.agents.find((a) => a.key === (t.acting ?? t.to))?.task?.id;
  // Its agent is on another task, so only a helper could start it.
  const noRoom = t.waiting?.on === 'full' && works !== undefined && works !== t.id;
  const key = stateKey(t, me);
  const left = t.time ? timeLeft(t.time, now).left : null;
  let text = '';
  if (key === 'doing') {
    const time = left === null ? '' : left < 0 ? 'Over time' : `${shortLength(left)} left`;
    text = [time, (t.spent_usd ?? 0) > 0 ? usdText(t.spent_usd ?? 0) : ''].filter(Boolean).join(' · ');
  } else if (key === 'blocked') {
    text = lease?.kind === 'run' ? lease.run : turnChain(t, me, nameOf) || nameOf(t.from);
  } else if (noRoom) text = 'No room for a helper';
  else if (key !== 'done' && key !== 'failed' && key !== 'discarded') text = `From ${nameOf(t.from)}`;
  if (!text) return null;
  return (
    <Txt kind="meta" tone="muted" numberOfLines={1}>
      {text}
    </Txt>
  );
}

const s = StyleSheet.create({
  list: { paddingHorizontal: SIDE, paddingBottom: 32 },
  head: { paddingTop: 16, paddingBottom: 4 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 8,
    minHeight: 44,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: 'rgba(128,128,128,0.35)',
  },
  fill: { flex: 1 },
  // The bar cuts off what is drawn outside the button, so the count's corner is inside it.
  button: { width: 36, height: 36, alignItems: 'center', justifyContent: 'center' },
  badge: {
    position: 'absolute',
    top: 0,
    right: 0,
    minWidth: 16,
    height: 16,
    borderRadius: 8,
    paddingHorizontal: 4,
    alignItems: 'center',
  },
  count: { fontSize: 11, lineHeight: 16 },
});
