// The choices of a device's CPU limit, opened from its row in the sidebar's list and from its page.
import type { ReactElement } from 'react';
import { refused } from '#src/settings/DeviceControls.tsx';
import type { CpuLimit, DeviceRow, useDevices } from '#src/settings/data/devices.ts';
import { Menu, MenuItem, MenuLabel } from '#src/ui/Menu.tsx';

const LIMITS: { pct: CpuLimit; label: string }[] = [
  { pct: 25, label: '25%' },
  { pct: 50, label: '50%' },
  { pct: 75, label: '75%' },
  { pct: null, label: 'No limit' },
];

export function CpuMenu({ row, q, trigger }: { row: DeviceRow; q: ReturnType<typeof useDevices>; trigger: ReactElement }) {
  const limit = row.node?.cpu_limit_pct ?? null;
  return (
    <Menu align="end" trigger={trigger}>
      <MenuLabel>{row.name} · CPU limit</MenuLabel>
      {LIMITS.map((l) => (
        <MenuItem
          key={l.label}
          checked={l.pct === limit}
          disabled={!row.may.includes('switch')}
          onClick={() => void q.setCpuLimit(row, l.pct).catch(refused)}
        >
          {l.label}
        </MenuItem>
      ))}
    </Menu>
  );
}
