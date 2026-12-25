// The Requests row shown beside the list. Its key is in the tab's address (requests/<key>), so choosing one is a Back step; what the key
// cannot carry (the task of a row that left the list) is kept with the tab for the rows chosen lately.
import { useContext } from 'react';
import { requestsOf } from '#src/layout/address.ts';
import { TabRoute } from '#src/layout/openTab.tsx';
import { useKept } from '@handline/app-react';

/** An agent's ask with no task: whose, which, and when it was asked. */
/** `title` and `ask` are what the row says, so the detail shows the same; `gone` is set once the row has left Your turn. */
export type AskedPrompt = { agent: string; id: string; at: string; title?: string; ask?: string | null; gone?: boolean };
export type Chosen = {
  key: string;
  at: number;
  task: number | null;
  proposal?: number;
  prompt?: AskedPrompt;
  cluster: string;
};
type Kept = { first: Chosen | null; rows: Chosen[] };

const KEEP = 20;
const OPEN = true;

/** `rows` with `c` first, at most KEEP. */
export const keep = (rows: Chosen[], c: Chosen) => [c, ...rows.filter((x) => x.key !== c.key)].slice(0, KEEP);

/** The chosen row for address key `routed` (null: the bare tab, which shows the first row it showed; so does a key this tab never kept,
 * until the list names it). */
export function chosenFor(kept: Kept, routed: string | null, { routes }: { routes: boolean }): Chosen | null {
  if (!routes) return kept.rows[0] ?? kept.first;
  if (routed === null) return kept.first;
  return kept.rows.find((x) => x.key === routed) ?? kept.first;
}

export function useChosen(routed: string | null) {
  const route = useContext(TabRoute);
  const [kept, setKept] = useKept<Kept>('chosen-rows', { first: null, rows: [] });
  // Without an address (a Town window), whether a narrow pane shows the chosen row in the list's place is kept with the tab.
  const [opened, setOpened] = useKept('row-open', !OPEN);
  return {
    /** A row was chosen: a pane too narrow for both shows it in the list's place. */
    open: route ? routed !== null : opened,
    /** Back to the list. */
    close: () => (route ? route(requestsOf(null)) : setOpened(!OPEN)),
    chosen: chosenFor(kept, routed, { routes: !!route }),
    /** The address names a row this tab never kept (opened from a link, the Town's board or a notice): what it is is not known yet. */
    unknown: !!route && routed !== null && !kept.rows.some((x) => x.key === routed),
    /** Keeps a row the address named, as it is in the list, so it stays shown once answered. */
    adopt: (c: Chosen) => setKept((k) => ({ ...k, rows: keep(k.rows, c) })),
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
