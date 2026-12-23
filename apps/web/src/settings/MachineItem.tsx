// A machine as a menu row: its name, the device list's marks, Busy when its CPU ran high over the last hour or its memory is nearly full, the check. Shared by every menu that picks a
// machine for a project.
import { Crown, Gauge, User } from 'lucide-react';
import { useNameOf } from '@handline/app-data';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { MenuItem } from '#src/ui/Menu.tsx';

/** The master's crown and "this Mac", crown first, as the device list marks a machine. */
export function MachineMarks({ r }: { r: Pick<DeviceRow, 'master' | 'here'> }) {
  return (
    <>
      {r.master && (
        <Crown size={14} role="img" aria-label="Main" className="shrink-0 text-fg">
          <title>Main</title>
        </Crown>
      )}
      {r.here && <span className="shrink-0 text-muted">this Mac</span>}
    </>
  );
}

/** Whose device it is: a person mark and their name (`first`: the first name only), muted. */
export function PersonMark({ person, size, first = false }: { person: string; size: number; first?: boolean }) {
  const name = useNameOf()(person);
  return (
    <span className="flex shrink-0 items-center gap-1 text-muted">
      <User size={size} aria-hidden />
      {first ? name.split(' ')[0] : name}
    </span>
  );
}

/** CPU over the last hour, or memory in use now, at or above these reads Busy. */
const BUSY_CPU_PCT = 80;
const BUSY_MEM_PCT = 90;

/** Why a machine reads Busy, or null when it has room. */
function busyWhy(n: DeviceRow['node']): string | null {
  const cpu = n?.cpu_hour_pct ?? 0;
  const mem = n?.mem_pct ?? 0;
  const why = [cpu >= BUSY_CPU_PCT && `CPU ${cpu}% over the last hour`, mem >= BUSY_MEM_PCT && `Memory ${mem}% in use`];
  return why.filter(Boolean).join(' · ') || null;
}

export function MachineItem({ r, checked, onClick }: { r: DeviceRow; checked: boolean; onClick: () => void }) {
  const busy = busyWhy(r.node);
  return (
    <MenuItem checked={checked} onClick={onClick}>
      <span className="flex min-w-0 items-center gap-2">
        <span className="truncate">{r.name}</span>
        <MachineMarks r={r} />
        {busy && (
          <span title={busy} className="flex shrink-0 items-center gap-1 text-xs text-warning-text">
            <Gauge size={12} />
            Busy
          </span>
        )}
      </span>
    </MenuItem>
  );
}

/** The machines a project may be made on: those On and online, the master first. */
export const pickable = (rows: DeviceRow[]): DeviceRow[] => rows.filter((r) => r.runner && !!r.node && r.state === 'on');
