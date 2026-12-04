import { chorded } from '@handline/app-core';
// The city's view: zoom and where its picture sits (zoom.ts): on the founder at every zoom but the whole town. The wheel zooms at once,
// a button or key eases there. Lives outside React, so only what draws by it follows it.
import { useEffect, useEffectEvent, useLayoutEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { notMine, type Founder, type Ground } from '#src/town/founder.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { eased, keepPoint, rangeOf, scaleAt, settle, stepped, zoomed, zooms, type Pair, type Shape } from '#src/town/zoom.ts';

/** What the view is of: the picture's size, the pane's, the founder's spot in the picture, if it is there, what of the picture is
 *  drawn on, and the close-up's scale. */
type Scene = { size: Pair; pane: Pair; spot: () => Pair | null; shape?: Shape; close: number; aside: number };

let kept: { level: number; o: Pair } = { level: 1, o: [0, 0] };
/** How long a step by a button or a key takes to ease to its level. */
const EASE_MS = 150;

function cameraOf() {
  const all = new Set<() => void>();
  const s = { ...kept, scene: null as Scene | null, at: `${Math.round(kept.o[0])},${Math.round(kept.o[1])}` };
  /** Rests the picture where it belongs now; tells whoever follows it when it moved, or when `changed` already. */
  const rest = (changed = false) => {
    const v = s.scene;
    if (!v) return;
    s.o = settle({ o: s.o, spot: v.spot(), level: s.level, size: v.size, pane: v.pane, shape: v.shape, close: v.close, aside: v.aside });
    kept = { level: s.level, o: s.o };
    const at = `${Math.round(s.o[0])},${Math.round(s.o[1])}`;
    if (at === s.at && !changed) return;
    s.at = at;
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
    cancelAnimationFrame(glide.frame);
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
      if (k < 1) glide.frame = requestAnimationFrame(tick);
      else glide.goal = null;
    };
    glide.frame = requestAnimationFrame(tick);
  };
  const aim = () => glide.goal ?? s.level;
  return {
    subscribe: (l: () => void) => {
      all.add(l);
      return () => void all.delete(l);
    },
    level: () => s.level,
    /** The picture's top left in the pane, in whole pixels, as "x,y". */
    at: () => s.at,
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
    /** The whole town, or from it back to the close-up on the founder. */
    toggle: () => ease(aim() === 0 ? 1 : 0),
    /** The view is going away: an easing ends where it was going, so that is what is kept. */
    leave: () => still(true),
  };
}

export type Camera = ReturnType<typeof cameraOf>;

/** The view of a picture of `size` in `pane` with the founder on `ground`, what is drawn on it filling the pane (`shape`): the camera, its
 *  level (0 the whole town, 1 the close-up), the scale to draw at, and whether there is anything to zoom. */
export function useCamera({
  founder,
  ground,
  size: [w, h],
  pane: [pw, ph],
  shape,
  close,
}: {
  founder: Founder;
  ground: Ground;
  size: Pair;
  pane: Pair;
  shape?: Shape;
  /** The close-up's scale. */
  close: number;
}) {
  const [camera] = useState(cameraOf);
  const { aside } = useTownShown();
  useLayoutEffect(() => {
    // A pane not yet measured has no middle to keep the founder near.
    if (pw <= 0 || ph <= 0) return;
    camera.look({
      size: [w, h],
      pane: [pw, ph],
      spot: () => {
        const me = founder.get();
        return me ? ground.toPixel(me.at[0], 0, me.at[1]) : null;
      },
      shape,
      close,
      aside,
    });
    return founder.subscribe(camera.moved);
  }, [camera, founder, ground, w, h, pw, ph, shape, close, aside]);
  useEffect(() => camera.leave, [camera]);
  const level = useSyncExternalStore(camera.subscribe, camera.level);
  const range = rangeOf([w, h], [pw, ph], close);
  const can = zooms(range);
  return { camera, level: can ? level : 1, scale: scaleAt(level, range), can, whole: can && level === 0 };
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

/** The city's own keys, while it is shown: / calls `find` (search), M calls `toggle` (the whole town, or back). */
export function useCityKeys(on: { find: () => void; toggle: () => void }) {
  const key = useEffectEvent((e: KeyboardEvent) => {
    if (e.repeat || chorded(e) || notMine(e.target)) return;
    if (e.key === '/') on.find();
    else if (e.code === 'KeyM') on.toggle();
    else return;
    e.preventDefault();
  });
  useEffect(() => {
    const down = (e: KeyboardEvent) => key(e);
    window.addEventListener('keydown', down);
    return () => window.removeEventListener('keydown', down);
  }, []);
}

/** The picture placed in the pane where the camera has it; only this follows each step and each turn of the wheel. */
export function Placed({ camera, children }: { camera: Camera; children: ReactNode }) {
  const [x, y] = useSyncExternalStore(camera.subscribe, camera.at).split(',').map(Number);
  return (
    <div className="absolute top-0 left-0" style={{ transform: `translate(${x}px, ${y}px)` }}>
      {children}
    </div>
  );
}
