// A machine as a menu row: its name, the device list's marks, Busy when its CPU ran high over the last hour, the check. Shared by every menu that picks a
// machine for a project.
import { Crown, Gauge } from 'lucide-react';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { MenuItem } from '#src/ui/Menu.tsx';

/** The master's crown and "this Mac", crown first, as the device list marks a machine. */
export function MachineMarks({ r }: { r: Pick<DeviceRow, 'master' | 'here'> }) {
  return (
    <>
      {r.master && (
        <Crown size={14} role="img" aria-label="Master" className="shrink-0 text-fg">
          <title>Master</title>
        </Crown>
      )}
      {r.here && <span className="shrink-0 text-muted">this Mac</span>}
    </>
  );
}

/** CPU over the last hour at or above this reads Busy. */
const BUSY_PCT = 80;

export function MachineItem({ r, checked, onClick }: { r: DeviceRow; checked: boolean; onClick: () => void }) {
  const busy = (r.node?.cpu_hour_pct ?? 0) >= BUSY_PCT;
  return (
    <MenuItem checked={checked} onClick={onClick}>
      <span className="flex min-w-0 items-center gap-2">
        <span className="truncate">{r.name}</span>
        <MachineMarks r={r} />
        {busy && (
          <span title={`CPU ${r.node?.cpu_hour_pct}% over the last hour`} className="flex shrink-0 items-center gap-1 text-xs text-warning">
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
