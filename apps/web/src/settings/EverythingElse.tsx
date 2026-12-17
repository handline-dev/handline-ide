// What runs on the daemon's machine beside the agents: Handline's own processes and the rest, each unfolding to its heaviest.
import { bytesText } from '@handline/app-core/devices';
import { useState } from 'react';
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
    <section className="flex flex-col gap-2">
      <h2 className="flex items-center justify-between gap-4 text-xs font-medium text-muted tabular-nums">
        <span>Everything else</span>
        <span>
          CPU {Math.round(all?.cpu_pct ?? 0)}% · {bytesText(all?.rss_bytes ?? 0)}
        </span>
      </h2>
      <div className="flex flex-col">
        <PartLine part="Handline" use={own} />
        <PartLine part="Other" use={other} />
      </div>
    </section>
  );
}

function PartLine({ part, use }: { part: 'Handline' | 'Other'; use: Part }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="flex flex-col border-b border-border">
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
