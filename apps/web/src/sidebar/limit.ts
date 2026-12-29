// What holds this Mac back now: the relay, its cellular data or Low Data Mode, as node.status says of this device's row.
import { useRead } from '@handline/app-data';
import { useDevices } from '#src/settings/data/devices.ts';

const MARKS = { cellular: 'Cellular data', low_data: 'Low Data Mode' } as const;

export type Limit = {
  /** The bar's words. */
  mark: string;
  /** This Mac's node id, where its setting is. */
  node: string;
  relayed: boolean;
  metered: keyof typeof MARKS | null;
  /** The metered network's limit holds: its setting is on. */
  capped: boolean;
  /** The main computer's name. */
  main: string;
  /** It takes others' work, so it has a copy to hold. */
  shared: boolean;
  /** The plan's relay carries agent pages and ports. */
  pages: boolean;
};

/** Null on the main computer, which nothing limits, and on a direct unmetered line. */
export function useLimit(): Limit | null {
  const { rows } = useDevices();
  const devices = useRead('devices.list', {}).data?.devices;
  const pages = useRead('daemon.status', {}).data?.relay_pages === true;
  const here = rows.find((r) => r.here);
  const node = here?.node;
  if (!here || !node) return null;
  const { relayed, metered = null } = node;
  if (!relayed && !metered) return null;
  const capped = !!metered && node.cellular_limit === true;
  // A metered network whose limit is off holds nothing: beside the relay it is left unsaid.
  const network = metered && (capped || !relayed) ? MARKS[metered] : null;
  return {
    mark: [relayed && 'Relay', network, (relayed || capped) && 'Limited'].filter(Boolean).join(' · '),
    node: node.id,
    relayed: !!relayed,
    metered,
    capped,
    main: rows.find((r) => r.master)?.name ?? 'the main computer',
    shared: devices?.find((d) => d.id === here.id)?.share_approval?.state === 'approved',
    pages,
  };
}
