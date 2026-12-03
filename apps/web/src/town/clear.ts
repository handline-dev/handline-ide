// Where an undocked window may stand along the town's width, in px: inside the free span between the docks, never over another window,
// GAP apart from each and from the span's ends. Pure, for the tests.

/** The space an undocked window keeps from the town's edges, the docks and the other windows, in px. */
export const GAP = 16;

/** A window's left and right edge, in px. */
export type Span = readonly [number, number];

const hits = (left: number, width: number, taken: readonly Span[]) => taken.some(([a, b]) => left < b + GAP && left + width > a - GAP);

/** The left edge nearest `want` for a window `width` wide between `lo` and `hi` that covers none of `taken`; with no such place, `want`
 *  kept inside the span. */
export function clearLeft({
  want,
  width,
  taken,
  lo,
  hi,
}: {
  want: number;
  width: number;
  taken: readonly Span[];
  lo: number;
  hi: number;
}): number {
  const inside = (x: number) => Math.max(lo, Math.min(hi - width, x));
  const tries = [want, ...taken.flatMap(([a, b]) => [a - GAP - width, b + GAP])]
    .filter((x) => x >= lo && x + width <= hi && !hits(x, width, taken))
    .sort((p, q) => Math.abs(p - want) - Math.abs(q - want));
  return tries[0] ?? inside(want);
}

/** How far a window from `left` to `right` may grow each way without covering one of `taken`: its least left and most right edge. */
export function reachOf({
  left,
  right,
  taken,
  lo,
  hi,
}: {
  left: number;
  right: number;
  taken: readonly Span[];
  lo: number;
  hi: number;
}): Span {
  const before = taken.filter(([, b]) => b <= left).map(([, b]) => b + GAP);
  const after = taken.filter(([a]) => a >= right).map(([a]) => a - GAP);
  return [Math.min(left, Math.max(lo, ...before)), Math.max(right, Math.min(hi, ...after))];
}

/** Where a float stands, between the docks, and the other floats as drawn, which it keeps clear of. */
export type Bounds = { lo: number; hi: number; taken: Span[] };

/** The bounds in a town `width` px wide whose docks take these shares of it, among `floats` (each at a share `x`, `w` px wide, never wider
 *  than the span between the docks), less the one named `except`. */
export function boundsIn({
  width,
  docks,
  floats,
  except,
}: {
  width: number;
  docks: { left: number; right: number };
  floats: readonly { id: string; x: number; w: number }[];
  except?: string;
}): Bounds {
  const [lo, hi] = [docks.left * width + GAP, (1 - docks.right) * width - GAP];
  const taken = floats
    .filter((f) => f.id !== except)
    .map((f) => {
      const w = Math.min(f.w, hi - lo);
      const l = Math.max(lo, Math.min(hi - w, f.x * width));
      return [l, l + w] as const;
    });
  return { lo, hi, taken };
}
