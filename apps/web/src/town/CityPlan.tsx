// What is drawn over the city while it is arranged, the camera up over it (cityAbove.ts): over each house a faint outline of its place
// with its name and counts. A house is dragged to any free spot on the lawn and turned with R or its right-click menu; the paving of its
// path follows (city.ts). The HQ stays where it is.
import { useState, type PointerEvent as ReactPointerEvent } from 'react';
import { fits, footprint, HQ, SITE, turnedOn, type Area, type City, type Lot, type HouseSpot } from '#src/town/city.ts';
import type { Rise } from '#src/town/cityAbove.ts';
import { useMenuAt } from '#src/town/CityMenu.tsx';
import type { Sign } from '#src/town/Signs.tsx';
import { U } from '#src/town/street.ts';
import { useTurnHouseKey } from '#src/town/useArrange.ts';

/** The pavement's height, where the outlines lie. */
const CURB = 0.1;

type Props = {
  city: City;
  signs: Record<string, Sign>;
  onPlace: (key: string, spot: HouseSpot) => void;
  up: Rise;
};

type Box = { x: number; y: number; w: number; h: number };

/** The spot a house takes turned a quarter more, when it fits there. */
export function turnedSpot(city: City, key: string): HouseSpot | null {
  const lot = city.lots.find((l) => l.key === key);
  if (!lot || lot.key === HQ) return null;
  const spot = turnedOn(lot);
  const others = city.lots.filter((l) => l.key !== key).map(footprint);
  return fits(city, footprint({ ...lot, ...spot }), [...others, city.site]) ? spot : null;
}

export function CityPlan({ city, signs, onPlace, up }: Props) {
  const { view, o, scale } = up;
  const [picked, setPicked] = useState<string | null>(null);
  const [drag, setDrag] = useState<{ key: string; spot: HouseSpot; fit: boolean } | null>(null);
  const menuAt = useMenuAt();
  const toPane = (tx: number, ty: number): [number, number] => {
    const [px, py] = view.toPixel(tx * U, CURB, ty * U);
    return [o[0] + scale * px, o[1] + scale * py];
  };
  /** The tile under a point of the pane: the picture's ground inverted, a few steps from the middle of the city. */
  const tileAt = (x: number, y: number): [number, number] => {
    let t: [number, number] = [city.w / 2, city.h / 2];
    for (let i = 0; i < 6; i++) {
      const [p, a, b] = [toPane(...t), toPane(t[0] + 1, t[1]), toPane(t[0], t[1] + 1)];
      const [ax, ay, bx, by] = [a[0] - p[0], a[1] - p[1], b[0] - p[0], b[1] - p[1]];
      const det = ax * by - bx * ay;
      const [rx, ry] = [x - p[0], y - p[1]];
      t = [t[0] + (rx * by - bx * ry) / det, t[1] + (ax * ry - ay * rx) / det];
    }
    return t;
  };
  /** A rectangle of tiles on the pavement, as the camera sees it: its four corners on the pane, and the box round them. */
  const on = ({ x, y, w, h }: Area) => {
    const corners = [toPane(x, y), toPane(x + w, y), toPane(x + w, y + h), toPane(x, y + h)];
    const [xs, ys] = [corners.map((c) => c[0]), corners.map((c) => c[1])];
    const box: Box = { x: Math.min(...xs), y: Math.min(...ys), w: Math.max(...xs) - Math.min(...xs), h: Math.max(...ys) - Math.min(...ys) };
    return { points: corners.map((c) => c.join(',')).join(' '), box };
  };
  const turn = (key: string) => {
    const spot = turnedSpot(city, key);
    if (spot) onPlace(key, spot);
  };
  useTurnHouseKey(picked, turn);
  const start = (lot: Lot, e: ReactPointerEvent<SVGPolygonElement>) => {
    setPicked(lot.key);
    if (lot.key === HQ || e.button !== 0) return;
    const r = e.currentTarget.ownerSVGElement?.getBoundingClientRect();
    if (!r) return;
    const grab = tileAt(e.clientX - r.left, e.clientY - r.top);
    const others = [...city.lots.filter((l) => l.key !== lot.key).map(footprint), city.site];
    const fitsAt = (spot: HouseSpot) => fits(city, footprint({ ...lot, ...spot }), others);
    let last: HouseSpot = lot;
    let moved = false;
    const move = (ev: PointerEvent) => {
      const [tx, ty] = tileAt(ev.clientX - r.left, ev.clientY - r.top);
      const spot: HouseSpot = { x: Math.round(lot.x + tx - grab[0]), y: Math.round(lot.y + ty - grab[1]), turn: lot.turn };
      if (spot.x === last.x && spot.y === last.y) return;
      moved = true;
      last = spot;
      setDrag({ key: lot.key, spot, fit: fitsAt(spot) });
    };
    const end = (ev: PointerEvent) => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', end);
      window.removeEventListener('pointercancel', end);
      setDrag(null);
      if (moved && ev.type === 'pointerup' && fitsAt(last)) onPlace(lot.key, last);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', end);
    window.addEventListener('pointercancel', end);
  };
  const openMenu = (key: string) => {
    setPicked(key);
    menuAt(key);
  };
  const letGo = (e: ReactPointerEvent<HTMLDivElement>) => e.target === e.currentTarget && setPicked(null);
  const ghost = drag && city.lots.find((l) => l.key === drag.key);
  return (
    <div className="absolute inset-0 z-10" data-no-walk onPointerDown={letGo}>
      <svg
        width="100%"
        height="100%"
        role="group"
        aria-label="Your workspaces from above"
        className="pointer-events-none absolute top-0 left-0"
      >
        <Site at={on(city.site)} name={signs[SITE]?.name} />
        {city.lots.map((l) => {
          const sign = signs[l.key];
          return (
            <House
              key={l.key}
              at={on(footprint(l))}
              name={sign?.name ?? (l.key === HQ ? 'Your HQ' : l.key)}
              marks={[sign?.decisions ? String(sign.decisions) : '', sign?.more ? `+${sign.more}` : ''].filter(Boolean)}
              picked={picked === l.key}
              carried={drag?.key === l.key}
              fixed={l.key === HQ}
              onPress={(e) => start(l, e)}
              onMenu={() => openMenu(l.key)}
            />
          );
        })}
        {drag && ghost && (
          <polygon
            points={on(footprint({ ...ghost, ...drag.spot })).points}
            fill={drag.fit ? 'var(--accent)' : 'var(--danger)'}
            fillOpacity={0.25}
            stroke={drag.fit ? 'var(--accent)' : 'var(--danger)'}
            strokeWidth={2.5}
          />
        )}
      </svg>
    </div>
  );
}

