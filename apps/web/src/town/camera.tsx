// The city's view: zoom and where its picture sits (zoom.ts): on the founder at every zoom. The wheel zooms at once,
// a button or key eases there. Lives outside React, so only what draws by it follows it.
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { notMine, type Founder, type Ground } from '#src/town/founder.tsx';
import { useShortcut } from '#src/ui/shortcut.ts';
import { eased, keepPoint, rangeOf, scaleAt, settle, stepped, zoomed, zooms, type Pair, type Shape } from '#src/town/zoom.ts';
import { aimOf, type Middle } from '#src/town/aim.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import { leanBy } from '#src/town/pan.ts';
import type { Look } from '#src/town/lookAround.ts';
import { whereabouts } from '#src/town/whereabouts.ts';

/** How the picture changes as the camera moves across (aim.ts): where its middle-depth points are, the camera's `span` (metres), and
 *  for a camera at an x the founder's spot, if it is there, and what of the picture is drawn on. */
export type Aim = { middle: Middle; span: Pair; at: (eye: number) => { spot: Pair | null; shape: Shape } };

/** What the view is of: the picture's size, the pane's, the camera's aim, and the close-up's scale. */
type Scene = { size: Pair; pane: Pair; aim: Aim; close: number };

/** How long a step by a button or a key takes to ease to its level. */
const EASE_MS = 150;

function cameraOf() {
  const all = new Set<() => void>();
  const s = { ...whereabouts.get().sight, scene: null as Scene | null, at: '' };
  /** Rests the picture where it belongs now, the camera across from the pane's middle; tells whoever follows it when it moved, or when
   *  `changed` already. */
  const rest = (changed = false) => {
    const v = s.scene;
    if (!v) return;
    const { level, o: was } = s;
    const place = (eye: number) => {
      const { spot, shape } = v.aim.at(eye);
      return settle({ o: was, spot, level, size: v.size, pane: v.pane, shape, close: v.close });
    };
    const scale = scaleAt(level, rangeOf(v.size, v.pane, v.close));
    const from = s.eye ?? (v.aim.span[0] + v.aim.span[1]) / 2;
    const aimed = aimOf({ place, middle: v.aim.middle, pane: v.pane[0], scale, span: v.aim.span, from });
    [s.o, s.eye] = [aimed.o, aimed.eye];
    const at = `${Math.round(s.o[0])},${Math.round(s.o[1])},${s.eye}`;
    if (at === s.at && !changed) return;
    s.at = at;
    whereabouts.looked({ level, o: s.o, eye: s.eye });
    all.forEach((l) => l());
  };
  /** To `level`, about the founder (settle); before it is out, the pane's middle kept still. */
  const to = (level: number) => {
    const v = s.scene;
    if (!v || level === s.level) return;
    const range = rangeOf(v.size, v.pane, v.close);
    const middle: Pair = [v.pane[0] / 2, v.pane[1] / 2];
    s.o = keepPoint({ o: s.o, p: middle, from: scaleAt(s.level, range), to: scaleAt(level, range) });
    s.level = level;
    rest(true);
  };
  const range = () => (s.scene ? rangeOf(s.scene.size, s.scene.pane, s.scene.close) : { min: 1, max: 1 });
  // A step by a button or a key eases to its level over a few frames; `goal` is where it is going, null when it is there.
  const glide = { goal: null as number | null, frame: 0 };
  /** Ends an easing where it is going (`settled`) or where it has got to. */
  const still = (settled: boolean) => {
    cancelFrame(glide.frame);
    if (settled && glide.goal !== null) to(glide.goal);
    glide.goal = null;
  };
  const ease = (level: number) => {
    still(false);
    if (!s.scene || level === s.level) return;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return to(level);
    const [from, start] = [s.level, performance.now()];
    glide.goal = level;
    const tick = (now: number) => {
      const k = Math.min(1, (now - start) / EASE_MS);
      to(eased(from, level, k));
      if (k < 1) glide.frame = requestFrame(tick);
      else glide.goal = null;
    };
    glide.frame = requestFrame(tick);
  };
  const aim = () => glide.goal ?? s.level;
  return {
    subscribe: (l: () => void) => {
      all.add(l);
      return () => void all.delete(l);
    },
    level: () => s.level,
    /** The picture's top left in the pane, in whole pixels, as "x,y", and where the camera stands across, as ",eye". */
    at: () => s.at,
    /** Where the camera stands across, in metres; null before the view is first placed. */
    eye: () => s.eye,
    /** The scale the picture is drawn at now. */
    scale: () => scaleAt(s.level, range()),
    look: (scene: Scene) => {
      s.scene = scene;
      rest(true);
    },
    moved: () => rest(),
    /** Closer by `factor` (under 1 is farther), at once: the wheel's own steps are small. */
    zoom: (factor: number) => {
      still(false);
      to(zoomed(s.level, factor, range()));
    },
    /** A press of + or -, from where the last press is going. */
    step: (dir: 1 | -1) => ease(stepped(aim(), dir)),
    /** All the way out, or from there back to the close-up. */
    toggle: () => ease(aim() === 0 ? 1 : 0),
    /** All the way out. */
    fit: () => ease(0),
    /** The view is going away: an easing ends where it was going, so that is what is kept. */
    leave: () => still(true),
  };
}

