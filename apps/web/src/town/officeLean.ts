// Where the office's canvas goes over its picture, and the screen's pixel ratio it is drawn at.
import { useEffect, useState } from 'react';
import { ratioFor } from '#src/town/gl.ts';
import type { Placed } from '#src/town/Followed.tsx';

/** How much more room a picture's canvas takes at a time for its rows leaning out, in layout pixels. */
const PAD_STEP = 32;

/** The screen's pixels to a layout pixel, heard again when the window moves to a screen with others. */
export function useScreenRatio() {
  const [ratio, setRatio] = useState(() => window.devicePixelRatio || 1);
  useEffect(() => {
    const q = window.matchMedia(`(resolution: ${ratio}dppx)`);
    const moved = () => setRatio(window.devicePixelRatio || 1);
    q.addEventListener('change', moved);
    return () => q.removeEventListener('change', moved);
  }, [ratio]);
  return ratio;
}

/** Where a canvas at the screen's pixels goes over a picture `w` by `h` placed by `placed`, and its top left's picture pixel (`origin`):
 *  over the pane in a walked room, so it is never more than the screen; over the whole picture in one held still, which glides, padded
 *  in steps for the rows the lean moves out. The page's lean on it is undone (its own is drawn into it). */
export function leantOf({ at, lean, pane }: Placed, w: number, h: number) {
  const reach = Math.max(Math.abs(lean.shift), Math.abs(lean.skew * h + lean.shift));
  const pad = PAD_STEP * Math.ceil((reach + 2) / PAD_STEP);
  const [x, y, vw, vh] = pane ? [-at[0], -at[1], Math.ceil(pane[0]), Math.ceil(pane[1])] : [-pad, 0, w + 2 * pad, h];
  const screen = window.devicePixelRatio || 1;
  // The pane is never more than the screen, so it takes the screen's own pixels: the office's scale is whole ones of them.
  const ratio = pane ? screen : ratioFor(vw, vh, screen);
  const style = {
    left: `${x}px`,
    top: `${y}px`,
    width: `${vw}px`,
    height: `${vh}px`,
    transform: `matrix(1, 0, ${-lean.skew}, 1, ${-(lean.shift + lean.skew * y)}, 0)`,
  };
  return { origin: [x, y] as [number, number], ratio, style, canvas: [Math.round(vw * ratio), Math.round(vh * ratio)] as [number, number] };
}
