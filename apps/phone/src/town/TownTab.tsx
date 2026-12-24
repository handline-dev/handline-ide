import { useNavigation } from '@react-navigation/native';
import { ChevronDown } from 'lucide-react-native';
import { MenuView } from '@expo/ui/community/menu';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useMemo, useRef, useState } from 'react';
import { StyleSheet, View, type GestureResponderEvent } from 'react-native';
import { activityOf, queuedBehind } from '@handline/app-core/shared';
import { useAgents, useDirectory } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { Me } from '#src/shell/Me.tsx';
import { Town } from '#src/town/Town.tsx';
import { TownSheet, spoke } from '#src/town/TownSheet.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Your turn first, then the most tasks waiting behind, then by name. */
export function strip(agents: readonly AgentView[]): AgentView[] {
  const rank = (a: AgentView) => Number(activityOf(a) === 'you');
  return [...agents].sort((x, y) => rank(y) - rank(x) || (queuedBehind(y) ?? 0) - (queuedBehind(x) ?? 0) || x.name.localeCompare(y.name));
}

/** The workspaces with someone who spoke to the person first, then as the directory keeps them. */
export function ordered<W extends { key: string }>(workspaces: readonly W[], agents: readonly AgentView[]): W[] {
  const waiting = new Set(agents.filter((a) => !a.hired_from && spoke(a)).map((a) => a.workspace));
  return [...workspaces.filter((w) => waiting.has(w.key)), ...workspaces.filter((w) => !waiting.has(w.key))];
}

/** The third tab: one workspace's office under its name, a swipe away from the next, and a pull-up sheet of its agents over the scene. */
export function TownTab() {
  const nav = useNavigation();
  const theme = useTheme();
  const inset = useSafeAreaInsets();
  const dir = useDirectory();
  const everyone = useAgents().data?.agents;
  const [key, setKey] = useState<string | null>(null);
  const [height, setHeight] = useState(0);
  const workspaces = useMemo(() => ordered(dir.workspaces, everyone ?? []), [dir.workspaces, everyone]);
  const found = workspaces.findIndex((w) => w.key === key);
  const index = found < 0 ? 0 : found;
  const workspace = workspaces[index];
  const cards = useMemo(
    () => strip((everyone ?? []).filter((a) => a.workspace === workspace?.key && !a.hired_from)),
    [everyone, workspace],
  );
  const open = (agent: string) => nav.getParent()?.navigate('Chat', { agent });
  const from = useRef<{ pageX: number; pageY: number } | null>(null);
  const swipe = (e: GestureResponderEvent) => {
    const start = from.current;
    if (!start) return;
    const dx = e.nativeEvent.pageX - start.pageX;
    const dy = e.nativeEvent.pageY - start.pageY;
    if (Math.abs(dx) < 60 || Math.abs(dx) < 2 * Math.abs(dy)) return;
    const next = workspaces[Math.min(workspaces.length - 1, Math.max(0, index + (dx < 0 ? 1 : -1)))];
    if (next) setKey(next.key);
  };
  if (!workspace) return null;
  return (
    <View style={[s.page, { backgroundColor: theme.bg }]}>
      <View style={[s.top, { paddingTop: inset.top + 8 }]}>
        <MenuView
          actions={workspaces.map((w) => ({ id: w.key, title: w.name, state: w.key === workspace.key ? 'on' : 'off' }))}
          onPressAction={({ nativeEvent }) => setKey(nativeEvent.event)}
          style={s.shrink}
        >
          <View style={s.name} accessibilityRole="button" accessibilityLabel={`${workspace.name}, change workspace`}>
            <Txt kind="title" bold numberOfLines={1} style={s.shrink}>
              {workspace.name}
            </Txt>
            <ChevronDown size={20} color={theme.muted} />
          </View>
        </MenuView>
        <View style={s.end}>
          {workspaces.length > 1 && (
            <Txt tone="muted">
              {index + 1} of {workspaces.length}
            </Txt>
          )}
          <Me />
        </View>
      </View>
      {/* A sideways swipe over the scene changes the workspace; a tap goes on to the page. */}
      <View
        style={s.body}
        onLayout={(e) => setHeight(e.nativeEvent.layout.height)}
        onTouchStartCapture={(e) => (from.current = e.nativeEvent)}
        onTouchEndCapture={swipe}
      >
        <Town workspace={workspace.key} onAgent={open} />
        {height > 0 && <TownSheet agents={cards} height={height} onOpen={open} />}
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  page: { flex: 1 },
  body: { flex: 1 },
  top: { paddingHorizontal: SIDE, paddingBottom: 8, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 10 },
  name: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  shrink: { flexShrink: 1 },
});
