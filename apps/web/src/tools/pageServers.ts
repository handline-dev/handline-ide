import { useAgents } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { useMemo } from 'react';

export type PageServer = NonNullable<AgentView['servers']>[number];

/** The servers of an agent that answer with a web page, as the Web tab's picker would open them: not one on a scoped link-local address. */
export const pageServersOf = (agent: Pick<AgentView, 'servers'>): PageServer[] =>
  (agent.servers ?? []).filter((s) => s.page === true && !s.address.includes('%'));

/** Every page server of the cluster's agents, with the agent that started it. */
export function usePageServers(): { agent: AgentView; server: PageServer }[] {
  const agents = useAgents().data?.agents;
  return useMemo(() => (agents ?? []).flatMap((agent) => pageServersOf(agent).map((server) => ({ agent, server }))), [agents]);
}
