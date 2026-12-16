// The one native client of the app: the clusters it joined, and the connection to the picked one.
import { Link } from '#link';
import { Clusters } from '#src/clusters.ts';
import { leaveNow, phonePort } from '#src/port.ts';
import { transportOver } from '#src/transport.ts';

/** Where the answers a cluster's computer has not answered yet are kept. */
export const answersOf = (cluster: string) => `answers:${cluster}`;

export const clusters = new Clusters(Link, {
  switching: leaveNow,
  left: (id) => phonePort.kept.write(answersOf(id), undefined),
});
export const connect = transportOver(Link);
