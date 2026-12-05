// The least size a pane is drawn at (Settings > General), kept per browser, and whether a pane on screen has room to split.
import { read, write } from '#src/persist/kv.ts';
import { createStore } from '#src/persist/store.ts';
import { useEffect, type RefObject } from 'react';
import { canSplit, minOf, type Edge, type Node, type Size } from '#src/layout/tree.ts';
import { shell } from '#src/shell.ts';
import { useSize } from '#src/ui/useSize.ts';

const KEY = 'pane-min';
export const PANE_MIN: Size = { w: 320, h: 200 };

export const paneMin = createStore<Size>({ ...PANE_MIN, ...read<Partial<Size>>(KEY, {}) });
export function setPaneMin(m: Size) {
  paneMin.set(m);
  write(KEY, m);
}

/** Pane `id`'s size on screen, or null when it is not drawn. */
export function paneSize(id: string): Size | null {
  const el = document.querySelector(`[data-pane="${CSS.escape(id)}"]`);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return { w: r.width, h: r.height };
}

/** Whether pane `id` has room for a new pane at `edge`; one not drawn is not held back. */
export function fitsOnScreen(id: string, edge: Edge | 'four'): boolean {
  const s = paneSize(id);
  return !s || canSplit(s, edge, paneMin.get());
}

/** Keeps the desktop window from getting smaller than `root`'s panes at their minimum plus what is around `area` (the sidebar, the
 *  title bar). A plain browser has no such control: there the panes shrink. */
export function useWindowMin(root: Node, area: RefObject<HTMLElement | null>, { on }: { on: boolean }) {
  const min = paneMin.useValue();
  const need = minOf(root, min);
  const box = useSize(area, (el) => ({ w: el.offsetWidth, h: el.offsetHeight }), null as Size | null);
  // In window px: the page's px times its zoom. A zoom change resizes `area` in page px, so this runs again.
  const zoom = shell()?.zoom?.() ?? 1;
  const width = box && Math.ceil((innerWidth - box.w + need.w) * zoom);
  const height = box && Math.ceil((innerHeight - box.h + need.h) * zoom);
  useEffect(() => {
    const send = shell()?.minSize;
    if (!on || !send || width === null || height === null) return;
    void send({ width, height });
    return () => void send({ width: 0, height: 0 });
  }, [on, width, height]);
}
