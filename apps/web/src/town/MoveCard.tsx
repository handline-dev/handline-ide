// A workspace's building sign while it moves to another machine: a dark card in place of its name and counts, with what is happening and
// how far. The building stays a click to enter; the card's lower part (its stage and bar) opens the move window.
import { Truck } from 'lucide-react';
import type { MouseEvent } from 'react';
import { MOVE_CARD as CARD, MOVE_EDGE, MOVE_INK as INK, MOVE_QUIET as QUIET, MOVE_TRACK } from '#src/town/palette.ts';
import type { Plate } from '#src/town/signs.ts';
import type { MoveStatus } from '#src/town/moveStatus.ts';
import { useOpenMove } from '#src/workspace/MoveTo.tsx';

/** The card over `plate`'s place, its bottom on the plate's: `name` the workspace's name, `status` the move. */
export function MoveCard({ ws, name, plate, status }: { ws: string; name: string; plate: Plate; status: MoveStatus }) {
  const open = useOpenMove(ws);
  const f = plate.font;
  const [pad, row] = [f * 0.5, f * 1.2];
  const line = `${status.title} · ${status.stage}`;
  const small = f * 0.72;
  const w = Math.max(plate.w, f * 12, line.length * small * 0.5 + pad * 2);
  const h = pad * 2 + row * 2 + f * 0.7;
  const [x, y] = [plate.x + plate.w / 2 - w / 2, plate.y + plate.h - h];
  const percent = status.percent === null ? null : `${status.percent}%`;
  const bar = { x: x + pad, y: y + h - pad - f * 0.3, width: w - pad * 2, height: f * 0.3 };
  const press = (e: MouseEvent) => {
    e.stopPropagation();
    if (e.detail < 2) open?.();
  };
  return (
    <g>
      <rect x={x} y={y} width={w} height={h} rx={f * 0.6} fill={CARD} stroke={MOVE_EDGE} strokeWidth={f * 0.08} />
      <g className="pointer-events-none">
        <Truck x={x + pad} y={y + pad + (row - f * 1.1) / 2} width={f * 1.1} height={f * 1.1} color={INK} strokeWidth={2.2} />
        <text x={x + pad + f * 1.5} y={y + pad + row / 2 + f * 0.35} fontSize={f} fontWeight={700} fill={INK}>
          {name}
        </text>
        {percent && (
          <text x={x + w - pad} y={y + pad + row / 2 + f * 0.32} textAnchor="end" fontSize={small} fontWeight={500} fill={QUIET}>
            {percent}
          </text>
        )}
        <text x={x + pad} y={y + pad + row + row / 2 + f * 0.3} fontSize={small} fontWeight={500} fill={QUIET}>
          {line}
        </text>
        <rect {...bar} rx={bar.height / 2} fill={MOVE_TRACK} />
        {status.percent !== null && (
          <rect {...bar} width={Math.max(bar.height, (bar.width * status.percent) / 100)} rx={bar.height / 2} fill="var(--accent)" />
        )}
      </g>
      {open && (
        <rect
          x={x}
          y={y + pad + row}
          width={w}
          height={h - pad - row}
          rx={f * 0.6}
          fill="transparent"
          className="pointer-events-auto cursor-pointer"
          onClick={press}
          onDoubleClick={(e) => e.stopPropagation()}
        >
          <title>Open the move</title>
        </rect>
      )}
    </g>
  );
}
