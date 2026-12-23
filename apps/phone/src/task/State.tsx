// Where a task stands, under its title: its state, priority, why it waits and what blocks it.
import { useNavigation } from '@react-navigation/native';
import { Check, CircleDot, Clock, Hand, Hourglass, Layers, LoaderCircle, X, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { STATE_WORD, stateKey } from '@handline/app-core/tasks';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { useTheme, wash } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const MARK: Record<string, { icon: LucideIcon; tone: 'run' | 'wait' | 'block' | 'muted' }> = {
  draft: { icon: CircleDot, tone: 'muted' },
  queued: { icon: Layers, tone: 'muted' },
  pending: { icon: Hourglass, tone: 'muted' },
  doing: { icon: LoaderCircle, tone: 'run' },
  waiting: { icon: Hand, tone: 'wait' },
  later: { icon: Clock, tone: 'muted' },
  blocked: { icon: Hourglass, tone: 'muted' },
  done: { icon: Check, tone: 'muted' },
  discarded: { icon: X, tone: 'muted' },
  failed: { icon: X, tone: 'block' },
};

export function State({ t }: { t: TaskDetail }) {
  const me = useMe();
  const theme = useTheme();
  const nav = useNavigation();
  const key = stateKey(t, me);
  const mark = MARK[key] ?? MARK.queued;
  const colour = theme[mark.tone];
  const open = t.state !== 'done' && t.state !== 'discarded';
  // The founder's own turn is the ask above; here only what else it waits on.
  const why = open && key !== 'waiting' && !t.blockers.length ? (t.waiting?.text ?? t.block_reason ?? t.hold_reason) : null;
  return (
    <View style={s.col}>
      <View style={s.line}>
        <View style={[s.pill, { backgroundColor: wash(colour) }]}>
          <mark.icon size={14} color={colour} strokeWidth={3} />
          <Txt kind="sub" bold style={{ color: colour }}>
            {STATE_WORD[key] ?? t.state}
          </Txt>
        </View>
        {!!t.priority && (
          <Txt kind="sub" tone="muted">
            {`P${t.priority}`}
          </Txt>
        )}
      </View>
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
  pill: { flexDirection: 'row', alignItems: 'center', gap: 5, borderRadius: 6, paddingHorizontal: 8, paddingVertical: 3 },
});
