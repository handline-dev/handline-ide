import { useIsFocused, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Server } from 'lucide-react-native';
import { useLayoutEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AgentPage } from '#link';
import { usePage } from '#src/page/usePage.ts';
import { HeaderAgent } from '#src/ui/HeaderAgent.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** An agent's localhost page in an in-app web view, on the machine the agent runs on; the bar names the address and the machine. */
export function PageScreen({ route }: StaticScreenProps<{ agent: string; url: string }>) {
  const { agent, url } = route.params;
  const nav = useNavigation();
  const theme = useTheme();
  const active = useIsFocused();
  const { machine, connection, openable, sameNetworkOnly } = usePage(agent);
  // The error belongs to the attempt that raised it: a new machine, connection or address starts without it.
  const [error, setError] = useState<{ attempt: string; message: string } | null>(null);
  const attempt = `${machine?.node}:${connection}:${url}`;
  const failed = error?.attempt === attempt ? error.message : null;
  useLayoutEffect(() => {
    nav.setOptions({ headerTitle: () => <HeaderAgent who={agent} line="Page" /> }); // the stack's options, which the app's list of screens does not type
  }, [nav, agent]);
  const ready = openable && machine !== null && connection !== null;
  return (
    <View style={[s.fill, { backgroundColor: theme.bg }]}>
      <View style={[s.bar, { borderBottomColor: theme.line }]}>
        <Server size={18} color={theme.muted} />
        <Txt numberOfLines={1} style={s.words}>
          {url.replace('http://', '')}
          {machine && <Txt tone="muted">{` · ${machine.name}`}</Txt>}
        </Txt>
      </View>
      {ready ? (
        <AgentPage
          style={s.fill}
          url={url}
          machine={machine.node}
          connection={connection}
          active={active}
          onPageError={(e) => setError({ attempt, message: e.nativeEvent.message })}
          onPageLoaded={() => setError(null)}
        />
      ) : (
        <View style={s.fill} />
      )}
      {sameNetworkOnly && (
        <Txt tone="muted" style={s.note}>
          Same network only
        </Txt>
      )}
      {failed && (
        <Txt tone="muted" style={s.note}>
          {failed}
        </Txt>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  bar: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: SIDE,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  words: { flex: 1 },
  note: { textAlign: 'center', padding: SIDE },
});
