// A machine as a menu row: its name, the device list's marks, its CPU over the last hour, the check. Shared by every menu that picks a
// machine for a project.
import { Crown } from 'lucide-react';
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

export function MachineItem({ r, checked, onClick }: { r: DeviceRow; checked: boolean; onClick: () => void }) {
  const busy = r.node?.cpu_hour_pct ?? null;
  return (
    <MenuItem checked={checked} onClick={onClick}>
      <span className="flex min-w-0 items-center gap-2">
        <span className="truncate">{r.name}</span>
        <MachineMarks r={r} />
        <span className="flex-1" />
        {busy != null && (
          <span title="Last hour" className="shrink-0 text-xs text-muted tabular-nums">
            CPU {busy}%
          </span>
        )}
      </span>
    </MenuItem>
  );
}

/** The machines a project may be made on: those On and online, the master first. */
export const pickable = (rows: DeviceRow[]): DeviceRow[] => rows.filter((r) => r.runner && !!r.node && r.state === 'on');
