// Parts of one agent's settings page (AgentPage): its spend and own values, and what it reaches.
import { useRead } from '@handline/app-data';
import { Cpu, Eye, Shrink, Variable, type LucideIcon } from 'lucide-react';
import { EnvRow, RegistryRow, Section } from '#src/settings/RegistryRow.tsx';
import { McpServers, ProjectRules } from '#src/settings/AgentLists.tsx';
import { AgentDevice } from '#src/settings/AgentDevice.tsx';
import { AgentAccount } from '#src/settings/AgentAccount.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { CaptureGrant } from '#src/settings/CaptureGrant.tsx';
import { SpendWeek } from '#src/settings/SpendWeek.tsx';

const RUNS_ON = 'Runs on';

/** Each settings group's icon; a rule group the list adds takes the eye. */
const GROUP_ICON: Record<string, LucideIcon> = { [RUNS_ON]: Cpu, Compaction: Shrink };

/** The agent's spend this week and its own values of what the owner changes, each with Reset while it differs from the default. */
export function AgentValues({ agent }: { agent: string }) {
  const list = useRead('settings.list', { agent }).data?.settings ?? [];
  const groups = [...new Set(list.filter((s) => s.surface).map((s) => s.group))];
  const section = (g: string) => {
    const Icon = GROUP_ICON[g] ?? Eye;
    return (
      <Section key={g} title={g} icon={<Icon size={16} />}>
        {list
          .filter((s) => s.surface && s.group === g)
          .map((s) => (
            <RegistryRow key={s.key} s={s} agent={agent} />
          ))}
        {g === RUNS_ON && <AgentAccount agent={agent} />}
        {g === RUNS_ON && <AgentDevice agent={agent} />}
      </Section>
    );
  };
  return (
    <>
      {groups.includes(RUNS_ON) && section(RUNS_ON)}
      <SpendWeek agent={agent} />
      {groups.filter((g) => g !== RUNS_ON).map(section)}
    </>
  );
}

/** What the agent reaches: its MCP servers, environment, secrets, project rules, and Screen Recording when it captures windows without it. */
export function AgentReach({ agent }: { agent: string }) {
  const env = (useRead('settings.list', { agent }).data?.settings ?? []).filter((s) => s.group === 'Environment');
  return (
    <>
      <McpServers agent={agent} />
      {env.length > 0 && (
        <Section title="Environment" icon={<Variable size={16} />}>
          {env.map((s) => (
            <EnvRow key={s.key} s={s} agent={agent} />
          ))}
        </Section>
      )}
      <Secrets owner={{ agent }} />
      <ProjectRules agent={agent} />
      <CaptureGrant agent={agent} />
    </>
  );
}
