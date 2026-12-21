// In the message box's place while the person's own seat of the agent cannot start and no login of theirs would help (agents.list seat_wait).
import type { AgentView } from '@handline/client';
import { useRead } from '@handline/app-data';
import { Ban, PowerOff } from 'lucide-react';

export type SeatWaitWord = Exclude<NonNullable<AgentView['seat_wait']>, 'no_account'>;

/** A wait the person cannot end here: the workspace's device takes no session (off, offline, on another version, without the tool), or its
 * accounts rule leaves out every account of theirs. */
export function SeatWait({ agent, wait }: { agent: AgentView; wait: SeatWaitWord }) {
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === agent.workspace);
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.id === ws?.machine);
  const [Icon, label] =
    wait === 'machine_off'
      ? [PowerOff, `${device?.name ?? 'Device'} unavailable`]
      : [Ban, `None of your accounts allowed ${ws ? `in ${ws.name}` : 'here'}`];
  return (
    <div role="status" className="my-3 flex items-center justify-center gap-2 rounded-lg border border-border py-3 text-sm text-muted">
      <Icon size={16} />
      {label}
    </div>
  );
}
