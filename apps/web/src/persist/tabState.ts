// A page's way of showing (a filter, a fold, what it compares against) is held in memory under its view, what its tab shows: going to
// another page and back opens it in a new tab, so state kept by tab id would start fresh. A reload starts it fresh. What a Markdown
// or Web tab keeps in storage goes with its tab.
import { createContext, useContext, useState } from 'react';
import { names, write } from '#src/persist/kv.ts';
import { laidTrees } from '#src/persist/laid.ts';
import { panes, type Node } from '#src/layout/tree.ts';
import { dropWebPages, webPageTabs } from '#src/tools/webPages.tsx';
import { sweep, webAgents } from '#src/tools/webAgents.ts';

/** The view a page is drawn in (viewOf); none outside a tab, as in a popover or Settings. */
export const TabId = createContext<string | null>(null);

/** A tab's view: its cluster and what it shows; an Empty tab's, its id. */
export function viewOf(tab: { id: string; opens?: string } | undefined, cluster: string): string | null {
  if (!tab) return null;
  return tab.opens ? `${cluster}|${tab.opens}` : tab.id;
}

const HELD_MAX = 500;
const held = new Map<string, unknown>();
/** How many view values are held: for a leak check. */
export const heldCount = () => held.size;

function hold(key: string, value: unknown) {
  held.delete(key);
  held.set(key, value);
  if (held.size > HELD_MAX) held.delete(held.keys().next().value!);
}

/** useState held with the view it is drawn in, read when the view is drawn again; outside a tab, plain useState. */
export function useTabState<T>(name: string, fallback: T) {
  const view = useContext(TabId);
  const key = view && `${view}/${name}`;
  const [value, setValue] = useState<T>(() => {
    if (!key || !held.has(key)) return fallback;
    const v = held.get(key) as T;
    hold(key, v);
    return v;
  });
  const set = (next: T | ((v: T) => T)) =>
    setValue((v) => {
      const n = typeof next === 'function' ? (next as (v: T) => T)(v) : next;
      if (key) hold(key, n);
      return n;
    });
  return [value, set] as const;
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

/** Drops what a Markdown or Web tab keeps in storage (persist/kv.ts) for tabs not among `laid`. A Web tab kept for an agent is in no
 * layout yet, and one closed while an agent holds it goes on in the background (the status bar's Background lists it); the rest the
 * person closed. */
export function sweepTabState(laid: ReadonlySet<string>) {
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
  sweepTabState(new Set(ids.split(' ')));
}
