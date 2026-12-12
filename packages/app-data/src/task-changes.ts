// Each task change heard while a screen is open, with the history rows that made it: the newest change of the task, all rows
// written at that moment. A chat draws them as the agent's task card.
import type { HistoryRow, Task } from '@handline/client';
import { useStore } from '@handline/app-react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useEffectEvent } from 'react';
import { useData } from '#src/provider.ts';
import { qk } from '#src/reads.ts';

export function useTaskChanges(take: (task: Task, rows: HistoryRow[]) => void): void {
  const { client } = useStore();
  const took = useEffectEvent(take);
  useEffect(
    () =>
      client.onEvent((e) => {
        if (e.type !== 'task.changed') return;
        const t = e.data as unknown as Task;
        void client.call('task.history', { task: t.id }).then(({ rows }) => {
          const at = rows[0]?.at;
          if (at)
            took(
              t,
              rows.filter((r) => r.at === at),
            );
        });
      }),
    [client],
  );
}

const NONE: never[] = [];

/** What `agent` made of tasks while this page is open, one `make` of each change it made, kept in its cluster's cache so it stays across
 *  chat switches and stays apart from another cluster's agent of the same name. */
export function useTaskMade<T extends { key: string }>(agent: string, make: (task: Task, rows: HistoryRow[]) => T | null): T[] {
  const qc = useQueryClient();
  const { daemon } = useData();
  useTaskChanges((t, rows) => {
    const by = rows[0]?.by;
    const ev = by ? make(t, rows) : null;
    if (!by || !ev) return;
    qc.setQueryData<T[]>(qk.taskMade(daemon, by), (list = []) => (list.some((x) => x.key === ev.key) ? list : [...list, ev]));
  });
  return useQuery({
    queryKey: qk.taskMade(daemon, agent),
    queryFn: () => qc.getQueryData<T[]>(qk.taskMade(daemon, agent)) ?? NONE,
    staleTime: Infinity,
    gcTime: Infinity,
    initialData: NONE,
  }).data;
}
