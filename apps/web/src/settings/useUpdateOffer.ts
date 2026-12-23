// The one Update of Settings > General: what this person's press updates from here, and the words beside it.
import { useHello } from '@handline/app-react';
import { hasUpdate, useDevices } from '#src/settings/data/devices.ts';
import type { ClusterUpdateStep } from '#src/settings/data/clusterUpdate.ts';
import { useOwnerUpdate } from '#src/settings/data/ownerUpdate.ts';

export interface UpdateOffer {
  /** The line beside the button. */
  text: string;
  label: string;
  press: () => void;
}

const plain = (version: string) => version.split('+')[0] ?? version;

/** The owner's main updates first and this Mac after it; on the main, or as a member, only this Mac. Null when there is nothing to press. */
export function useUpdateOffer(step: ClusterUpdateStep | undefined): UpdateOffer | null {
  const q = useDevices();
  const owner = useHello()?.role === 'owner';
  const away = useOwnerUpdate(step);
  if (away.offer) return { text: `${away.offer.version} available`, label: 'Update main and this Mac', press: away.press };
  const here = q.rows.find((r) => r.here);
  const ready = !!here && here.online && here.mayUpdate;
  if (!here || !ready || !hasUpdate(here) || here.node?.updating) return null;
  // The write's own notice says why it failed, with Try again.
  const press = () => void Promise.allSettled([q.update(here)]);
  if (here.master || owner) return { text: `${plain(here.node?.update_to ?? '')} available`, label: 'Update', press };
  const main = q.rows.find((r) => r.master)?.node?.version;
  return { text: `Main runs ${plain(main ?? here.node?.update_to ?? '')}`, label: "Update to main's version", press };
}
