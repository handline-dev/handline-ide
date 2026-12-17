// What the daemon's machine, each agent, Handline and the rest use now (load.get), for the status bar's list and the machine's page: one
// source, so both say the same. The daemon counts 100 for each core; here every CPU is a share of the machine.
import { useRead } from '@handline/app-data';
import { useEffect } from 'react';
import type { Methods } from '@handline/client';
import type { Use } from '#src/settings/data/deviceAgents.ts';

/** How often an open screen reads: about the daemon's own sampling. */
export const LOAD_EVERY_MS = 5000;

type Reply = NonNullable<Methods['load.get']['result']>;
export type Proc = Reply['processes'][number];
export type Part = Use & { top: readonly Proc[] };
export type Load = {
  /** The sum of the agents, Handline and the rest, so the rows add up to it. */
  total: Use;
  ramTotal: number;
  /** The total as whole percents, as node.status names them. */
  shares: { cpu_pct: number; mem_pct: number };
  /** Each agent with a process running, its helpers' counted in it. */
  agents: ReadonlyMap<string, Use>;
  processes: readonly Proc[];
  handline: Part;
  other: Part;
};

function loadOf(r: Reply): Load {
  const cores = Math.max(1, r.machine.cores);
  const ram = r.machine.ram_total_bytes;
  const share = <T extends Use>(u: T): T => ({ ...u, cpu_pct: u.cpu_pct / cores });
  const total = share(r.total);
  return {
    total,
    ramTotal: ram,
    shares: { cpu_pct: Math.round(total.cpu_pct), mem_pct: ram > 0 ? Math.round((100 * total.rss_bytes) / ram) : 0 },
    agents: new Map(r.agents.filter((a) => a.processes > 0).map((a) => [a.agent, share(a)])),
    processes: r.processes.map(share),
    handline: { ...share(r.handline), top: r.handline.top.map(share) },
    other: { ...share(r.other), top: r.other.top.map(share) },
  };
}

/** Undefined until read; with `fresh`, a reading kept from an earlier opening does not count. */
export function useLoad({ fresh = false }: { fresh?: boolean } = {}): Load | undefined {
  const q = useRead('load.get', {}, { refetchMs: LOAD_EVERY_MS });
  const { refetch } = q;
  // A reading under 30 s old is not read again on mount by itself.
  useEffect(() => {
    if (fresh) void refetch({ cancelRefetch: false });
  }, [fresh, refetch]);
  return q.data && (!fresh || q.isFetchedAfterMount) ? loadOf(q.data) : undefined;
}
