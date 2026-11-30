// How near the office is shown and where a click on its floor would walk to: a smooth zoom kept in this browser, the wheel or a pinch over
// the office and the + and − buttons at its bottom right; the square under the pointer that a click walks to.
import { Minus, Plus } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';
import { usePersisted } from '#src/persist/kv.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { notMine, type Ground } from '#src/town/founder.tsx';
import { freeAt, tileMiddle, type Spot } from '#src/town/walk.ts';

/** How far out and in the office zooms, as a share of its picture's own size. */
export const ZOOM = { min: 0.5, max: 3 } as const;
const START = 1;
/** How much a press of + or − zooms by. */
const PRESS = 1.25;

const held = (z: number) => (Number.isFinite(z) && z > 0 ? Math.min(ZOOM.max, Math.max(ZOOM.min, z)) : START);
/** The zoom `factor` times `z` (over 1 is closer), kept between the ends. */
export const zoomBy = (z: number, factor: number) => held(held(z) * factor);

/** The office's zoom, smooth: the wheel or a pinch over `pane` zooms it as far as it turns; `step` is a press of + (1) or − (-1). */
export function useOfficeZoom(pane: RefObject<HTMLElement | null>) {
  const [zoom, setZoom] = usePersisted<number>('town-office-zoom', START, held);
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
      if (!dir || e.metaKey || e.ctrlKey || e.altKey || notMine(e.target)) return;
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
  return (
    <div data-no-walk className="absolute right-3 bottom-3 z-10 flex flex-col rounded-md border border-border bg-bg">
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
    if (!g || !mid || !on(mid[0], g.floor.cols) || !on(mid[1], g.floor.rows) || !freeAt(g.floor, mid)) return setAt(null);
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
