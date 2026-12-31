// Moving the view of an office being arranged: the founder does not walk then, so a drag on its bare floor moves what is held in the
// pane's middle (Followed hold), from where the founder stood as arranging began.
import { useEffect, useRef, useState, type RefObject } from 'react';
import type { Pair } from '#src/town/zoom.ts';

type Press = (what: 'down' | 'move' | 'up' | 'cancel', at: [number, number] | null, piece: string | null) => void;
type Ground = { toPixel: (x: number, y: number, z: number) => [number, number]; toFloor: (x: number, y: number) => [number, number] };

/** The floor point the view holds, from `hold` after the pointer moved `by` screen pixels at `scale`, kept on the floor `size` big:
 *  the view moves with the pointer. */
export function pannedTo({
  ground,
  hold,
  by,
  scale,
  size: [w, d],
}: {
  ground: Ground;
  hold: Pair;
  by: Pair;
  scale: number;
  size: Pair;
}): Pair {
  const [x, y] = ground.toPixel(hold[0], 0, hold[1]);
  const [fx, fz] = ground.toFloor(x - by[0] / scale, y - by[1] / scale);
  return [Math.min(w, Math.max(0, fx)), Math.min(d, Math.max(0, fz))];
}

/** While `on`, the floor point the view holds, starting at `start()`, and the press over the office (OfficePicture onPress) that pans
 *  it: a press on no piece while nothing is carried (`free`) drags the view, and the rest goes to `inner`. */
export function usePan({
  pane,
  on,
  start,
  ground,
  size,
  scale,
  free,
}: {
  pane: RefObject<HTMLElement | null>;
  on: boolean;
  start: () => Pair;
  ground: Ground;
  size: Pair;
  scale: number;
  free: () => boolean;
}) {
  const [hold, setHold] = useState<Pair | null>(null);
  if (on && !hold) setHold(start());
  else if (!on && hold) setHold(null);
  const from = useRef<{ pointer: Pair; hold: Pair } | null>(null);
  // Where the pointer is on the screen: the picture under it moves as the view does, so a drag is counted in screen pixels.
  const pointer = useRef<Pair>([0, 0]);
  useEffect(() => {
    const el = pane.current;
    if (!el) return;
    const seen = (e: PointerEvent) => {
      pointer.current = [e.clientX, e.clientY];
    };
    el.addEventListener('pointerdown', seen, { capture: true });
    el.addEventListener('pointermove', seen, { capture: true });
    return () => {
      el.removeEventListener('pointerdown', seen, { capture: true });
      el.removeEventListener('pointermove', seen, { capture: true });
    };
  }, [pane]);
  const press =
    (inner: Press): Press =>
    (what, at, piece) => {
      // A press starts afresh: a drag cut off (arranging ended before its release) does not go on.
      if (what === 'down') from.current = !piece && hold && free() ? { pointer: pointer.current, hold } : null;
      const f = from.current;
      if (!f) return inner(what, at, piece);
      if (what === 'move') {
        const by: Pair = [pointer.current[0] - f.pointer[0], pointer.current[1] - f.pointer[1]];
        setHold(pannedTo({ ground, hold: f.hold, by, scale, size }));
      } else if (what !== 'down') from.current = null;
      // Pressed, the picked piece is let go as before.
      if (what === 'down') inner(what, at, piece);
    };
  return { hold, setHold, press };
}
