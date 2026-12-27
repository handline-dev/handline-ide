// The groups a workspace's agents are grouped in, as the lists hold them. Pure.
import type { AgentView, Workspace, WorkspaceGroup } from '@handline/client';

/** A workspace's agents by group: those in none first, then each group in the workspace's order; inside a group they stand as given. A
 * group none of them is in is left out. A workspace with no groups is one group. An agent whose group the workspace does not list yet (the
 * two lists are read apart) is in none. */
export function byGroup<A extends Pick<AgentView, 'group'>>(
  workspace: Pick<Workspace, 'groups'> | null,
  agents: readonly A[],
): { group: WorkspaceGroup | null; agents: A[] }[] {
  const groups = workspace?.groups ?? [];
  if (!groups.length) return [{ group: null, agents: [...agents] }];
  const known = new Set(groups.map((t) => t.id));
  const none = agents.filter((a) => a.group === undefined || !known.has(a.group));
  return [{ group: null, agents: none }, ...groups.map((group) => ({ group, agents: agents.filter((a) => a.group === group.id) }))].filter(
    (g) => g.agents.length > 0,
  );
}
