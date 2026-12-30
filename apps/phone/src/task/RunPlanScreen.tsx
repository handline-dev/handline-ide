// The Run window of a story's drafts: each draft's turn to start, what waits, and a swipe to skip a draft or ask its opener to change it.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Play, Send } from 'lucide-react-native';
import { useState } from 'react';
import { KeyboardAvoidingView, ScrollView, StyleSheet, View } from 'react-native';
import { groupsOf, isChanging, runPlanOf, startsAfter } from '@handline/app-core/tasks';
import { useAskChange, useNameOf, useTask, useTasks, useWrite, why } from '@handline/app-data';
import type { Task, TaskDetail } from '@handline/client';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Face } from '#src/ui/Face.tsx';
import { Button } from '#src/ui/Button.tsx';
import { NoteBox } from '#src/ui/NoteBox.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SwipeRow } from '#src/ui/SwipeRow.tsx';
import { SkeletonLine, SkeletonMark } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';
import { Waiting } from '#src/ui/Screen.tsx';

/** The most drafts a story's window lists. */
const MOST_DRAFTS = 200;

/** A story's drafts and the tasks that hold them: `open` is every sub-task not done. */
export function useStoryDrafts(t: TaskDetail) {
  const kids = useTasks({ parent: t.id, all: true, limit: MOST_DRAFTS }).data?.items;
  const live = (kids ?? []).filter((x) => x.state !== 'discarded');
  return {
    ready: !!kids,
    drafts: live.filter((x) => x.state === 'draft'),
    open: new Set(live.filter((x) => x.state !== 'done').map((x) => x.id)),
  };
}

export function RunPlanScreen({ route }: StaticScreenProps<{ task: number }>) {
  const read = useTask(route.params.task);
  const nav = useNavigation();
  const theme = useTheme();
  if (!read.data)
    return (
      <View style={[s.sheet, { backgroundColor: theme.bg }]}>
        <SheetHead title="Run this plan" close={() => nav.goBack()} />
        <Waiting failed={read.isError} retry={() => void read.refetch()}>
          <PlanShape />
        </Waiting>
      </View>
    );
  return <Window story={read.data} />;
}

/** The plan's name and four drafts while they load. */
function PlanShape() {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading">
      <View style={s.goal}>
        <SkeletonLine width="70%" kind="sub" />
      </View>
      {[82, 64, 90, 56].map((title) => (
        <View key={title} style={[s.row, { borderBottomColor: theme.line }]}>
          <SkeletonLine width={`${title}%`} />
          <View style={s.meta}>
            <SkeletonMark size={18} />
            <View style={s.fill}>
              <SkeletonLine width="34%" kind="meta" />
            </View>
          </View>
        </View>
      ))}
    </View>
  );
}

