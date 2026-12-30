// A device's update in progress, which the list and its page say in words.
import { usePending } from '@handline/app-data';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { useShellUpdateValue } from '#src/shell-values.ts';
import { nodePastDownload, ownShare, pastDownload, useShellUpdate } from '#src/sidebar/UpdateButton.tsx';

/** Whether `row` is updating: its Update is on its way, node.status says so, or this Mac's own app is at its update. Once this Mac's app
 * runs the new version, node.status's last word of it is old. */
export function useDeviceUpdating(row: DeviceRow): { on: boolean; share: number | undefined; restarting: boolean } {
  const sent = usePending('device.update').some((p) => p.device === row.id);
  const shellUpdate = useShellUpdate();
  const own = row.here && shellUpdate?.phase === 'preparing';
  const arrived = !!useShellUpdateValue()?.updated && row.here;
  const node = arrived ? undefined : row.node?.updating;
  const restarting = own ? pastDownload(shellUpdate) : nodePastDownload(node);
  // A restart says no share: the download is over, so it is the whole of it.
  const share = restarting ? 1 : own ? ownShare(shellUpdate) : node?.fraction;
  return { on: own || !!node || sent, share, restarting };
}
