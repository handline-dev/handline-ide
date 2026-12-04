import { chorded } from '@handline/app-core';
// How near the office is shown and where a click on its floor would walk to: a smooth zoom kept in this browser, the wheel or a pinch over
// the office and the + and − buttons at its bottom right; the square under the pointer that a click walks to.
import { Minus, Plus } from 'lucide-react';
import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type RefObject } from 'react';
import { pixelViewOf, ratioFor, type LeanBy, type PixelView, type Shadow } from '#src/town/pixelView.ts';
import { SHADOW } from '#src/town/palette.ts';

/** How much more room a picture's canvas takes at a time for its rows leaning out, in layout pixels. */
const PAD_STEP = 32;
import { usePersisted } from '#src/persist/kv.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { notMine, type Ground } from '#src/town/founder.tsx';
import type { Box } from '#src/town/people.ts';
import { freeAt, tileMiddle, type Spot } from '#src/town/walk.ts';
import { DoorSwing, type Way } from '#src/town/door.tsx';
import type { Front } from '#src/town/office.ts';
import { useScreens, type Lit } from '#src/town/monitors.tsx';

/** How far out and in the office zooms, as a share of its default size (Cast.tsx OFFICE_SCALE). */
export const ZOOM = { min: 0.3, max: 2 } as const;
const START = 1;
/** How much a press of + or − zooms by. */
const PRESS = 1.25;

const held = (z: number) => (Number.isFinite(z) && z > 0 ? Math.min(ZOOM.max, Math.max(ZOOM.min, z)) : START);
/** The zoom `factor` times `z` (over 1 is closer), kept between the ends. */
export const zoomBy = (z: number, factor: number) => held(held(z) * factor);

/** The office's zoom, smooth: the wheel or a pinch over `pane` zooms it as far as it turns; `step` is a press of + (1) or − (-1). */
export function useOfficeZoom(pane: RefObject<HTMLElement | null>) {
  const [zoom, setZoom] = usePersisted<number>('town-office-near', START, held);
  const step = (dir: 1 | -1) => setZoom((z) => zoomBy(z, dir > 0 ? PRESS : 1 / PRESS));
  useEffect(() => {
    const el = pane.current;
    if (!el) return;
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      setZoom((z) => zoomBy(z, Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.002))));
    };
    // The + and − keys too, as the buttons.
    const key = (e: KeyboardEvent) => {
      const dir = e.key === '+' || e.key === '=' ? PRESS : e.key === '-' ? 1 / PRESS : 0;
      if (!dir || chorded(e) || notMine(e.target)) return;
      e.preventDefault();
      setZoom((z) => zoomBy(z, dir));
    };
    el.addEventListener('wheel', wheel, { passive: false });
    window.addEventListener('keydown', key);
    return () => {
      el.removeEventListener('wheel', wheel);
      window.removeEventListener('keydown', key);
    };
  }, [pane, setZoom]);
  return { zoom: held(zoom), step };
}

/** The + and − at the office's bottom right. */
export function ZoomButtons({ zoom, step }: { zoom: number; step: (dir: 1 | -1) => void }) {
  const { rightCover } = useTownShown();
  return (
    <div
      data-no-walk
      style={{ right: 12 + rightCover }}
      className="absolute bottom-3 z-10 flex flex-col rounded-md border border-border bg-bg"
    >
      <IconButton label="Zoom in" disabled={zoom >= ZOOM.max} onClick={() => step(1)}>
        <Plus size={14} />
      </IconButton>
      <IconButton label="Zoom out" disabled={zoom <= ZOOM.min} onClick={() => step(-1)}>
        <Minus size={14} />
      </IconButton>
    </div>
  );
}

/** The square under picture pixel (x, y), where a click walks to, as its four corners in picture pixels, while it is free floor. */
export function useFloorCursor(ground: Pick<Ground, 'floor' | 'toFloor' | 'toPixel' | 'tile'> | null) {
  const [at, setAt] = useState<string | null>(null);
  const over = (x: number, y: number) => {
    const g = ground?.tile ? ground : null;
    const mid = g && tileMiddle(g.tile!, g.toFloor(x, y));
    const on = (v: number, n: number) => v >= 0 && v < n * g!.floor.cell;
    // Off the floor or over a taken square (a desk, a wall), none.
    const onFloor = g && mid && on(mid[0], g.floor.cols) && on(mid[1], g.floor.rows);
    if (!onFloor || !freeAt(g.floor, mid)) return setAt(null);
    const h = g.tile! / 2;
    const corners: Spot[] = [
      [-h, -h],
      [h, -h],
      [h, h],
      [-h, h],
    ];
    setAt(corners.map(([dx, dz]) => g.toPixel(mid[0] + dx, 0, mid[1] + dz).join(',')).join(' '));
  };
  return { at, over, out: () => setAt(null) };
}

