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
import { sendOfTask, startWords, STATE_WORD, stateKey } from '@handline/app-core/tasks';
import {
  progressMark,
  progressWork,
  useDirectory,
  useNameOf,
  useRequests,
  useSentTask,
  useStartNow,
  useTagOf,
  useTaskBar,
  type ProgressWork,
} from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { CauseBar } from '#src/task/CauseBar.tsx';
import { taskLayout } from '#src/task/Shape.tsx';
import { StartNow } from '#src/task/StartOn.tsx';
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

/** Why the task waits, where the page says it, and its start on a device: offered, or sent already, which its Runs on row says. A
 * request's work says why each of its tasks waits; the founder's own turn is the ask above. */
function useWait(t: TaskDetail, shown: boolean, request: boolean) {
  const dir = useDirectory();
  const sentTask = useSentTask(t);
  const offer = useStartNow(t);
  // One that failed is the bar's to say.
  const sent = !!sendOfTask(sentTask);
  const start = shown && !sent ? offer : null;
  if (start) return { sent, start, why: waitWhy(dir, t) ?? startWords(dir, start.reason) };
  const says = shown && !sent && !request && !t.blockers.length;
  return { sent, start, why: says ? waitWhy(dir, t) : null };
}

export function State({ t, who }: { t: TaskDetail; who: string | null }) {
  const tagOf = useTagOf();
  const me = useMe();
  const theme = useTheme();
  const nav = useNavigation();
  const nameOf = useNameOf();
  const { fontScale } = useWindowDimensions();
  // A request in progress says how all of its work stands, not its own task alone; one on the person's turn is their ask above.
  const request = useRequests().inProgress.find((r) => r.task === t.id && progressMark(r));
  const key = (request && progressMark(request)) ?? stateKey(t, me);
  const open = t.state !== 'done' && t.state !== 'discarded';
  const waits = open && key !== 'waiting';
  const { sent, start, why } = useWait(t, waits, !!request);
  const { bar: cause, behind } = useTaskBar(t);
  // On the person's own turn only a device that is offline or did not start it is worth a bar.
  const bar = waits || cause?.kind === 'offline' || cause?.kind === 'failed' ? cause : null;
  const offered = !!start && !bar;
  const said = sent || !!start || !!bar;
  // The pill and the agent beside it already say who works on the page's own task, or that it is next; the rows below, its start.
  const works = (request ? progressWork(request, nameOf) : []).filter(
    (w) => w.task !== t.id || !(said || w.mark === 'doing' || w.note === STATE_WORD.queued),
  );
  const mark = MARK[key] ?? MARK.queued;
  const colour = theme[mark.tone];
  return (
    <View style={s.col}>
      <View style={[taskLayout.state, offered && fontScale > 1.4 && s.wrap]}>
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
        {offered && (
          <View style={s.start}>
            <StartNow task={t} />
          </View>
        )}
      </View>
      {!!works.length && (
        <View style={s.works}>
          {works.map((w) => (
            <Work key={w.task} w={w} own={w.task === t.id} />
          ))}
        </View>
      )}
      {bar && <CauseBar t={t} bar={bar} />}
      <TaskFacts t={t} />
      {bar ? null : start || (why && behind) ? (
        <View style={s.wait}>
          <View style={s.work}>
            <View style={[s.workMark, { height: LINE_HEIGHT.sub * fontScale }]}>
              <Hourglass size={16} color={theme.muted} />
            </View>
            {behind ? (
              <Txt kind="sub" style={s.words}>
                {'Starts after '}
                <Txt kind="sub" tone="link" accessibilityRole="link" onPress={() => nav.navigate('Task', { task: behind })}>
                  {`T${behind}`}
                </Txt>
              </Txt>
            ) : (
              <Txt kind="sub" style={s.words}>
                {why}
              </Txt>
            )}
          </View>
        </View>
      ) : (
        !!why && <Txt kind="sub">{why}</Txt>
      )}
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
  start: { marginLeft: 'auto' },
  // At the largest text sizes the button has no room beside the state.
  wrap: { flexWrap: 'wrap', rowGap: 6 },
  // As tall as the device line, which takes its place once the task is sent.
  wait: { minHeight: 32, justifyContent: 'center' },
  col: { gap: 6 },
  fact: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  name: { flexShrink: 1 },
  pill: { flexDirection: 'row', alignItems: 'center', gap: 5 },
});
