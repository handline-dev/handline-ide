// Settings › a workspace › one agent: this week's spend, its cost settings and environment (Reset where it differs), its MCP servers,
// secrets, project rules and schedules, and this Mac's grants. Values are put in by asking an agent; the page shows them.
import { useNameOf, useRead } from '@handline/app-data';
import { Bot } from 'lucide-react';
import { EnvRow, RegistryRow, Row, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { McpServers, ProjectRules, AgentSchedules } from '#src/settings/AgentLists.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { MacAccessRows } from '#src/settings/MacAccessRows.tsx';
import { usd } from '#src/tools/taskCost.tsx';
import { count } from '#src/format/count.ts';

const AFTER: Record<string, string> = { context_k: 'k tokens' };

export function AgentSettings({ agent, ws, back }: { agent: string; ws: string; back: () => void }) {
  const nameOf = useNameOf(ws);
  const wsName = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === ws)?.name ?? ws;
  const list = useRead('settings.list', { agent }).data?.settings ?? [];
  const models = useRead('agent.options', {}).data?.models;
  const cost = list.filter((s) => s.group === 'Cost');
  const env = list.filter((s) => s.group === 'Environment');
  return (
    <SettingsPage
      keep={`settings-agent-page-${agent}`}
      bar={<SettingsBar title={nameOf(agent)} icon={<Bot size={16} className="shrink-0 text-muted" />} back={back} backTo={wsName} />}
    >
      <ThisWeek agent={agent} />
      {cost.length > 0 && (
        <Section title="Cost">
          {cost.map((s) => (
            <RegistryRow key={s.key} s={s} agent={agent} choices={s.key === 'model' ? models : undefined} after={AFTER[s.key]} />
          ))}
        </Section>
      )}
      <McpServers agent={agent} />
      {env.length > 0 && (
        <Section title="Environment">
          {env.map((s) => (
            <EnvRow key={s.key} s={s} agent={agent} />
          ))}
        </Section>
      )}
      <Secrets agent={agent} />
      <ProjectRules agent={agent} />
      <AgentSchedules agent={agent} />
      <MacAccessRows />
    </SettingsPage>
  );
}

function ThisWeek({ agent }: { agent: string }) {
  const w = useRead('spend.week', {}).data;
  if (!w) return null;
  const mine = w.agents.find((a) => a.agent === agent);
  const median = typeof mine?.median_task_usd === 'number' ? mine.median_task_usd : null;
  return (
    <Section title="This week">
      <Row label="Spend">
        <span className="font-semibold tabular-nums text-fg">{usd(mine?.usd ?? 0)}</span>
        <span className="text-muted tabular-nums">
          {[count(mine?.tasks_done ?? 0, 'task'), median != null && `median ${usd(median)}`].filter(Boolean).join(' · ')}
        </span>
      </Row>
    </Section>
  );
}
