// What a change to a workspace's groups makes of the two lists that hold them, as the daemon would. Pure.
import type { AgentView, GroupOp, Workspace, WorkspaceGroup } from '@handline/client';

type InGroup = Pick<AgentView, 'key' | 'workspace' | 'hired_from' | 'group'>;

/** The workspaces and agents as `op` on `workspace`'s groups leaves them once the daemon takes it. A group made is `made` until the daemon
 * numbers it. An agent's temps go with it, and a group left with no agent goes. */
export function groupsAfter<W extends Pick<Workspace, 'key' | 'groups'>, A extends InGroup>({
  workspaces,
  agents,
  workspace,
  op,
  made,
}: {
  workspaces: readonly W[];
  agents: readonly A[];
  workspace: string;
  op: GroupOp;
  made: number;
}): { workspaces: W[]; agents: A[] } {
  const group = typeof op.group === 'number' ? op.group : undefined;
  const name = (op.name ?? '').trim().replace(/\s+/g, ' ');
  const put = (keys: readonly string[], to: number | undefined) =>
    agents.map((a) => (a.workspace === workspace && keys.includes(a.hired_from || a.key) ? inGroup(a, to) : a));
  let after = [...agents];
  let groups = workspaces.find((w) => w.key === workspace)?.groups ?? [];
  if (op.op === 'make') {
    groups = [...groups.filter((t) => t.id !== made), { id: made, name }];
    after = put(op.agents ?? [], made);
  } else if (op.op === 'move') after = put([op.agent ?? ''], group);
  else if (op.op === 'rename') groups = groups.map((t) => (t.id === group ? { ...t, name } : t));
  else if (op.op === 'remove') after = agents.map((a) => (a.workspace === workspace && a.group === group ? inGroup(a, undefined) : a));
  else if (op.op === 'reorder') groups = (op.groups ?? []).flatMap((id) => groups.find((t) => t.id === id) ?? []);
  groups = groups.filter((t) => after.some((a) => a.workspace === workspace && !a.hired_from && a.group === t.id));
  return { workspaces: workspaces.map((w) => (w.key === workspace ? withGroups(w, groups) : w)), agents: after };
}

/** `a` in group `to`, or in none: the daemon leaves the field out then. */
export function inGroup<A extends { group?: number }>(a: A, to: number | undefined): A {
  const { group: _, ...rest } = a;
  return (to === undefined ? rest : { ...rest, group: to }) as A;
}

function withGroups<W extends { groups?: WorkspaceGroup[] }>(w: W, groups: WorkspaceGroup[]): W {
  const { groups: _, ...rest } = w;
  return (groups.length ? { ...rest, groups } : rest) as W;
}
