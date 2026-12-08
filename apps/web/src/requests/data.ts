import type { LaterAt } from '@handline/app-core/requests';
import { useData, useFeed, useRead } from '@handline/app-data';
import type { RequestsDecision, RequestsViewRow } from '@handline/client';
import { useAllHeld, verdictKey, type Held } from '#src/ui/held.ts';
import { noNeeds, type ByNeed } from '#src/requests/words.ts';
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
    (f) => {
      subs.add(f);
      return () => subs.delete(f);
    },
    () => decidedLimit,
  );

/** The founder's requests as the daemon lays them out, in one read: their turn, the machine's alerts, rows put off, and what they
 * decided. `count`, `by` and `workspaces` are the daemon's counts of the turn, less a verdict held for Undo. */
export function useRequests() {
  // The daemon's notices and the founder's turns arrive as for_you events, which keep this read current.
  useFeed('for_you');
  const view = useRead('requests.view', { decided_limit: useDecidedLimit() }, { keepRows: true });
  const v = view.data;
  // A verdict held for Undo is not sent yet; its row shows as decided now, as the task's card does.
  const { daemon } = useData();
  const allHeld = useAllHeld();
  const heldOf = (p: RequestsViewRow) => (p.task == null ? undefined : allHeld.get(verdictKey(daemon, p.task)));
  const rows = v?.turn ?? [];
  const turn = rows.filter((p) => !heldOf(p));
  const given = rows.flatMap((p) => {
    const h = heldOf(p);
    return h ? [decision(p, h)] : [];
  });
  const by: ByNeed = { ...noNeeds(), ...v?.counts.by };
  for (const p of rows) if (heldOf(p) && p.need && p.need !== 'alert') by[p.need] -= 1;
  const workspaces: Record<string, number> = { ...v?.counts.workspaces };
  for (const p of rows) if (heldOf(p) && p.workspace && workspaces[p.workspace]) workspaces[p.workspace] -= 1;
  return {
    loaded: !!v,
    failed: view.isError,
    retry: view.refetch,
    turn,
    /** Rows about the machine, not questions to the founder: the bar's Alerts. */
    alerts: v?.alerts ?? [],
    /** Rows put off for later, each with when it comes back. */
    later: (v?.later ?? []).map((p) => ({ p, at: p.later as LaterAt })),
    decided: [...given, ...(v?.decided ?? [])],
    decidedMore: v?.decided_more ?? false,
    count: (v?.counts.turn ?? 0) - given.length,
    by,
    /** `count` by workspace key; a workspace missing has none. */
    workspaces,
    /** Rows with something the founder has not opened: the Requests row's dot. */
    unseen: v?.counts.new ?? 0,
  };
}

const decision = (p: RequestsViewRow, h: Held): RequestsDecision => ({
  kind: 'task',
  at: h.at,
  task: {
    id: p.task ?? 0,
    title: p.title,
    to: p.agent ?? '',
    state: p.state ?? 'doing',
    decided: { at: h.at, ask: p.ask ?? '', answer: h.value === 'ok' ? 'Approved' : 'Sent back' },
  },
  proposal: null,
  warning: null,
  new: false,
});

export type ViewRow = RequestsViewRow;
