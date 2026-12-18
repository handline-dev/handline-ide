// Later on a task's own page: its rows in Requests put off or brought back from there.
import { laterKey } from '@handline/app-core/requests';
import { type LaterAt, laterWhen } from '@handline/app-core/shared';
import type { PendingRequest } from '@handline/client';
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

/** The soonest of these to return at a time; none when each waits for a task. */
export function laterNext(all: readonly LaterAt[]): LaterAt | undefined {
  const timed = all.filter((l) => 'until' in l);
  return timed.sort((a, b) => Date.parse(a.until) - Date.parse(b.until))[0];
}

/** The rows of requests.view one task stands on that can be put off, and, when every one of them is, the soonest they return. A warning about
 * a task is not its turn. */
export function taskLater(task: number, turn: readonly PendingRequest[], later: readonly { p: PendingRequest; at: LaterAt }[]) {
  const keyOf = (p: PendingRequest) => (p.task === task && p.source !== 'machine' ? laterKey(p) : null);
  const waiting = turn.flatMap((p) => keyOf(p) ?? []);
  const off = later.filter((l) => keyOf(l.p));
  return {
    keys: [...waiting, ...off.flatMap((l) => keyOf(l.p) ?? [])],
    at: waiting.length || !off.length ? null : (laterNext(off.map((l) => l.at)) ?? off[0].at),
  };
}
