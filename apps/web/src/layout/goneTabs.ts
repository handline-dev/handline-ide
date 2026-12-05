// The tabs of what was deleted: an agent's own tabs (its chat, terminal, changes, settings) and a workspace's page, once its key leaves
// the lists this session had it in. Another cluster's tabs are left to that cluster.
import { splitSpace } from '#src/connection/clusters.tsx';
import { opened } from '#src/layout/kinds.tsx';
import { agentOf } from '#src/layout/screenLayout.ts';
import { panes, type Node } from '#src/layout/tree.ts';

/** The keys in `before` that `now` lacks: what left the lists, not what was never in them (another daemon's, one not listed yet). */
export const leftKeys = (before: ReadonlySet<string> | null, now: ReadonlySet<string>) =>
  new Set([...(before ?? [])].filter((k) => !now.has(k)));

/** The ids of the tabs that open one of the `gone` agents or workspaces. */
export function goneTabs(root: Node, gone: ReadonlySet<string>): string[] {
  if (!gone.size) return [];
  return panes(root).flatMap((p) =>
    p.tabs.flatMap((t) => {
      const opens = t.opens ?? '';
      if (splitSpace(opens).cluster) return [];
      const key = agentOf(opens) ?? opened(opens, 'agent') ?? opened(opens, 'ws');
      return key && gone.has(key) ? [t.id] : [];
    }),
  );
}
