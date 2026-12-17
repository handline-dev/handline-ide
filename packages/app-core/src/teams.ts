// The teams a workspace's agents are grouped in, as the lists hold them. Pure.
import type { AgentView, Workspace, WorkspaceTeam } from '@handline/client';

/** A workspace's agents by team: those in none first, then each team in the workspace's order; inside a group they stand as given. A
 * team none of them is in is left out. A workspace with no teams is one group. An agent whose team the workspace does not list yet (the
 * two lists are read apart) is in none. */
export function byTeam<A extends Pick<AgentView, 'team'>>(
  workspace: Pick<Workspace, 'teams'> | null,
  agents: readonly A[],
): { team: WorkspaceTeam | null; agents: A[] }[] {
  const teams = workspace?.teams ?? [];
  if (!teams.length) return [{ team: null, agents: [...agents] }];
  const known = new Set(teams.map((t) => t.id));
  const none = agents.filter((a) => a.team === undefined || !known.has(a.team));
  return [{ team: null, agents: none }, ...teams.map((team) => ({ team, agents: agents.filter((a) => a.team === team.id) }))].filter(
    (g) => g.agents.length > 0,
  );
}
