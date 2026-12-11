// An account's usage over time as SVG path data: percent left against time, a gap where no sample was read. Pure.

export type Point = { at: string; left: number | null };

/** The path of `points` in a box `w` by `h` from `from` to `to` (ms), percent left up: 100% at the top; a null breaks it. */
export function leftPath({ points, from, to, w, h }: { points: readonly Point[]; from: number; to: number; w: number; h: number }): string {
  const span = Math.max(1, to - from);
  let d = '';
  let pen = false;
  for (const p of points) {
    if (p.left === null) {
      pen = false;
      continue;
    }
    const x = ((Date.parse(p.at) - from) / span) * w;
    const y = h - (Math.min(100, Math.max(0, p.left)) / 100) * h;
    d += `${pen ? 'L' : 'M'}${x.toFixed(1)},${y.toFixed(1)}`;
    pen = true;
  }
  return d;
}

/** The times of `window`'s resets from `from` to `to` (ms). */
export const resetMarks = ({
  resets,
  window,
  from,
  to,
}: {
  resets: readonly { at: string; window: string }[] | undefined;
  window: '5h' | '7d';
  from: number;
  to: number;
}) => (resets ?? []).filter((r) => r.window === window && Date.parse(r.at) >= from && Date.parse(r.at) <= to).map((r) => r.at);
