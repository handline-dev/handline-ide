// Looking round the phone's Town by touch: one finger drags the view, two fingers pinch it nearer or farther. A touch that moved is not
// a tap, so the picture under it is not pressed.
import { useEffect, useEffectEvent, useRef, useState, type RefObject } from 'react';
import { pastSlop } from '#src/ui/dragSlop.ts';
import type { Pair } from '#src/town/zoom.ts';

/** How far out and in the pinch goes, as a share of the framed view. */
export const LOOK_ZOOM = { min: 1, max: 4 } as const;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const gap = (a: Touch, b: Touch) => Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY);

/** The view's zoom (a share of the framed one) and how far it is dragged (picture pixels from the framed middle), and `moved`: whether
 *  the touch just ended moved the view, so a tap handler can tell. `base` is the scale at the framed zoom, to turn a drag into picture pixels. */
export function usePhoneLook(pane: RefObject<HTMLElement | null>, base: number) {
  const [zoom, setZoom] = useState<number>(LOOK_ZOOM.min);
  const [pan, setPan] = useState<Pair>([0, 0]);
  const moved = useRef(false);
  const at = useEffectEvent(() => base * zoom);
  useEffect(() => {
    const el = pane.current;
    if (!el) return;
    let last: Touch[] = [];
    let start: Touch | null = null;
    const begin = (e: TouchEvent) => {
      last = [...e.touches];
      if (e.touches.length === 1) {
        start = e.touches[0] ?? null;
        moved.current = false;
      }
    };
    const move = (e: TouchEvent) => {
      e.preventDefault();
      const now = [...e.touches];
      if (now.length === 1 && last.length === 1) {
        const [a] = now;
        const [b] = last;
        if (!a || !b) return;
        if (start && !pastSlop({ x: start.clientX, y: start.clientY }, { x: a.clientX, y: a.clientY }) && !moved.current) return;
        moved.current = true;
        const k = at();
        setPan(([x, y]) => [x - (a.clientX - b.clientX) / k, y - (a.clientY - b.clientY) / k]);
      } else if (now.length >= 2 && last.length >= 2) {
        const [a, b] = now as [Touch, Touch];
        const [c, d] = last as [Touch, Touch];
        moved.current = true;
        const before = gap(c, d);
        if (before > 0) setZoom((z) => clamp((z * gap(a, b)) / before, LOOK_ZOOM.min, LOOK_ZOOM.max));
      }
      last = now;
    };
    const end = (e: TouchEvent) => {
      last = [...e.touches];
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
  }, [pane]);
  return { zoom, pan, moved };
}
