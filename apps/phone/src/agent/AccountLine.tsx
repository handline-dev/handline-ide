// The agent's account as a line of its Runs on group: its name and what is left of its week, opening the Account screen.
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { ChevronRight } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { useAccounts, useAgentDetail } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { weekLeft } from '#src/agent/AgentAccount.tsx';
import { Line } from '#src/settings/Group.tsx';
import type { Screens } from '#src/shell/nav.ts';
import { ToolMark } from '#src/ui/ToolMark.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function AccountLine({ agent }: { agent: string }) {
  const theme = useTheme();
  const nav = useNavigation<NativeStackNavigationProp<Screens>>();
  const name = useAgentDetail(agent).data?.account;
  const account = useAccounts().data?.accounts.find((a) => a.name === name);
  const now = useNow(60_000);
  const left = account ? weekLeft(account, now) : undefined;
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
          {left !== undefined && <Txt tone={left < 15 ? 'wait' : 'muted'}>{` · ${left}% left`}</Txt>}
          <ChevronRight size={16} color={theme.muted} />
        </View>
      }
      last
    />
  );
}

const s = StyleSheet.create({
  end: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  text: { flexShrink: 1 },
});
