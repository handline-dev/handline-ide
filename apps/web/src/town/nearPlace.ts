// Where the nearby window goes among the town's windows (Windows.tsx, nearTab.ts).
import type { Size } from '#src/layout/tree.ts';
import { freeOf, GAP, inSight, last, mostIn, other, sideOf, unfilled, WIN_W, type Side, type Windows } from '#src/town/windows.ts';

/** Floating in the free place, the right first or `at`, where it floats already, so a window closing elsewhere does not move it; with no
 *  room, a preview tab in the `kept` tab bar, else the last of the window without `keyed`, the one with the keys. */
export function nearIn({
  width,
  w,
  min,
  keyed,
  kept,
  at,
}: {
  width: number;
  w: Windows;
  min: Size;
  keyed?: Side;
  kept?: string | null;
  at?: Side | null;
}): {
  side: Side;
  width: number;
  pane?: string;
} {
  const own = w.fill ? unfilled(w) : w;
  const free = freeOf(w, at ?? 'right');
  const room = free ? mostIn({ width, w: own, side: free, min }) : 0;
  if (free && (!w[other(free)] || room >= Math.min(WIN_W, min.w))) return { side: free, width: Math.min(WIN_W, room) };
  const seen = (['right', 'left'] as const).filter((s) => inSight(w, s));
  const there = kept ? sideOf(w, kept) : undefined;
  if (there && seen.includes(there)) return { side: there, width: 0, pane: kept! };
  const side = seen.find((s) => s !== keyed) ?? seen[0];
  // Every window slid out or folded, the town is clear for it.
  if (!side) return { side: 'right', width: Math.max(0, Math.min(WIN_W, width - 2 * GAP)) };
  return { side, width: 0, pane: last(w[side]!.root).id };
}
