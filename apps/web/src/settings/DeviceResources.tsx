// A device's CPU, memory and disk on its page, as columns of one number over its bar.
import { pct } from '#src/format/count.ts';
import { bytesText } from '@handline/app-core/devices';
import { Cpu, HardDrive, MemoryStick, TriangleAlert, type LucideIcon } from 'lucide-react';
import { hotTone } from '#src/settings/ClusterList.tsx';
import type { Node } from '@handline/client';
import { Bar, toneOf, type Tone } from '#src/ui/Meter.tsx';

/** The disk line turns red under the 10 GB where the daemon raises a card. */
const LOW_DISK_BYTES = 10 * 2 ** 30;

type Disk = { disk_free_bytes: number; disk_total_bytes: number };

function Column({
  icon: Icon,
  label,
  value,
  of,
  share,
  tone,
  warning,
}: {
  icon: LucideIcon;
  label: string;
  value: string;
  of: string | null;
  share: number;
  tone: Tone;
  warning?: string;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1" data-resource={label}>
      <span className="flex items-center gap-2 text-xs text-muted">
        <span className="flex items-center gap-1.5">
          <Icon size={14} aria-hidden />
          {label}
        </span>
        {warning && (
          <span className="inline-flex items-center gap-1 text-danger">
            <TriangleAlert size={12} />
            {warning}
          </span>
        )}
      </span>
      <span className="flex flex-wrap items-baseline gap-x-1.5 tabular-nums">
        <span className="text-xl font-semibold text-fg">{value}</span>
        {of && <span className="text-sm text-muted">of {of}</span>}
      </span>
      <span className="flex">
        <Bar pct={share} tone={tone} />
      </span>
    </div>
  );
}

/** `disk`: only the master's is read. */
export function DeviceResources({ node, disk }: { node: Node | null; disk?: Disk }) {
  const cpu = node?.cpu_pct ?? null;
  const mem = node?.mem_pct ?? null;
  if (cpu === null && mem === null && !disk) return <p className="text-sm text-muted">No reading</p>;
  const used = disk ? disk.disk_total_bytes - disk.disk_free_bytes : 0;
  const diskShare = disk ? pct(used, disk.disk_total_bytes) : 0;
  const low = !!disk && disk.disk_free_bytes < LOW_DISK_BYTES;
  return (
    <div className="grid grid-cols-3 gap-6">
      {cpu !== null && (
        <Column
          icon={Cpu}
          label="CPU"
          value={`${cpu}%`}
          of={node?.cores ? `${node.cores} cores` : null}
          share={Math.min(100, cpu)}
          tone={hotTone(cpu)}
        />
      )}
      {mem !== null && (
        <Column
          icon={MemoryStick}
          label="Memory"
          value={`${mem}%`}
          of={node?.ram_total ? bytesText(node.ram_total) : null}
          share={mem}
          tone={hotTone(mem)}
        />
      )}
      {disk && (
        <Column
          icon={HardDrive}
          label="Disk"
          value={bytesText(used)}
          of={bytesText(disk.disk_total_bytes)}
          share={diskShare}
          tone={toneOf(diskShare, low)}
          warning={low ? 'Disk low' : undefined}
        />
      )}
    </div>
  );
}
