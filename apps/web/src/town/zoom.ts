// The city's zoom, as sums (camera.tsx keeps the view): the scales a pane allows, from the whole town in view to the close-up, a level
// between the two, and where the picture sits in the pane: the founder in its middle, as in an office, and with the whole town in view
// the town in the middle.

export type Pair = readonly [number, number];
/** The scales a picture may be shown at: `min` shows the whole of it in the pane, `max` is the close-up. */
export type Range = { min: number; max: number };

/** How near either end a zoom snaps to it, as a share of the way. */
const SNAP = 0.02;
/** How many presses of + take the whole town to the close-up. */
const STEPS = 3;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** The scales for a picture of `size` in `pane`: the close-up is `close` (the picture's own pixels when left out), or larger when the
 *  whole fits larger (then there is nothing to zoom). */
export function rangeOf([w, h]: Pair, [pw, ph]: Pair, close = 1): Range {
  const fit = Math.min(pw / w, ph / h);
  if (!(fit > 0) || !Number.isFinite(fit)) return { min: close, max: close };
  return { min: fit, max: Math.max(close, fit) };
}

export const zooms = ({ min, max }: Range) => max > min;

/** The scale at a level: 0 is the whole town, 1 the close-up (each exactly its end, with no rounding), even steps of level being even
 *  steps of zoom. */
export const scaleAt = (level: number, { min, max }: Range) => (level >= 1 ? max : level <= 0 ? min : min * (max / min) ** level);

/** The level a scale is at, kept between the two ends; the close-up when there is nothing to zoom. */
export const levelOf = (scale: number, r: Range) => (zooms(r) ? clamp(Math.log(scale / r.min) / Math.log(r.max / r.min), 0, 1) : 1);

/** The level after zooming by `factor` (over 1 is closer), resting on the end it is going to when nearly there. Never on the end it is
 *  leaving: the small steps of a pinch or a slow wheel add up from there. */
export function zoomed(level: number, factor: number, r: Range): number {
  const next = levelOf(scaleAt(level, r) * factor, r);
  if (factor < 1 && next < SNAP) return 0;
  if (factor > 1 && next > 1 - SNAP) return 1;
  return next;
}

/** The level a press of + (`dir` 1) or - (`dir` -1) goes to: the next of a few even stops between the two ends. */
export function stepped(level: number, dir: 1 | -1): number {
  const at = level * STEPS;
  const next = dir > 0 ? Math.floor(at + 1e-6) + 1 : Math.ceil(at - 1e-6) - 1;
  return clamp(next / STEPS, 0, 1);
}

/** The level `k` of the way (0 to 1) through an eased step from `from` to `to`: fast at first, slowing into where it is going. */
export const eased = (from: number, to: number, k: number) => from + (to - from) * (1 - (1 - clamp(k, 0, 1)) ** 3);

/** What of the picture is drawn on, in its pixels: from the `top` of its back edge to the `bottom` of its front edge, and the `side`s
 *  at a height, which seen in perspective come closer together toward the back. */
export type Shape = { top: number; bottom: number; side: (y: number) => Pair };

/** One axis of the picture in the pane, what is drawn on it running from `a` to `b` (picture pixels): in the middle when that fits, else
 *  never showing past either of its ends. */
const held = ({ ends: [a, b], pane, o, scale }: { ends: Pair; pane: number; o: number; scale: number }) =>
  (b - a) * scale <= pane ? (pane - (a + b) * scale) / 2 : clamp(o, pane - b * scale, 0 - a * scale);

/** The picture's top left in the pane, moved the least so what is drawn on it (`shape`, else the whole picture) fills the pane, or sits
 *  in its middle where it is smaller. Across, the sides are taken where they are nearest, at the top of what shows. */
export const inPane = ({
  o,
  size: [w, h],
  pane: [pw, ph],
  scale,
  shape,
}: {
  o: Pair;
  size: Pair;
  pane: Pair;
  scale: number;
  shape?: Shape;
}): Pair => {
  if (!shape) return [held({ ends: [0, w], pane: pw, o: o[0], scale }), held({ ends: [0, h], pane: ph, o: o[1], scale })];
  const y = held({ ends: [shape.top, shape.bottom], pane: ph, o: o[1], scale });
  const whole = (shape.bottom - shape.top) * scale <= ph;
  return [held({ ends: shape.side(whole ? shape.bottom : clamp(-y / scale, shape.top, shape.bottom)), pane: pw, o: o[0], scale }), y];
};

/** The top left that keeps the picture's point under pane point `p` still as the scale goes from `from` to `to`. */
export const keepPoint = ({ o, p, from, to }: { o: Pair; p: Pair; from: number; to: number }): Pair => [
  p[0] - ((p[0] - o[0]) * to) / from,
  p[1] - ((p[1] - o[1]) * to) / from,
];

/** Where the picture rests at `level`, starting from top left `o`: the founder's `spot` (in picture pixels, if it is there) in the pane's
 *  middle, past the picture's edges too, from the first step up from the whole town; below that, eased toward the picture kept in the
 *  pane, which is all of it with the whole town in view. */
export function settle({
  o,
  spot,
  level,
  size,
  pane,
  shape,
  close,
  aside = 0,
}: {
  o: Pair;
  spot: Pair | null;
  level: number;
  size: Pair;
  pane: Pair;
  shape?: Shape;
  close?: number;
  /** How far right of the pane's middle the middle of what the windows leave of it is, in px. */
  aside?: number;
}): Pair {
  const range = rangeOf(size, pane, close);
  const scale = scaleAt(level, range);
  if (!spot) return inPane({ o, size, pane, scale, shape });
  const on: Pair = [pane[0] / 2 + aside - spot[0] * scale, pane[1] / 2 - spot[1] * scale];
  const kept = inPane({ o: on, size, pane, scale, shape });
  // With nothing to zoom, the whole town stays in view.
  const k = zooms(range) ? clamp(level * STEPS, 0, 1) : 0;
  return [kept[0] + (on[0] - kept[0]) * k, kept[1] + (on[1] - kept[1]) * k];
}
