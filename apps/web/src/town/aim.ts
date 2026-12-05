// One camera for the office and the city: it stands across from whatever the pane's middle shows, so where the picture sits and the
// angle it is drawn from never part. Where the picture sits depends on the camera too (its sides lean as it moves), in straight lines
// between where it meets the room's edges, so the two are solved together a line at a time.
import type { Pair } from '#src/town/zoom.ts';

/** The most lines tried: one each time the picture meets another edge of the pane. */
const ROUNDS = 8;
/** Near enough, in metres. */
const CLOSE = 1e-6;
/** The camera's steps, in metres, so the same view comes out the same whichever way the sum got there. */
const GRAIN = 1e-4;

/** Picture pixel x of a point at the middle of the depth: `a + b x`, the same from wherever the camera stands (view.ts `middle`). */
export type Middle = Pair;

/** The x, in metres, of the middle-depth point drawn at pane x `px`, the picture's top left at `o` and drawn `scale` times as big. */
export const xAt = ({ middle: [a, b], o, px, scale }: { middle: Middle; o: number; px: number; scale: number }) =>
  ((px - o) / scale - a) / b;

/** Where the camera stands across, in metres, between `span`'s ends, and the picture's top left in the pane: `place` says where the
 *  picture sits for a camera at an x, unrounded, `from` is where the sum starts. */
export function aimOf({
  place,
  middle,
  pane,
  scale,
  span: [lo, hi],
  from,
}: {
  place: (eye: number) => Pair;
  middle: Middle;
  pane: number;
  scale: number;
  span: Pair;
  from: number;
}): { eye: number; o: Pair } {
  const held = (x: number) => (Number.isFinite(x) ? Math.max(lo, Math.min(hi, x)) : lo);
  /** How far the camera at `eye` is from what the pane's middle shows with it there. */
  const off = (eye: number) => xAt({ middle, o: place(eye)[0], px: pane / 2, scale }) - eye;
  let a = held(from);
  let b = held(a + 1) === a ? held(a - 1) : held(a + 1);
  let [fa, fb] = [off(a), off(b)];
  for (let k = 0; k < ROUNDS && Math.abs(fb) > CLOSE && fa !== fb; k++) {
    const next = held(b - (fb * (b - a)) / (fb - fa));
    [a, fa] = [b, fb];
    [b, fb] = [next, off(next)];
  }
  // Stopped short (the most lines tried, or flat between the last two): the nearer of the two.
  const best = Math.abs(fa) < Math.abs(fb) ? a : b;
  const eye = Math.round(best / GRAIN) * GRAIN;
  return { eye, o: place(eye) };
}
