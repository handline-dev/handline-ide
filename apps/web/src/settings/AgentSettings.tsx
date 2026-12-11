// Parts of one agent's settings page (AgentPage): its spend and own values, and what it reaches.
import { useRead } from '@handline/app-data';
import { EnvRow, RegistryRow, Row, Section } from '#src/settings/RegistryRow.tsx';
import { McpServers, ProjectRules } from '#src/settings/AgentLists.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { MacAccessRows } from '#src/settings/MacAccessRows.tsx';
import { usd } from '#src/tools/taskCost.tsx';
import { count } from '#src/format/count.ts';

const AFTER: Record<string, string> = { context_k: 'k tokens' };

/** The agent's spend this week and its own values of what the owner changes, each with Reset while it differs from the default. */
export function AgentValues({ agent }: { agent: string }) {
  const list = useRead('settings.list', { agent }).data?.settings ?? [];
  const models = useRead('agent.options', {}).data?.models;
  const groups = [...new Set(list.filter((s) => s.surface).map((s) => s.group))];
  return (
    <>
      <ThisWeek agent={agent} />
      {groups.map((g) => (
        <Section key={g} title={g}>
          {list
            .filter((s) => s.surface && s.group === g)
            .map((s) => (
              <RegistryRow key={s.key} s={s} agent={agent} choices={s.key === 'model' ? models : undefined} after={AFTER[s.key]} />
            ))}
        </Section>
      ))}
    </>
  );
}

/** What the agent reaches: its MCP servers, environment, secrets, project rules, and this Mac's grants. */
export function AgentReach({ agent }: { agent: string }) {
  const env = (useRead('settings.list', { agent }).data?.settings ?? []).filter((s) => s.group === 'Environment');
  return (
    <>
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
      <MacAccessRows />
    </>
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
        <span className="text-muted">at list prices</span>
        <span className="text-muted tabular-nums">
          {[count(mine?.tasks_done ?? 0, 'task'), median != null && `median ${usd(median)}`].filter(Boolean).join(' · ')}
        </span>
      </Row>
    </Section>
  );
}
