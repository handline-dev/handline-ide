// The account an agent runs on, as a pushed screen: each tool's accounts with the room left, the current one checked. An account of the
// agent's own tool moves it at once; another tool's asks which of that tool's models it runs there first.
import { type StaticScreenProps, useNavigation } from '@react-navigation/native';
import { Check } from 'lucide-react-native';
import { ActionSheetIOS, ScrollView, StyleSheet, View } from 'react-native';
import { modelGroups, modelWord } from '@handline/app-core/shared';
import { shownLeftOfUsed } from '@handline/app-core/usage';
import {
  loggedInOn,
  toolName,
  useAccounts,
  useAgentDetail,
  useAgentDevice,
  useAgentOptions,
  useNameOf,
  useWrite,
} from '@handline/app-data';
import type { Account } from '@handline/client';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import { notice } from '#src/ui/toasts.ts';
import { ToolMark } from '#src/ui/ToolMark.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The room an account has left this week, as a percent; undefined when it is not read. */
export const weekLeft = (a: Account): number | undefined => (a.weekly ? shownLeftOfUsed(a.weekly.used_pct) : undefined);

export function AgentAccount({ route }: StaticScreenProps<{ agent: string }>) {
  const { agent } = route.params;
  const theme = useTheme();
  const nav = useNavigation();
  const nameOf = useNameOf();
  const accounts = useAccounts().data?.accounts ?? [];
  const now = useAgentDetail(agent).data?.account;
  const device = useAgentDevice(agent);
  const options = useAgentOptions(agent).data;
  const move = useWrite('agent.move', agent);
  const tools = [...new Set(accounts.map((a) => a.vendor))];
  const ownTool = accounts.find((a) => a.name === now)?.vendor;
  const send = (account: Account, model?: string) =>
    move.mutate(
      { agent, account: account.name, ...(model && { model }) },
      { onSuccess: () => nav.goBack(), onError: () => notice('Did not move') },
    );
  const pick = (a: Account) => {
    if (a.name === now) return;
    if (a.vendor === ownTool) return send(a);
    const group = modelGroups({ models: options?.tool_models ?? [], tools: [a.vendor], own: a.vendor, model: null, efforts: [] }).at(0);
    const listed = [...(group?.short ?? []), ...(group?.more ?? [])];
    if (!listed.length) return notice('No models listed');
    ActionSheetIOS.showActionSheetWithOptions(
      {
        title: `Move ${nameOf(agent)} to ${toolName(a.vendor)} · ${a.label}`,
        message: 'New conversation when idle',
        options: [...listed.map((m) => modelWord(m.id, m)), 'Cancel'],
        cancelButtonIndex: listed.length,
      },
      (i) => i < listed.length && send(a, listed[i].id),
    );
  };
  return (
    <ScrollView contentContainerStyle={s.page} contentInsetAdjustmentBehavior="automatic">
      {tools.map((tool) => {
        const rows = accounts.filter((a) => a.vendor === tool);
        return (
          <View key={tool}>
            <Label text={toolName(tool).toUpperCase()} />
            <Group>
              {rows.map((a, i) => {
                const out = !!device && !loggedInOn(a, device);
                const left = weekLeft(a);
                return (
                  <Line
                    key={a.name}
                    label={a.label}
                    sub={out ? 'Logged out' : undefined}
                    start={<ToolMark tool={tool} size={18} />}
                    onPress={out || move.isPending ? undefined : () => pick(a)}
                    end={
                      <View style={s.end}>
                        {left !== undefined && !out && <Txt tone={left < 15 ? 'wait' : 'muted'}>{`${left}% left`}</Txt>}
                        {a.name === now && <Check size={18} color={theme.accent} />}
                      </View>
                    }
                    last={i === rows.length - 1}
                  />
                );
              })}
            </Group>
          </View>
        );
      })}
    </ScrollView>
  );
}

const s = StyleSheet.create({
  page: { paddingHorizontal: SIDE, paddingBottom: 32, gap: 8 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 8 },
});
