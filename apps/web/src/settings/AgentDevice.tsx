// The agent page's Device row: the device it runs on, with the same menu as its chat's chip.
import { useAgentDevicePick } from '@handline/app-data';
import { clockOrDay } from '@handline/app-core/shared';
import { ChevronDown, Server, TriangleAlert } from 'lucide-react';
import { useDismissedTaskMove } from '#src/chat/agent/AgentBar.tsx';
import { AgentDeviceMenu, DeviceValue } from '#src/chat/agent/DeviceItem.tsx';
import { useAgentDevice } from '#src/settings/data/devices.ts';
import { Row } from '#src/settings/RegistryRow.tsx';
import { control } from '#src/ui/Field.tsx';

/** Nothing with one device. */
export function AgentDevice({ agent }: { agent: string }) {
  const pick = useAgentDevicePick(agent);
  const device = useAgentDevice(agent);
  const [dismissed] = useDismissedTaskMove(agent);
  if (!pick) return null;
  // Only of the device the button names: under Automatic, work not started yet names the one it would take.
  const offline =
    device && !device.online && device.name === pick.name ? `Offline${device.since ? ` since ${clockOrDay(device.since)}` : ''}` : null;
  const move = pick.deviceMove;
  const moving = move?.kind === 'moving' ? `Moving to ${move.to}` : null;
  // Gone once dismissed in the chat's bar, as it is there.
  const failed = move?.kind === 'failed' && String(move.action) !== dismissed ? move : null;
  const why = failed?.why.replace(/\.$/, '');
  const failure = failed && (
    <span className="flex items-start gap-1.5 text-warning-text">
      <TriangleAlert size={12} className="mt-0.5 shrink-0" aria-hidden />
      <span className="min-w-0 break-words">{`Did not move to ${failed.to}${why ? ` · ${why}` : ''}`}</span>
    </span>
  );
  return (
    <Row label="Device" note={moving ?? failure ?? offline}>
      <div className="w-fit max-w-64 min-w-40">
        <AgentDeviceMenu
          agent={agent}
          pick={pick}
          trigger={
            <button type="button" aria-label="Device" disabled={!pick.canMove} className={`${control} flex items-center gap-1.5 text-left`}>
              <Server size={14} className="shrink-0 text-muted" />
              <span className="flex min-w-0 flex-1 gap-1 whitespace-nowrap">
                <DeviceValue pick={pick} />
              </span>
              <ChevronDown size={14} className="shrink-0 text-muted" />
            </button>
          }
        />
      </div>
    </Row>
  );
}
