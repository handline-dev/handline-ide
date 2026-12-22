// What is drawn over the city while it is arranged, the camera up over it (cityAbove.ts): the grid of lots, and over each building a faint
// outline of its lot with its name, its counts and a handle. A building that moves is dragged onto another (reorder.tsx), a bar at its
// side showing where it would go.
import { BACK, BUILD, LOT, SITE, type City } from '#src/town/city.ts';
import type { Rise } from '#src/town/cityAbove.ts';
import { DragSpot } from '#src/town/DragSpot.tsx';
import { MoveMark, MovingGroup, type Moving } from '#src/town/reorder.tsx';
import type { Sign } from '#src/town/Signs.tsx';
import { DEPTH, U } from '#src/town/street.ts';

const PER_BLOCK = 3;
/** The pavement's height, where the outlines lie. */
const CURB = 0.1;

type Props = {
  city: City;
  signs: Record<string, Sign>;
  moving: (key: string) => Moving | undefined;
  up: Rise;
};

type Rect = { x: number; y: number; w: number; h: number };

export function CityPlan({ city, signs, moving, up }: Props) {
  const { view, o, scale } = up;
  /** A rectangle of tiles on the pavement, as the camera sees it: its four corners on the pane, and the box round them. */
  const on = ({ x, y, w, h }: Rect) => {
    const corners = [
      [x, y],
      [x + w, y],
      [x + w, y + h],
      [x, y + h],
    ].map(([tx, ty]) => {
      const [px, py] = view.toPixel(tx * U, CURB, ty * U);
      return [o[0] + scale * px, o[1] + scale * py] as [number, number];
    });
    const [xs, ys] = [corners.map((c) => c[0]), corners.map((c) => c[1])];
    const box: Rect = {
      x: Math.min(...xs),
      y: Math.min(...ys),
      w: Math.max(...xs) - Math.min(...xs),
      h: Math.max(...ys) - Math.min(...ys),
    };
    return { points: corners.map((c) => c.join(',')).join(' '), box };
  };
  const taken = new Set(city.lots.map((l) => `${l.x},${l.y + l.h - BUILD}`));
  taken.add(`${city.site.x},${city.site.y}`);
  taken.add(`${city.square.x},${city.square.y}`);
  return (
    <div className="absolute inset-0 z-10" data-no-walk>
      <svg
        width="100%"
        height="100%"
        role="group"
        aria-label="Your workspaces from above"
        className="pointer-events-none absolute top-0 left-0"
      >
        {city.blocks.flatMap((b) =>
          Array.from({ length: PER_BLOCK }, (_, i) => {
            const [x, y] = [b.x + 1 + i * LOT, b.y + BACK];
            const free = !taken.has(`${x},${y}`);
            return (
              <polygon
                key={`g${x},${y}`}
                points={on({ x, y, w: LOT, h: BUILD }).points}
                fill="none"
                stroke="var(--fg)"
                strokeWidth={free ? 2 : 1.25}
                strokeOpacity={free ? 0.85 : 0.55}
                strokeDasharray={free ? '5 4' : undefined}
              />
            );
          }),
        )}
      </svg>
      {city.lots.map((l) => (
        <House
          key={l.key}
          at={on({ x: l.x, y: l.y + l.h - DEPTH / U, w: l.w, h: DEPTH / U })}
          keyOf={l.key}
          sign={signs[l.key]}
          move={moving(l.key)}
        />
      ))}
      <Site at={on(city.site)} name={signs[SITE]?.name} />
    </div>
  );
}

function Site({ at: { points, box }, name }: { at: { points: string; box: Rect }; name?: string }) {
  return (
    <svg className="pointer-events-none absolute top-0 left-0" width="100%" height="100%">
      <title>{name}</title>
      <polygon points={points} fill="none" stroke="var(--fg)" strokeWidth={1.5} strokeOpacity={0.7} strokeDasharray="5 4" />
      <path
        d={`M${box.x + box.w / 2 - 8} ${box.y + box.h / 2}h16M${box.x + box.w / 2} ${box.y + box.h / 2 - 8}v16`}
        stroke="var(--fg)"
        strokeOpacity={0.7}
        strokeWidth={1.5}
      />
    </svg>
  );
}

type HouseProps = {
  at: { points: string; box: Rect };
  keyOf: string;
  sign?: Sign;
  move?: Moving;
};

/** One building: the outline of its lot over it, its name and counts and, when it moves, the drag over it. */
function House({ at: { points, box }, keyOf, sign, move }: HouseProps) {
  const name = sign?.name ?? keyOf;
  const drags = sign?.page ?? sign?.drags;
  const marks = [sign && sign.decisions > 0 && String(sign.decisions), sign && sign.more > 0 && `+${sign.more}`].filter(Boolean);
  const tint = 'var(--accent)';
  const mid = box.x + box.w / 2;
  return (
    <>
      <svg className="pointer-events-none absolute top-0 left-0" width="100%" height="100%" opacity={move?.carried ? 0.45 : 1}>
        <polygon
          points={points}
          fill={tint}
          fillOpacity={0.16}
          stroke={tint}
          strokeWidth={2}
          strokeDasharray={move?.carried ? '5 3' : undefined}
        />
      </svg>
      <div
        className="pointer-events-none absolute flex -translate-x-1/2 -translate-y-1/2 items-center gap-1 rounded bg-bg/85 px-1.5 py-0.5 text-xs font-semibold whitespace-nowrap"
        style={{ left: mid, top: box.y + box.h * 0.5, opacity: move?.carried ? 0.45 : 1 }}
      >
        <span>{name}</span>
        {marks.length > 0 && <span className="opacity-80">{marks.join('  ')}</span>}
      </div>
      <svg className="absolute top-0 left-0 overflow-visible" width="100%" height="100%">
        <MovingGroup moving={move}>
          <title>{name}</title>
          {move && drags && (
            <DragSpot
              box={{ x: box.x, y: box.y, w: box.w, h: box.h }}
              opens={drags}
              title={name}
              onStart={move.onPick}
              onEnd={move.onEnd}
            />
          )}
          {move?.side && <MoveMark box={{ x: box.x, y: box.y, w: box.w, h: box.h }} side={move.side} scale={1} />}
        </MovingGroup>
      </svg>
    </>
  );
}
