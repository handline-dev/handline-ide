import { useAgentDevicePick, useAgentPlace } from '@handline/app-data';
import { Server } from 'lucide-react';
import { cloneElement, type ReactElement } from 'react';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { DeviceMenu } from '#src/tools/RunsOn.tsx';
import { openTakeOver } from '#src/tools/TakeOverDialog.tsx';

/* eslint-disable handline/copy -- the agreed words */
const STAYS = 'A device you pick stays until you change it.';
const edits = (device: string) => `Edits not committed come along when possible. The rest stay on ${device}.`;
/* eslint-enable handline/copy */

/** The device the agent runs on, under its chat's message box. Nothing with one device. */
export function DeviceItem({ agent }: { agent: string }) {
  const pick = useAgentDevicePick(agent);
  if (!pick) return null;
  return (
    <AgentDeviceMenu
      agent={agent}
      pick={pick}
      side="top"
      trigger={
        <button type="button" disabled={!pick.canMove} className={`${chip} disabled:hover:bg-transparent disabled:hover:text-muted`}>
          <Server size={13} className="shrink-0" />
          <DeviceValue pick={pick} />
        </button>
      }
    />
  );
}

type Pick = NonNullable<ReturnType<typeof useAgentDevicePick>>;

/** `Mac mini · Automatic`, or the device alone once a person picked it. */
export function DeviceValue({ pick: { name, chosen } }: { pick: Pick }) {
  return (
    <>
      <span className="truncate">{name ?? 'Automatic'}</span>
      {name && !chosen && <span className="shrink-0">· Automatic</span>}
    </>
  );
}

/** What `trigger` opens: the menu that picks another device or Automatic, or while the agent's task's device is offline the take-over
 *  of the work. */
export function AgentDeviceMenu({
  agent,
  pick,
  side,
  trigger,
}: {
  agent: string;
  pick: Pick;
  side?: 'top';
  trigger: ReactElement<{ onClick?: () => void }>;
}) {
  const { at, task } = useAgentPlace(agent);
  const { name } = pick;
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
      side={side}
      foot={pick.editsMayStay && name ? `${STAYS} ${edits(name)}` : STAYS}
      trigger={trigger}
    />
  );
}
