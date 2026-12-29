// The workspaces of the clusters this Mac joined (connection/clusters.tsx), as buildings beside this board's: each read in its own
// cluster, its keys and its people's carrying `@<cluster>/` in the town, and drawn inside that cluster again, as the sidebar opens its rows.
import { useAgents, useRead, useRequests } from '@handline/app-data';
import { useEffect, useMemo, type ReactNode } from 'react';
import { Across, InCluster, useCluster, useClusterName, useJoined, useOnline, type Of } from '#src/connection/clusters.tsx';
import { awayHouse, bareHouse } from '#src/town/awayKeys.ts';
import { townOf, type House } from '#src/town/model.ts';
import { ShownIn } from '#src/town/Windows.tsx';

/** A joined cluster as the town draws it: its name, whether it answers, and its buildings; `pending` while they are being read. */
export type Away = { cluster: string; name: string; online: boolean; houses: House[]; pending: boolean };

/** The cluster the subtree reads as the town draws it; none for this Mac's own. */
function useAway(now: number): Away | null {
  const cluster = useCluster();
  const j = useJoined().find((c) => c.id === cluster);
  const listed = useRead('workspaces.list', {});
  const all = useAgents();
  const [workspaces, agents] = [listed.data?.workspaces, all.data?.agents];
  // With the temps, which useAgents leaves out.
  const seats = useRead('agents.list', {}).data?.agents;
  const { turn, workspaces: counts } = useRequests();
  const said = useClusterName();
  const online = useOnline(j);
  if (!j) return null;
  const name = said?.name || j.name;
  if (!workspaces || !agents) {
    const pending = online && !listed.isError && !all.isError;
    return { cluster, name, online, houses: [], pending };
  }
  const houses = townOf({ workspaces, agents, seats, turn, counts, now }).houses.map((h) => awayHouse(h, cluster));
  return { cluster, name, online, houses, pending: false };
}

/** Reads every joined cluster in that cluster and hands up what the town draws of them, in the shell's order. */
export function JoinedTowns({ now, onChange }: { now: number; onChange: (away: Away[]) => void }) {
  const useHere = () => useAway(now);
  return (
    <Across hook={useHere} sig={(a) => a}>
      {(all) => <Put all={all} onChange={onChange} />}
    </Across>
  );
}

function Put({ all, onChange }: { all: Of<Away | null>[]; onChange: (away: Away[]) => void }) {
  useEffect(() => onChange(all.flatMap((o) => (o.data ? [o.data] : []))), [all, onChange]);
  return null;
}

/** Draws `children` with `house` as its cluster names it, in that cluster, the town's windows opening there; this board's as it is. */
export function InHouse({ house, children }: { house: House; children: (bare: House) => ReactNode }) {
  const bare = useMemo(() => bareHouse(house), [house]);
  if (!house.cluster) return children(house);
  return (
    <InCluster id={house.cluster}>
      <ShownIn cluster={house.cluster}>{children(bare)}</ShownIn>
    </InCluster>
  );
}
