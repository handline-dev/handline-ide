// A view's own steps (the request shown beside the Requests list) in the browser's history, under the layout's entry (screenLayout.ts):
// `nav.views` holds each stepped view's value and `nav.seq` counts the steps, so a Back or Forward that lands on what is already on
// screen (a step of a tab closed since) is passed over, as a browser drops a closed tab's history.
export type Nav = { layout?: unknown; views?: Record<string, unknown>; seq?: number };
type Entry = { nav?: Nav; modal?: boolean } & Record<string, unknown>;

const entry = (): Entry => (history.state as Entry | null) ?? {};
/** The step the screen is on now. */
let at = entry().nav?.seq ?? 0;
const shown = new Map<string, (v: unknown) => void>();

/** The entry a move pushes: the views and a step count past the current one. A modal's mark stays on its own entry. */
export function pushed(nav: Nav): Entry {
  const { modal: _modal, ...kept } = entry();
  at += 1;
  return { ...kept, nav: { ...kept.nav, ...nav, seq: at } };
}

/** Pushes `key` going from `before` to `after`; the entry it leaves keeps `before`, so Back brings it again. */
export function stepView(key: string, before: unknown, after: unknown) {
  const now = entry();
  history.replaceState({ ...now, nav: { ...now.nav, views: { ...now.nav?.views, [key]: before } } }, '');
  history.pushState(pushed({ views: { ...entry().nav?.views, [key]: after } }), '');
}

/** While mounted, `set` takes the value a Back or Forward brings to `key`. */
export function onView(key: string, set: (v: unknown) => void) {
  shown.set(key, set);
  return () => {
    if (shown.get(key) === set) shown.delete(key);
  };
}

/** Restores an entry's views; whether a view on screen changed. `held` is each view's value now. */
export function restoreViews(nav: Nav, held: (key: string) => unknown, keep: (key: string, v: unknown) => void): boolean {
  let changed = false;
  for (const [key, v] of Object.entries(nav.views ?? {})) {
    if (JSON.stringify(held(key)) === JSON.stringify(v)) continue;
    keep(key, v);
    const set = shown.get(key);
    if (set) {
      set(v);
      changed = true;
    }
  }
  return changed;
}

/** After a Back or Forward to step `seq` that changed nothing on screen: goes on the same way. A modal's or the town's entry shares
 *  its step's count, so it is never passed over. */
export function landed(seq: number | undefined, { changed }: { changed: boolean }) {
  const from = at;
  at = seq ?? 0;
  if (changed || seq === undefined || seq === from) return;
  if (seq < from) history.back();
  else history.forward();
}
