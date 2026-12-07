import type { DaemonClient } from '@handline/client';

/** A person's Update on the master's own Mac, put to its daemon as a cluster update (devices.update_all): true when it asked this
 * Mac's app to install, through app.update; false otherwise (no cluster to ask, or the master's own refused), and this app updates
 * alone, which says its own reason when it fails. */
export async function clusterPress(client: Pick<DaemonClient, 'call'>): Promise<boolean> {
  try {
    const r = await client.call('devices.update_all', {});
    return r.updated.some((u) => u.master);
  } catch {
    return false; // a daemon that serves no cluster
  }
}
