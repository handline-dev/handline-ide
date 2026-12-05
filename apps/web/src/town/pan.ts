// The office keeps the founder in the middle of the view as it walks, the room filling the view: the camera never shows past the room's
// edges, and a room smaller than the view sits in its middle, the camera still. A window opening over the town does not move it.
import { useSyncExternalStore } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import { inPane, type Pair, type Shape } from '#src/town/zoom.ts';
import { aimOf, type Middle } from '#src/town/aim.ts';

/** The room's top left in the pane, in whole pixels: the founder's `spot` (picture pixels) in the pane's middle, moved the least so the
 *  room (`shape`) fills the pane; the room in the middle before the founder is in it. */
export function followOf(at: Parameters<typeof placeOf>[0]): Pair {
  const [ox, oy] = placeOf(at);
  return [Math.round(ox), Math.round(oy)];
}

/** followOf, unrounded. */
function placeOf({ spot, size, pane, scale, shape }: { spot: Pair | null; size: Pair; pane: Pair; scale: number; shape?: Shape }): Pair {
  const [x, y] = spot ? [spot[0] * scale, spot[1] * scale] : [(size[0] * scale) / 2, (size[1] * scale) / 2];
  const centred: Pair = [pane[0] / 2 - x, pane[1] / 2 - y];
  return shape ? inPane({ o: centred, size, pane, scale, shape }) : centred;
}

/** How much of the pane an example office's room takes, its grounds going on past the edges. */
const ROOM_SHARE = 0.9;

/** The scale at which the room (`shape`, its grounds left out) fills the pane to ROOM_SHARE, and the room's middle in picture pixels. */
export function roomFit(shape: Shape, [pw, ph]: Pair): { scale: number; mid: Pair } {
  const r = roomBox(shape);
  return { scale: ROOM_SHARE * Math.min(pw / r.w, ph / r.h), mid: [r.x + r.w / 2, r.y + r.h / 2] };
}

/** How much closer than the room's fit a lit thing of an example office is shown, and the screen pixels kept between it and the view's edge. */
const LIT_ZOOM = 1.7;
const LIT_EDGE = 24;

/** The room's box in picture pixels, its grounds left out: all of it, or (`inner`) only where every row is inside the walls. */
function roomBox(shape: Shape, { inner = false } = {}) {
  const [top, bottom] = [shape.side(shape.top), shape.side(shape.bottom)];
  const [min, max] = inner ? [Math.max, Math.min] : [Math.min, Math.max];
  const [left, right] = [min(top[0], bottom[0]), max(top[1], bottom[1])];
  return { x: left, y: shape.top, w: right - left, h: shape.bottom - shape.top };
}

type Box = { x: number; y: number; w: number; h: number };

/** An example office with `lit` lit (`pad` picture pixels round it): LIT_ZOOM times the room's `fit`, less when the lit box would not fit,
 *  and the picture pixel to hold in the pane's middle, so the view shows only the room and the whole lit box, clear of the edge. */
export function litFrame({ shape, lit, pane: [pw, ph], fit, pad }: { shape: Shape; lit: Box; pane: Pair; fit: number; pad: number }) {
  const room = roomBox(shape, { inner: true });
  const fits = Math.min((pw - 2 * LIT_EDGE) / (lit.w + 2 * pad), (ph - 2 * LIT_EDGE) / (lit.h + 2 * pad));
  const scale = Math.max(fit, Math.min(fit * LIT_ZOOM, fits));
  const margin = pad + LIT_EDGE / scale;
  /** Along one axis: the lit span `[at, at + size]`, the room's `[from, from + len]`, and the view's length. */
  const hold = ([at, size]: Pair, [from, len]: Pair, view: number) => {
    const inRoom = view >= len ? from + len / 2 : Math.min(Math.max(at + size / 2, from + view / 2), from + len - view / 2);
    const [lo, hi] = [at + size + margin - view / 2, at - margin + view / 2];
    return lo > hi ? at + size / 2 : Math.min(Math.max(inRoom, lo), hi);
  };
  const mid: Pair = [hold([lit.x, lit.w], [room.x, room.w], pw / scale), hold([lit.y, lit.h], [room.y, room.h], ph / scale)];
  return { scale, mid };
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

/** A picture drawn by a camera standing across from `eye`, in a room `w` wide, how its rows move across as the camera moves on (view.ts
 *  `side`), and where its middle-depth points are (view.ts `middle`). */
export type Lean = { eye: number; w: number; side: Pair; middle: Middle };

/** Where the room sits in the pane and where the camera stands across, for the founder at `x` metres across and `spot` on the picture
 *  (null before it is in): one camera decides both (aim.ts), so while the room stands still in the pane the angle does too. */
export function followedOf({
  x,
  spot,
  size,
  pane,
  scale,
  lean,
  shape,
}: {
  x: number;
  spot: Pair | null;
  size: Pair;
  pane: Pair;
  scale: number;
  lean: Lean;
  shape?: Shape;
}): { o: Pair; eye: number } {
  const place = (eye: number) => {
    const d = eye - lean.eye;
    const seen: Pair | null = spot && [spot[0] + d * (lean.side[0] + lean.side[1] * spot[1]), spot[1]];
    return placeOf({ spot: seen, size, pane, scale, shape: shape && leaned(shape, lean.side, d) });
  };
  const { eye, o } = aimOf({ place, middle: lean.middle, pane: pane[0], scale, span: [0, lean.w], from: x });
  return { eye, o: [Math.round(o[0]), Math.round(o[1])] };
}

/** Where the room sits in the pane as the founder walks, where the camera stands across (`eye`, metres), and `d`, how far that is from
 *  where the picture was drawn from: the picture leans by it, each row moved across as the camera would see it. */
export function useFollow({
  founder,
  toPixel,
  size,
  pane,
  scale,
  lean,
  shape,
}: {
  founder: Founder;
  toPixel: ((x: number, y: number, z: number) => Pair) | null;
  size: Pair;
  pane: Pair;
  scale: number;
  lean: Lean | null;
  /** What of the picture is the room, which fills the pane. */
  shape?: Shape;
}) {
  const at = useSyncExternalStore(founder.subscribe, () => {
    const me = founder.get();
    const spot = me && toPixel ? toPixel(me.at[0], 0, me.at[1]) : null;
    if (!lean) return [...followOf({ spot, size, pane, scale, shape }), 0, 0].join(',');
    const { o, eye } = followedOf({ x: me?.at[0] ?? lean.eye, spot, size, pane, scale, lean, shape });
    return [...o, eye - lean.eye, eye].join(',');
  });
  const [x, y, d, eye] = at.split(',').map(Number);
  return { at: [x, y] as Pair, d, eye };
}
