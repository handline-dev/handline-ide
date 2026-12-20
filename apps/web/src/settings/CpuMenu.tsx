// The choices of a device's CPU limit, opened from its row in the sidebar's list and from its page.
import type { ReactElement } from 'react';
import { refused } from '#src/settings/DeviceControls.tsx';
import type { CpuLimit, DeviceRow, useDevices } from '#src/settings/data/devices.ts';
import { Menu, MenuItem, MenuLabel } from '#src/ui/Menu.tsx';
import { useSettingItem } from '#src/settings/data/settingItem.ts';

export function CpuMenu({ row, q, trigger }: { row: DeviceRow; q: ReturnType<typeof useDevices>; trigger: ReactElement }) {
  const limit = row.node?.cpu_limit_pct ?? null;
  const { item } = useSettingItem('cpu_limit_pct', { device: row.node?.id ?? '' });
  // The values settings.list allows, then its default (none: no limit).
  const limits: { pct: CpuLimit; label: string }[] = [
    ...(item?.choices ?? []).map((pct) => ({ pct: Number(pct), label: `${pct}%` })),
    { pct: null, label: 'No limit' },
  ];
  return (
    <Menu align="end" trigger={trigger}>
      <MenuLabel>
        {row.name} · {item?.label}
      </MenuLabel>
      {limits.map((l) => (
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
