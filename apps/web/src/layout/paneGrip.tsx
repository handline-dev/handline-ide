// A tab bar's handle, the dots at the top of its middle as on a tablet: clicked or right-clicked, it opens its menu when it has one; dragged, the whole tab bar goes where it is let go, onto another
// pane (its middle joins the tabs, an edge splits there) or onto a place that takes tab bars (the town's scene). Its shown tab's title
// follows the pointer.
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type MouseEvent } from 'react';
import { MenuAt } from '#src/ui/Menu.tsx';
import {
  carryTabs,
  halfAt,
  hideZone,
  showBox,
  showWidened,
  showZone,
  zoneAt,
  type TabMove,
  type Widened,
  type Zone,
} from '#src/ui/dnd.tsx';
import { DRAG_SLOP } from '#src/ui/dragSlop.ts';
import { fitsOnScreen } from '#src/layout/paneMin.ts';
import type { Edge } from '#src/layout/tree.ts';

/** On a pane's body: its id. */
export const PANE_BODY = 'data-pane-body';
/** On a pane's tab bar: its id. */
export const PANE_BAR = 'data-pane-bar';
/** On another place that takes a tab bar: its name. A drop there goes to the half it is let go on. */
export const PANE_PLACE = 'data-pane-place';

/** `bar`: let go on the pane's tab bar, which joins the tabs as its middle does. */
export type PaneDrop = { pane: string; zone: Zone; bar: boolean } | { place: string; half: 'left' | 'right' };
export type At = { x: number; y: number };

/** What a window that can widen (the town's) would look like with a new column at this side of a pane with no room there; null: it cannot. */
export type Widen = (pane: string, side: Edge) => Widened | null;

/** The zone of pane `pane` (its body `el`) the pointer is in: a side only with room for a new pane there, or in a window that widens for it. */
export const paneZone = (e: Parameters<typeof zoneAt>[0], el: HTMLElement, { pane, widen }: { pane: string; widen?: Widen }) =>
  zoneAt(e, el, (side) => fitsOnScreen(pane, side) || !!widen?.(pane, side));

/** Shows where a drop in `zone` of pane `pane` lands. */
export function showPaneZone(el: HTMLElement, zone: Zone, { pane, widen }: { pane: string; widen?: Widen }) {
  const wide = zone === 'center' || fitsOnScreen(pane, zone) ? null : widen?.(pane, zone);
  if (wide) showWidened(wide);
  else showZone(el, zone);
}

/** On what is carried along under the pointer (a town window by its grip): it takes no drop, what is under it does. */
export const CARRIED = 'data-carried';

/** What takes a tab bar let go at (x, y). */
export function dropAt({ x, y }: At, widen?: Widen): { el: HTMLElement; drop: PaneDrop } | null {
  const under = document.elementsFromPoint(x, y).find((e) => !e.closest(`[${CARRIED}]`));
  const el = under?.closest<HTMLElement>(`[${PANE_BODY}],[${PANE_PLACE}],[${PANE_BAR}]`);
  if (!el) return null;
  const bar = el.getAttribute(PANE_BAR);
  if (bar) return { el, drop: { pane: bar, zone: 'center', bar: true } };
  const pane = el.getAttribute(PANE_BODY);
  if (pane) return { el, drop: { pane, zone: paneZone({ clientX: x, clientY: y }, el, { pane, widen }), bar: false } };
  return { el, drop: { place: el.getAttribute(PANE_PLACE) ?? '', half: halfAt({ clientX: x }, el) } };
}

export type GripProps = {
  /** The shown tab's title, carried under the pointer. */
  label: string;
  /** Let go at `at`, moving at `speed` px a millisecond then. */
  onDrop: (drop: PaneDrop | null, at: At, speed: At) => void;
  /** Arrow keys on the focused handle: where it goes without a pointer. */
  onKey?: (key: 'ArrowLeft' | 'ArrowRight' | 'ArrowUp') => void;
  /** Said by the handle, for the keys it takes. */
  hint?: string;
  /** Where on screen the bar would go, let go on a place; outlined while it is carried there. */
  floatBox?: (at: At) => { left: number; top: number; width: number; height: number };
  /** The items a click or a right-click on the handle opens. */
  menu?: ReactNode;
  /** Buttons the tab bar shows at its end, for where it is (the town's Fill). */
  extra?: ReactNode;
  /** Whether the tab bar offers its split button; the town's windows do not. */
  splits?: boolean;
  /** In a window that widens for a new column (the town's): the window with it. */
  widen?: Widen;
  /** Shows where a drop at `at` lands when the place it is let go in takes it otherwise (the town's hide and swap); false: as a pane would. */
  aim?: (at: At, drop: PaneDrop | null) => boolean;
  /** Told as the tab bar starts to be carried and as it is let go. */
  onCarry?: (carried: boolean) => void;
  /** While it is carried, how far the pointer is from where it was pressed: what holds the tab bar follows it (the town's window), so
   *  no title is carried under the pointer. */
  onMove?: (by: At) => void;
};

