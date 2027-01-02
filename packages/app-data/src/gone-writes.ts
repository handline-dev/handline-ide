// Deleting an agent or a workspace: the daemon's events for what is gone come seconds after its answer, so the answer takes the rows out.
import type { AgentView, Workspace } from '@handline/client';
import type { QueryClient } from '@tanstack/react-query';
import { edit } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

interface Gone {
  qc: QueryClient;
  d: string;
  agent: string;
  /** The event's position: a list read at or past it holds the removal already. */
  cursor?: number;
}

export function dropAgent({ qc, d, agent, cursor }: Gone): void {
  edit<{ agents: AgentView[] }>({
    qc,
    key: qk.agents(d),
    fn: (l) => ({ ...l, agents: l.agents.filter((x) => x.key !== agent) }),
    cursor,
  });
  qc.removeQueries({ queryKey: qk.agent(d, agent) });
}

export const agentRetired: Patch = {
  reconcile: (c, p) => dropAgent({ qc: c.qc, d: c.d, agent: (p as { agent: string }).agent }),
};

export const workspaceDeleted: Patch = {
  reconcile: (c, p) => {
    const { workspace } = p as { workspace: string };
    const listed = c.qc.getQueryData<{ agents: AgentView[] }>(qk.agents(c.d))?.agents ?? [];
    for (const a of listed) if (a.workspace === workspace) dropAgent({ qc: c.qc, d: c.d, agent: a.key });
    edit<{ workspaces: Workspace[] }>({
      qc: c.qc,
      key: qk.resource(c.d, 'workspaces.list'),
      fn: (l) => ({ ...l, workspaces: l.workspaces.filter((w) => w.key !== workspace) }),
    });
  },
};
