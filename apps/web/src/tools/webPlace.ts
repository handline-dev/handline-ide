// Where each web tab's page is drawn, told to the shell: the box of its canvas on screen (a press there is the page's, not the app's),
// whether the person's keys go to it, and whether anything shows it (a page nothing shows paints nothing, but an agent's goes on
// painting for the agent). One loop for every page, writing only what changed.
import { shell } from '#src/shell.ts';
import { webAgents } from '#src/tools/webAgents.ts';
import { paintAct, paintId, paintSelect } from '#src/tools/webPaint.ts';

/** Each tab's canvases (the newest last) and the field each takes keys in. */
const canvases = new Map<string, HTMLCanvasElement[]>();
const fields = new WeakMap<HTMLCanvasElement, HTMLElement>();
const told = new Map<string, string>();
const shown = new Map<string, boolean>();

/** A canvas of the tab and its field, until the answer is called. */
export function placeCanvas(tab: string, canvas: HTMLCanvasElement, field: HTMLElement): () => void {
  addEventListener('pointerdown', pressed, { capture: true });
  canvases.set(tab, [...(canvases.get(tab) ?? []), canvas]);
  fields.set(canvas, field);
  placeAll();
  return () => {
    const left = (canvases.get(tab) ?? []).filter((c) => c !== canvas);
    if (left.length) canvases.set(tab, left);
    else canvases.delete(tab);
    if (!canvases.size) removeEventListener('pointerdown', pressed, { capture: true });
    placeAll();
  };
}

/** Tells the shell, which sees only where a press was, of one on something the app draws over a page (a menu, a dialog): the window's
 * own, unlike one on a page or on the menu of the page's own dropdown. */
function pressed(e: PointerEvent): void {
  if (e.target instanceof HTMLCanvasElement && e.target.dataset.webPaint !== undefined) return;
  const over = [...canvases.keys()].find((tab) => {
    const r = seenCanvas(tab)?.getBoundingClientRect();
    if (!r) return false;
    const x = e.clientX - r.left;
    const y = e.clientY - r.top;
    return Math.min(x, y) >= 0 && x < r.width && y < r.height;
  });
  if (over !== undefined && !paintSelect(over)) paintAct(over, { act: 'covered' });
}

/** The tab's canvas the person sees: the newest drawn, and not in a window put away (inert), which keeps its last frame. */
export function seenCanvas(tab: string): HTMLCanvasElement | undefined {
  const drawn = (c: HTMLCanvasElement) =>
    c.isConnected && c.checkVisibility({ visibilityProperty: true }) && c.clientWidth > 0 && !c.closest('[inert]');
  return (canvases.get(tab) ?? []).filter(drawn).at(-1);
}

const driven = (tab: string) => {
  const s = webAgents.get();
  return !!s.tabs[tab]?.agent || s.kept.some((k) => k.tab === tab);
};

/** Tells the shell where `tabs`' pages are now; a tab the shell has no page of yet is told once it has. */
export function placeAll(tabs: Iterable<string> = canvases.keys()): void {
  const zoom = shell()?.zoom?.() ?? 1;
  for (const tab of new Set([...tabs, ...told.keys()])) {
    if (paintId(tab) === null) {
      told.delete(tab);
      shown.delete(tab);
      continue;
    }
    const c = seenCanvas(tab);
    const r = c?.getBoundingClientRect();
    const box = r ? { x: r.left * zoom, y: r.top * zoom, width: r.width * zoom, height: r.height * zoom } : null;
    const focused = !!c && document.activeElement === fields.get(c);
    const key = JSON.stringify([box, focused]);
    if (told.get(tab) !== key) {
      told.set(tab, key);
      paintAct(tab, { act: 'box', box, focused });
    }
    const show = !!c || driven(tab);
    if ((shown.get(tab) ?? true) !== show) paintAct(tab, { act: show ? 'show' : 'hide' });
    shown.set(tab, show);
  }
}

/** Forgets the tab's page: one opened anew starts shown, with nothing told yet. */
export function unplace(tab: string): void {
  told.delete(tab);
  shown.delete(tab);
}
