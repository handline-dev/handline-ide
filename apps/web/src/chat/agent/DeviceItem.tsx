import { useAgentPlace } from '@handline/app-data';
import { Server } from 'lucide-react';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { RunOnMenu } from '#src/tools/RunsOn.tsx';

/** The device the agent's task runs on; a press moves it. Nothing while there is no other device to move to. */
export function DeviceItem({ agent }: { agent: string }) {
  const { at } = useAgentPlace(agent);
  if (!at) return null;
  const { place, runOn } = at;
  const elsewhere = [...runOn.shared, ...runOn.own].some((c) => c.to !== 'shared' && c.to !== place.node);
  if (!elsewhere) return null;
  return (
    <RunOnMenu
      runOn={runOn}
      side="top"
      // An offline device's work is taken over, which has its own words about what is lost.
      foot={
        // eslint-disable-next-line handline/copy -- the agreed words
        place.held?.kind === 'offline' ? undefined : `Moves when its turn ends. Edits not committed stay on ${place.device}.`
      }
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
