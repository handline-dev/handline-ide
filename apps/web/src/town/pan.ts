// The office keeps the founder in the middle of what the windows leave of the view as it walks, the room filling the view: the camera
// never shows past the room's edges, and a room smaller than the view sits in its middle.
import { useSyncExternalStore } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import { inPane, type Pair, type Shape } from '#src/town/zoom.ts';

/** The room's top left in the pane, in whole pixels: the founder's `spot` (picture pixels) in the middle, `aside` px right of the pane's,
 *  moved the least so the room (`shape`) fills the pane; the room in the middle before the founder is in it. */
export function followOf({
  spot,
  size,
  pane,
  scale,
  aside = 0,
  shape,
}: {
  spot: Pair | null;
  size: Pair;
  pane: Pair;
  scale: number;
  aside?: number;
  shape?: Shape;
}): Pair {
  const [x, y] = spot ? [spot[0] * scale, spot[1] * scale] : [(size[0] * scale) / 2, (size[1] * scale) / 2];
  const centred: Pair = [pane[0] / 2 + aside - x, pane[1] / 2 - y];
  const [ox, oy] = shape ? inPane({ o: centred, size, pane, scale, shape }) : centred;
  return [Math.round(ox), Math.round(oy)];
}

/** `shape` as the picture leans by `d` (`Lean`): each row moved across by as much. */
export const leaned = (shape: Shape, side: Pair, d: number): Shape => ({
  ...shape,
  side: (y) => {
    const [l, r] = shape.side(y);
    const by = d * (side[0] + side[1] * y);
    return [l + by, r + by];
  },
});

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
  shape,
}: {
  founder: Founder;
  toPixel: ((x: number, y: number, z: number) => Pair) | null;
  size: Pair;
  pane: Pair;
  scale: number;
  lean: Lean | null;
  /** How far right of the pane's middle the middle of what the windows leave of it is, in px. */
  aside: number;
  /** What of the picture is the room, which fills the pane. */
  shape?: Shape;
}) {
  const at = useSyncExternalStore(founder.subscribe, () => {
    const me = founder.get();
    const spot = me && toPixel ? toPixel(me.at[0], 0, me.at[1]) : null;
    const d = me && lean ? leanOf(lean, me.at[0]) : 0;
    const seen: Pair | null = spot && lean ? [spot[0] + d * (lean.side[0] + lean.side[1] * spot[1]), spot[1]] : spot;
    const room = shape && lean ? leaned(shape, lean.side, d) : shape;
    return [...followOf({ spot: seen, size, pane, scale, aside, shape: room }), d].join(',');
  });
  const [x, y, d] = at.split(',').map(Number);
  return { at: [x, y] as Pair, d };
}
