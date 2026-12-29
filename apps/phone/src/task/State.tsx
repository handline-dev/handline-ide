// Where a task stands, under its title: its state, priority, why it waits and what blocks it.
import { useNavigation } from '@react-navigation/native';
import { Check, CircleDot, Clock, Flag, Hand, Hourglass, Layers, LoaderCircle, X, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { isPerson } from '@handline/app-core/shared';
import { STATE_WORD, stateKey } from '@handline/app-core/tasks';
import { useDirectory, useTagOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { TaskFacts } from '#src/task/TaskFacts.tsx';
import { waitWhy } from '#src/task/waitWhy.ts';
import { AgentLink } from '#src/ui/AgentLink.tsx';
import { Face } from '#src/ui/Face.tsx';
import { Spinning } from '#src/ui/Spinning.tsx';
import { useTheme, wash } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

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
};

/** The mark of a task's state, as the pill draws it: a list row carries it in place of a plain icon. */
export function StateMark({ t, size = 18 }: { t: Parameters<typeof stateKey>[0]; size?: number }) {
  const me = useMe();
  const theme = useTheme();
  const mark = MARK[stateKey(t, me)] ?? MARK.queued;
  const icon = <mark.icon size={size} color={theme[mark.tone]} strokeWidth={2.5} />;
  return mark.turns ? <Spinning>{icon}</Spinning> : icon;
}

export function State({ t, who }: { t: TaskDetail; who: string | null }) {
  const tagOf = useTagOf();
  const dir = useDirectory();
  const me = useMe();
  const theme = useTheme();
  const nav = useNavigation();
  const key = stateKey(t, me);
  const mark = MARK[key] ?? MARK.queued;
  const colour = theme[mark.tone];
  const open = t.state !== 'done' && t.state !== 'discarded';
  // The founder's own turn is the ask above; here only what else it waits on.
  const why = open && key !== 'waiting' && !t.blockers.length ? waitWhy(dir, t) : null;
  return (
    <View style={s.col}>
      <View style={s.line}>
        <View style={[s.pill, { backgroundColor: wash(colour) }]}>
          {mark.turns ? (
            <Spinning>
              <mark.icon size={14} color={colour} strokeWidth={3} />
            </Spinning>
          ) : (
            <mark.icon size={14} color={colour} strokeWidth={3} />
          )}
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
              <Txt kind="sub" tone="muted" numberOfLines={1} style={s.name}>
                {isPerson(who, me) ? 'You' : tagOf(who)}
              </Txt>
            </AgentLink>
          </>
        )}
      </View>
      <TaskFacts t={t} />
      {!!why && <Txt kind="sub">{why}</Txt>}
      {open &&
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

const s = StyleSheet.create({
  col: { gap: 6 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  fact: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  name: { flexShrink: 1 },
  pill: { flexDirection: 'row', alignItems: 'center', gap: 5, borderRadius: 6, paddingHorizontal: 8, paddingVertical: 3 },
});
