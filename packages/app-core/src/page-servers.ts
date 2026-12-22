import type { AgentView } from '@handline/client';

/** The servers of an agent that answer with a web page, as a page would open them: not one on a scoped link-local address. */
export const pageServersOf = (agent: Pick<AgentView, 'servers'>) =>
  (agent.servers ?? []).filter((s) => s.page === true && !s.address.includes('%'));
