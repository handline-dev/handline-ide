// The one Update of Settings > General and Devices: what this person's press updates, and the words beside it.
import { useHello } from '@handline/app-react';
import { hasUpdate, useDevices } from '#src/settings/data/devices.ts';
import type { ClusterUpdateStep } from '#src/settings/data/clusterUpdate.ts';
import { heldBack, useOwnerUpdate } from '#src/settings/data/ownerUpdate.ts';

export type UpdateOffer = {
  /** The line beside the button. */
  text: string;
} & ({ label: string; press: () => void } | { label?: undefined; press?: undefined });

const plain = (version: string) => version.split('+')[0] ?? version;
const offered = (version: string, press: () => void): UpdateOffer => ({
  text: `${version} available`,
  label: `Update to ${version}`,
  press,
});

/** Null when there is nothing to say; with no press, the version waits for another person's device. */
export function useUpdateOffer(step: ClusterUpdateStep | undefined): UpdateOffer | null {
  const q = useDevices();
  const me = useHello()?.caller.key ?? null;
  const own = useOwnerUpdate(step);
  if (own.offer) return offered(own.offer.version, own.press);
  const here = q.rows.find((r) => r.here);
  const takes = !!here?.online && here.mayUpdate && hasUpdate(here);
  if (here && takes && !here.node?.updating) {
    // The write's own notice says why it failed, with Try again.
    return offered(plain(here.node?.update_to ?? ''), () => void Promise.allSettled([q.update(here)]));
  }
  const held = heldBack(q.rows, me);
  return held && { text: `${held.version} comes after ${held.name} updates` };
}
