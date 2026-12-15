// The agents running on a device, under their workspaces, for its page.
import { byWorkspace } from '@handline/app-core/shared';
import type { AgentView, Workspace } from '@handline/client';

type Agent = Pick<AgentView, 'key' | 'name' | 'workspace' | 'hired_from'>;
/** `cpu_pct` is a share of the device: 100 is every core. */
export type Use = { cpu_pct: number; rss_bytes: number };
type Row = { key: string; name: string; use: Use | undefined };
/** An agent with its helpers (temps) under it. `total` adds theirs to its own; `running` is false for one that stands here only for them. */
export type AgentRow = Row & { helpers: Row[]; total: Use | undefined; running: boolean };
/** `running` counts its sessions here, helpers included. */
export type AgentGroup = { workspace: Workspace | null; running: number; rows: AgentRow[] };

/** What `rows` use together; undefined when none has a reading. */
export const sumUse = (rows: readonly { use: Use | undefined }[]): Use | undefined =>
  rows.reduce<Use | undefined>(
    (t, { use }) => (use ? { cpu_pct: (t?.cpu_pct ?? 0) + use.cpu_pct, rss_bytes: (t?.rss_bytes ?? 0) + use.rss_bytes } : t),
    undefined,
  );

/** `keys` as rows under their workspace, each helper under its agent, the highest total CPU first and those with no reading last; with
 * `held`, an order drawn before, the rows keep it. A key no list holds comes last, named by `nameOf`. */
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
  const agentOf = (key: string): Agent => known.get(key) ?? { key, name: nameOf(key), workspace: '' };
  const here = new Set(keys);
  const helpersOf = new Map<string, string[]>();
  for (const key of keys) {
    const agent = known.get(key)?.hired_from;
    if (agent) helpersOf.set(agent, [...(helpersOf.get(agent) ?? []), key]);
  }
  const place = (key: string) => {
    const at = held?.indexOf(key) ?? -1;
    return at < 0 ? Infinity : at;
  };
  const order = (a: Row & { total?: Use }, b: Row & { total?: Use }) => {
    const [x, y] = [place(a.key), place(b.key)];
    const cpu = (r: Row & { total?: Use }) => (r.total ?? r.use)?.cpu_pct ?? -1;
    return x === y ? cpu(b) - cpu(a) || a.name.localeCompare(b.name) : x - y;
  };
  const rowOf = (key: string): Row => ({ key, name: agentOf(key).name, use: use.get(key) });
  const tops = [...new Set([...keys.filter((k) => !known.get(k)?.hired_from), ...helpersOf.keys()])];
  return byWorkspace({ workspaces: [...directory.workspaces] }, tops.map(agentOf)).map((g) => {
    const rows = g.agents
      .map((a) => {
        const row = rowOf(a.key);
        const helpers = (helpersOf.get(a.key) ?? []).map(rowOf).sort(order);
        return { ...row, helpers, total: sumUse([row, ...helpers]), running: here.has(a.key) };
      })
      .sort(order);
    return { workspace: g.workspace, running: rows.reduce((n, r) => n + r.helpers.length + Number(r.running), 0), rows };
  });
}
