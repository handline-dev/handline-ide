import type { LaterAt } from '@handline/app-core';
import { useFeed, useRead } from '@handline/app-data';
import type { RequestsViewRow } from '@handline/client';
import { useSyncExternalStore } from 'react';

/** How many decisions the Decided section reads; Show more asks for ten more, for every cluster at once. */
let decidedLimit = 10;
const subs = new Set<() => void>();
export const showMoreDecided = () => {
  decidedLimit = Math.min(200, decidedLimit + 10);
  for (const f of subs) f();
};
const useDecidedLimit = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => subs.delete(f)),
    () => decidedLimit,
  );

/** The founder's requests as the daemon lays them out, in one read: their turn, rows put off, and what they decided. `count` is the
 * daemon's count, alerts included (the Requests row leaves them out). */
export function useRequests() {
  // The daemon's notices and the founder's turns arrive as for_you events, which keep this read current.
  useFeed('for_you', true);
  const view = useRead('requests.view', { decided_limit: useDecidedLimit() });
  const v = view.data;
  return {
    loaded: !!v,
    failed: view.isError,
    turn: v?.turn ?? [],
    /** Rows put off for later, each with when it comes back. */
    later: (v?.later ?? []).map((p) => ({ p, at: p.later as LaterAt })),
    decided: v?.decided ?? [],
    decidedMore: v?.decided_more ?? false,
    count: v?.counts.turn ?? 0,
    /** Finished requests the founder has not opened since they ended: the Requests row's dot. */
    unseen: v?.counts.unseen_results ?? 0,
  };
}

export type ViewRow = RequestsViewRow;
