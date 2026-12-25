// A device's update in progress, in place of its Update: the list row, its page head and its version note show the same button.
import { usePending } from '@handline/app-data';
import { Check, Clock } from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';
import type { UpdateMachine } from '#src/settings/data/clusterUpdate.ts';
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

const BOX = 'inline-flex h-7 shrink-0 items-center justify-center gap-2 rounded-md border px-3 text-sm font-medium [&>svg]:size-3.5';

/** A machine of the run that is not updating now, in the same box as Updating: waiting its turn, waiting to be online, or done. */
function RunBox({ machine }: { machine: UpdateMachine }) {
  const offline = machine.wait === 'offline';
  const tone = offline ? 'border-border text-muted' : 'border-accent/40 text-accent';
  return (
    <span className={`${BOX} ${tone}`} onClick={(e) => e.stopPropagation()}>
      <Clock />
      <span className="min-w-24 text-center">{offline ? 'When online' : 'Waiting'}</span>
    </span>
  );
}

/** A device that follows the main by itself, in the same box as the run's, though no run is going. */
export function AfterMainBox({ title }: { title: string }) {
  return (
    <span className={`${BOX} border-border text-muted`} title={title} onClick={(e) => e.stopPropagation()}>
      <Clock />
      <span className="min-w-24 text-center">Waiting</span>
    </span>
  );
}

/** Updating, with its share as a fill when known, while `row` updates; else `children` (its Update, or nothing). While `machine`, a
 * machine of the update run (clusterUpdate.ts), it shows where it stands in the run: updating, next, when online, or Updated. When the
 * update ends with no Update to offer (`offer`), the button fades out where it stood. */
export function DeviceUpdate({
  row,
  offer,
  machine,
  children,
}: {
  row: DeviceRow;
  offer: boolean;
  machine?: UpdateMachine;
  children: ReactNode;
}) {
  const own = useDeviceUpdating(row);
  const moving = !!machine && !machine.done && !machine.wait && (!!machine.main || machine.share !== undefined);
  const on = own.on || moving;
  const share = own.share ?? (moving ? machine.share : undefined);
  const shown = on || !!machine;
  const [was, setWas] = useState(shown);
  const [leaving, setLeaving] = useState(false);
  if (was !== shown) {
    setWas(shown);
    setLeaving(!shown && !offer);
  }
  useEffect(() => {
    if (!leaving) return;
    const t = setTimeout(() => setLeaving(false), FADE_MS);
    return () => clearTimeout(t);
  }, [leaving]);
  if (!shown && !leaving) return children;
  if (!on && machine && !machine.done) return <RunBox machine={machine} />;
  return (
    <Button
      icon={machine?.done && !on ? <Check /> : <Spinner />}
      progress={machine?.done && !on ? 1 : share}
      aria-live="polite"
      className={`transition-opacity duration-700 ${leaving ? 'opacity-0' : ''}`}
      onClick={(e) => e.stopPropagation()}
    >
      <span className="min-w-24 text-center tabular-nums">
        {machine?.done && !on ? 'Updated' : own.restarting ? 'Restarting' : updatingLabel('Updating', share)}
      </span>
    </Button>
  );
}
