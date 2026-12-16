// What the shell sees in a web tab's page and the tab carries out: a link the person opens in a new tab from the page's right-click
// menu, a browser key the page left alone that asks for the tab's find bar or address bar, and the person's press or key in it.
type Listener<T> = (tab: string, v: T) => void;

function perTab<T>() {
  const listeners = new Set<Listener<T>>();
  return {
    emit(tab: string, v: T) {
      for (const f of listeners) f(tab, v);
    },
    /** Calls back with each one from `tab`'s page; the answer stops it. */
    on(tab: string, f: (v: T) => void): () => void {
      const mine: Listener<T> = (t, v) => t === tab && f(v);
      listeners.add(mine);
      return () => void listeners.delete(mine);
    },
  };
}

export const linkOpens = perTab<string>();
export const barKeys = perTab<'find' | 'address'>();
export const pagePresses = perTab<void>();