/** How far back the pointer's last moves are taken for its speed as it is let go, in ms. */
const SPEED_MS = 80;
/** How long the pointer stands still before it is let go for it to be let go at rest, in ms: about three frames. */
const PAUSE_MS = 50;

/** The speed, in px a millisecond, of the pointer let go at time `now`: over its last SPEED_MS of moves, none when it stood still for
 *  PAUSE_MS before it was let go. */
export function speedOf(trail: (At & { t: number })[], now: number): At {
  const last = trail.at(-1);
  if (!last || now - last.t > PAUSE_MS) return { x: 0, y: 0 };
  const first = trail.find((p) => last.t - p.t <= SPEED_MS);
  if (!first || last.t === first.t) return { x: 0, y: 0 };
  return { x: (last.x - first.x) / (last.t - first.t), y: (last.y - first.y) / (last.t - first.t) };
}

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

/** The handle's place and look, at the top of the middle of what it moves; a floating panel's (town/panelGrip.tsx) too. */
export const GRIP =
  'app-no-drag absolute top-0 left-1/2 z-10 flex h-3 w-10 -translate-x-1/2 cursor-grab touch-none items-center justify-center gap-0.5 rounded-b-md outline-none hover:bg-hover focus-visible:bg-hover active:cursor-grabbing';

export const GripDots = () => [0, 1, 2].map((i) => <span key={i} className="size-1 rounded-full bg-muted" />);

export function PaneGrip({
  label,
  onDrop,
  onKey,
  hint = 'Drag to move this tab bar',
  floatBox,
  menu,
  widen,
  aim,
  onCarry,
  onMove,
  carries,
}: GripProps & { carries: TabMove }) {
  const start = useRef<At | null>(null);
  const trail = useRef<(At & { t: number })[]>([]);
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  // A press let go where it began is a click: it opens the menu once the click itself is over, so the click does not close it again.
  const clicked = useRef(false);
  const moved = useRef(false);
  const chip = useRef<HTMLElement | null>(null);
  // A tab bar that goes while it is carried takes its label with it.
  useEffect(
    () => () => {
      if (!moved.current) return;
      chip.current?.remove();
      carryTabs(null);
      hideZone();
      onCarry?.(false);
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the cleanup of the last render's carry, once
    [],
  );
  const over = (p: At) => {
    const hit = dropAt(p, widen);
    if (aim?.(p, hit?.drop ?? null)) return;
    // Its own tab bar takes nothing.
    if (hit && 'zone' in hit.drop && hit.drop.bar) return hit.drop.pane === carries.pane ? hideZone() : showZone(hit.el, 'center');
    else if (hit && 'zone' in hit.drop) showPaneZone(hit.el, hit.drop.zone, { pane: hit.drop.pane, widen });
    else if (hit && floatBox) showBox(floatBox(p));
    else hideZone();
  };
  const end = (p: At | null, now = 0) => {
    const dragged = moved.current;
    const drop = dragged && p ? (dropAt(p, widen)?.drop ?? null) : null;
    const speed = speedOf(trail.current, now);
    trail.current = [];
    start.current = null;
    moved.current = false;
    chip.current?.remove();
    chip.current = null;
    carryTabs(null);
    hideZone();
    if (dragged) onCarry?.(false);
    if (dragged && p) onDrop(drop, p, speed);
    clicked.current = !dragged && !!p;
  };
  const pressGrip = (e: PointerEvent) => {
    if (e.button !== 0) return; // a right press opens the menu, never a drag
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    start.current = { x: e.clientX, y: e.clientY };
    trail.current = [];
  };
  const dragGrip = (e: PointerEvent<HTMLButtonElement>) => {
    const s = start.current;
    if (!s) return;
    const p = { x: e.clientX, y: e.clientY };
    if (!moved.current && Math.hypot(p.x - s.x, p.y - s.y) < DRAG_SLOP) return;
    if (!moved.current) onCarry?.(true);
    moved.current = true;
    trail.current = [...trail.current.filter((q) => e.timeStamp - q.t <= SPEED_MS), { ...p, t: e.timeStamp }];
    carryTabs(carries);
    if (onMove) onMove({ x: p.x - s.x, y: p.y - s.y });
    else chip.current = chipAt(chip.current, label, p);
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
        className={GRIP}
        onPointerDown={pressGrip}
        onPointerMove={dragGrip}
        onPointerUp={(e) => end({ x: e.clientX, y: e.clientY }, e.timeStamp)}
        onLostPointerCapture={() => start.current && end(null)}
        onClick={openMenuOnClick}
        onContextMenu={openMenuOnRightClick}
        onKeyDown={openMenuOnKey}
      >
        <GripDots />
      </button>
      {menu && (
        <MenuAt anchor={button} open={open} onOpenChange={setOpen}>
          {menu}
        </MenuAt>
      )}
    </>
  );
}
