// The tour's camera: the scale and the held picture pixel of an example office, and what it lights, move together from one stop to the
// next over one ease (the zoom buttons' glide, glide.ts, with a slow start as well as a slow end).
import { useEffect, useState } from 'react';
import { litFrame } from '#src/town/pan.ts';
import { SPOT_PAD } from '#src/town/lit.ts';
import type { Drawn } from '#src/town/office.ts';
import { useSpot } from '#src/town/Spotlight.tsx';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import type { SpotKeys } from '#src/town/lit.ts';
import type { Pair } from '#src/town/zoom.ts';

/** How long a step from one stop to the next takes. */
export const TOUR_MS = 650;

/** Where the camera stands at a stop; `ready` once the pane is measured, before which it only places itself. */
export type TourView = { scale: number; mid: Pair | null; spot: SpotKeys | null; ready: boolean };

/** What is shown `k` (0 to 1) of the way, by an ease in and out: the camera's scale and middle, and what was lit and is. */
export type TourShown = { scale: number; mid: Pair | null; spot: SpotKeys | null; from: SpotKeys | null; k: number };

/** `k` of the way through an ease in and out. */
export const easedInOut = (k: number) => (k < 0.5 ? 4 * k ** 3 : 1 - (-2 * k + 2) ** 3 / 2);

const keyOf = (v: TourView) => `${v.ready}|${v.scale}|${v.mid}|${typeof v.spot === 'string' ? v.spot : v.spot?.join(',')}`;

const lerp = (a: number, b: number, k: number) => a + (b - a) * k;

/** `goal` as it is shown: put where it is at once, else (`glides`) reached over TOUR_MS from wherever the camera was. */
function useTourEase(goal: TourView, glides: boolean): TourShown {
  const [run, setRun] = useState<{ from: TourShown; to: TourView; k: number }>({
    from: { ...goal, from: goal.spot, k: 1 },
    to: goal,
    k: 1,
  });
  const shownOf = (r: typeof run): TourShown => {
    const e = easedInOut(r.k);
    const { from, to } = r;
    return {
      scale: lerp(from.scale, to.scale, e),
      mid: from.mid && to.mid ? [lerp(from.mid[0], to.mid[0], e), lerp(from.mid[1], to.mid[1], e)] : to.mid,
      spot: to.spot,
      from: from.spot,
      k: e,
    };
  };
  if (keyOf(goal) !== keyOf(run.to)) {
    const still = !glides || !run.to.ready || !goal.ready || matchMedia('(prefers-reduced-motion: reduce)').matches;
    // A step that comes in the middle of another starts from where the camera is.
    setRun({ from: { ...shownOf(run), spot: run.to.spot, from: run.to.spot }, to: goal, k: still ? 1 : 0 });
  }
  const to = run.to;
  useEffect(() => {
    if (run.k >= 1) return;
    const start = performance.now();
    let frame = 0;
    const tick = (now: number) => {
      const k = Math.min(1, (now - start) / TOUR_MS);
      setRun((r) => (r.to === to ? { ...r, k } : r));
      if (k < 1) frame = requestFrame(tick);
    };
    frame = requestFrame(tick);
    return () => cancelFrame(frame);
    // Only a new stop starts the ease.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [to]);
  return shownOf(run);
}

/** The camera of an example office at `spot` (null for the whole room, undefined outside the tour, where it stays at the zoom `shown`): the
 *  lit box brought up close with the view kept inside the walls (pan.ts litFrame), reached by an ease. `still` is the room fitted to the
 *  pane, null before it is measured. */
export function useTourView(
  at: {
    drawn: Drawn;
    spot: SpotKeys | null | undefined;
    shown: number;
    still: { fit: number; mid: Pair; pane: Pair; within: (scale: number) => number } | null;
  },
  demo: boolean,
): TourShown {
  const { drawn, spot, shown, still } = at;
  const lit = useSpot({ drawn, spot });
  const near =
    still && lit ? litFrame({ shape: drawn.shape, lit, pane: still.pane, fit: still.fit, pad: SPOT_PAD, shown: still.within }) : null;
  const goal = { scale: near?.scale ?? shown, mid: near?.mid ?? still?.mid ?? null, spot: spot ?? null, ready: !!still };
  return useTourEase(goal, demo && spot !== undefined);
}
