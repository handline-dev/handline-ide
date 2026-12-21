type Point = { at: string; left: number | null };

/** What `points` read at a time: a point's own level, or the line between the two around it; null outside them and across a gap. */
export function levelAt(points: readonly Point[], at: string): number | null {
  const t = Date.parse(at);
  const next = points.findIndex((p) => Date.parse(p.at) >= t);
  if (next < 0) return null;
  const b = points[next];
  if (Date.parse(b.at) === t) return b.left;
  const a = points[next - 1];
  if (!a || a.left === null || b.left === null) return null;
  return a.left + ((b.left - a.left) * (t - Date.parse(a.at))) / (Date.parse(b.at) - Date.parse(a.at));
}
