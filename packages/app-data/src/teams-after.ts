// What a change to a workspace's teams makes of the two lists that hold them, as the daemon would. Pure.
import type { AgentView, TeamOp, Workspace, WorkspaceTeam } from '@handline/client';

type InTeam = Pick<AgentView, 'key' | 'workspace' | 'hired_from' | 'team'>;

/** The workspaces and agents as `op` on `workspace`'s teams leaves them once the daemon takes it. A team made is `made` until the daemon
 * numbers it. An agent's temps go with it, and a team left with no agent goes. */
export function teamsAfter<W extends Pick<Workspace, 'key' | 'teams'>, A extends InTeam>({
  workspaces,
  agents,
  workspace,
  op,
  made,
}: {
  workspaces: readonly W[];
  agents: readonly A[];
  workspace: string;
  op: TeamOp;
  made: number;
}): { workspaces: W[]; agents: A[] } {
  const team = typeof op.team === 'number' ? op.team : undefined;
  const name = (op.name ?? '').trim().replace(/\s+/g, ' ');
  const put = (keys: readonly string[], to: number | undefined) =>
    agents.map((a) => (a.workspace === workspace && keys.includes(a.hired_from || a.key) ? inTeam(a, to) : a));
  let after = [...agents];
  let teams = workspaces.find((w) => w.key === workspace)?.teams ?? [];
  if (op.op === 'make') {
    teams = [...teams.filter((t) => t.id !== made), { id: made, name }];
    after = put(op.agents ?? [], made);
  } else if (op.op === 'move') after = put([op.agent ?? ''], team);
  else if (op.op === 'rename') teams = teams.map((t) => (t.id === team ? { ...t, name } : t));
  else if (op.op === 'remove') after = agents.map((a) => (a.workspace === workspace && a.team === team ? inTeam(a, undefined) : a));
  else if (op.op === 'reorder') teams = (op.teams ?? []).flatMap((id) => teams.find((t) => t.id === id) ?? []);
  teams = teams.filter((t) => after.some((a) => a.workspace === workspace && !a.hired_from && a.team === t.id));
  return { workspaces: workspaces.map((w) => (w.key === workspace ? withTeams(w, teams) : w)), agents: after };
}

/** `a` in team `to`, or in none: the daemon leaves the field out then. */
export function inTeam<A extends { team?: number }>(a: A, to: number | undefined): A {
  const { team: _, ...rest } = a;
  return (to === undefined ? rest : { ...rest, team: to }) as A;
}

function withTeams<W extends { teams?: WorkspaceTeam[] }>(w: W, teams: WorkspaceTeam[]): W {
  const { teams: _, ...rest } = w;
  return (teams.length ? { ...rest, teams } : rest) as W;
}
