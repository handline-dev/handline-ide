// Agents the daemon has stopped trying to run while tasks wait on them (rows of source stopped_agent): what waits on them, and Restart for one or all.
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { newOperationId } from '#src/send-ops.ts';
import { usePending, useWrite } from '#src/write.ts';

export type Stopped = NonNullable<RequestsViewRow['stopped_agent']>;

export const stoppedIn = (rows: readonly PendingRequest[]): Stopped[] => rows.flatMap((p) => (p as RequestsViewRow).stopped_agent ?? []);

/** How many tasks wait on all of them. */
export const stoppedWaits = (rows: readonly PendingRequest[]): number => stoppedIn(rows).reduce((n, s) => n + s.tasks.length, 0);

/** The restarts that failed, of `asked`; `again` asks only those. */
export interface NotRestarted {
  failed: { agent: string; error: unknown }[];
  asked: number;
  again: () => void;
}

/** The row leaves the list as soon as the start begins, so the press's own wait is all there is to show. A start that fails brings the
 * row back with the same `since`, its button ready again. `started` hears of those whose start was accepted. */
export function useRestartStopped(tell: (x: NotRestarted) => void, started?: (agents: string[]) => void) {
  const { mutateAsync: restart } = useWrite('session.restart', undefined, { inline: true });
  const pending = usePending('session.restart');
  const busy = (agent: string) => pending.some((w) => w.agent === agent);
  /** Restarts each agent once; those that failed are told together. */
  const run = async (agents: readonly string[]): Promise<void> => {
    const results = await Promise.allSettled(agents.map((agent) => restart({ agent, request_id: newOperationId() })));
    const failed = results.flatMap((r, i) => (r.status === 'rejected' ? [{ agent: agents[i], error: r.reason as unknown }] : []));
    if (failed.length < agents.length) started?.(agents.filter((_, i) => results[i].status === 'fulfilled'));
    if (failed.length) tell({ failed, asked: agents.length, again: () => void run(failed.map((x) => x.agent)) });
  };
  return { busy, run: (agents: readonly string[]) => void run(agents) };
}
