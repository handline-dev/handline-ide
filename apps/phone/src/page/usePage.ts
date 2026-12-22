import { machineOf } from '@handline/app-core/shared';
import { useAgents, useRead, useStatus } from '@handline/app-data';
import { useClusterId } from '#src/shell/clusterId.ts';
import { usePhoneNetwork } from '#src/shell/session.ts';

/** Where an agent's localhost pages are: its machine, whether this connection may open them, and the connection the view dials. */
export function usePage(agent: string) {
  const cluster = useClusterId();
  const { way, connection } = usePhoneNetwork(cluster);
  const agents = useAgents().data?.agents;
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const relayPages = useStatus().data?.relay_pages === true;
  const machine = machineOf(agent, agents, nodes);
  return {
    machine,
    connection,
    /** The route is the relay and the plan has no relay pages: only the same network opens it. */
    sameNetworkOnly: way === 'relay' && !relayPages,
    /** A connection is there, the machine is known and online (the daemon answers 503 for an offline runner), and the route may carry a page. */
    openable: connection !== null && machine !== null && !machine.offline && (way !== 'relay' || relayPages),
  };
}
