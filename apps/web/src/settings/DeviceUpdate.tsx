// A device's update in progress, in place of its Update: its page head and its version note show the same button; the list says it in words.
import { usePending } from '@handline/app-data';
import { type ReactNode, useEffect, useState } from 'react';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { ownShare, updatingLabel, useShellUpdate } from '#src/sidebar/UpdateButton.tsx';

const FADE_MS = 700;

/** Whether `row` is updating: its Update is on its way, node.status says so, or this Mac's own app is at its update. */
export function useDeviceUpdating(row: DeviceRow): { on: boolean; share: number | undefined; restarting: boolean } {
  const sent = usePending('device.update').some((p) => p.device === row.id);
  const shellUpdate = useShellUpdate();
  const own = row.here && shellUpdate?.phase === 'preparing';
  const node = row.node?.updating;
  const restarting = own && shellUpdate?.step === 'Restarting';
  return { on: own || !!node || sent, share: own ? ownShare(shellUpdate) : node?.fraction, restarting };
}

/** Updating, with its share as a fill when known, while `row` updates; else `children` (its Update, or nothing). When the update ends
 * with no Update to offer (`offer`), the button fades out where it stood. */
export function DeviceUpdate({ row, offer, children }: { row: DeviceRow; offer: boolean; children: ReactNode }) {
  const { on, share, restarting } = useDeviceUpdating(row);
  const [was, setWas] = useState(on);
  const [leaving, setLeaving] = useState(false);
  if (was !== on) {
    setWas(on);
    setLeaving(!on && !offer);
  }
  useEffect(() => {
    if (!leaving) return;
    const t = setTimeout(() => setLeaving(false), FADE_MS);
    return () => clearTimeout(t);
  }, [leaving]);
  if (!on && !leaving) return children;
  return (
    <Button
      icon={<Spinner />}
      progress={share}
      aria-live="polite"
      className={`transition-opacity duration-700 ${leaving ? 'opacity-0' : ''}`}
      onClick={(e) => e.stopPropagation()}
    >
      <span className="min-w-24 text-center tabular-nums">{restarting ? 'Restarting' : updatingLabel('Updating', share)}</span>
    </Button>
  );
}