export type Camera = ReturnType<typeof cameraOf>;

/** The view of a picture of `size` in `pane` with the founder in it: `look` says, for a camera standing across from an x, where a point
 *  on the ground is drawn and what of the picture is drawn on, which fills the pane. The camera, its level (0 all the way out, 1 the
 *  close-up), the scale to draw at, and whether there is anything to zoom. */
export function useCamera({
  founder,
  size: [w, h],
  pane: [pw, ph],
  look,
  middle,
  span,
  close,
  away,
}: {
  founder: Founder;
  size: Pair;
  pane: Pair;
  look: (eye: number) => { toPixel: Ground['toPixel']; shape: Shape };
  middle: Middle;
  span: Pair;
  /** The close-up's scale. */
  close: number;
  /** The floor point a drag moved the view to, held instead of the founder (lookAround.ts). */
  away?: Look;
}) {
  const [camera] = useState(cameraOf);
  const [m0, m1, s0, s1] = [...middle, ...span];
  useLayoutEffect(() => {
    // A pane not yet measured has no middle to keep the founder near.
    if (pw <= 0 || ph <= 0) return;
    const at = (eye: number) => {
      const { toPixel, shape } = look(eye);
      const me = away?.hold() ?? founder.get()?.at;
      return { spot: me ? toPixel(me[0], 0, me[1]) : null, shape };
    };
    camera.look({ size: [w, h], pane: [pw, ph], aim: { middle: [m0, m1], span: [s0, s1], at }, close });
    const offs = [founder.subscribe(camera.moved), ...(away ? [away.subscribe(camera.moved)] : [])];
    return () => offs.forEach((off) => off());
  }, [camera, founder, look, away, m0, m1, s0, s1, w, h, pw, ph, close]);
  useEffect(() => camera.leave, [camera]);
  const level = useSyncExternalStore(camera.subscribe, camera.level);
  const range = rangeOf([w, h], [pw, ph], close);
  const can = zooms(range);
  return { camera, level: can ? level : 1, scale: scaleAt(level, range), can, farthest: can && level === 0 };
}

/** The wheel over `pane` zooms about the founder, a trackpad's pinch (a wheel with Ctrl) faster for its small steps; not over a field
 *  or a list in the pane, which scrolls. */
export function useWheelZoom(pane: HTMLElement | null, camera: Camera) {
  useEffect(() => {
    if (!pane) return;
    const wheel = (e: WheelEvent) => {
      if (notMine(e.target)) return;
      e.preventDefault();
      const turned = e.deltaY * (e.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16 : 1);
      camera.zoom(Math.exp(-turned * (e.ctrlKey ? 0.01 : 0.002)));
    };
    pane.addEventListener('wheel', wheel, { passive: false });
    return () => pane.removeEventListener('wheel', wheel);
  }, [pane, camera]);
}

/** The city's own keys, while it is shown in `pane`: / calls `find` (search), M calls `toggle` (all the way out, or back), + and - call
 *  `step`, as in an office. None while the city is under an office it covers (Town.tsx, inert), whose keys they are. */
export function useCityKeys(pane: HTMLElement | null, on: { find: () => void; toggle: () => void; step: (dir: 1 | -1) => void }) {
  const mine = (e: KeyboardEvent) => !notMine(e.target) && !pane?.closest('[inert]');
  const once = (e: KeyboardEvent) => mine(e) && !e.repeat;
  useShortcut('town.zoomIn', () => on.step(1), { overCover: true, when: mine });
  useShortcut('town.zoomOut', () => on.step(-1), { overCover: true, when: mine });
  useShortcut('town.find', on.find, { overCover: true, when: once });
  useShortcut('town.overview', on.toggle, { overCover: true, when: once });
}

/** The picture placed in the pane where the camera has it, moved at each step and each turn of the wheel outside React renders; what is
 *  in it, placed from a camera standing across from `from.eye`, leans to where the camera stands now. */
export function Placed({ camera, from, children }: { camera: Camera; from: { eye: number; side: Pair }; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  const [eye, a, b] = [from.eye, ...from.side];
  useLayoutEffect(() => {
    const put = () => {
      const [x, y] = camera.at().split(',').map(Number);
      const { skew, shift } = leanBy([a, b], (camera.eye() ?? eye) - eye, camera.scale());
      if (ref.current) ref.current.style.transform = `translate(${x}px, ${y}px) matrix(1, 0, ${skew}, 1, ${shift}, 0)`;
    };
    put();
    return camera.subscribe(put);
  }, [camera, eye, a, b]);
  // A layer of its own, which the page moves at each step without painting again what lies over it (a window, the controls).
  return (
    <div ref={ref} className="absolute top-0 left-0 origin-top-left will-change-transform">
      {children}
    </div>
  );
}
