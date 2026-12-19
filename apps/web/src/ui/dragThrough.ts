// While something is dragged over the app (a tab, a window's edge, a split), the web pages laid over it let the pointer through: a page
// the pointer crosses would take the drag and its focus, and a dragged tab drops on the places under the pages.

let tab = false;
let edge = false;
const heard = new Set<() => void>();
const tell = () => {
  for (const f of heard) f();
};

/** Whether the pages let the pointer through now. */
export const dragsThrough = () => tab || edge;

/** An edge or a split pressed by the pointer (`on`) or let go. Told at once, before the pointer's next move can reach a page. */
export function holdEdge(on: boolean) {
  edge = on;
  tell();
}

/** Follows tab drags and calls `f` on each change of an edge held; returns what stops it. */
export function onDragsThrough(f: () => void) {
  const on = () => (tab = true);
  // A drag that ends outside the window may send no dragend: the next press or leaving the window ends it.
  const off = () => (tab = false);
  const ons = [
    ['dragstart', on],
    ['dragend', off],
    ['drop', off],
    ['pointerdown', off],
    ['blur', off],
  ] as const;
  for (const [e, g] of ons) addEventListener(e, g, { capture: true });
  heard.add(f);
  return () => {
    heard.delete(f);
    for (const [e, g] of ons) removeEventListener(e, g, { capture: true });
  };
}
