import { pageServersOf } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { useMemo } from 'react';

export type PageServer = NonNullable<AgentView['servers']>[number];
export { pageServersOf };

/** Every page server of the cluster's agents, with the agent that started it. */
export function usePageServers(): { agent: AgentView; server: PageServer }[] {
  const agents = useAgents().data?.agents;
  return useMemo(() => (agents ?? []).flatMap((agent) => pageServersOf(agent).map((server) => ({ agent, server }))), [agents]);
}
