// A page's way of showing (a filter, a fold, what it compares against) is held in memory under its view, what its tab shows: going to
// another page and back opens it in a new tab, so state kept by tab id would start fresh. A reload starts it fresh. What a Markdown
// or Web tab keeps in storage goes with its tab.
import { createContext, useContext, useEffect, useState } from 'react';
import { onView, stepView } from '#src/persist/viewSteps.ts';
import { names, write } from '#src/persist/kv.ts';
import { panes, type Node } from '#src/layout/tree.ts';
import { dropWebPages } from '#src/tools/webPages.tsx';
import { webAgents } from '#src/tools/webAgents.ts';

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

/** A held view value, for a Back or Forward to compare and restore (viewSteps.ts). */
export const heldValue = (key: string) => held.get(key);
export const keepHeld = hold;

/** useState held with the view it is drawn in, read when the view is drawn again; outside a tab, plain useState. With `steps`, each
 *  change is a step Back and Forward walk, but one set `{ quiet: true }` (a default the view picks itself). */
export function useTabState<T>(name: string, fallback: T, opts: { steps?: boolean } = {}) {
  const view = useContext(TabId);
  const key = view && `${view}/${name}`;
  const [value, setValue] = useState<T>(() => {
    if (!key || !held.has(key)) return fallback;
    const v = held.get(key) as T;
    hold(key, v);
    return v;
  });
  const steps = !!opts.steps && !!key;
  useEffect(() => (steps ? onView(key, (v) => setValue(v as T)) : undefined), [steps, key]);
  const set = (next: T | ((v: T) => T), how: { quiet?: boolean } = {}) => {
    if (steps && !how.quiet) {
      const n = typeof next === 'function' ? (next as (v: T) => T)(value) : next;
      if (JSON.stringify(n) !== JSON.stringify(value)) stepView(key, value, n);
    }
    setValue((v) => {
      const n = typeof next === 'function' ? (next as (v: T) => T)(v) : next;
      if (key) hold(key, n);
      return n;
    });
  };
  return [value, set] as const;
}

/** The names that belong to a tab not among `tabs`. */
export function strayTabNames(kept: string[], tabs: ReadonlySet<string>): string[] {
  return kept.filter((n) => {
    const id = /^tab\/(?<id>[^/]+)\//.exec(n)?.groups?.id;
    return id !== undefined && !tabs.has(id);
  });
}

/** Every tab id in `layouts`, sorted, as one string: what a sweep depends on, so one runs only when it changes. */
export const tabIds = (layouts: Node[]) =>
  layouts
    .flatMap((l) => panes(l).flatMap((p) => p.tabs.map((t) => t.id)))
    .sort()
    .join(' ');

/** Drops what a Markdown or Web tab keeps in storage (persist/kv.ts) for tabs not among `tabs`. */
export function sweepTabState(laid: ReadonlySet<string>) {
  // A Web tab kept for an agent is in no layout yet, but its page and what it keeps go on; once laid, it is kept no more.
  const kept = webAgents.get().kept.map((k) => k.tab);
  for (const t of kept) if (laid.has(t)) webAgents.unkeep(t);
  const tabs = new Set([...laid, ...kept]);
  for (const n of strayTabNames(names('tab/'), tabs)) write(n, undefined);
  dropWebPages(tabs);
}
