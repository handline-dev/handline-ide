// Links the person opens in a new tab from a web tab's right-click menu: the shell sees the pick in the page, and the tab, which can
// open tabs, carries it out.
type Open = { tab: string; url: string };
const listeners = new Set<(o: Open) => void>();

export const linkOpens = {
  emit(o: Open) {
    for (const f of listeners) f(o);
  },
  /** Calls back with each link opened from `tab`'s page; the answer stops it. */
  on(tab: string, f: (url: string) => void): () => void {
    const mine = (o: Open) => o.tab === tab && f(o.url);
    listeners.add(mine);
    return () => void listeners.delete(mine);
  },
};
