import { newOperationId, useTagOf, useWrite, type Watched } from '@handline/app-data';
import type { AgentScreen } from '@handline/client';
import { Hand, Undo2 } from 'lucide-react-native';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { actWord, type Shown } from '#src/browser/useAgentScreen.ts';
import { Face } from '#src/ui/Face.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Who has an agent's screen, under its picture, with Take over or Give back. `view` is the size a taken page is laid out at. */
export function HoldPill({
  agent,
  source,
  screen,
  watched,
  view,
}: {
  agent: string;
  source: Shown;
  screen: AgentScreen | null;
  watched: Watched;
  view: { width?: number; height?: number; touch?: boolean };
}) {
  const theme = useTheme();
  const name = useTagOf()(agent);
  const take = useWrite('screen.take', agent);
  const release = useWrite('screen.release', agent);
  const mine = watched.holder?.kind === 'device';
  const other = !!watched.holder && watched.holder.kind !== 'agent' && !mine;
  const waits = !!screen && (!screen.in_use || screen.needs === 'login');
  const id = () => ({ request_id: newOperationId() });
  if (mine)
    return (
      <View style={[s.pill, { backgroundColor: theme.bg, borderColor: theme.line }]}>
        <Hand size={18} color={theme.ink} />
        <Txt bold>You have it</Txt>
        {source === 'browser' && <Txt tone="muted" numberOfLines={1} style={s.shrink}>{`${name} waits`}</Txt>}
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Give back"
          disabled={release.isPending}
          onPress={() => void release.mutateAsync({ agent, source, ...id() }).catch(() => {})}
          style={s.give}
        >
          {release.isPending ? <ActivityIndicator color={theme.ink} /> : <Undo2 size={18} color={theme.ink} />}
          <Txt>Give back</Txt>
        </Pressable>
      </View>
    );
  if (!screen) return null;
  return (
    <View style={[s.pill, { backgroundColor: theme.bg, borderColor: theme.line }]}>
      <Face who={agent} size={28} />
      <Txt bold tone="accent" numberOfLines={1} style={s.shrink}>
        {name}
      </Txt>
      <Txt tone="muted" numberOfLines={1}>
        {other ? 'is held' : waits ? 'waits for you' : actWord(watched.action?.kind)}
      </Txt>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Take over"
        disabled={take.isPending}
        onPress={() => void take.mutateAsync({ agent, source, force: other, ...view, ...id() }).catch(() => {})}
        style={[s.takeOver, { backgroundColor: theme.accent }]}
      >
        {take.isPending ? <ActivityIndicator color={theme.accentInk} /> : <Hand size={18} color={theme.accentInk} />}
        <Txt bold style={{ color: theme.accentInk }}>
          Take over
        </Txt>
      </Pressable>
    </View>
  );
}

const s = StyleSheet.create({
  shrink: { flexShrink: 1 },
  pill: {
    maxWidth: '94%',
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    borderRadius: 28,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 6,
    paddingLeft: 14,
  },
  takeOver: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 44, borderRadius: 22, paddingHorizontal: 16 },
  give: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 44, paddingHorizontal: 10 },
});
