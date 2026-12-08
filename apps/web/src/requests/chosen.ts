// The Requests row shown beside the list. Its key is in the tab's address (requests/<key>), so choosing one is a Back step; what the key
// cannot carry (the task of a row that left the list, an answered offer) is kept with the tab for the rows chosen lately.
import { useContext } from 'react';
import { requestsOf } from '#src/layout/address.ts';
import { TabRoute } from '#src/layout/openTab.tsx';
import { useTabState } from '#src/persist/tabState.ts';
import type { DecidedWarning } from '#src/requests/DecidedRows.tsx';

export type Chosen = {
  key: string;
  at: number;
  task: number | null;
  proposal?: number;
  offer?: { agent: string; work: string };
  /** A step-down offer chosen in Decided, as the founder answered it. */
  answered?: DecidedWarning;
  cluster: string;
};
type Kept = { first: Chosen | null; rows: Chosen[] };

const KEEP = 20;
const OPEN = true;

/** `rows` with `c` first, at most KEEP. */
export const keep = (rows: Chosen[], c: Chosen) => [c, ...rows.filter((x) => x.key !== c.key)].slice(0, KEEP);

/** The chosen row for address key `routed` (null: the bare tab, which shows the first row it showed). */
export function chosenFor(kept: Kept, routed: string | null, { routes }: { routes: boolean }): Chosen | null {
  if (!routes) return kept.rows[0] ?? kept.first;
  if (routed === null) return kept.first;
  return kept.rows.find((x) => x.key === routed) ?? { key: routed, at: kept.first?.at ?? 0, task: null, cluster: '' };
}

export function useChosen(routed: string | null) {
  const route = useContext(TabRoute);
  const [kept, setKept] = useTabState<Kept>('chosen-rows', { first: null, rows: [] });
  // Without an address (a Town window), whether a narrow pane shows the chosen row in the list's place is kept with the tab.
  const [opened, setOpened] = useTabState('row-open', !OPEN);
  return {
    /** A row was chosen: a pane too narrow for both shows it in the list's place. */
    open: route ? routed !== null : opened,
    /** Back to the list. */
    close: () => (route ? route(requestsOf(null)) : setOpened(!OPEN)),
    chosen: chosenFor(kept, routed, { routes: !!route }),
    /** A row the person chose: a step Back returns from. */
    choose: (c: Chosen) => {
      setKept((k) => ({ ...k, rows: keep(k.rows, c) }));
      setOpened(OPEN);
      route?.(requestsOf(c.key));
    },
    /** The row the bare tab shows before one is chosen. */
    showFirst: (c: Chosen) => setKept((k) => ({ ...k, first: c })),
  };
}
