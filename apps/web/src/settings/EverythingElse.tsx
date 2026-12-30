// What runs on the daemon's machine beside the agents: Handline's own processes and the rest, each unfolding to its heaviest.
import { bytesText } from '@handline/app-core/devices';
import { useState } from 'react';
import { Layers } from 'lucide-react';
import { Block } from '#src/settings/Meter.tsx';
import { DeviceLine } from '#src/settings/DeviceLine.tsx';
import { Processes } from '#src/settings/Processes.tsx';
import { sumUse } from '#src/settings/data/deviceAgents.ts';
import type { Load, Part } from '#src/settings/data/load.ts';
import { Unfold } from '#src/ui/Grow.tsx';
import { PartMark } from '#src/ui/PartMark.tsx';

export function EverythingElse({ load }: { load: Load }) {
  const { handline: own, other } = load;
  const all = sumUse([{ use: own }, { use: other }]);
  return (
    <Block
      title="Everything else"
      icon={<Layers size={16} />}
      action={
        <span className="ml-auto text-xs font-normal text-muted tabular-nums">
          CPU {Math.round(all?.cpu_pct ?? 0)}% · {bytesText(all?.rss_bytes ?? 0)}
        </span>
      }
    >
      <div className="flex flex-col px-4 py-1">
        <PartLine part="Handline" use={own} />
        <PartLine part="Other" use={other} />
      </div>
    </Block>
  );
}

function PartLine({ part, use }: { part: 'Handline' | 'Other'; use: Part }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="flex flex-col border-b border-border last:border-b-0">
      <DeviceLine use={use} read fold={{ open, toggle: () => setOpen(!open) }}>
        <PartMark part={part} />
        <span className="truncate font-semibold">{part}</span>
      </DeviceLine>
      <Unfold open={open}>
        <Processes of={use.top} />
      </Unfold>
    </div>
  );
}
