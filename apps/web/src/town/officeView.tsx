// How near the office is shown and where a click on its floor would walk to: a zoom kept in this browser, shown in the steps at which a
// picture pixel is a whole number of screen pixels, from the wheel or a pinch over the office and the zoom at its bottom (ZoomPill);
// the square under the pointer that a click walks to.
import { Maximize, Minus, Plus } from 'lucide-react';
import { useEffect, useMemo, useState, type MouseEvent, type RefObject } from 'react';
import { glideOf } from '#src/town/glide.ts';
import { wheelZoom } from '#src/town/camera.tsx';
export { leantOf, useScreenRatio } from '#src/town/officeLean.ts';

import { usePersisted } from '#src/persist/kv.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import type { Ground } from '#src/town/founder.tsx';
import { freeAt, tileMiddle, type Spot } from '#src/town/walk.ts';

/** How far out and in the office zooms, as a share of its default size (Cast.tsx OFFICE_SCALE). */
export const ZOOM = { min: 0.3, max: 2 } as const;
const START = 1;
/** How much a press of + or − zooms by. */
const PRESS = 1.25;

const held = (z: number) => (Number.isFinite(z) && z > 0 ? Math.min(ZOOM.max, Math.max(ZOOM.min, z)) : START);
/** The zoom `factor` times `z` (over 1 is closer), kept between the ends. */
export const zoomBy = (z: number, factor: number) => held(held(z) * factor);

/** A press of + (1) or − (-1) from zoom `z`: on by PRESS at a time till the scale shown (`shownAt`) changes, or to the end. */
export function pressed(z: number, dir: 1 | -1, shownAt: (zoom: number) => number): number {
  const from = shownAt(held(z));
  let next = held(z);
  for (;;) {
    const after = zoomBy(next, dir > 0 ? PRESS : 1 / PRESS);
    if (after === next || shownAt(after) !== from) return after;
    next = after;
  }
}

/** All the way out from zoom `z`, or, shown (`shownAt`) that far already, back to the default. */
export const overview = (z: number, shownAt: (zoom: number) => number) => (shownAt(held(z)) === shownAt(ZOOM.min) ? START : ZOOM.min);

/** The office's zoom: the wheel or a pinch over `pane` zooms it as far as it turns, shown at the scale `shownAt` gives; `shown` is the scale drawn, `step` is a press
 *  of + (1) or − (-1), `to` sets it, `toggle` goes all the way out, or from there back to the default, `can` says which presses
 *  still change what is shown. */
export function useOfficeZoom(pane: RefObject<HTMLElement | null>, shownAt: (zoom: number) => number) {
  const [zoom, setZoom] = usePersisted<number>('town-office-near', START, held);
  // A press of + or − sets its zoom at once and eases the scale shown to it as the city's does (glide.ts), through scales that are not
  // whole pixels; the wheel and Fit end an ease. `from` is the scale it left, `k` how far it is.
  const [move, setMove] = useState<{ from: number; k: number } | null>(null);
  const glide = useMemo(() => glideOf({ get: () => 0, set: (k) => setMove((m) => (m && k < 1 ? { ...m, k } : null)) }), []);
  const cut = () => {
    glide.still(false);
    setMove(null);
  };
  const now = held(zoom);
  const shown = move ? move.from + (shownAt(now) - move.from) * move.k : shownAt(now);
  const step = (dir: 1 | -1) => {
    const goal = pressed(now, dir, shownAt);
    if (goal === now) return;
    setMove({ from: shown, k: 0 });
    setZoom(goal);
    glide.ease(1);
  };
  useEffect(() => {
    const el = pane.current;
    if (!el) return;
    const wheel = (e: WheelEvent) => {
      const by = wheelZoom(e);
      if (!by) return;
      glide.still(false);
      setMove(null);
      setZoom((z) => zoomBy(z, by));
    };
    el.addEventListener('wheel', wheel, { passive: false });
    return () => el.removeEventListener('wheel', wheel);
  }, [pane, setZoom, glide]);
  useEffect(() => () => glide.still(false), [glide]);
  const changes = (dir: 1 | -1) => shownAt(pressed(now, dir, shownAt)) !== shownAt(now);
  const toggle = () => {
    cut();
    setZoom((z) => overview(z, shownAt));
  };
  return {
    zoom: now,
    shown,
    step,
    to: (z: number) => {
      cut();
      setZoom(held(z));
    },
    toggle,
    can: { in: changes(1), out: changes(-1) },
  };
}

const keepFocus = (e: MouseEvent) => e.preventDefault();

/** How much of the pane's left and right an open window covers (Followed centres the camera on what is left). */
export function useCovers(): [number, number] {
  const { leftCover, rightCover } = useTownShown();
  return [leftCover, rightCover];
}

/** The zoom at the bottom's middle: − and + while each still changes what is shown (`can`), how near it is shown, and Fit, which shows
 *  the whole place. */
export function ZoomPill({
  can,
  step,
  percent,
  onFit,
}: {
  can: { in: boolean; out: boolean };
  step: (dir: 1 | -1) => void;
  percent: number;
  onFit: () => void;
}) {
  const { leftCover, rightCover } = useTownShown();
  return (
    <div className="pointer-events-none absolute bottom-3 z-10 flex justify-center" style={{ left: leftCover, right: rightCover }}>
      {/* A press takes no focus: a focused button is in data-no-walk, and the town's keys would stop till the next click elsewhere. */}
      <div data-no-walk className="pointer-events-auto flex items-center gap-0.5 rounded-lg border border-border bg-bg p-0.5">
        <IconButton label="Zoom out" disabled={!can.out} onMouseDown={keepFocus} onClick={() => step(-1)}>
          <Minus size={14} />
        </IconButton>
        <span className="w-11 text-center text-xs text-muted tabular-nums">{Math.round(percent)}%</span>
        <IconButton label="Zoom in" disabled={!can.in} onMouseDown={keepFocus} onClick={() => step(1)}>
          <Plus size={14} />
        </IconButton>
        <IconButton label="Fit" onMouseDown={keepFocus} onClick={onFit}>
          <Maximize size={14} />
        </IconButton>
      </div>
    </div>
  );
}

/** The square under picture pixel (x, y), where a click walks to, as its four corners in picture pixels, while it is free floor. */
export function useFloorCursor(ground: () => Pick<Ground, 'floor' | 'toFloor' | 'toPixel' | 'tile'> | null) {
  const [at, setAt] = useState<string | null>(null);
  const over = (x: number, y: number) => {
    const now = ground();
    const g = now?.tile ? now : null;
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