function Window({ story }: { story: TaskDetail }) {
  const nav = useNavigation();
  const theme = useTheme();
  // The sheet starts below the screen's top edge; the keyboard lifts it by what is left.
  const top = useSafeAreaInsets().top;
  const nameOf = useNameOf();
  const queue = useWrite('task.queue');
  const ask = useAskChange();
  const { drafts, open } = useStoryDrafts(story);
  const [skipped, setSkipped] = useState<Set<number>>(new Set());
  const [changing, setChanging] = useState<Task>();
  const [refusal, setRefusal] = useState('');
  const plan = runPlanOf({ drafts, open, skipped });
  const toggle = (id: number) =>
    setSkipped((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const go = () => {
    setRefusal('');
    // A plan's own task, when it is a draft too, goes with its drafts as its one OK.
    const tasks = [...(story.state === 'draft' ? [story.id] : []), ...plan.runs.map((d) => d.id)];
    queue.mutate({ tasks }, { onSuccess: () => nav.goBack(), onError: (e) => setRefusal(why(e)) });
  };
  const waits = (d: Task) => Number(startsAfter(d, open).length > 0);
  return (
    <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={top} style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead title="Run this plan" close={() => nav.goBack()} />
      <Txt kind="sub" tone="muted" style={s.goal} numberOfLines={2}>
        {story.title}
      </Txt>
      <ScrollView contentContainerStyle={s.list}>
        {groupsOf(drafts, story).map((g) => (
          <View key={g.key}>
            {g.head && (
              <Txt kind="sub" tone={g.warn ? 'wait' : 'muted'} bold style={s.head}>
                {g.head} · {g.drafts.length}
              </Txt>
            )}
            {[...g.drafts]
              .sort((a, b) => waits(a) - waits(b))
              .map((d) => (
                <Row
                  key={d.id}
                  d={d}
                  open={open}
                  skipped={skipped.has(d.id)}
                  leftBehind={plan.leftBehind(d)}
                  toggle={() => toggle(d.id)}
                  change={() => setChanging(d)}
                />
              ))}
          </View>
        ))}
      </ScrollView>
      {changing ? (
        <NoteBox
          box={`change:${changing.id}`}
          head={`Change T${changing.id} · to ${nameOf(changing.from)}`}
          hint="What to change"
          label="Send"
          icon={Send}
          kept={undefined}
          send={(note) =>
            void ask.ask(changing, note).then(
              () => setChanging(undefined),
              (e: unknown) => setRefusal(why(e)),
            )
          }
          close={() => setChanging(undefined)}
        />
      ) : (
        <View style={[s.foot, { borderTopColor: theme.line }]}>
          <Txt kind="sub" tone={refusal ? 'block' : 'muted'} style={s.count}>
            {refusal || `${plan.now} start now · ${plan.wait} wait${plan.left ? ` · ${plan.left} left out` : ''}`}
          </Txt>
          <Button
            label={`Run ${plan.runs.length} ${plan.runs.length === 1 ? 'task' : 'tasks'}`}
            icon={Play}
            tone="primary"
            busy={queue.isPending}
            disabled={!plan.runs.length}
            onPress={go}
          />
        </View>
      )}
    </KeyboardAvoidingView>
  );
}

interface RowProps {
  d: Task;
  open: Set<number>;
  skipped: boolean;
  leftBehind: number[];
  toggle: () => void;
  change: () => void;
}

function Row({ d, open, skipped, leftBehind, toggle, change }: RowProps) {
  const nameOf = useNameOf();
  const theme = useTheme();
  const out = skipped || isChanging(d);
  const after = startsAfter(d, open);
  const status = skipped ? (
    <Txt kind="sub" tone="link" bold onPress={toggle} accessibilityRole="button">
      Undo
    </Txt>
  ) : isChanging(d) ? (
    <Txt kind="sub" tone="muted" style={s.italic}>
      Changing
    </Txt>
  ) : leftBehind.length ? (
    <Txt kind="sub" tone="wait" bold>
      waits T{leftBehind[0]}
    </Txt>
  ) : after.length ? (
    <Txt kind="sub" tone="muted">
      after T{after[0]}
      {after.length > 1 && ` +${after.length - 1}`}
    </Txt>
  ) : (
    <Txt kind="sub" tone="ok" bold>
      Now
    </Txt>
  );
  const row = (
    <View style={[s.row, { borderBottomColor: theme.line }]}>
      <Txt style={out && s.struck} tone={out ? 'muted' : 'ink'}>
        {d.title}
      </Txt>
      <View style={s.meta}>
        <Txt kind="meta" tone="muted">
          T{d.id} ·
        </Txt>
        <Face who={d.to} size={18} />
        <Txt kind="meta" tone="muted" style={s.fill} numberOfLines={1}>
          {nameOf(d.to)}
        </Txt>
        {status}
      </View>
    </View>
  );
  return out ? (
    row
  ) : (
    <SwipeRow
      actions={[
        { label: 'Skip', press: toggle },
        { label: 'Change', press: change },
      ]}
    >
      {row}
    </SwipeRow>
  );
}

const s = StyleSheet.create({
  sheet: { flex: 1, paddingHorizontal: SIDE },
  goal: { paddingBottom: 8 },
  list: { paddingBottom: 16 },
  head: { paddingTop: 14, paddingBottom: 4 },
  row: { paddingVertical: 12, gap: 6, borderBottomWidth: StyleSheet.hairlineWidth },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  fill: { flex: 1 },
  struck: { textDecorationLine: 'line-through' },
  italic: { fontStyle: 'italic' },
  foot: { gap: 8, paddingTop: 10, paddingBottom: 10, borderTopWidth: StyleSheet.hairlineWidth },
  count: { textAlign: 'center' },
});
