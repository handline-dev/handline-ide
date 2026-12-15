// The machine a web tab's localhost is: its agent's (where the agent's session is held, else its cluster's master). The shell decides
// whether that is this Mac (webRoute); the page only names the cluster and the node, and words a failed load on another machine.
import { useAgents, useRead, useSettings } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { useCallback, useSyncExternalStore } from 'react';
import { useCluster, useJoined } from '#src/connection/clusters.tsx';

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

type Node = { id: string; name: string; self?: boolean };

const short = (name: string) => name.split('.')[0] || name;

/** The agent's machine: the one its session is held on, else the master's own; null before the agents and the master are read. */
export function machineOf(agent: string, agents: readonly Pick<AgentView, 'key' | 'held_on'>[] | undefined, nodes: readonly Node[]) {
  const master = nodes.find((n) => n.self);
  if (!master || !agents) return null;
  const held = agents.find((a) => a.key === agent)?.held_on;
  return held
    ? { node: held.node, name: short(held.machine), master: short(master.name), offline: held.silent_since !== null }
    : { node: master.id, name: short(master.name), master: short(master.name), offline: false };
}

/** The machine of the agent a tab was opened from, in the cluster the tab reads; null for a tab no agent opened, and until the
 * agents and the machines are read. */
export function useMachine(agent: string | null): Machine | null {
  const cluster = useCluster();
  const several = useJoined().length > 0;
  const agents = useAgents().data?.agents;
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const clusterName = useSettings().data?.values.cluster_name ?? '';
  const store = useStore();
  const subscribe = useCallback((cb: () => void) => store.subscribe(cb), [store]);
  const unreachable = useSyncExternalStore(subscribe, () => store.unreachable || store.conn === 'reconnecting');
  const m = agent ? machineOf(agent, agents, nodes) : null;
  if (!m) return null;
  return { ...m, cluster, clusterName: several ? clusterName : '', unreachable };
}
