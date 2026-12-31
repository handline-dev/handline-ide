// The choices of a device's CPU limit, opened from its row in the sidebar's list and from its page.
import type { ReactElement } from 'react';
import { refused } from '#src/settings/DeviceControls.tsx';
import { cpuLimitOf, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';
import { Menu, MenuItem, MenuLabel } from '#src/ui/Menu.tsx';
import { useSettingItem } from '#src/settings/data/settingItem.ts';

export function CpuMenu({ row, q, trigger }: { row: DeviceRow; q: ReturnType<typeof useDevices>; trigger: ReactElement }) {
  const limit = cpuLimitOf(row);
  const { item } = useSettingItem('cpu_limit_pct', { device: row.node?.id ?? '' });
  return (
    <Menu align="end" trigger={trigger}>
      <MenuLabel>
        {row.name} · {item?.label}
      </MenuLabel>
      {(item?.choices ?? []).map(Number).map((pct) => (
        <MenuItem
          key={pct}
          checked={pct === limit}
          disabled={!row.may.includes('switch')}
          onClick={() => void q.setCpuLimit(row, pct).catch(refused)}
        >
          <span className="flex items-center gap-2">
            {pct}%{pct === item?.default && <span className="text-xs text-muted">Default</span>}
          </span>
        </MenuItem>
      ))}
    </Menu>
  );
}
