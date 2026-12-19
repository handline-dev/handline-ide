// What a secret ask's head says beside its title: Hidden from agent when every value is for runs only, and whose the values are.
import { useAgents, useNameOf, useRead } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { EyeOff } from 'lucide-react';

/** Where the values go and in which mode: "Hidden from agent" when every name is, and "For <workspace>" or "For <agent>". */
function useSecretScope(p: Proposal): { runsOnly: boolean; scope: string } | null {
  const nameOf = useNameOf();
  const asker = p.requested_by ?? p.agent;
  const wsKey = useAgents().data?.agents.find((a) => a.key === asker)?.workspace;
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === wsKey);
  if (!p.secret) return null;
  const scope = p.secret.scope === 'workspace' ? `For ${ws?.name ?? wsKey ?? 'workspace'}` : `For ${nameOf(asker)}`;
  return { runsOnly: p.secret.names.every((n) => n.runs_only), scope };
}

/** Hidden from agent and "For <name>" after a secret ask's title; nothing for another kind. */
export function SecretTags({ p }: { p: Proposal }) {
  const tags = useSecretScope(p);
  if (!tags) return null;
  return (
    <>
      {tags.runsOnly && (
        <span className="flex shrink-0 items-center gap-1 text-xs font-normal text-muted">
          <EyeOff size={12} />
          Hidden from agent
        </span>
      )}
      <span className="text-xs font-normal text-muted">{tags.scope}</span>
    </>
  );
}