function Site({ at: { points, box }, name }: { at: { points: string; box: Box }; name?: string }) {
  return (
    <g className="pointer-events-none">
      <title>{name}</title>
      <polygon points={points} fill="none" stroke="var(--fg)" strokeWidth={1.5} strokeOpacity={0.7} strokeDasharray="5 4" />
      <path
        d={`M${box.x + box.w / 2 - 8} ${box.y + box.h / 2}h16M${box.x + box.w / 2} ${box.y + box.h / 2 - 8}v16`}
        stroke="var(--fg)"
        strokeOpacity={0.7}
        strokeWidth={1.5}
      />
    </g>
  );
}

type HouseProps = {
  at: { points: string; box: Box };
  name: string;
  marks: string[];
  picked: boolean;
  carried: boolean;
  fixed: boolean;
  onPress: (e: ReactPointerEvent<SVGPolygonElement>) => void;
  onMenu: () => void;
};

/** One house: the outline of its place over it, its name and counts, and the drag. */
function House({ at: { points, box }, name, marks, picked, carried, fixed, onPress, onMenu }: HouseProps) {
  const tint = 'var(--accent)';
  return (
    <g opacity={carried ? 0.45 : 1}>
      <title>{name}</title>
      <polygon
        points={points}
        fill={tint}
        fillOpacity={picked ? 0.28 : 0.16}
        stroke={tint}
        strokeWidth={picked ? 3 : 2}
        strokeDasharray={carried ? '5 3' : undefined}
        className={`pointer-events-auto ${fixed ? '' : 'cursor-grab'}`}
        onPointerDown={onPress}
        onContextMenu={onMenu}
      />
      <foreignObject x={box.x} y={box.y + box.h / 2 - 12} width={box.w} height={24} className="pointer-events-none overflow-visible">
        <div className="flex h-full items-center justify-center">
          <div className="flex items-center gap-1 rounded bg-bg/85 px-1.5 py-0.5 text-xs font-semibold whitespace-nowrap">
            <span>{name}</span>
            {marks.length > 0 && <span className="opacity-80">{marks.join('  ')}</span>}
          </div>
        </div>
      </foreignObject>
    </g>
  );
}
