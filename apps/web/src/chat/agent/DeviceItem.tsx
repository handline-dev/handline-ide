import { useAgentDevicePick, useAgentPlace } from '@handline/app-data';
import { Server } from 'lucide-react';
import { cloneElement } from 'react';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { DeviceMenu } from '#src/tools/RunsOn.tsx';
import { openTakeOver } from '#src/tools/TakeOverDialog.tsx';

/* eslint-disable handline/copy -- the agreed words */
const STAYS = 'A device you pick stays until you change it.';
const edits = (device: string) => `Edits not committed come along when possible. The rest stay on ${device}.`;
/* eslint-enable handline/copy */

/** The device the agent runs on, with a task or without; a press picks another or Automatic, and while its task's device is offline takes
 *  the work over. Nothing with one device. */
export function DeviceItem({ agent }: { agent: string }) {
  const pick = useAgentDevicePick(agent);
  const { at, task } = useAgentPlace(agent);
  if (!pick) return null;
  const { name, chosen, canMove } = pick;
  const trigger = (
    <button type="button" disabled={!canMove} className={`${chip} disabled:hover:bg-transparent disabled:hover:text-muted`}>
      <Server size={13} className="shrink-0" />
      <span className="truncate">{name ?? 'Automatic'}</span>
      {name && !chosen && <span className="shrink-0">· Automatic</span>}
    </button>
  );
  if (task !== undefined && at?.place.held?.kind === 'offline') {
    const from = at.place.node;
    return cloneElement(trigger, { onClick: () => void openTakeOver([{ task, from }]) });
  }
  return (
    <DeviceMenu
      label="Run on"
      shared={pick.choices.shared}
      own={pick.choices.own}
      pick={pick.move}
      onOpen={pick.refresh}
      side="top"
      foot={pick.editsMayStay && name ? `${STAYS} ${edits(name)}` : STAYS}
      trigger={trigger}
    />
  );
}
