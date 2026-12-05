// A tab bar's handle, the dots at the top of its middle as on a tablet: clicked or right-clicked, it opens its menu when it has one; dragged, the whole tab bar goes where it is let go, onto another
// pane (its middle joins the tabs, an edge splits there) or onto a place that takes tab bars (the town's scene). Its shown tab's title
// follows the pointer.
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type MouseEvent } from 'react';
import { MenuAt } from '#src/ui/Menu.tsx';
import { halfAt, hideZone, showBox, showZone, zoneAt, type Zone } from '#src/ui/dnd.tsx';
import { DRAG_SLOP } from '#src/ui/dragSlop.ts';
import { fitsOnScreen } from '#src/layout/paneMin.ts';

/** On a pane's body: its id. */
export const PANE_BODY = 'data-pane-body';
/** On another place that takes a tab bar: its name. A drop there goes to the half it is let go on. */
export const PANE_PLACE = 'data-pane-place';

export type PaneDrop = { pane: string; zone: Zone } | { place: string; half: 'left' | 'right' };
export type At = { x: number; y: number };

/** What takes a tab bar let go at (x, y). */
export function dropAt({ x, y }: At): { el: HTMLElement; drop: PaneDrop } | null {
  const el = document.elementFromPoint(x, y)?.closest<HTMLElement>(`[${PANE_BODY}],[${PANE_PLACE}]`);
  if (!el) return null;
  const pane = el.getAttribute(PANE_BODY);
  if (pane) return { el, drop: { pane, zone: zoneAt({ clientX: x, clientY: y }, el, (side) => fitsOnScreen(pane, side)) } };
  return { el, drop: { place: el.getAttribute(PANE_PLACE) ?? '', half: halfAt({ clientX: x }, el) } };
}

export type GripProps = {
  /** The shown tab's title, carried under the pointer. */
  label: string;
  onDrop: (drop: PaneDrop | null, at: At) => void;
  /** Arrow keys on the focused handle: where it goes without a pointer. */
  onKey?: (key: 'ArrowLeft' | 'ArrowRight' | 'ArrowUp') => void;
  /** Said by the handle, for the keys it takes. */
  hint?: string;
  /** Where on screen the bar would go, let go on a place; outlined while it is carried there. */
  floatBox?: (at: At) => { left: number; top: number; width: number; height: number };
  /** The items a click or a right-click on the handle opens. */
  menu?: ReactNode;
  /** Buttons the tab bar shows at its end, for where it is (the town's maximize). */
  extra?: ReactNode;
  /** Whether the tab bar offers its split button; the town's windows do not. */
  splits?: boolean;
};

/** The shown tab's title under the pointer while a docked tab bar is carried: a plain element, as the tab drag's own picture is. */
function chipAt(chip: HTMLElement | null, text: string, p: At): HTMLElement {
  const el = chip ?? document.createElement('div');
  if (!chip) {
    el.textContent = text;
    el.className = 'pointer-events-none fixed z-50 rounded-md bg-accent px-2.5 py-1 text-xs text-accent-fg shadow-md';
    document.body.append(el);
  }
  el.style.left = `${p.x + 10}px`;
  el.style.top = `${p.y + 10}px`;
  return el;
}

export function PaneGrip({ label, onDrop, onKey, hint = 'Drag to move this tab bar', floatBox, menu }: GripProps) {
  const start = useRef<At | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  // A press let go where it began is a click: it opens the menu once the click itself is over, so the click does not close it again.
  const clicked = useRef(false);
  const moved = useRef(false);
  const chip = useRef<HTMLElement | null>(null);
  // A tab bar that goes while it is carried takes its label with it.
  useEffect(
    () => () => {
      if (!chip.current) return;
      chip.current.remove();
      hideZone();
    },
    [],
  );
  const over = (p: At) => {
    const hit = dropAt(p);
    if (hit && 'zone' in hit.drop) showZone(hit.el, hit.drop.zone);
    else if (hit && floatBox) showBox(floatBox(p));
    else hideZone();
  };
  const end = (p: At | null) => {
    const dragged = moved.current;
    const drop = dragged && p ? (dropAt(p)?.drop ?? null) : null;
    start.current = null;
    moved.current = false;
    chip.current?.remove();
    chip.current = null;
    hideZone();
    if (dragged && p) onDrop(drop, p);
    clicked.current = !dragged && !!p;
  };
  const pressGrip = (e: PointerEvent) => {
    if (e.button !== 0) return; // a right press opens the menu, never a drag
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    start.current = { x: e.clientX, y: e.clientY };
  };
  const dragGrip = (e: PointerEvent<HTMLButtonElement>) => {
    const s = start.current;
    if (!s) return;
    const p = { x: e.clientX, y: e.clientY };
    if (!moved.current && Math.hypot(p.x - s.x, p.y - s.y) < DRAG_SLOP) return;
    moved.current = true;
    chip.current = chipAt(chip.current, label, p);
    over(p);
  };
  const openMenuOnClick = () => {
    if (clicked.current && menu) setOpen(true);
    clicked.current = false;
  };
  const openMenuOnRightClick = (e: MouseEvent<HTMLButtonElement>) => {
    if (!menu) return;
    e.preventDefault();
    setOpen(true);
  };
  const openMenuOnKey = (e: KeyboardEvent) => {
    if (menu && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault();
      setOpen(true);
    }
    if (!onKey || !['ArrowLeft', 'ArrowRight', 'ArrowUp'].includes(e.key)) return;
    e.preventDefault();
    onKey(e.key as 'ArrowLeft');
  };
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-label={hint}
        title={hint}
        className="app-no-drag absolute top-0 left-1/2 z-10 flex h-3 w-10 -translate-x-1/2 cursor-grab touch-none items-center justify-center gap-0.5 rounded-b-md outline-none hover:bg-hover focus-visible:bg-hover active:cursor-grabbing"
        onPointerDown={pressGrip}
        onPointerMove={dragGrip}
        onPointerUp={(e) => end({ x: e.clientX, y: e.clientY })}
        onLostPointerCapture={() => start.current && end(null)}
        onClick={openMenuOnClick}
        onContextMenu={openMenuOnRightClick}
        onKeyDown={openMenuOnKey}
      >
        {[0, 1, 2].map((i) => (
          <span key={i} className="size-1 rounded-full bg-muted" />
        ))}
      </button>
      {menu && (
        <MenuAt anchor={button} open={open} onOpenChange={setOpen}>
          {menu}
        </MenuAt>
      )}
    </>
  );
}
