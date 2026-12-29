import { ChevronDown } from 'lucide-react-native';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import { MenuView } from '@expo/ui/community/menu';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useMemo, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useAgents, useDirectory } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { Me } from '#src/shell/Me.tsx';
import type { TownScreens } from '#src/shell/nav.ts';
import { Town } from '#src/town/Town.tsx';
import { TownSheet, spoke } from '#src/town/TownSheet.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Newest message to the person first, as the time on each row says; those who never wrote go last, by name. */
export function strip(agents: readonly AgentView[]): AgentView[] {
  const at = (a: AgentView) => (a.last_to_founder ? Date.parse(a.last_to_founder.at) : 0);
  return [...agents].sort((x, y) => at(y) - at(x) || x.name.localeCompare(y.name));
}

/** The workspaces with someone who spoke to the person first, then as the directory keeps them. */
export function ordered<W extends { key: string }>(workspaces: readonly W[], agents: readonly AgentView[]): W[] {
  const waiting = new Set(agents.filter((a) => !a.hired_from && spoke(a)).map((a) => a.workspace));
  return [...workspaces.filter((w) => waiting.has(w.key)), ...workspaces.filter((w) => !waiting.has(w.key))];
}

/** The third tab: one workspace's office under its name, and a pull-up sheet of its agents over the scene. */
export function TownTab({ navigation: nav, route }: NativeStackScreenProps<TownScreens, 'Town list'>) {
  const theme = useTheme();
  const inset = useSafeAreaInsets();
  const dir = useDirectory();
  const everyone = useAgents().data?.agents;
  const [height, setHeight] = useState(0);
  const workspaces = useMemo(() => ordered(dir.workspaces, everyone ?? []), [dir.workspaces, everyone]);
  const found = workspaces.findIndex((w) => w.key === route.params?.workspace);
  const index = found < 0 ? 0 : found;
  const workspace = workspaces[index];
  const cards = useMemo(
    () => strip((everyone ?? []).filter((a) => a.workspace === workspace?.key && !a.hired_from)),
    [everyone, workspace],
  );
  const open = (agent: string) => nav.getParent()?.navigate('Chat', { agent });
  if (!workspace) return null;
  return (
    <View style={[s.page, { backgroundColor: theme.bg }]}>
      <View style={[s.top, { paddingTop: inset.top + 8 }]}>
        <MenuView
          actions={workspaces.map((w) => ({ id: w.key, title: w.name, state: w.key === workspace.key ? 'on' : 'off' }))}
          onPressAction={({ nativeEvent }) => nav.setParams({ workspace: nativeEvent.event })}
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
          <Me />
        </View>
      </View>
      {/* A drag over the scene looks round it and a pinch zooms it (the page's); the workspace is changed from its name. */}
      <View style={s.body} onLayout={(e) => setHeight(e.nativeEvent.layout.height)}>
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
