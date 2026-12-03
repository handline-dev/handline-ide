/** How far the pointer goes before a press is a drag, app-wide. */
export const DRAG_SLOP = 8;

type Point = { x: number; y: number };

export const pastSlop = (from: Point, to: Point) => Math.hypot(to.x - from.x, to.y - from.y) >= DRAG_SLOP;

/** Chromium starts a native drag after about 4px and has no setting for it. A drag that ends within DRAG_SLOP of its press is
 *  undone: its drop reaches no target, and the pressed element gets its click. */
export function installDragSlop(win: Window = window) {
  // Cleared on release; a native drag's release comes after its dragend, so a drag from outside the app finds none.
  let press: { target: EventTarget | null; e: PointerEvent } | null = null;
  const tiny = (e: DragEvent) => !!press && !pastSlop({ x: press.e.clientX, y: press.e.clientY }, { x: e.clientX, y: e.clientY });
  const on = <K extends keyof WindowEventMap>(type: K, fn: (e: WindowEventMap[K]) => void) =>
    win.addEventListener(type, fn, { capture: true });
  on('pointerdown', (e) => {
    press = e.button === 0 ? { target: e.target, e } : null;
  });
  on('pointerup', () => {
    press = null;
  });
  on('drop', (e) => {
    if (!tiny(e)) return;
    e.preventDefault();
    e.stopPropagation();
  });
  on('dragend', (end) => {
    if (!press || !tiny(end)) return;
    // The press's own position and keys, so Cmd-click still opens a new tab.
    press.target?.dispatchEvent(new MouseEvent('click', press.e));
    press = null;
  });
}
