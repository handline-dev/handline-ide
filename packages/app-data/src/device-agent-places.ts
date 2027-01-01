import { useStore } from '@handline/app-react';
import { useQueries, type Query } from '@tanstack/react-query';
import type { Methods } from '@handline/client';
import { useData, useFeed, useServes } from '#src/data-context.ts';
import { keyOf } from '#src/reads.ts';

/** The device choices and move state of the sessions visible on a device. */
export function useDeviceAgentPlaces(agents: readonly string[]) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('agent.places');
  useFeed('agents', served);
  const reads = useQueries({
    queries: agents.map((agent) => ({
      queryKey: keyOf(daemon, 'agent.places', { agent }),
      queryFn: () => store.client.call('agent.places', { agent }),
      enabled: served && open,
      staleTime: Infinity,
      refetchInterval: (query: Query<Methods['agent.places']['result']>) =>
        query.state.data?.last_action?.state === 'running' ? 1000 : 10000,
    })),
  });
  return {
    places: new Map(agents.flatMap((agent, index) => (reads[index]?.data ? [[agent, reads[index].data] as const] : []))),
    refresh: () => {
      for (const read of reads) void read.refetch();
    },
  };
}
