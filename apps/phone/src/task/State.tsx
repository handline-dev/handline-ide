// Where a task stands, under its title: its state, priority, why it waits and what blocks it.
import { useNavigation } from '@react-navigation/native';
import {
  Check,
  CircleAlert,
  CircleDot,
  Clock,
  Flag,
  Hand,
  Hourglass,
  Layers,
  LoaderCircle,
  Pause,
  X,
  type LucideIcon,
} from 'lucide-react-native';
import { Pressable, StyleSheet, useWindowDimensions, View } from 'react-native';
import { isPerson } from '@handline/app-core/shared';
import { STATE_WORD, stateKey } from '@handline/app-core/tasks';
import { progressMark, progressWork, useDirectory, useNameOf, useRequests, useTagOf, type ProgressWork } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { taskLayout } from '#src/task/Shape.tsx';
import { TaskFacts } from '#src/task/TaskFacts.tsx';
import { waitWhy } from '#src/task/waitWhy.ts';
import { AgentLink } from '#src/ui/AgentLink.tsx';
import { Face } from '#src/ui/Face.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { Spinning } from '#src/ui/Spinning.tsx';
import { useTheme, wash } from '#src/ui/theme.ts';
import { LINE_HEIGHT, Txt } from '#src/ui/Txt.tsx';

const MARK: Record<string, { icon: LucideIcon; tone: 'run' | 'wait' | 'block' | 'muted'; turns?: true }> = {
  draft: { icon: CircleDot, tone: 'muted' },
  queued: { icon: Layers, tone: 'muted' },
  pending: { icon: Hourglass, tone: 'muted' },
  doing: { icon: LoaderCircle, tone: 'run', turns: true },
  waiting: { icon: Hand, tone: 'wait' },
  later: { icon: Clock, tone: 'muted' },
  blocked: { icon: Hourglass, tone: 'muted' },
  done: { icon: Check, tone: 'muted' },
  discarded: { icon: X, tone: 'muted' },
  failed: { icon: X, tone: 'block' },
  stopped: { icon: CircleAlert, tone: 'block' },
  paused: { icon: Pause, tone: 'muted' },
};

/** The mark of a task's state, as the pill draws it: a list row carries it in place of a plain icon. */
export function StateMark({ t, size }: { t: Parameters<typeof stateKey>[0]; size?: number }) {
  const me = useMe();
  return <MarkOf state={stateKey(t, me)} size={size} />;
}

/** The mark of the state named `state`. */
export function MarkOf({ state, size = 18, stroke = 2.5 }: { state: string; size?: number; stroke?: number }) {
  const theme = useTheme();
  const mark = MARK[state] ?? MARK.queued;
  const icon = <mark.icon size={size} color={theme[mark.tone]} strokeWidth={stroke} />;
  return mark.turns ? <Spinning>{icon}</Spinning> : icon;
}

export function State({ t, who }: { t: TaskDetail; who: string | null }) {
  const tagOf = useTagOf();
  const dir = useDirectory();
  const me = useMe();
  const theme = useTheme();
  const nav = useNavigation();
  const nameOf = useNameOf();
  // A request in progress says how all of its work stands, not its own task alone; one on the person's turn is their ask above.
  const request = useRequests().inProgress.find((r) => r.task === t.id && progressMark(r));
  // The pill and the agent beside it already say who works on the page's own task, or that it is next.
  const works = (request ? progressWork(request, nameOf) : []).filter(
    (w) => w.task !== t.id || (w.mark !== 'doing' && w.note !== STATE_WORD.queued),
  );
  const key = (request && progressMark(request)) ?? stateKey(t, me);
  const mark = MARK[key] ?? MARK.queued;
  const colour = theme[mark.tone];
  const open = t.state !== 'done' && t.state !== 'discarded';
  // The founder's own turn is the ask above; here only what else it waits on.
  const why = open && !request && key !== 'waiting' && !t.blockers.length ? waitWhy(dir, t) : null;
  return (
    <View style={s.col}>
      <View style={taskLayout.state}>
        <View style={[taskLayout.pill, s.pill, { backgroundColor: wash(colour) }]}>
          <MarkOf state={key} size={14} stroke={3} />
          <Txt kind="sub" bold style={{ color: colour }}>
            {STATE_WORD[key] ?? t.state}
          </Txt>
        </View>
        {!!t.priority && (
          <View style={s.fact}>
            <Flag size={14} color={theme.muted} />
            <Txt kind="sub" tone="muted">{`P${t.priority}`}</Txt>
          </View>
        )}
        {!!who && (
          <>
            <Txt kind="sub" tone="muted">
              ·
            </Txt>
            <AgentLink who={who} style={[s.fact, s.name]}>
              <Face who={who} size={16} />
              <NameTxt known={isPerson(who, me)} kind="sub" tone="muted" numberOfLines={1} style={s.name}>
                {isPerson(who, me) ? 'You' : tagOf(who)}
              </NameTxt>
            </AgentLink>
          </>
        )}
      </View>
      {!!works.length && (
        <View style={s.works}>
          {works.map((w) => (
            <Work key={w.task} w={w} own={w.task === t.id} />
          ))}
        </View>
      )}
      <TaskFacts t={t} />
      {!!why && <Txt kind="sub">{why}</Txt>}
      {open &&
        !request &&
        t.blockers.map((b) => (
          <Pressable key={b.task} accessibilityRole="link" onPress={() => nav.navigate('Task', { task: b.task })}>
            <Txt kind="sub">
              <Txt kind="sub" tone="link">{`T${b.task}`}</Txt>
              {`  ${b.title}`}
            </Txt>
          </Pressable>
        ))}
    </View>
  );
}

/** A task of the request, over its agent or why it does not move; the page's own task needs no link to itself. */
function Work({ w, own }: { w: ProgressWork; own: boolean }) {
  const theme = useTheme();
  const nav = useNavigation();
  const { fontScale } = useWindowDimensions();
  const note = (
    <NameTxt kind="sub" tone="muted" style={w.red && { color: theme.block }}>
      {w.note}
    </NameTxt>
  );
  if (own) return note;
  return (
    <Pressable
      accessibilityRole="link"
      accessibilityLabel={`T${w.task}, ${w.title}, ${w.note}`}
      onPress={() => nav.navigate('Task', { task: w.task })}
      style={s.work}
    >
      <View style={[s.workMark, { height: LINE_HEIGHT.sub * fontScale }]}>
        <MarkOf state={w.mark} size={14} />
      </View>
      <View style={s.words}>
        <Txt kind="sub" numberOfLines={1}>
          <Txt kind="sub" tone="link">{`T${w.task}`}</Txt>
          {`  ${w.title}`}
        </Txt>
        {note}
      </View>
    </Pressable>
  );
}

const s = StyleSheet.create({
  // With the column's gap, 10 to the device line.
  works: { gap: 6, marginBottom: 4 },
  work: { flexDirection: 'row', gap: 8 },
  workMark: { justifyContent: 'center' },
  words: { flex: 1 },
  col: { gap: 6 },
  fact: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  name: { flexShrink: 1 },
  pill: { flexDirection: 'row', alignItems: 'center', gap: 5 },
});
