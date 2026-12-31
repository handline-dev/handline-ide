// The agent's account as a line of its Runs on group: its name and the room it has left, opening the Account screen.
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { ChevronRight } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { accountRoom } from '@handline/app-core/usage';
import { useAccounts, useAgentDetail, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { Line } from '#src/settings/Group.tsx';
import type { Screens } from '#src/shell/nav.ts';
import { ToolMark } from '#src/ui/ToolMark.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function AccountLine({ agent, last }: { agent: string; last: boolean }) {
  const theme = useTheme();
  const nav = useNavigation<NativeStackNavigationProp<Screens>>();
  const name = useAgentDetail(agent).data?.account;
  const account = useAccounts().data?.accounts.find((a) => a.name === name);
  const now = useNow(60_000);
  // Helpers too, which useAgents leaves out.
  const wait = useRead('agents.list', {}).data?.agents.find((a) => a.key === agent)?.limit_wait;
  const room = account ? accountRoom(account, wait, now) : null;
  return (
    <Line
      label="Account"
      onPress={() => nav.navigate('AgentAccount', { agent })}
      end={
        <View style={s.end}>
          {account && <ToolMark tool={account.vendor} size={16} />}
          <Txt tone="muted" numberOfLines={1} style={s.text}>
            {account?.label ?? 'None'}
          </Txt>
          {room && <Txt tone={room.low ? 'wait' : 'muted'}>{` · ${room.words}`}</Txt>}
          <ChevronRight size={16} color={theme.muted} />
        </View>
      }
      last={last}
    />
  );
}

const s = StyleSheet.create({
  end: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  text: { flexShrink: 1 },
});
