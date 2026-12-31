// Fit, the button in the zoom at the bottom: the whole town or room in the pane, its middle in the middle, the view off the founder till
// it moves (lookAround.ts). M does the same, and from there goes back to the founder.
import type { RefObject } from 'react';
import { usePan } from '#src/town/arrangePan.ts';
import type { Camera } from '#src/town/camera.tsx';
import type { Crowd } from '#src/town/crowd.ts';
import type { Founder } from '#src/town/founder.tsx';
import { useFollowView, useLookAround, type Look } from '#src/town/lookAround.ts';
import type { Drawn } from '#src/town/office.ts';
import { useCovers, zoomBy } from '#src/town/officeView.tsx';
import { roomFit } from '#src/town/pan.ts';
import type { Pair, Shape } from '#src/town/zoom.ts';

type ToFloor = (x: number, y: number) => Pair;

/** How much of the pane Fit lets a room take: nearly all of it, as each step down in whole pixels halves a small zoom. */
const FIT_SHARE = 0.95;

/** The city's: all the way out, on the middle of what is drawn (`shape`). */
export function cityFit({ camera, look, shape, toFloor }: { camera: Camera; look: Look; shape: Shape; toFloor: ToFloor }) {
  const fit = () => {
    const [left, right] = shape.side(shape.bottom);
    look.show(toFloor((left + right) / 2, (shape.top + shape.bottom) / 2));
    camera.fit();
  };
  const toggle = () => {
    if (!camera.out() || !look.hold()) return fit();
    look.back();
    camera.toggle();
  };
  return { fit, toggle };
}

/** The drags that move an office's view, its view after whom is followed, how much of it windows cover, and its Fit: the room in what of the `pane` no window covers (`covers`,
 *  left and right), at the zoom that shows a scale that fits. Arranged, `hold` puts the room's middle in the pane's; else the look does. */
export function useOfficeLook(at: {
  element: RefObject<HTMLElement | null>;
  founder: Founder;
  crowd: Crowd;
  drawn: Drawn;
  /** A drag looks round. */
  on: boolean;
  /** Arranged: a drag on the bare floor moves the view while nothing is carried (`free`). */
  arranged: boolean;
  free: () => boolean;
  pane: Pair;
  /** The scale the picture is drawn at, the scale at the usual size, and what a scale that must fit is drawn at. */
  scale: number;
  usual: number;
  within: (scale: number) => number;
  /** The office's zoom (officeView.tsx). */
  zoom: { zoom: number; to: (zoom: number) => void };
}) {
  const {
    drawn,
    pane: [pw, ph],
  } = at;
  const covers = useCovers();
  const [left, right] = covers;
  // Arranged, the founder does not walk: a drag on the bare floor moves the view.
  const { hold, setHold, press } = usePan({
    pane: at.element,
    on: at.arranged,
    start: () => at.founder.get()?.at ?? drawn.ground.entry,
    ground: drawn.ground,
    size: [drawn.plan.frame.w, drawn.plan.frame.d],
    scale: at.scale,
    free: at.free,
  });
  // Outside Arrange, a drag looks round the office till the founder moves.
  const look = useLookAround({
    pane: at.element,
    founder: at.founder,
    on: at.on,
    view: () => ({ ground: drawn.ground, scale: at.scale, size: [drawn.plan.frame.w, drawn.plan.frame.d] }),
  });
  // A person followed (following.ts): the view eases after it, walking or at its seat, till the founder moves or drags the view.
  useFollowView(look, at.crowd);
  const whole = () => roomFit(drawn.shape, [pw - left - right, ph], FIT_SHARE);
  /** The zoom and the floor point Fit goes to. */
  const goal = () => {
    const { scale, mid } = whole();
    return { zoom: zoomBy(at.within(scale) / at.usual, 1), mid: drawn.ground.toFloor(...mid) };
  };
  const fit = () => {
    if (pw <= 0) return;
    const { zoom, mid } = goal();
    at.zoom.to(zoom);
    (at.arranged ? setHold : look.show)(mid);
  };
  const toggle = () => {
    const { zoom, mid } = goal();
    // Arranged, the view is always held somewhere: on the middle is Fit's.
    const onMiddle = at.arranged ? String(hold) === String(mid) : !!look.hold();
    if (!onMiddle || at.zoom.zoom !== zoom) return fit();
    at.zoom.to(1);
    if (at.arranged) setHold(at.founder.get()?.at ?? drawn.ground.entry);
    else look.back();
  };
  return { hold, press, look, covers, whole: { fit, toggle } };
}
