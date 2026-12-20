// A workspace's building dragged onto another to move it in the person's order (nav.workspace_order), which the sidebar follows. The
// building carried is outlined, and a bar at the side of the one under the pointer shows where it would go.
import { useState, type DragEvent, type ReactNode, type SVGProps } from 'react';
import { moveBefore } from '#src/sidebar/workspaceDrag.ts';
import { hideZone } from '#src/ui/dnd.tsx';
import { useDropTarget, type DropOptions } from '#src/ui/dropTarget.tsx';
import type { Box } from '#src/town/people.ts';
import { SIGN_PLATE } from '#src/town/palette.ts';

type Side = 'left' | 'right';
export type Moving = {
  /** It is the building being dragged. */
  carried: boolean;
  /** Its side the dragged one would go to. */
  side: Side | null;
  onPick: () => void;
  onEnd: () => void;
  drop: DropOptions;
};

/** `order`: the keys of the buildings that can move, in the person's order; `onMove` hears the new order. None for any other building. */
export function useMoving(order: readonly string[], onMove: (keys: string[]) => void): (key: string) => Moving | undefined {
  const [carried, setCarried] = useState<string | null>(null);
  const [spot, setSpot] = useState<{ over: string; side: Side } | null>(null);
  const after = (key: string) => order[order.indexOf(key) + 1] ?? null;
  const nextOf = ({ over, side }: { over: string; side: Side }) => (side === 'left' ? over : after(over));
  const end = () => {
    setCarried(null);
    setSpot(null);
  };
  // A building gone mid-drag (its workspace deleted) gives no dragend.
  if (carried !== null && !order.includes(carried)) end();
  return (key) =>
    order.includes(key)
      ? {
          carried: carried === key,
          side: spot?.over === key ? spot.side : null,
          onPick: () => setCarried(key),
          onEnd: end,
          drop: {
            accepts: () => carried !== null,
            // Kept from the town's picture, which would open it in a window.
            onOver: (e: DragEvent) => {
              e.stopPropagation();
              hideZone();
              if (carried === null) return;
              const r = e.currentTarget.getBoundingClientRect();
              const side = e.clientX < r.left + r.width / 2 ? 'left' : 'right';
              const next = nextOf({ over: key, side });
              const stays = next === carried || next === after(carried);
              setSpot((s) => (stays ? null : s?.over === key && s.side === side ? s : { over: key, side }));
            },
            onLeave: () => setSpot((s) => (s?.over === key ? null : s)),
            onDrop: (e: DragEvent) => {
              e.stopPropagation();
              if (carried === null || !spot) return end();
              const next = nextOf(spot);
              onMove(moveBefore(order, carried, next));
              end();
            },
          },
        }
      : undefined;
}

const NO_DROP: DropOptions = { accepts: () => false, onDrop: () => {} };

/** A building's group in the city's SVG, taking a building dropped on it when it can move. */
export function MovingGroup({ moving, children, ...props }: { moving?: Moving; children: ReactNode } & SVGProps<SVGGElement>) {
  const { handlers } = useDropTarget(moving?.drop ?? NO_DROP);
  return (
    <g {...props} {...handlers}>
      {children}
    </g>
  );
}

/** Where the dragged building would go: a bar in the accent colour at `side` of `box`, as wide on screen at any `scale`, edged in the
 *  signs' dark so it shows on any of the city's colours. */
export function MoveMark({ box, side, scale }: { box: Box; side: Side; scale: number }) {
  const w = 8 / scale;
  return (
    <rect
      className="pointer-events-none"
      x={(side === 'left' ? box.x : box.x + box.w) - w / 2}
      y={box.y - w}
      width={w}
      height={box.h + 2 * w}
      rx={w / 2}
      fill="var(--accent)"
      stroke={SIGN_PLATE}
      strokeWidth={1.5 / scale}
    />
  );
}
