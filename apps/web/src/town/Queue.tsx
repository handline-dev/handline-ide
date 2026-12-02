// The queue at the HQ's door (places.ts): those waiting for the founder stand in line behind its rope, facing the door, the first nearest
// it; a click on one opens what it waits for. Drawn by the graphics card as the founder is (figures.tsx), hidden where the city stands
// nearer.
import type { Cover } from '#src/town/cover.ts';
import { Figures } from '#src/town/figures.tsx';
import type { Ground } from '#src/town/founder.tsx';
import { WALKERS } from '#src/town/look.ts';
import { walkColumn } from '#src/town/people.ts';
import type { Waiting } from '#src/town/places.ts';
import { inQueue, QUEUE_MOST, type Door } from '#src/town/street.ts';
import { walkerSprite } from '#src/town/walking.tsx';

/** Round the queue's sprites, in steps of this many picture pixels, so its canvas is seldom made again as the camera moves. */
const STEP = 8;
/** The part of a cell's width its figure takes, in its middle: what a click on it hits. */
const BODY = 0.4;

export function Queue({
  hq,
  queue,
  ground,
  cover,
  fresh,
  w,
  h,
  scale,
  onOpen,
}: {
  /** The HQ's door, which the queue stands beside. */
  hq: Door;
  queue: readonly Waiting[];
  ground: Ground;
  cover: Cover;
  fresh: unknown;
  w: number;
  h: number;
  scale: number;
  onOpen: (opens: string, title: string) => void;
}) {
  const shown = queue.slice(0, QUEUE_MOST);
  if (!shown.length) return null;
  const sprites = shown.map((p, k) =>
    walkerSprite(`queue:${p.key}`, ground, { sheet: WALKERS, at: inQueue(hq, k), col: walkColumn('left', 0), row: p.row, flip: false }),
  );
  const boxes = sprites.map((s) => s.box);
  const [x0, y0] = [Math.min(...boxes.map((b) => b.x)), Math.min(...boxes.map((b) => b.y))];
  const [x1, y1] = [Math.max(...boxes.map((b) => b.x + b.w)), Math.max(...boxes.map((b) => b.y + b.h))];
  const part = {
    x: STEP * Math.floor(x0 / STEP) - STEP,
    y: STEP * Math.floor(y0 / STEP) - STEP,
    w: STEP * Math.ceil((x1 - x0) / STEP) + 3 * STEP,
    h: STEP * Math.ceil((y1 - y0) / STEP) + 3 * STEP,
  };
  return (
    <>
      {/* Back to front: the last in line, furthest from the door, is drawn first. */}
      <Figures sprites={[...sprites].reverse()} cover={cover} fresh={fresh} w={w} h={h} scale={scale} part={part} />
      <svg width={w * scale} height={h * scale} viewBox={`0 0 ${w} ${h}`} className="pointer-events-none absolute top-0 left-0">
        {shown.map((p, k) => {
          const b = boxes[k];
          return (
            <rect
              key={p.key}
              x={b.x + (b.w * (1 - BODY)) / 2}
              y={b.y + b.h * 0.2}
              width={b.w * BODY}
              height={b.h * 0.8}
              fill="transparent"
              className="pointer-events-auto cursor-pointer"
              onClick={() => onOpen(p.opens, p.title)}
            >
              <title>{`${p.name} · ${p.title}`}</title>
            </rect>
          );
        })}
      </svg>
    </>
  );
}
