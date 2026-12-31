import { pickable, useAgentPlace } from '@handline/app-data';
import { Server } from 'lucide-react';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { MoveMenu } from '#src/tools/RunsOn.tsx';

/** The device the agent's task runs on; a press moves it, or while that device is offline takes its work over. Nothing while there is no other device to move to. */
export function DeviceItem({ agent }: { agent: string }) {
  const { at, task } = useAgentPlace(agent);
  if (!at || task === undefined) return null;
  const { place, runOn } = at;
  const elsewhere = pickable([...runOn.shared, ...runOn.own]).some((c) => c.to !== 'shared' && c.to !== place.node);
  if (!elsewhere) return null;
  return (
    <MoveMenu
      task={task}
      place={place}
      runOn={runOn}
      side="top"
      // eslint-disable-next-line handline/copy -- the agreed words
      foot={`Moves when its turn ends. Edits not committed stay on ${place.device}.`}
      trigger={
        <button
          type="button"
          disabled={!place.canMove || runOn.moving}
          className={`${chip} disabled:hover:bg-transparent disabled:hover:text-muted`}
        >
          <Server size={13} className="shrink-0" />
          <span className="truncate">{place.device}</span>
        </button>
      }
    />
  );
}
