// A Mac's Share as its switch reads it, on its page and in the device list: what is set, where the owners' approval stands, and a turn.
import { useRead } from '@handline/app-data';
import { refused } from '#src/settings/DeviceControls.tsx';
import { askShare } from '#src/settings/ShareWindow.tsx';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';

export function useShare(row: DeviceRow) {
  const node = row.node!.id;
  const item = useRead('settings.list', { device: node }).data?.settings.find((s) => s.key === 'share');
  const approval = useRead('devices.list', {}).data?.devices.find((d) => d.id === row.id)?.share_approval;
  const set = useSetOne(node);
  const on = (item?.value ?? item?.default ?? 'off') !== 'off';
  const waiting = approval?.state === 'waiting';
  // An ask not yet answered has copied nothing: taking it back needs no window.
  const turn = (next: boolean) =>
    !next && waiting ? void set.setAsync('share', 'off', { device: node }).catch(refused) : void askShare(row.id, { on: next });
  return { on, approval, waiting, disabled: !item || set.isPending, turn };
}
