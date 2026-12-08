// The office keeps the founder in the middle of the view as it walks, at the room's walls too; before the founder is in, the room sits
// in the view's middle. A window opening over the town does not move it.
import { inPane, type Pair, type Shape } from '#src/town/zoom.ts';
import { aimOf, type Middle } from '#src/town/aim.ts';
import type { LeanBy } from '#src/town/gl.ts';

/** The room's top left in the pane, in whole pixels: the founder's `spot` (picture pixels) in the pane's middle; before the founder is
 *  in, the room (`shape`) held in the pane as it fits. */
export function followOf(at: Parameters<typeof placeOf>[0]): Pair {
  const [ox, oy] = placeOf(at);
  return [Math.round(ox), Math.round(oy)];
}

/** followOf, unrounded. */
function placeOf(at: { spot: Pair | null; size: Pair; pane: Pair; scale: number; shape?: Shape; held?: boolean }): Pair {
  const { spot, size, pane, scale, shape } = at;
  const [x, y] = spot ? [spot[0] * scale, spot[1] * scale] : [(size[0] * scale) / 2, (size[1] * scale) / 2];
  const centred: Pair = [pane[0] / 2 - x, pane[1] / 2 - y];
  return shape && (!spot || at.held) ? inPane({ o: centred, size, pane, scale, shape }) : centred;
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
 *  as `shown` takes it, and the picture pixel to hold in the pane's middle, so the view shows only the room and the whole lit box, clear
 *  of the edge. */
export function litFrame(at: { shape: Shape; lit: Box; pane: Pair; fit: number; pad: number; shown?: (scale: number) => number }) {
  const {
    shape,
    lit,
    pane: [pw, ph],
    fit,
    pad,
    shown = (s: number) => s,
  } = at;
  const room = roomBox(shape, { inner: true });
  const fits = Math.min((pw - 2 * LIT_EDGE) / (lit.w + 2 * pad), (ph - 2 * LIT_EDGE) / (lit.h + 2 * pad));
  const wanted = Math.max(fit, Math.min(fit * LIT_ZOOM, fits));
  const scale = shown(wanted);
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
 *  (null before it is in): one camera decides both (aim.ts), so the angle moves only as the room does. */
export function followedOf({
  x,
  spot,
  size,
  pane,
  scale,
  lean,
  shape,
  held,
}: {
  x: number;
  spot: Pair | null;
  size: Pair;
  pane: Pair;
  scale: number;
  lean: Lean;
  shape?: Shape;
  /** The room kept filling the pane, as before the founder is in, `spot` only as near the middle as that lets it. */
  held?: boolean;
}): { o: Pair; eye: number } {
  const place = (eye: number) => {
    const d = eye - lean.eye;
    const seen: Pair | null = spot && [spot[0] + d * (lean.side[0] + lean.side[1] * spot[1]), spot[1]];
    return placeOf({ spot: seen, size, pane, scale, shape: shape && leaned(shape, lean.side, d), held });
  };
  const { eye, o } = aimOf({ place, middle: lean.middle, pane: pane[0], scale, span: [0, lean.w], from: x });
  return { eye, o: [Math.round(o[0]), Math.round(o[1])] };
}

/** A room drawn from `lean.eye`, `w` by `h` picture pixels, `toPixel` placing a floor point on it, `shape` what of it is the room. */
export type Room = { w: number; h: number; toPixel: (x: number, y: number, z: number) => Pair; lean: Lean; shape: Shape };
/** Where the room sits in the pane (`at`, its top left), where the camera stands across (`eye`, metres), and how what was placed leans
 *  for it, in screen pixels: the rows move across as the camera moves on, a + b y pixels a metre (view.ts). */
export type Placement = { at: Pair; eye: number; lean: LeanBy };

/** Where `room`, drawn `scale` times as big, sits in `pane` with the founder standing at `me` (null before it is in); `still` holds `focus`
 *  (or the room's middle) in the pane's middle instead, the camera where the room was drawn from; `held` keeps the room filling the pane,
 *  `me` only as near the middle as that lets it. */
export function placementOf({
  me,
  room,
  pane,
  scale,
  still,
  held,
}: {
  me: Pair | null;
  room: Room;
  pane: Pair;
  scale: number;
  still?: { focus: Pair | null };
  held?: boolean;
}): Placement {
  const size: Pair = [room.w, room.h];
  if (still) return { at: followOf({ spot: still.focus, size, pane, scale }), eye: room.lean.eye, lean: { skew: 0, shift: 0 } };
  const spot = me && room.toPixel(me[0], 0, me[1]);
  const { o, eye } = followedOf({ x: me?.[0] ?? room.lean.eye, spot, size, pane, scale, lean: room.lean, shape: room.shape, held });
  return { at: o, eye, lean: leanBy(room.lean.side, eye - room.lean.eye, scale) };
}

/** How what was placed from a camera `d` metres back leans, drawn `scale` times as big, its rows moving `side` (view.ts) a metre. */
export const leanBy = ([a, b]: Pair, d: number, scale: number): LeanBy => ({ skew: d * b, shift: d * a * scale });

/** How far the founder walks from where it came in before the view, opened on the team, follows the founder alone, in metres. */
const OPENING_M = 3;

/** How far over from the team to the founder the view is, 0 to 1, for the founder at `me`, come in at `from`: it goes over as the founder
 *  walks its first OPENING_M metres, so the view never jumps. */
export const openingShare = (me: Pair, from: Pair) => Math.min(1, Math.hypot(me[0] - from[0], me[1] - from[1]) / OPENING_M);

/** The placement `k` of the way from `from` to `to` (0 to 1) in `room`, drawn `scale` times as big. */
export function mixed({
  from: a,
  to: b,
  k,
  room,
  scale,
}: {
  from: Placement;
  to: Placement;
  k: number;
  room: Room;
  scale: number;
}): Placement {
  const by = (x: number, y: number) => x + (y - x) * k;
  const eye = by(a.eye, b.eye);
  const at: Pair = [Math.round(by(a.at[0], b.at[0])), Math.round(by(a.at[1], b.at[1]))];
  return { at, eye, lean: leanBy(room.lean.side, eye - room.lean.eye, scale) };
}
