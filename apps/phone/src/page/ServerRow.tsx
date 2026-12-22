import { useNavigation } from '@react-navigation/native';
import { Server } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { pageServersOf } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import { usePage } from '#src/page/usePage.ts';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The line above an agent's chat for the page its server answers: the address and machine, and Open (or why not). */
export function ServerRow({ agent }: { agent: string }) {
  const nav = useNavigation();
  const theme = useTheme();
  const server = pageServersOf({ servers: useAgents().data?.agents.find((a) => a.key === agent)?.servers })[0];
  const { machine, openable, sameNetworkOnly } = usePage(agent);
  if (!server) return null;
  const address = `localhost:${server.port}`;
  // The phone dials its own loopback; the daemon routes by port to the server's bind address on the remote machine.
  const url = `http://127.0.0.1:${server.port}`;
  const tone = openable ? 'link' : 'muted';
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Open ${address}`}
      disabled={!openable}
      onPress={() => nav.navigate('Page', { agent, url })}
      style={[s.row, { borderBottomColor: theme.line }]}
    >
      <Server size={18} color={theme[tone]} />
      <View style={s.words}>
        <Txt tone={tone} numberOfLines={1}>
          {address}
        </Txt>
        {machine && (
          <Txt kind="sub" tone="muted" numberOfLines={1}>
            {`· ${machine.name}`}
          </Txt>
        )}
      </View>
      <Txt tone={tone}>{sameNetworkOnly ? 'Same network only' : 'Open'}</Txt>
    </Pressable>
  );
}

const s = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: SIDE,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  words: { flex: 1, flexDirection: 'row', alignItems: 'baseline', gap: 6 },
});
