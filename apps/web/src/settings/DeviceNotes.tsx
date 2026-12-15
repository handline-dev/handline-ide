// What stops agents on a device, on its page: one row a reason, with the agents it stops.
import { passesByItself } from '@handline/app-core/devices';
import { useNameOf } from '@handline/app-data';
import { Clock, TriangleAlert } from 'lucide-react';
import { MachineLogin } from '#src/usage/MachineLogin.tsx';
import type { DeviceRow } from '#src/settings/data/devices.ts';

/** The agents a row names before the rest are a count. */
const NAMED = 3;

export function Blockers({ row }: { row: DeviceRow }) {
  if (row.blockers.length === 0) return null;
  return (
    <div className="@container flex flex-col border-t border-border">
      {row.blockers.map((b) => {
        const Icon = passesByItself(b) ? Clock : TriangleAlert;
        return (
          <div
            key={`${b.kind}:${b.text}`}
            data-blocker={b.kind}
            className="flex min-h-10 items-center gap-3 border-b border-border py-1.5 text-sm"
          >
            <Icon size={14} className={`shrink-0 ${passesByItself(b) ? 'text-muted' : 'text-warning'}`} />
            <div className="flex min-w-0 flex-1 flex-col gap-x-4 @lg:flex-row @lg:items-center">
              <span className="flex min-w-0 flex-1 flex-col">
                <span>{b.text}</span>
                {b.detail && <span className="text-xs text-muted">{b.detail}</span>}
              </span>
              {b.all ? <span className="shrink-0 font-medium">All agents</span> : <Stopped agents={b.agents ?? []} />}
            </div>
            {b.kind === 'login' && row.mine && <MachineLogin node={row.node?.id} here={row.master} vendor={b.vendor} />}
          </div>
        );
      })}
    </div>
  );
}

function Stopped({ agents }: { agents: string[] }) {
  const nameOf = useNameOf();
  if (agents.length === 0) return null;
  const names = agents.map((a) => nameOf(a));
  const rest = names.slice(NAMED);
  return (
    <span className="flex min-w-0 items-center gap-2 text-muted">
      <span className="truncate">{names.slice(0, NAMED).join(', ')}</span>
      {rest.length > 0 && (
        <span title={rest.join(', ')} className="shrink-0 rounded-full bg-surface px-2 text-xs leading-5 tabular-nums">
          +{rest.length}
        </span>
      )}
    </span>
  );
}
