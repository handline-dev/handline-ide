// A device's CPU, memory and disk on its page, as columns of one number over its bar.
import type { ReactNode } from 'react';
import { pct } from '#src/format/count.ts';
import { bytesText } from '@handline/app-core/devices';
import { Activity, ChevronDown, Cpu, HardDrive, MemoryStick, TriangleAlert, type LucideIcon } from 'lucide-react';
import { hotTone } from '#src/settings/ClusterList.tsx';
import type { Node } from '@handline/client';
import { CpuMenu } from '#src/settings/CpuMenu.tsx';
import { CpuWait } from '#src/settings/DeviceCpuWait.tsx';
import { cpuLimitOf, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';
import { Block } from '#src/settings/Meter.tsx';
import { Bar, toneOf, type Tone } from '#src/ui/Meter.tsx';
import { Unfold } from '#src/ui/Grow.tsx';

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
  limit,
  mark,
}: {
  icon: LucideIcon;
  label: string;
  value: string;
  of: string | null;
  share: number;
  tone: Tone;
  warning?: string;
  limit?: ReactNode;
  mark?: number;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1" data-resource={label}>
      <span className="flex h-5 items-center gap-2 text-xs text-muted">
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
        {limit && <span className="ml-auto">{limit}</span>}
      </span>
      <span className="flex flex-wrap items-baseline gap-x-1.5 tabular-nums">
        <span className="font-semibold text-fg">{value}</span>
        {of && <span className="text-sm text-muted">of {of}</span>}
      </span>
      <span className="flex">
        <Bar pct={share} tone={tone} mark={mark} />
      </span>
    </div>
  );
}

/** `disk`: only the master's is read. */
export function DeviceResources({
  node,
  disk,
  row,
  q,
}: {
  node: Node | null;
  disk?: Disk;
  row: DeviceRow;
  q: ReturnType<typeof useDevices>;
}) {
  const cpu = node?.cpu_pct ?? null;
  const mem = node?.mem_pct ?? null;
  const unread = cpu === null && mem === null && !disk;
  const used = disk ? disk.disk_total_bytes - disk.disk_free_bytes : 0;
  const diskShare = disk ? pct(used, disk.disk_total_bytes) : 0;
  const low = !!disk && disk.disk_free_bytes < LOW_DISK_BYTES;
  const held = row.blockers.find((b) => b.kind === 'load');
  return (
    <Block title="Load" icon={<Activity size={16} />}>
      {/* One child of the card, so no divider is drawn for a notice that is not there. */}
      <div>
        {unread ? (
          <p className="px-4 py-3 text-sm text-muted">No reading</p>
        ) : (
          <div className="grid grid-cols-3 gap-6 px-4 py-3">
            {cpu !== null && (
              <Column
                icon={Cpu}
                label="CPU"
                value={`${cpu}%`}
                of={node?.cores ? `${node.cores} cores` : null}
                share={Math.min(100, cpu)}
                tone={hotTone(cpu)}
                mark={cpuLimitOf(row)}
                limit={<LimitMenu row={row} q={q} />}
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
                warning={low ? `${bytesText(disk.disk_free_bytes)} free` : undefined}
              />
            )}
          </div>
        )}
        <Unfold open={!!held} className="border-t border-border">
          {held && <CpuWait why={held.text} agents={held.agents ?? []} />}
        </Unfold>
      </div>
    </Block>
  );
}

/** The CPU limit, always at hand on the CPU box; words only for a device the caller may not change. */
function LimitMenu({ row, q }: { row: DeviceRow; q: ReturnType<typeof useDevices> }) {
  if (!row.may.includes('switch')) return <span className="text-xs text-muted">Limit {cpuLimitOf(row)}%</span>;
  return (
    <CpuMenu
      row={row}
      q={q}
      trigger={
        <button
          type="button"
          disabled={q.pending === `cpu_limit_pct:${row.id}`}
          className="flex items-center gap-0.5 rounded-sm text-xs text-muted outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
        >
          Limit {cpuLimitOf(row)}%
          <ChevronDown size={12} aria-hidden />
        </button>
      }
    />
  );
}