/** The square on the floor a click would walk to. */
export function FloorCursor({ at }: { at: string | null }) {
  if (!at) return null;
  return <polygon points={at} className="pointer-events-none fill-accent/20 stroke-accent" strokeWidth={1} />;
}

/** How the office's rows lean as the walk moves the camera on (Inside.tsx Followed); its pictures draw the lean themselves. */
export const Leaning = createContext<LeanBy>({ skew: 0, shift: 0 });

/** Where a canvas drawn at the screen's pixels over a picture `w` by `h` layout pixels goes: room either side for the rows the lean
 *  moves out, in steps so the canvas is seldom made again, and the page's lean on it undone (its own is drawn into it). With `part`, only
 *  that part of the picture (layout pixels), as leant. */
export function useLeant(w: number, h: number, part?: Box) {
  const lean = useContext(Leaning);
  const reach = Math.max(Math.abs(lean.shift), Math.abs(lean.skew * h + lean.shift));
  const pad = PAD_STEP * Math.ceil((reach + 2) / PAD_STEP);
  const across = (y: number) => lean.skew * y + lean.shift;
  const [x0, y0] = part ? [Math.floor(part.x + Math.min(across(part.y), across(part.y + part.h))), Math.floor(part.y)] : [-pad, 0];
  // A part's canvas keeps its size as it moves, so it is not made again.
  const [vw, vh] = part
    ? [Math.ceil(part.w + Math.abs(across(part.y + part.h) - across(part.y))) + 1, Math.ceil(part.h) + 1]
    : [w + 2 * pad, h];
  const ratio = ratioFor(vw, vh, window.devicePixelRatio || 1);
  const style = {
    left: x0,
    top: y0,
    width: vw,
    height: vh,
    imageRendering: 'pixelated',
    transform: `matrix(1, 0, ${-lean.skew}, 1, ${-lean.shift - lean.skew * y0}, 0)`,
  } as const;
  return { lean, pad, ratio, style, at: [x0, y0] as [number, number], view: [vw, vh] as [number, number] };
}

/** A drawing's canvas (`source`, at the picture's own size) shown `scale` times as big at the screen's pixels by the graphics card,
 *  nearest-neighbour: its own lean drawn into it, and the page's lean on it undone, so no step of the way blurs a pixel. `shadows` darken
 *  its floor; the working agents' screens (`lit`) move on it. */
export function Picture({
  source,
  scale,
  shadows,
  drawnAt,
  lit,
  onPoint,
}: {
  source: HTMLCanvasElement;
  scale: number;
  shadows?: readonly Shadow[];
  /** Changes when `source` is drawn again in place. */
  drawnAt?: number;
  lit?: Lit;
  /** The pointer moving over it, leaving it or clicking, at that pixel of the picture. */
  onPoint?: (what: 'move' | 'leave' | 'click', at: [number, number]) => void;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [view, setView] = useState<PixelView | null>(null);
  useLayoutEffect(() => {
    const made = ref.current && pixelViewOf(ref.current);
    setView(made);
    return () => made?.dispose();
  }, []);
  const { lean, pad, ratio, style } = useLeant(source.width * scale, source.height * scale);
  useLayoutEffect(() => {
    view?.show(source, shadows, SHADOW);
    view?.lit(lit ?? null);
  }, [view, source, shadows, drawnAt, lit]);
  useLayoutEffect(() => view?.draw({ scale, ratio, lean, pad }), [view, source, shadows, drawnAt, lit, scale, ratio, lean, pad]);
  useScreens(view, lit);
  // Where the pointer is on the canvas, unleant, then back through the lean drawn into it to the picture's pixel.
  const at = (e: MouseEvent<HTMLCanvasElement>): [number, number] => {
    const [x, y] = [e.nativeEvent.offsetX - pad, e.nativeEvent.offsetY];
    return [(x - lean.skew * y - lean.shift) / scale, y / scale];
  };
  return (
    <canvas
      ref={ref}
      className="absolute origin-top-left"
      style={style}
      onPointerMove={onPoint && ((e) => onPoint('move', at(e)))}
      onPointerLeave={onPoint && ((e) => onPoint('leave', at(e)))}
      onClick={onPoint && ((e) => onPoint('click', at(e)))}
    />
  );
}

/** The office's front wall, its door swinging `swing`: drawn again onto its canvas at each step of the swing and shown at once. */
export function FrontWall({
  front,
  scale,
  swing,
  onDone,
}: {
  front: Front;
  scale: number;
  swing: { way: Way; out?: boolean } | null;
  onDone: () => void;
}) {
  const [drawnAt, setDrawnAt] = useState(0);
  const swingDoor = (angle: number | null) => {
    front.swing(angle === null ? null : { angle, out: !!swing?.out });
    setDrawnAt((n) => n + 1);
  };
  return (
    <>
      <Picture source={front.canvas} scale={scale} drawnAt={drawnAt} />
      {front.door && swing && <DoorSwing way={swing.way} on={front} onAngle={swingDoor} onDone={onDone} />}
    </>
  );
}
