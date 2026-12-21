// A page's way of showing (a filter, a fold, what it compares against) is held in memory under its view, what its tab shows: going to
// another page and back opens it in a new tab, so state kept by tab id would start fresh. A reload starts it fresh. What a Markdown
// or Web tab keeps in storage goes with its tab.
import { KeptScope, setKeptStorage, sweepKept } from '@handline/app-react';
import { tabIn } from '#src/connection/clusters.tsx';
import { names, read, write } from '#src/persist/kv.ts';
import { laidTrees } from '#src/persist/laid.ts';
import { mountKey } from '#src/layout/address.ts';
import { panes, type Node } from '#src/layout/tree.ts';
import { dropWebPages, webPageTabs } from '#src/tools/webPages.tsx';
import { sweep, webAgents } from '#src/tools/webAgents.ts';

/** The view a page is drawn in (viewOf), or the name a container without a tab gives: the scope useKept holds values in. */
export const TabId = KeptScope;
/** The scopes of the containers that are always drawn, which no tab shows: Settings and the town. */
export const CONTAINERS = ['settings', 'town'];
setKeptStorage({ read, write });

/** A tab's view: its cluster and what it shows, whichever row or part of it its address names; an Empty tab's, its id. */
export function viewOf(tab: { id: string; opens?: string } | undefined, cluster: string): string | null {
  if (!tab) return null;
  return tab.opens ? `${cluster}|${mountKey(tab.opens)}` : tab.id;
}

/** The names that belong to a tab not among `tabs`. */
export function strayTabNames(kept: string[], tabs: ReadonlySet<string>): string[] {
  return kept.filter((n) => {
    const id = /^tab\/(?<id>[^/]+)\//.exec(n)?.groups?.id;
    return id !== undefined && !tabs.has(id);
  });
}

/** Every tab id in `layouts`, with the pages each can go back and forward to, sorted, as one string: what a sweep depends on, so one runs only when it changes. */
export const tabIds = (layouts: Node[]) =>
  layouts
    .flatMap((l) => panes(l).flatMap((p) => p.tabs.flatMap((t) => [t, ...(t.past ?? []), ...(t.ahead ?? [])].map((x) => x.id))))
    .sort()
    .join(' ');

/** Every tab in `layouts` by its id and by its view, named as it is drawn (viewOf): the views a secret kept by useKept may stay for. */
export const tabViews = (layouts: Node[]) =>
  new Set(
    layouts.flatMap((l) =>
      panes(l).flatMap((p) =>
        p.tabs.flatMap((t) => {
          const { tab, cluster } = tabIn(t);
          return [t.id, viewOf(tab, cluster)!];
        }),
      ),
    ),
  );

/** Drops what a Markdown or Web tab keeps in storage (persist/kv.ts) for tabs not among `laid`. A Web tab kept for an agent is in no
 * layout yet, and one closed while an agent holds it goes on in the background (the status bar's Background lists it); the rest the
 * person closed. */
export function sweepTabState(laid: ReadonlySet<string>, views: ReadonlySet<string> = laid) {
  sweepKept(new Set([...views, ...CONTAINERS]));
  const { state, keep } = sweep(webAgents.get(), { laid, pages: webPageTabs() });
  webAgents.set(state);
  for (const n of strayTabNames(names('tab/'), keep)) write(n, undefined);
  dropWebPages(keep, { byPerson: true });
}

let swept: string | null = null;

/** Sweeps what no layout (persist/laid.ts) has, once their tab ids change. */
export function sweepLaid() {
  const ids = tabIds(laidTrees());
  if (ids === swept) return;
  swept = ids;
  const trees = laidTrees();
  sweepTabState(new Set(ids.split(' ')), tabViews(trees));
}
