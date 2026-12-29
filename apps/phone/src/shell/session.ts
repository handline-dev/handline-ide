// The one native client of the app: the clusters it joined, and the connection to the picked one.
import { Link } from '#link';
import { useSyncExternalStore } from 'react';
import { Clusters } from '#src/clusters.ts';
import { leaveNow, phonePort } from '#src/port.ts';
import { transportOver } from '#src/transport.ts';

/** Where the answers a cluster's computer has not answered yet are kept. */
export const answersOf = (cluster: string) => `answers:${cluster}`;

export const clusters = new Clusters(Link, {
  switching: leaveNow,
  left: (id) => phonePort.kept.write(answersOf(id), undefined),
});
const transport = transportOver(Link);
export const { connect } = transport;

const subscribePath = (listen: () => void) => {
  const sub = Link.addListener('path', listen);
  return () => sub.remove();
};
const networkAvailable = () => Link.networkAvailable();

/** Raw path and route for the displayed cluster. The board's connection state says whether the Mac answered hello.
 *  `unreachable`: no address of the Mac answered the last dial and this phone has no relay. */
export function usePhoneNetwork(cluster: string) {
  const hasNetworkPath = useSyncExternalStore(subscribePath, networkAvailable);
  const route = useSyncExternalStore(transport.subscribe, transport.snapshot);
  const picked = route?.cluster === cluster ? route : null;
  const unreachable = useSyncExternalStore(transport.subscribe, transport.noWay) === cluster && hasNetworkPath !== false;
  return { hasNetworkPath, unreachable, way: picked?.way ?? null, connection: picked?.conn ?? null };
}
