// Parts of one agent's settings page (AgentPage): its spend and own values, and what it reaches.
import { useRead } from '@handline/app-data';
import { EnvRow, RegistryRow, Row, Section } from '#src/settings/RegistryRow.tsx';
import { McpServers, ProjectRules } from '#src/settings/AgentLists.tsx';
import { AgentAccount } from '#src/settings/AgentAccount.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { CaptureGrant } from '#src/settings/CaptureGrant.tsx';
import { usd } from '@handline/app-core/shared';
import { count } from '@handline/app-core/shared';

const RUNS_ON = 'Runs on';

/** The agent's spend this week and its own values of what the owner changes, each with Reset while it differs from the default. */
export function AgentValues({ agent }: { agent: string }) {
  const list = useRead('settings.list', { agent }).data?.settings ?? [];
  const groups = [...new Set(list.filter((s) => s.surface).map((s) => s.group))];
  const section = (g: string) => (
    <Section key={g} title={g}>
      {list
        .filter((s) => s.surface && s.group === g)
        .map((s) => (
          <RegistryRow key={s.key} s={s} agent={agent} />
        ))}
      {g === RUNS_ON && <AgentAccount agent={agent} />}
    </Section>
  );
  return (
    <>
      {groups.includes(RUNS_ON) && section(RUNS_ON)}
      <ThisWeek agent={agent} />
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
        <Section title="Environment">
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
