// The office keeps the founder in the middle of what the windows leave of the view as it walks, past the room's edges too.
import { useSyncExternalStore } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import type { Pair } from '#src/town/zoom.ts';

/** The room's top left in the pane, in whole pixels: the founder's `spot` (picture pixels) in the middle, `aside` px right of the pane's;
 *  the room in the middle before the founder is in it. */
export function followOf({
  spot,
  size,
  pane,
  scale,
  aside = 0,
}: {
  spot: Pair | null;
  size: Pair;
  pane: Pair;
  scale: number;
  aside?: number;
}): Pair {
  const [x, y] = spot ? [spot[0] * scale, spot[1] * scale] : [(size[0] * scale) / 2, (size[1] * scale) / 2];
  return [Math.round(pane[0] / 2 + aside - x), Math.round(pane[1] / 2 - y)];
}

/** A picture drawn by a camera standing across from `eye`, in a room `w` wide, and how its rows move across as the camera moves on
 *  (view.ts `side`). */
export type Lean = { eye: number; w: number; side: Pair };

/** How far the camera, across from the founder, has moved on from where the picture was drawn, in metres. */
export const leanOf = (lean: Lean, x: number) => Math.max(0, Math.min(lean.w, x)) - lean.eye;

/** Where the room sits in the pane as the founder walks, and `d`, how far the camera has moved on past where it was drawn from: the
 *  picture leans by it, each row moved across as the camera would see it. */
export function useFollow({
  founder,
  toPixel,
  size,
  pane,
  scale,
  lean,
  aside,
}: {
  founder: Founder;
  toPixel: ((x: number, y: number, z: number) => Pair) | null;
  size: Pair;
  pane: Pair;
  scale: number;
  lean: Lean | null;
  /** How far right of the pane's middle the middle of what the windows leave of it is, in px. */
  aside: number;
}) {
  const at = useSyncExternalStore(founder.subscribe, () => {
    const me = founder.get();
    const spot = me && toPixel ? toPixel(me.at[0], 0, me.at[1]) : null;
    const d = me && lean ? leanOf(lean, me.at[0]) : 0;
    const seen: Pair | null = spot && lean ? [spot[0] + d * (lean.side[0] + lean.side[1] * spot[1]), spot[1]] : spot;
    return [...followOf({ spot: seen, size, pane, scale, aside }), d].join(',');
  });
  const [x, y, d] = at.split(',').map(Number);
  return { at: [x, y] as Pair, d };
}
