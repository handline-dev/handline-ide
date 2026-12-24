// Over an office whose workspace is moving to another device: the card of its building (MoveCard.tsx) at the top, saying what is
// happening and how far. Its agents stay where they are, paused, and a click on one reads its chat as usual; the lower part of the card
// opens the move window.
import { Truck } from 'lucide-react';
import { MOVE_CARD, MOVE_EDGE, MOVE_INK, MOVE_QUIET, MOVE_TRACK } from '#src/town/palette.ts';
import { useMoveStatuses } from '#src/town/moveStatus.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { useOpenMove } from '#src/workspace/MoveTo.tsx';

export function OfficeMove({ ws }: { ws: string }) {
  const status = useMoveStatuses().get(ws);
  const open = useOpenMove(ws);
  const { leftCover, rightCover } = useTownShown();
  if (!status) return null;
  const pct = status.percent;
  return (
    <div className="pointer-events-none absolute top-3 z-20 flex justify-center px-3" style={{ left: leftCover, right: rightCover }}>
      <div
        data-no-walk
        className="pointer-events-auto w-80 max-w-full rounded-lg border px-3 pt-2.5 pb-3 shadow-popover"
        style={{ background: MOVE_CARD, color: MOVE_INK, borderColor: MOVE_EDGE }}
      >
        <div className="flex items-center gap-2">
          <Truck size={15} />
          <span className="flex-1 truncate text-sm font-semibold">{status.title}</span>
          {pct !== null && (
            <span className="text-xs" style={{ color: MOVE_QUIET }}>
              {pct}%
            </span>
          )}
        </div>
        <button
          type="button"
          disabled={!open}
          onClick={open ?? undefined}
          className="mt-1 block w-full cursor-pointer text-left outline-none disabled:cursor-default"
        >
          <span className="block truncate text-xs" style={{ color: MOVE_QUIET }}>
            {status.detail} · agents paused
          </span>
          <span className="mt-2 block h-1.5 overflow-hidden rounded-full" style={{ background: MOVE_TRACK }}>
            <span className="block h-full rounded-full bg-accent" style={{ width: `${pct ?? 0}%` }} />
          </span>
        </button>
      </div>
    </div>
  );
}
