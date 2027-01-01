// The machine a web tab's localhost is: its agent's (where the agent's session is held, else its cluster's master). The shell decides
// whether that is this Mac (webRoute); the page only names the cluster and the node, and words a failed load on another machine.
import { useAgents, useRead, useSettings } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { machineOf } from '@handline/app-core/shared';
import { useCallback, useSyncExternalStore } from 'react';
import { useCluster, useJoined } from '#src/connection/clusters.tsx';
import { useMachines } from '#src/connection/PlaceWord.tsx';

/** Where a tab's agent runs: the cluster's id, the machine's node id and name, the master's name, and what is down. */
export type Machine = {
  cluster: string;
  node: string;
  name: string;
  /** The cluster's name, only when several clusters show. */
  clusterName: string;
  master: string;
  /** The cluster's master does not answer. */
  unreachable: boolean;
  /** The machine is silent (offline, or no link to it). */
  offline: boolean;
};

export { machineOf };

/** What a Machine says of its cluster, whichever machine it is. */
function useClusterFacts() {
  const cluster = useCluster();
  const several = useJoined().length > 0;
  const clusterName = useSettings().data?.values.cluster_name ?? '';
  const store = useStore();
  const subscribe = useCallback((cb: () => void) => store.subscribe(cb), [store]);
  const unreachable = useSyncExternalStore(subscribe, () => store.unreachable || store.conn === 'reconnecting');
  return { cluster, clusterName: several ? clusterName : '', unreachable };
}

/** The machine of the agent a tab was opened from, in the cluster the tab reads; null for a tab no agent opened, and until the
 * agents and the machines are read. */
export function useMachine(agent: string | null): Machine | null {
  const facts = useClusterFacts();
  const agents = useAgents().data?.agents;
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const m = agent ? machineOf(agent, agents, nodes) : null;
  return m ? { ...m, ...facts } : null;
}

/** A recorded server's machine when it is another than this Mac; null for this Mac's and for a tab with no recorded server;
 * undefined until its machine is known. */
export function useRecordedMachine(node: string | undefined): Machine | null | undefined {
  const facts = useClusterFacts();
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const machines = useMachines();
  const at = nodes.find((n) => n.id === node);
  if (!node || (at && machines.self(at.id))) return null;
  if (!at) return undefined;
  const master = nodes.find((n) => n.self)?.name ?? at.name;
  return { ...facts, node: at.id, name: at.name.split('.')[0] ?? at.name, master: master.split('.')[0] ?? master, offline: !at.online };
}
