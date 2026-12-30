// Later on a task's own page: its rows in Requests put off or brought back from there.
import { taskLater } from '@handline/app-core/requests';
import { laterWhen } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { useAllRequests } from '#src/requests/shared.tsx';

/** `state`: what the task's chip reads while it is put off, "Later · Dec 20"; null while it waits. `put` takes when it comes
 * back. */
export type TaskLater = { state: string | null; put: (until: string) => void };

/** Later for a task of the cluster this is drawn in; null when it has no row that can be put off. */
export function useTaskLater(task: number): TaskLater | null {
  const here = useCluster();
  const all = useAllRequests();
  const act = useRowActions();
  const now = useNow();
  const data = all?.find((a) => a.cluster === here)?.data;
  if (!data) return null;
  const { keys, at } = taskLater(task, data.turn, data.later);
  if (!keys.length) return null;
  const rows = keys.map((key) => ({ keys: [key], later: key }));
  return { state: at && `Later · ${laterWhen(at, now)}`, put: (until) => void act.later(rows, until) };
}
