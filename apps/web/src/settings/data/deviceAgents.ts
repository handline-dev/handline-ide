// The agents running on a device, under their workspaces, for its page.
import { byWorkspace } from '@handline/app-core/shared';
import type { AgentView, Workspace } from '@handline/client';

type Agent = Pick<AgentView, 'key' | 'name' | 'workspace'>;
export type Use = { cpu_pct: number; rss_bytes: number };
export type AgentRow = { key: string; name: string; use: Use | undefined };
export type AgentGroup = { workspace: Workspace | null; rows: AgentRow[] };

/** `keys` as rows under their workspace, the highest CPU first and those with no reading last; with `held`, an order drawn before, the
 * rows keep it. A temp is a row of its own under its own name, as it runs and stops apart from its agent. A key no list holds comes last,
 * named by `nameOf`. */
export function agentGroups({
  directory,
  keys,
  use,
  nameOf,
  held,
}: {
  directory: { agents: readonly Agent[]; workspaces: readonly Workspace[] };
  keys: readonly string[];
  use: ReadonlyMap<string, Use>;
  nameOf: (key: string) => string;
  held: readonly string[] | null;
}): AgentGroup[] {
  const known = new Map(directory.agents.map((a) => [a.key, a]));
  const agents = keys.map((key) => known.get(key) ?? { key, name: nameOf(key), workspace: '' });
  const place = (key: string) => {
    const at = held?.indexOf(key) ?? -1;
    return at < 0 ? Infinity : at;
  };
  const cpu = (r: AgentRow) => r.use?.cpu_pct ?? -1;
  const order = (a: AgentRow, b: AgentRow) => {
    const [x, y] = [place(a.key), place(b.key)];
    return x === y ? cpu(b) - cpu(a) || a.name.localeCompare(b.name) : x - y;
  };
  return byWorkspace({ workspaces: [...directory.workspaces] }, agents).map((g) => ({
    workspace: g.workspace,
    rows: g.agents.map((a) => ({ key: a.key, name: a.name, use: use.get(a.key) })).sort(order),
  }));
}
