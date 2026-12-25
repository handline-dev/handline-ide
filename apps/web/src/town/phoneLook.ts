// Looking round the phone's Town by touch: one finger drags the view, two fingers pinch it nearer or farther about the middle of the
// screen. A touch that moved is not a tap, so the picture under it is not pressed.
import { useEffect, useEffectEvent, useRef, useState, type RefObject } from 'react';
import { pastSlop } from '#src/ui/dragSlop.ts';
import type { Pair } from '#src/town/zoom.ts';

/** How near the pinch goes, as a share of the framed view; how far out it goes is the room's (phoneScene.ts farthestOf). */
export const LOOK_MAX = 4;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const gap = (a: Touch, b: Touch) => Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY);

type Look = { zoom: number; centre: Pair | null };

/** The view's zoom (a share of the framed one) and the picture pixel held in the middle of the screen (null: the framed one), and `moved`:
 *  whether the touch just ended moved the view, so a tap handler can tell. `base` is the scale at the framed zoom, to turn a drag into
 *  picture pixels; `farthest` the zoom all the way out; `frame` gives the pixel the room lets the view hold at a scale, near `centre`. */
export function usePhoneLook(
  pane: RefObject<HTMLElement | null>,
  {
    base,
    farthest,
    frame,
    touching,
  }: { base: number; farthest: number; frame: (scale: number, centre: Pair | null) => Pair | null; touching: (on: boolean) => void },
) {
  const [look, setLook] = useState<Look>({ zoom: 1, centre: null });
  const now = useRef(look);
  const moved = useRef(false);
  const put = (next: Look) => {
    now.current = next;
    setLook(next);
  };
  const heldAt = useEffectEvent(() => frame(base * now.current.zoom, now.current.centre));
  const reach = useEffectEvent(() => farthest);
  const told = useEffectEvent(touching);
  useEffect(() => {
    const el = pane.current;
    if (!el) return;
    let last: Touch[] = [];
    let start: Touch | null = null;
    const begin = (e: TouchEvent) => {
      last = [...e.touches];
      told(true);
      if (e.touches.length === 1) {
        start = e.touches[0] ?? null;
        moved.current = false;
      }
    };
    const move = (e: TouchEvent) => {
      e.preventDefault();
      const next = [...e.touches];
      const held = heldAt();
      if (held && next.length === 1 && last.length === 1) {
        const [a] = next;
        const [b] = last;
        if (!a || !b) return;
        if (start && !pastSlop({ x: start.clientX, y: start.clientY }, { x: a.clientX, y: a.clientY }) && !moved.current) return;
        moved.current = true;
        const k = base * now.current.zoom;
        put({ ...now.current, centre: [held[0] - (a.clientX - b.clientX) / k, held[1] - (a.clientY - b.clientY) / k] });
      } else if (held && next.length >= 2 && last.length >= 2) {
        const [a, b] = next as [Touch, Touch];
        const [c, d] = last as [Touch, Touch];
        moved.current = true;
        const before = gap(c, d);
        // The middle of the screen stays where it is: only the zoom changes, and the room's walls keep the view in.
        if (before > 0) put({ centre: held, zoom: clamp((now.current.zoom * gap(a, b)) / before, reach(), LOOK_MAX) });
      }
      last = next;
    };
    const end = (e: TouchEvent) => {
      last = [...e.touches];
      if (!e.touches.length) told(false);
    };
    el.addEventListener('touchstart', begin, { passive: true });
    el.addEventListener('touchmove', move, { passive: false });
    el.addEventListener('touchend', end, { passive: true });
    el.addEventListener('touchcancel', end, { passive: true });
    return () => {
      el.removeEventListener('touchstart', begin);
      el.removeEventListener('touchmove', move);
      el.removeEventListener('touchend', end);
      el.removeEventListener('touchcancel', end);
    };
  }, [pane, base]);
  return { ...look, moved };
}
