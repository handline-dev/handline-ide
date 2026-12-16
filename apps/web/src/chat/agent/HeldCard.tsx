import { useNow } from '@handline/app-react';
import { useAgents } from '@handline/app-data';
import { CloudOff } from 'lucide-react';
import { agoOrDate } from '@handline/app-core/shared';

/** At the chat's foot, in the dots row's place: the agent's session is on a machine gone silent, and it waits for that machine. */
export function HeldCard({ agent }: { agent: string }) {
  const held = useAgents().data?.agents.find((x) => x.key === agent)?.held_on;
  const now = useNow();
  if (!held || held.silent_since === null) return null;
  const silent = agoOrDate(new Date(held.silent_since * 1000).toISOString(), now);
  return (
    <div role="status" className="flex max-w-150 items-center gap-2.5 rounded-lg border border-border p-3 text-sm">
      <span className="grid size-4 shrink-0 place-items-center text-muted">
        <CloudOff size={14} />
      </span>
      <span className="min-w-0 flex-1 truncate">
        <span className="font-medium">{held.machine} is offline</span>
        <span className="text-muted"> · silent {silent}</span>
      </span>
    </div>
  );
}
