// One agent's settings, the PC's agent page as iOS Settings draws it: who it is and what it runs on, its spend this week, then a line for each
// thing it holds, each opening its own screen.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { ScrollView, StyleSheet, View } from 'react-native';
import { count } from '@handline/app-core/shared';
import { usdText } from '@handline/app-core/tasks';
import {
  useAgentContext,
  useAgentDetail,
  useAgentDevice,
  useAgentDevicePick,
  useAgentMemory,
  useAgents,
  useLessons,
  useNameOf,
  useRead,
} from '@handline/app-data';
import { PART_TITLE, type Part } from '#src/agent/AgentPart.tsx';
import { CostGroups } from '#src/agent/CostGroup.tsx';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import type { Screens } from '#src/shell/nav.ts';
import { Face } from '#src/ui/Face.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Nav = NativeStackNavigationProp<Screens, 'AgentSettings'>;

export function AgentSettings({ route }: StaticScreenProps<{ agent: string }>) {
  const { agent } = route.params;
  return (
    <ScrollView contentContainerStyle={s.page} contentInsetAdjustmentBehavior="automatic">
      <Top agent={agent} />
      <CostGroups agent={agent} />
      <ThisWeek agent={agent} />
      <View>
        <Label text="WHO IT IS" />
        <Group>
          <Open agent={agent} part="role" text={firstWord(useAgentContext(agent).data, 'role')} />
          <Open agent={agent} part="base" text={firstWord(useAgentContext(agent).data, 'base')} />
          <Open agent={agent} part="memory" text={String(useAgentMemory(agent).data?.notes.length ?? '')} />
          <Open agent={agent} part="lessons" text={String(useLessons(agent).data?.items.length ?? '')} last />
        </Group>
      </View>
      <Reach agent={agent} />
    </ScrollView>
  );
}

const sandboxWord = (sandbox?: string) => (sandbox === undefined ? '' : sandbox === 'on' ? 'On' : 'Off');

/** Whether a text is set; nothing until it is read. */
const firstWord = (context: ReturnType<typeof useAgentContext>['data'], part: 'role' | 'base') => {
  if (!context) return '';
  return context[part]?.text?.trim() ? 'Set' : 'None';
};

function Top({ agent }: { agent: string }) {
  const nameOf = useNameOf();
  const row = useAgents().data?.agents.find((a) => a.key === agent);
  const workspace = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === row?.workspace)?.name;
  const work = useAgentDevice(agent)?.name;
  const device = useAgentDevicePick(agent)?.name ?? work;
  return (
    <View style={s.top}>
      <Face who={agent} size={72} />
      <NameTxt width={128} kind="title">
        {nameOf(agent)}
      </NameTxt>
      <Txt tone="muted">{[workspace, device && `On ${device}`].filter(Boolean).join(' · ')}</Txt>
    </View>
  );
}

function ThisWeek({ agent }: { agent: string }) {
  const week = useRead('spend.week', {}).data;
  const mine = week?.agents.find((a) => a.agent === agent);
  return (
    <View>
      <Label text="THIS WEEK" />
      <Group>
        <Line
          label="Spend"
          end={<Txt tone="muted">{week ? `${usdText(mine?.usd ?? 0)} · ${count(mine?.tasks_done ?? 0, 'task')}` : ''}</Txt>}
          last
        />
      </Group>
    </View>
  );
}

/** The lines that hold a list: a value or a count, and what they open. */
function Reach({ agent }: { agent: string }) {
  const detail = useAgentDetail(agent).data;
  const schedules = useRead('schedules.list', { agent }).data?.schedules.length;
  const allowed = useRead('access.list', { agent }).data?.rules.length;
  const env = useRead('settings.list', { agent }).data?.settings.filter((x) => x.group === 'Environment').length;
  const secrets = useRead('secrets.list', { agent }).data?.secrets.filter((x) => x.scope === 'agent').length;
  const context = useAgentContext(agent).data;
  const rules = detail && context && (detail.project_rules?.length ?? 0) + (context.role?.text ? 1 : 0);
  const lines: [Part, string][] = [
    ['schedules', String(schedules ?? '')],
    ['allowed', String(allowed ?? '')],
    ['sandbox', sandboxWord(detail?.settings?.sandbox)],
    ['mcp', String(detail?.mcp_servers?.length ?? '')],
    ['env', String(env ?? '')],
    ['secrets', String(secrets ?? '')],
    ['rules', String(rules ?? '')],
  ];
  return (
    <Group>
      {lines.map(([part, text], i) => (
        <Open key={part} agent={agent} part={part} text={text} last={i === lines.length - 1} />
      ))}
    </Group>
  );
}

function Open({ agent, part, text, last = false }: { agent: string; part: Part; text: string; last?: boolean }) {
  const nav = useNavigation<Nav>();
  return (
    <Line
      label={PART_TITLE[part]}
      end={
        <View style={s.end}>
          <Txt tone="muted">{text}</Txt>
          <Txt tone="muted">›</Txt>
        </View>
      }
      onPress={() => nav.navigate('AgentPart', { agent, part })}
      last={last}
    />
  );
}

const s = StyleSheet.create({
  page: { gap: 28, paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32 },
  top: { alignItems: 'center', gap: 6, paddingVertical: 8 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 8 },
});
