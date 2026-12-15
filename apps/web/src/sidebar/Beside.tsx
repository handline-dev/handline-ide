// An agent's row with its seats: its own mark (a seat's when that seat waits on the person), and the tasks they run beside its own.
import { withSeats } from '@handline/app-core/shared';
import { useAgentOptions, useRead } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { Globe, Layers, Monitor } from 'lucide-react';
import { useMemo, useSyncExternalStore } from 'react';
import { hasWebTab, webAgents } from '#src/tools/webAgents.ts';
import { AlongsideStrip, ownRunning, runsOf } from '#src/chat/agent/AlongsideStrip.tsx';

export type Merged = AgentView & { beside?: AgentView[] };

/** Each agent as its row shows it: a seat's state facts when that seat waits on the person, and the seats at work. */
export function useWithSeats(agents: readonly AgentView[]): Merged[] {
  const all = useRead('agents.list', {}).data?.agents;
  return useMemo(() => {
    const seats = new Map<string, AgentView[]>();
    for (const s of all ?? []) if (s.hired_from) seats.set(s.hired_from, [...(seats.get(s.hired_from) ?? []), s]);
    return agents.map((a) => {
      const { lead, beside } = withSeats(a, seats.get(a.key) ?? []);
      const facts =
        lead === a
          ? {}
          : {
              state: lead.state,
              has_dialog: lead.has_dialog,
              handoff: lead.handoff,
              status: lead.status,
              wall_reason: lead.wall_reason,
              state_detail: lead.state_detail,
              state_since: lead.state_since,
            };
      return beside.length ? { ...a, ...facts, beside } : { ...a, ...facts };
    });
  }, [agents, all]);
}

/** The trail's count of tasks run beside the agent's own. */
export function BesideCount({ n }: { n: number }) {
  return (
    <span className="flex items-center gap-0.5" title="tasks alongside">
      <Layers size={12} />
      {n}
    </span>
  );
}

/** While the agent has a screen open (its browser, its simulator): a mark; a globe when its only screen is a Web tab here. */
export function ScreenMark({ agent }: { agent: AgentView }) {
  const web = useSyncExternalStore(webAgents.subscribe, () => hasWebTab(webAgents.get(), agent.key));
  const held = useSyncExternalStore(webAgents.subscribe, () =>
    Object.values(webAgents.get().tabs).some((d) => d.held && d.agent === agent.key),
  );
  const screens = (agent.screens ?? []).filter((s) => s.source !== 'window');
  if (!screens.length) return null;
  if (screens.every((s) => s.web_tab || (web && s.source === 'browser')))
    return (
      <span className="inline-flex" title={held ? `Yours · ${agent.name} waits` : `${agent.name} is using a web page`}>
        <Globe size={12} className="text-accent" aria-label="using a web page" />
      </span>
    );
  return <Monitor size={12} className="text-accent" aria-label="using its screen" />;
}

/** The hover card's list of the agent's own task and its sub-agents', a sub-agent's marked Sub, as the chat's Working alongside strip draws them. */
export function BesideList({ agent }: { agent: Merged }) {
  const all = [agent, ...(agent.beside ?? [])];
  const options = useAgentOptions(agent.key).data;
  const runs = runsOf(all, { models: options?.tool_models ?? [], tools: options?.tools ?? [] });
  const running = all.flatMap((a) => ownRunning(a).map((r) => ({ ...r, runs: runs(a), doing: a.status?.text })));
  return (
    <div className="w-75">
      <AlongsideStrip running={running} ruled={false} />
    </div>
  );
}
