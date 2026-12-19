// A panel over the town moved by its grip at the top, as a town window is: it follows the pointer, inside the town, and stays where it is
// let go for the rest of the session.
import { useLayoutEffect, useRef, useState, type PointerEvent, type RefObject } from 'react';
import { GRIP, GripDots, type At } from '#src/layout/paneGrip.tsx';
import { pastSlop } from '#src/ui/dragSlop.ts';

/** Where each panel was let go, by its name: how far from where it is placed, in px. */
const kept = new Map<string, At>();

type Press = { from: At; by: At; least: At; most: At };

/** How far a box spanning `[lo, hi]` moves to be inside `[from, to]`, its start first when it does not fit. */
const into = ([lo, hi]: number[], [from, to]: number[]) => (lo < from ? from - lo : hi > to ? Math.max(to - hi, from - lo) : 0);

/** How far the panel `name` is moved, and the grip that moves its box `box` within the box's offset parent. */
export function useMovedPanel(name: string, box: RefObject<HTMLElement | null>) {
  const [by, setBy] = useState<At>(() => kept.get(name) ?? { x: 0, y: 0 });
  const press = useRef<Press | null>(null);
  const moved = useRef(false);
  // Kept from a bigger town, or grown taller, it comes back inside the town.
  useLayoutEffect(() => {
    const el = box.current;
    const parent = el?.offsetParent;
    if (!el || !parent) return;
    const fit = () => {
      const [r, room] = [el.getBoundingClientRect(), parent.getBoundingClientRect()];
      const [dx, dy] = [into([r.left, r.right], [room.left, room.right]), into([r.top, r.bottom], [room.top, room.bottom])];
      if (!dx && !dy) return;
      setBy((b) => {
        const next = { x: b.x + dx, y: b.y + dy };
        kept.set(name, next);
        return next;
      });
    };
    const seen = new ResizeObserver(fit);
    seen.observe(el);
    seen.observe(parent);
    return () => seen.disconnect();
  }, [box, name]);
  const down = (e: PointerEvent<HTMLButtonElement>) => {
    const el = box.current;
    const room = el?.offsetParent?.getBoundingClientRect();
    if (e.button !== 0 || !el || !room) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    const r = el.getBoundingClientRect();
    // As far as the panel goes each way before it would leave the town.
    press.current = {
      from: { x: e.clientX, y: e.clientY },
      by,
      least: { x: by.x + room.left - r.left, y: by.y + room.top - r.top },
      most: { x: by.x + room.right - r.right, y: by.y + room.bottom - r.bottom },
    };
    moved.current = false;
  };
  const move = (e: PointerEvent<HTMLButtonElement>) => {
    const p = press.current;
    if (!p) return;
    const at = { x: e.clientX, y: e.clientY };
    if (!moved.current && !pastSlop(p.from, at)) return;
    moved.current = true;
    const within = (v: number, k: 'x' | 'y') => Math.min(p.most[k], Math.max(p.least[k], v));
    const next = { x: within(p.by.x + at.x - p.from.x, 'x'), y: within(p.by.y + at.y - p.from.y, 'y') };
    kept.set(name, next);
    setBy(next);
  };
  const up = () => {
    press.current = null;
  };
  const grip = (
    <button
      type="button"
      aria-label="Drag to move"
      title="Drag to move"
      className={GRIP}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onLostPointerCapture={up}
    >
      <GripDots />
    </button>
  );
  return { by, grip };
}
