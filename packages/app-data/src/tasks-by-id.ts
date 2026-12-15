// Tasks read by number, for a screen whose list of them grows (a chat's task cards as its older pages land).
import { useState } from 'react';
import { useQueries, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import type { Task } from '@handline/client';
import { useData, useFeed, useServes } from '#src/provider.ts';
import { SNAPSHOT_STALE_MS } from '#src/read.ts';
import { keyOf, qk } from '#src/reads.ts';

/** The most numbers one tasks.list takes; it refuses more. */
export const IDS_PER_READ = 200;

/** `ids` as reads of at most IDS_PER_READ: those asked before stay as they were asked, so numbers that come later are read alone. */
export function idBatches(asked: number[][], ids: number[]): number[][] {
  const known = new Set(asked.flat());
  const fresh = [...new Set(ids)].filter((id) => !known.has(id));
  if (!fresh.length) return asked;
  const out = [...asked];
  for (let i = 0; i < fresh.length; i += IDS_PER_READ) out.push(fresh.slice(i, i + IDS_PER_READ));
  return out;
}

/** The reads of some of `ids` the cache holds an answer to, so a chat opened again draws from them at once. */
export function cachedBatches(qc: QueryClient, daemon: string, ids: number[]): number[][] {
  const left = new Set(ids);
  return qc
    .getQueryCache()
    .findAll({ queryKey: qk.tasks(daemon) })
    .flatMap((q) => {
      const params = (q.queryKey[3] ?? {}) as { ids?: number[] };
      const batch = params.ids;
      if (!batch || Object.keys(params).length > 1 || q.state.data === undefined || !batch.some((id) => left.has(id))) return [];
      for (const id of batch) left.delete(id);
      return [batch];
    });
}

/** The tasks numbered `ids`, kept current by the tasks feed; `ready` once every read has answered or failed. */
export function useTasksById(ids: number[]): { items: Task[]; ready: boolean } {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('tasks.list');
  useFeed('tasks', served);
  const qc = useQueryClient();
  const [asked, setAsked] = useState(() => cachedBatches(qc, daemon, ids));
  const batches = idBatches(asked, ids);
  if (batches !== asked) setAsked(batches);
  return useQueries({
    queries: batches.map((batch) => ({
      queryKey: keyOf(daemon, 'tasks.list', { ids: batch }),
      queryFn: () => store.client.call('tasks.list', { ids: batch }),
      enabled: served && open,
      staleTime: Infinity,
      // A read that failed is asked again while its rows show: nothing else would, as its numbers never change.
      refetchInterval: (q: { state: { status: string } }) => (q.state.status === 'error' ? SNAPSHOT_STALE_MS : false),
    })),
    combine,
  });
}
const combine = (reads: { data?: { items: Task[] }; isPending: boolean }[]) => ({
  items: reads.flatMap((r) => r.data?.items ?? []),
  ready: reads.every((r) => !r.isPending),
});
