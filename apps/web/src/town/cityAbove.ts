// The camera rising over the city while it is arranged: from where it stands, tilted as the city is laid out, up to nearly straight down
// with the whole city in the pane, one frame of the way at a time. The picture keeps its scale (a pixel to a metre) all the way, so the
// houses simply turn up to face the sky.
import { ABOVE_PITCH, CITY_PITCH } from '#src/town/city.ts';
import type { CityRoom } from '#src/town/street.ts';
import { viewOf, type View } from '#src/town/view.ts';

/** How long the camera takes to rise or come back, in milliseconds. */
export const RISE_MS = 700;
/** Pane pixels kept clear round the city seen from above. */
const PAD = 28;

/** Where the camera stands now: the picture's top left on the pane `o`, drawn `scale` times as big, across from `eye` metres. */
export type Stand = { o: [number, number]; scale: number; eye: number };
/** One frame of the rise: how the camera looks, and where the picture sits on the pane. */
export type Rise = Stand & { pitch: number; view: View };

const ease = (t: number) => t * t * (3 - 2 * t);
const lerp = (a: number, b: number, t: number) => a + (b - a) * t;

/** The city seen from above, fitted to a pane `pane`: where its picture sits and the view it is drawn through. */
export function aboveOf(room: CityRoom, pane: [number, number]): Rise {
  const { s } = viewOf(room);
  const eye = Math.round((room.w / 2) * 16) / 16;
  const view = viewOf({ ...room, eye, pitch: ABOVE_PITCH }, { s });
  const corners = [0, room.w].flatMap((x) => [0, room.d].map((z) => view.toPixel(x, 0, z)));
  const [xs, ys] = [corners.map((c) => c[0]), corners.map((c) => c[1])];
  const [x0, x1, y0, y1] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
  const scale = Math.min((pane[0] - 2 * PAD) / (x1 - x0), (pane[1] - 2 * PAD) / (y1 - y0));
  const o: [number, number] = [pane[0] / 2 - (scale * (x0 + x1)) / 2, pane[1] / 2 - (scale * (y0 + y1)) / 2];
  return { o, scale, eye, pitch: ABOVE_PITCH, view };
}

/** The camera `t` (0 to 1) of the way up from `from` to `above`. */
export function riseAt({ room, from, above, t }: { room: CityRoom; from: Stand; above: Rise; t: number }): Rise {
  if (t >= 1) return above;
  const e = ease(Math.max(0, t));
  const { s } = viewOf(room);
  const mid = (view: View) => view.toPixel(room.w / 2, 0, room.d / 2);
  const start = viewOf({ ...room, eye: from.eye });
  const [p0, p1] = [mid(start), mid(above.view)];
  const pitch = lerp(room.pitch ?? CITY_PITCH, ABOVE_PITCH, e);
  const eye = Math.round(lerp(from.eye, above.eye, e) * 16) / 16;
  const view = viewOf({ ...room, eye, pitch }, { s });
  const scale = lerp(from.scale, above.scale, e);
  // The city's middle goes in a line from where it was on the pane to where it ends.
  const at = [0, 1].map((i) => lerp(from.o[i] + from.scale * p0[i], above.o[i] + above.scale * p1[i], e));
  const p = mid(view);
  return { o: [at[0] - scale * p[0], at[1] - scale * p[1]], scale, eye, pitch, view };
}
