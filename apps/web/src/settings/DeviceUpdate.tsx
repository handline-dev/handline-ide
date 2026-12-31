// A device's update in progress, which the list and its page say in words.
import { usePending } from '@handline/app-data';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { useShellUpdateValue } from '#src/shell-values.ts';
import { useKeptStage } from '#src/settings/data/clusterUpdate.ts';
import { ASKED, further, nodeStage, shellStage, type Stage } from '#src/settings/data/updateStep.ts';
import { useShellUpdate } from '#src/sidebar/UpdateButton.tsx';

/** Whether `row` is updating and at which step: its Update is on its way, node.status says so, or this Mac's own app is at its update.
 * Once this Mac's app runs the new version, node.status's last word of it is old. */
export function useDeviceUpdating(row: DeviceRow): { on: boolean; phase?: Stage['phase']; share?: number } {
  const sent = usePending('device.update').some((p) => p.device === row.id);
  const shellUpdate = useShellUpdate();
  const kept = useKeptStage(row.id);
  const own = row.here ? shellStage(shellUpdate) : undefined;
  const arrived = !!useShellUpdateValue()?.updated && row.here;
  const node = arrived ? undefined : nodeStage(row.node?.updating);
  const now = own ?? node ?? (sent ? ASKED : undefined);
  return now ? { on: true, ...further(kept, now) } : { on: false };
}
